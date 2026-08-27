package runtime

import (
	"context"
	"errors"
	"fmt"
	"time"

	"LiveFlowStudio/internal/accesscontrol"
	"LiveFlowStudio/internal/tiktok"
	livehttp "github.com/PirateTok/live-go/http"
)

var liveReconnectDelays = []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}

func defaultAutoLiveIntervals() []time.Duration {
	return []time.Duration{10 * time.Second}
}

func jitterAutoLiveDelay(base time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	spread := base / 10
	if spread <= 0 {
		return base
	}
	offset := time.Duration(time.Now().UnixNano()%int64(2*spread+1)) - spread
	return base + offset
}

func waitForContext(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *Service) verifyAutoLiveAuthorization(ctx context.Context, username string) error {
	s.mu.RLock()
	token := s.authAccessToken
	deviceToken := s.authDeviceToken
	userID := s.authUserID
	authorizedUsername := s.authorizedUsername
	verifier := s.usernameAccess
	s.mu.RUnlock()
	username = accesscontrol.NormalizeTikTokUsername(username)
	if token == "" || deviceToken == "" || userID == "" || authorizedUsername == "" || username != authorizedUsername {
		return errors.New("the authenticated TikTok assignment is no longer available")
	}
	if verifier == nil {
		return errors.New("Supabase authorization verifier is not configured")
	}
	if err := verifier.VerifyAuthenticatedAssignment(ctx, token, deviceToken, userID, username); err != nil {
		return fmt.Errorf("revalidate Supabase assignment: %w", err)
	}
	return nil
}

func (s *Service) setAutoLivePaused(paused bool) {
	s.autoLiveMu.Lock()
	s.autoLivePaused = paused
	s.autoLiveMu.Unlock()
}

func (s *Service) resumeAutoLiveMonitoring(initialDelay time.Duration) {
	s.setAutoLivePaused(false)
	s.startAutoLiveMonitoring(initialDelay)
}

func (s *Service) startAutoLiveMonitoring(initialDelay time.Duration) {
	settings, err := s.store.SetupSettings(s.ctx)
	if err != nil {
		s.monitor.Add("live", "Auto LIVE monitor unavailable", err.Error(), "warning")
		return
	}
	username := accesscontrol.NormalizeTikTokUsername(settings.TikTokUsername)
	s.mu.RLock()
	authorized := username != "" && username == s.authorizedUsername
	connectorRunning := s.connectorCancel != nil || s.live
	s.mu.RUnlock()
	if !authorized || connectorRunning {
		return
	}

	s.autoLiveMu.Lock()
	if s.autoLivePaused || s.autoLiveCancel != nil {
		s.autoLiveMu.Unlock()
		return
	}
	monitorCtx, cancel := context.WithCancel(s.ctx)
	done := make(chan struct{})
	s.autoLiveCancel = cancel
	s.autoLiveDone = done
	s.autoLiveMu.Unlock()

	go s.runAutoLiveMonitor(monitorCtx, done, username, initialDelay)
}

func (s *Service) scheduleAutoLiveMonitoring(delay time.Duration) {
	go func() {
		if waitForContext(s.ctx, delay) {
			s.startAutoLiveMonitoring(0)
		}
	}()
}

func (s *Service) stopAutoLiveMonitoring(pause bool) {
	s.autoLiveMu.Lock()
	if pause {
		s.autoLivePaused = true
	}
	cancel := s.autoLiveCancel
	done := s.autoLiveDone
	s.autoLiveMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (s *Service) runAutoLiveMonitor(ctx context.Context, done chan struct{}, username string, initialDelay time.Duration) {
	defer func() {
		s.autoLiveMu.Lock()
		if s.autoLiveDone == done {
			s.autoLiveCancel = nil
			s.autoLiveDone = nil
		}
		s.autoLiveMu.Unlock()
		close(done)
	}()
	if !waitForContext(ctx, initialDelay) {
		return
	}

	offlineAttempt := 0
	errorAttempt := 0
	blockedAttempt := 0
	for ctx.Err() == nil {
		s.publish("live.status", tiktok.Lifecycle{State: "checking", Detail: fmt.Sprintf("Checking whether @%s is LIVE", username)})
		online, err := s.liveOnlineChecker(ctx, username)
		if ctx.Err() != nil {
			return
		}
		if err == nil && online {
			authCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			err = s.autoLiveAuthorizer(authCtx, username)
			cancel()
			if err == nil {
				if err = s.startLiveConnector(username); err == nil {
					s.monitor.Add("live", "TikTok LIVE detected", "Auto-connecting to @"+username, "success")
					return
				}
			}
		}

		baseDelay := s.autoLiveIntervals[min(offlineAttempt, len(s.autoLiveIntervals)-1)]
		state := "monitoring"
		detail := fmt.Sprintf("@%s is offline; checking again in %%s", username)
		var blocked *livehttp.TikTokBlockedError
		if errors.As(err, &blocked) && (blocked.StatusCode == 403 || blocked.StatusCode == 429) {
			baseDelay = s.autoLiveBlocked[min(blockedAttempt, len(s.autoLiveBlocked)-1)]
			if blocked.RetryAfter > baseDelay {
				baseDelay = blocked.RetryAfter
			}
			blockedAttempt++
			errorAttempt = 0
			state = "backoff"
			detail = fmt.Sprintf("TikTok returned HTTP %d; pausing checks for %%s", blocked.StatusCode)
		} else if err != nil {
			baseDelay = s.autoLiveErrors[min(errorAttempt, len(s.autoLiveErrors)-1)]
			errorAttempt++
			blockedAttempt = 0
			state = "backoff"
			detail = "LIVE check failed; slowing down for %s"
		} else {
			blockedAttempt = 0
			errorAttempt = 0
			offlineAttempt++
		}
		delay := s.autoLiveJitter(baseDelay)
		if err != nil {
			s.monitor.Add("live", "Auto LIVE check delayed", err.Error(), "warning")
		}
		s.publish("live.status", tiktok.Lifecycle{State: state, Detail: fmt.Sprintf(detail, delay.Round(time.Second))})
		if !waitForContext(ctx, delay) {
			return
		}
	}
}

func (s *Service) startLiveConnector(username string) error {
	username = accesscontrol.NormalizeTikTokUsername(username)
	if username == "" {
		return errors.New("tiktok username is required")
	}
	connectorCtx, cancel := context.WithCancel(s.ctx)
	done := make(chan struct{})
	s.mu.Lock()
	if s.connectorCancel != nil {
		s.mu.Unlock()
		cancel()
		return errors.New("TikTok LIVE connector is already running")
	}
	s.connectorCancel = cancel
	s.connectorDone = done
	s.liveUsername = username
	realtime := s.cloudRealtime
	s.mu.Unlock()
	if realtime != nil {
		realtime.SetUsername(username)
	}
	go s.runLiveConnector(connectorCtx, done, username)
	return nil
}

func (s *Service) runLiveConnector(ctx context.Context, done chan struct{}, username string) {
	defer close(done)
	for attempt := 0; attempt <= len(liveReconnectDelays); attempt++ {
		err := s.liveRunner(ctx, username, s.ingest)
		if ctx.Err() != nil || errors.Is(err, tiktok.ErrLiveEnded) {
			break
		}
		if attempt == len(liveReconnectDelays) {
			s.monitor.Add("live", "TikTok connector paused", "Returning to lightweight LIVE monitoring", "warning")
			break
		}
		delay := liveReconnectDelays[attempt]
		s.monitor.Add("live", "Connector supervisor retry", fmt.Sprintf("retry in %s", delay), "warning")
		if !waitForContext(ctx, delay) {
			return
		}
	}

	s.mu.Lock()
	if s.connectorDone != done {
		s.mu.Unlock()
		return
	}
	s.connectorCancel = nil
	s.connectorDone = nil
	s.live = false
	s.liveUsername = ""
	s.sessionID = ""
	setupUsername := s.setupUsername
	realtime := s.cloudRealtime
	s.mu.Unlock()
	if realtime != nil {
		realtime.SetUsername(setupUsername)
	}
	if ctx.Err() == nil {
		s.publish("live.status", tiktok.Lifecycle{
			State:  "monitoring",
			Detail: fmt.Sprintf("LIVE listener stopped; checking again in %s", s.autoLiveRestart.Round(time.Second)),
		})
		s.scheduleAutoLiveMonitoring(s.autoLiveRestart)
	}
}

func (s *Service) disconnectLiveConnector() {
	s.mu.Lock()
	cancel := s.connectorCancel
	done := s.connectorDone
	previousSession := s.sessionID
	previousUsername := s.liveUsername
	if previousUsername == "" {
		previousUsername = s.setupUsername
	}
	s.connectorCancel = nil
	s.connectorDone = nil
	s.live = false
	s.sessionID = ""
	s.liveUsername = ""
	setupUsername := s.setupUsername
	realtime := s.cloudRealtime
	s.eventCatalog.Online = false
	s.mu.Unlock()
	// End the old username-scoped cloud room before switching publisher
	// identity. Otherwise its Durable Object can retain Goals, Widgets, and
	// Screen queues after a username change or logout.
	s.endRealtimeRoomFor(previousUsername, previousSession)
	if realtime != nil {
		realtime.SetUsername(setupUsername)
	}
	s.resetOverlayWidgetStates()
	s.publish("tiktok.catalog", s.EventCatalog())
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	s.resetActionSession()
}
