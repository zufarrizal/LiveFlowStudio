package runtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"LiveFlowStudio/internal/accesscontrol"
	"LiveFlowStudio/internal/apperrors"
	"LiveFlowStudio/internal/cloudoverlay"
	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/engine"
	"LiveFlowStudio/internal/hostcounter"
	"LiveFlowStudio/internal/integrations"
	"LiveFlowStudio/internal/localsecrets"
	"LiveFlowStudio/internal/mediaassets"
	"LiveFlowStudio/internal/monitor"
	"LiveFlowStudio/internal/overlay"
	"LiveFlowStudio/internal/redact"
	"LiveFlowStudio/internal/saweria"
	"LiveFlowStudio/internal/soundlibrary"
	"LiveFlowStudio/internal/store"
	"LiveFlowStudio/internal/tiktok"
	"github.com/google/uuid"
)

type EmitFunc func(topic string, data interface{})

type SoundLibraryClient interface {
	Search(context.Context, string) ([]domain.SoundLibraryItem, error)
	PreviewDataURL(context.Context, string) (string, error)
	Download(context.Context, string, string) (string, error)
	ValidateAudioURL(string) error
}

type LocalAudioPlayer interface {
	Play(context.Context, string, int) error
	Close(context.Context) error
}

const (
	localAccountOwner            = "local"
	manualTestMaximumRepeats     = 100
	simulatedGiftMinimumInterval = 200 * time.Millisecond
	simulatedGiftMaximumInterval = time.Second
)

type Options struct {
	DatabasePath           string
	OverlayAddress         string
	ManualTestDelay        time.Duration
	SupabaseURL            string
	SupabasePublishableKey string
	CloudOverlayURL        string
	IntegrationVault       localsecrets.Vault
	LiveOnlineChecker      func(context.Context, string) (bool, error)
	LiveRunner             func(context.Context, string, chan<- domain.NormalizedEvent) error
	AutoLiveAuthorizer     func(context.Context, string) error
	AutoLiveIntervals      []time.Duration
	AutoLiveErrorDelays    []time.Duration
	AutoLiveBlockedDelays  []time.Duration
	AutoLiveRestartDelay   time.Duration
	AutoLiveJitter         func(time.Duration) time.Duration
	SoundLibrary           SoundLibraryClient
	LocalAudioPlayer       LocalAudioPlayer
}

type Service struct {
	ctx                    context.Context
	cancel                 context.CancelFunc
	store                  *store.Store
	monitor                *monitor.Monitor
	overlay                *overlay.Server
	hostCounter            *hostcounter.Server
	engine                 *engine.Engine
	actionDispatcher       *actionDispatcher
	executionHistory       *actionExecutionHistory
	executionPublishMu     sync.Mutex
	tiktok                 *tiktok.Adapter
	saweria                *saweria.Client
	ingest                 chan domain.NormalizedEvent
	emit                   EmitFunc
	mu                     sync.RWMutex
	presetMu               sync.RWMutex
	engineRefreshMu        sync.Mutex
	backgroundMu           sync.Mutex
	backgroundWG           sync.WaitGroup
	backgroundClosing      bool
	goals                  *goalRuntime
	widgets                *widgetRuntime
	cloudConfigMu          sync.Mutex
	credentialMu           sync.RWMutex
	live                   bool
	liveUsername           string
	sessionID              string
	eventCatalog           domain.TikTokEventCatalog
	catalogVersion         uint64
	connectorCancel        context.CancelFunc
	connectorDone          chan struct{}
	autoLiveMu             sync.Mutex
	autoLiveCancel         context.CancelFunc
	autoLiveDone           chan struct{}
	autoLivePaused         bool
	liveOnlineChecker      func(context.Context, string) (bool, error)
	liveRunner             func(context.Context, string, chan<- domain.NormalizedEvent) error
	autoLiveAuthorizer     func(context.Context, string) error
	autoLiveIntervals      []time.Duration
	autoLiveErrors         []time.Duration
	autoLiveBlocked        []time.Duration
	autoLiveRestart        time.Duration
	autoLiveJitter         func(time.Duration) time.Duration
	saweriaMu              sync.Mutex
	saweriaCancel          context.CancelFunc
	saweriaDone            chan struct{}
	saweriaGeneration      uint64
	saweriaStatus          domain.SaweriaConnectionStatus
	simulatedID            atomic.Int64
	manualTestDelay        time.Duration
	manualTestWait         func(context.Context, time.Duration) error
	giftSimulationInterval func() time.Duration
	giftSimulationWait     func(context.Context, time.Duration) error
	minecraftKey           string
	integrationVault       localsecrets.Vault
	integrationSecrets     localsecrets.IntegrationCredentials
	credentialOwner        string
	keystrokeExecutor      func(context.Context, string, time.Duration, int) error
	keystrokeExecution     sync.Mutex
	keystrokeSafetyMu      sync.Mutex
	keystrokesStopped      bool
	keystrokeSequence      uint64
	keystrokeCancels       map[uint64]context.CancelFunc
	keystrokePresses       []time.Time
	soundLibrary           SoundLibraryClient
	localAudioPlayer       LocalAudioPlayer
	usernameAccess         *accesscontrol.Supabase
	audioDirectory         string
	pictureDirectory       string
	videoDirectory         string
	giftDirectory          string
	cloudRealtime          *cloudoverlay.RealtimePublisher
	overlayID              string
	setupUsername          string
	authorizedUsername     string
	authAccessToken        string
	authUserID             string
	authRequired           bool
	sessionReplacedHandler func()
}

func New(parent context.Context, emit EmitFunc) (*Service, error) {
	return NewWithOptions(parent, emit, Options{
		ManualTestDelay: 5 * time.Second, SupabaseURL: accesscontrol.DefaultProjectURL, SupabasePublishableKey: accesscontrol.DefaultPublishableKey, CloudOverlayURL: cloudoverlay.DefaultBaseURL,
	})
}

func NewWithOptions(parent context.Context, emit EmitFunc, options Options) (*Service, error) {
	ctx, cancel := context.WithCancel(parent)
	var usernameAccess *accesscontrol.Supabase
	if strings.TrimSpace(options.SupabaseURL) != "" || strings.TrimSpace(options.SupabasePublishableKey) != "" {
		var err error
		usernameAccess, err = accesscontrol.NewSupabase(options.SupabaseURL, options.SupabasePublishableKey)
		if err != nil {
			cancel()
			return nil, err
		}
	}
	repo, err := store.Open(options.DatabasePath)
	if err != nil {
		cancel()
		return nil, err
	}
	credentialVault := options.IntegrationVault
	if credentialVault == nil {
		if executable := strings.ToLower(filepath.Base(os.Args[0])); strings.HasSuffix(executable, ".test") || strings.HasSuffix(executable, ".test.exe") {
			credentialVault = localsecrets.NewMemoryVault()
		} else {
			credentialVault = localsecrets.NewDefaultVault()
		}
	}
	integrationSecrets, err := migrateIntegrationCredentials(ctx, repo, credentialVault, localAccountOwner)
	if err != nil {
		repo.Close()
		cancel()
		return nil, err
	}
	soundLibraryClient := options.SoundLibrary
	if soundLibraryClient == nil {
		soundLibraryClient = soundlibrary.New()
	}
	s := &Service{ctx: ctx, cancel: cancel, store: repo, ingest: make(chan domain.NormalizedEvent, 10000), emit: emit,
		eventCatalog: emptyEventCatalog(), soundLibrary: soundLibraryClient, usernameAccess: usernameAccess, saweria: saweria.New(),
		authRequired:           true,
		executionHistory:       newActionExecutionHistory(defaultActionExecutionHistoryLimit),
		manualTestDelay:        max(options.ManualTestDelay, 0),
		giftSimulationInterval: randomGiftSimulationInterval,
		keystrokeExecutor:      integrations.SimulateKeystroke,
		integrationVault:       credentialVault,
		integrationSecrets:     integrationSecrets,
		credentialOwner:        localAccountOwner,
		keystrokeCancels:       make(map[uint64]context.CancelFunc),
		saweriaStatus:          domain.SaweriaConnectionStatus{State: "disabled", Detail: "Save a Saweria stream key to enable donation events."},
		goals:                  newGoalRuntime(),
		widgets:                newWidgetRuntime(),
		audioDirectory:         filepath.Join(filepath.Dir(repo.Path()), "media", "audio"),
		pictureDirectory:       filepath.Join(filepath.Dir(repo.Path()), "media", "pictures"),
		videoDirectory:         filepath.Join(filepath.Dir(repo.Path()), "media", "videos"),
		giftDirectory:          filepath.Join(filepath.Dir(repo.Path()), "media", "gifts")}
	s.liveOnlineChecker = options.LiveOnlineChecker
	if s.liveOnlineChecker == nil {
		s.liveOnlineChecker = tiktok.CheckOnline
	}
	s.liveRunner = options.LiveRunner
	if s.liveRunner == nil {
		s.liveRunner = func(ctx context.Context, username string, out chan<- domain.NormalizedEvent) error {
			return s.tiktok.Run(ctx, username, out)
		}
	}
	s.autoLiveAuthorizer = options.AutoLiveAuthorizer
	if s.autoLiveAuthorizer == nil {
		s.autoLiveAuthorizer = s.verifyAutoLiveAuthorization
	}
	s.autoLiveIntervals = append([]time.Duration(nil), options.AutoLiveIntervals...)
	if len(s.autoLiveIntervals) == 0 {
		s.autoLiveIntervals = defaultAutoLiveIntervals()
	}
	s.autoLiveErrors = append([]time.Duration(nil), options.AutoLiveErrorDelays...)
	if len(s.autoLiveErrors) == 0 {
		s.autoLiveErrors = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute}
	}
	s.autoLiveBlocked = append([]time.Duration(nil), options.AutoLiveBlockedDelays...)
	if len(s.autoLiveBlocked) == 0 {
		s.autoLiveBlocked = []time.Duration{5 * time.Minute, 15 * time.Minute, 30 * time.Minute}
	}
	s.autoLiveRestart = options.AutoLiveRestartDelay
	if s.autoLiveRestart <= 0 {
		s.autoLiveRestart = 15 * time.Second
	}
	s.autoLiveJitter = options.AutoLiveJitter
	if s.autoLiveJitter == nil {
		s.autoLiveJitter = jitterAutoLiveDelay
	}
	initialGoals, err := repo.ListGoals(ctx)
	if err != nil {
		repo.Close()
		cancel()
		return nil, err
	}
	s.setGoalActiveGoals(initialGoals)
	initialWidgets, err := repo.ListOverlayWidgets(ctx)
	if err != nil {
		repo.Close()
		cancel()
		return nil, err
	}
	s.setWidgetActiveSettings(initialWidgets)
	s.monitor = monitor.New(500, func(item domain.MonitorItem) { s.publish("runtime.monitor", item) })
	screens, err := repo.ListOverlayScreens(ctx)
	if err != nil {
		repo.Close()
		cancel()
		return nil, err
	}
	setup, err := repo.SetupSettings(ctx)
	if err != nil {
		repo.Close()
		cancel()
		return nil, err
	}
	if strings.TrimSpace(options.CloudOverlayURL) != "" && setup.PublicOverlayURL == "" {
		setup.PublicOverlayURL = strings.TrimRight(strings.TrimSpace(options.CloudOverlayURL), "/")
		if _, err := repo.SaveSetupSettings(ctx, setup); err != nil {
			repo.Close()
			cancel()
			return nil, err
		}
	}
	s.setupUsername = accesscontrol.NormalizeTikTokUsername(setup.TikTokUsername)
	overlayAddress := options.OverlayAddress
	if overlayAddress == "" {
		overlayAddress = "127.0.0.1:18080"
	}
	s.overlay, err = overlay.NewConfigured(overlayAddress, screens, func(screen domain.OverlayScreen) { s.publish("overlay.status", s.displayOverlayScreen(screen)) }, func(job domain.ExecutionJob, state string) {
		s.monitor.Add("overlay", "Overlay "+state, job.Name, "success")
	})
	if err != nil {
		repo.Close()
		cancel()
		return nil, err
	}
	s.overlay.SetAudioDirectory(s.audioDirectory)
	s.overlay.SetPictureDirectory(s.pictureDirectory)
	s.overlay.SetVideoDirectory(s.videoDirectory)
	s.overlay.SetGiftDirectory(s.giftDirectory)
	if err := s.overlay.Start(); err != nil {
		repo.Close()
		cancel()
		return nil, err
	}
	hostCounter, hostCounterErr := hostcounter.New(ctx, "")
	if hostCounterErr == nil {
		hostCounterErr = hostCounter.Start()
	}
	if hostCounterErr != nil {
		s.monitor.Add("integration", "Host Counter unavailable", hostCounterErr.Error(), "warning")
	} else {
		s.hostCounter = hostCounter
		s.monitor.Add("integration", "Host Counter bridge ready", "http://"+hostCounter.Address(), "success")
	}
	if s.cloudRealtime != nil {
		s.cloudRealtime.SetOverlayID(s.overlayID)
	}
	s.monitor.Add("overlay", "Local media server ready", "http://"+s.overlay.Address(), "success")
	s.engine = engine.New(repo, s, s.monitor, runtimeCapabilities())
	s.engine.SetEffectExecutor(s.executeEffects)
	s.engine.SetEffectObserver(s.publishActionEffect)
	s.actionDispatcher = newActionDispatcher(s.ctx, defaultActionDispatchLimit, defaultActionConcurrency, s.executeDispatchedAction, s.actionExecutionTargets, s.publishActionExecution, s.monitor)
	s.engine.SetJobDispatcher(s.actionDispatcher.Dispatch)
	if err := s.engine.Refresh(ctx); err != nil {
		_ = s.actionDispatcher.Close(context.Background())
		if s.hostCounter != nil {
			_ = s.hostCounter.Close(context.Background())
		}
		s.overlay.Close(context.Background())
		repo.Close()
		cancel()
		return nil, err
	}
	s.localAudioPlayer = options.LocalAudioPlayer
	if s.localAudioPlayer == nil {
		s.localAudioPlayer = integrations.NewAudioPlayer(s.ctx)
	}
	// Loading local configuration must never activate automation before an
	// authenticated Supabase assignment has been verified.
	s.engine.SetEnabled(false)
	s.tiktok = tiktok.New(s.handleLifecycle)
	s.runBackground(s.ingestLoop)
	s.runBackground(s.goalBroadcastLoop)
	startupUsername := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(setup.TikTokUsername), "@"))
	s.scheduleGiftCatalogLoad(startupUsername)
	s.monitor.Add("system", "Application ready", "Live event processing started", "success")
	return s, nil
}

func (s *Service) newRealtimePublisher(baseURL, token string) (*cloudoverlay.RealtimePublisher, error) {
	publisher, err := cloudoverlay.NewRealtimePublisher(s.ctx, baseURL, token, func(status cloudoverlay.RealtimeStatus) {
		level := "warning"
		title := "Online overlays disconnected"
		if status.Connected {
			level = "success"
			title = "Online overlays connected"
		}
		s.monitor.Add("overlay", title, fmt.Sprintf("Overlay %s · %s", status.OverlayID, status.Detail), level)
		s.publishOverlayScreenStatuses()
	}, func(overlayID string) {
		s.runBackground(func() { s.syncRealtimeSession(overlayID) })
	})
	if err != nil {
		return nil, err
	}
	publisher.SetSessionReplacedHandler(s.notifySessionReplaced)
	publisher.SetMediaHandler(func(request cloudoverlay.MediaRequest) cloudoverlay.MediaResponse {
		switch request.Kind {
		case "picture":
			return cloudoverlay.ReadPictureAsset(request, s.pictureDirectory)
		default:
			return cloudoverlay.ReadVideoAsset(request, s.videoDirectory)
		}
	})
	publisher.SetScreenStatusHandler(func(cloudoverlay.ScreenStatus) {
		s.publishOverlayScreenStatuses()
	})
	return publisher, nil
}

func (s *Service) SetSessionReplacedHandler(handler func()) {
	s.mu.Lock()
	s.sessionReplacedHandler = handler
	s.mu.Unlock()
}

func (s *Service) notifySessionReplaced() {
	s.mu.RLock()
	handler := s.sessionReplacedHandler
	s.mu.RUnlock()
	if handler != nil {
		handler()
	}
}

func (s *Service) publish(topic string, data interface{}) {
	if s.emit != nil {
		s.emit(topic, data)
	}
}

func (s *Service) publishActionExecution(item domain.ActionExecutionItem) {
	s.executionPublishMu.Lock()
	defer s.executionPublishMu.Unlock()
	if !s.executionHistory.RecordExecution(item) {
		return
	}
	s.publish("action.execution", item)
}

func (s *Service) resetActionExecutionHistory() {
	s.executionPublishMu.Lock()
	defer s.executionPublishMu.Unlock()
	s.resetActionSession()
	s.executionHistory.Clear()
}

func runtimeCapabilities() domain.CapabilitySet {
	capabilities := domain.CapabilitySet{}
	for trigger, supported := range tiktok.Capabilities() {
		capabilities[trigger] = supported
	}
	capabilities[domain.TriggerSaweria] = true
	capabilities[domain.TriggerSaweriaDonation] = true
	capabilities[domain.TriggerSaweriaMediaShare] = true
	return capabilities
}

func isSaweriaEvent(event domain.NormalizedEvent) bool {
	return event.Trigger == domain.TriggerSaweriaDonation || event.Trigger == domain.TriggerSaweriaMediaShare || strings.HasPrefix(event.SessionID, "saweria:")
}

func (s *Service) setSaweriaStatus(generation uint64, configured bool, state, detail string) {
	s.saweriaMu.Lock()
	if generation != s.saweriaGeneration {
		s.saweriaMu.Unlock()
		return
	}
	status := domain.SaweriaConnectionStatus{Configured: configured, Connected: state == "connected", State: state, Detail: detail, UpdatedAt: time.Now().UTC()}
	s.saweriaStatus = status
	s.saweriaMu.Unlock()
	s.publish("saweria.status", status)
}

func (s *Service) stopSaweria() {
	s.saweriaMu.Lock()
	s.saweriaGeneration++
	cancel := s.saweriaCancel
	done := s.saweriaDone
	s.saweriaCancel = nil
	s.saweriaDone = nil
	status := domain.SaweriaConnectionStatus{State: "disabled", Detail: "Saweria listener is disabled.", UpdatedAt: time.Now().UTC()}
	s.saweriaStatus = status
	s.saweriaMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	s.publish("saweria.status", status)
}

func (s *Service) configureSaweria(streamKey string) {
	s.stopSaweria()
	streamKey = strings.TrimSpace(streamKey)
	if streamKey == "" || !s.hasAuthorizedSession() || s.saweria == nil {
		return
	}
	s.saweriaMu.Lock()
	s.saweriaGeneration++
	generation := s.saweriaGeneration
	listenerContext, cancel := context.WithCancel(s.ctx)
	done := make(chan struct{})
	s.saweriaCancel = cancel
	s.saweriaDone = done
	s.saweriaStatus = domain.SaweriaConnectionStatus{Configured: true, State: "connecting", Detail: "Connecting to Saweria Alert and MediaShare...", UpdatedAt: time.Now().UTC()}
	status := s.saweriaStatus
	s.saweriaMu.Unlock()
	s.publish("saweria.status", status)
	started := s.runBackground(func() {
		defer close(done)
		err := s.saweria.Run(listenerContext, streamKey, s.ingest, func(state, detail string) {
			s.setSaweriaStatus(generation, true, state, detail)
		})
		if err != nil && listenerContext.Err() == nil {
			s.setSaweriaStatus(generation, true, "error", "Saweria listener stopped unexpectedly; save Setup to retry.")
		}
	})
	if !started {
		cancel()
		close(done)
		s.setSaweriaStatus(generation, true, "error", "Saweria listener could not be started.")
	}
}

func (s *Service) runBackground(task func()) bool {
	s.backgroundMu.Lock()
	if s.backgroundClosing || s.ctx.Err() != nil {
		s.backgroundMu.Unlock()
		return false
	}
	s.backgroundWG.Add(1)
	s.backgroundMu.Unlock()
	go func() {
		defer s.backgroundWG.Done()
		task()
	}()
	return true
}

func (s *Service) stopBackground() {
	s.backgroundMu.Lock()
	s.backgroundClosing = true
	s.backgroundMu.Unlock()
	s.backgroundWG.Wait()
}

func (s *Service) ingestLoop() {
	likeGoalTicker := time.NewTicker(250 * time.Millisecond)
	defer likeGoalTicker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-likeGoalTicker.C:
			s.flushLikeGoal()
		case event := <-s.ingest:
			if !s.acceptEventRoom(event) {
				continue
			}
			if event.WidgetSnapshot != nil {
				if snapshot, applied := s.applyOverlayWidgetSnapshot(*event.WidgetSnapshot); applied {
					s.publishRealtimeWidgetSnapshot(snapshot)
				}
			}
			if event.Historical {
				s.processOverlayWidgetEvent(event)
				s.publishRealtimeWidgetEvent(event)
				continue
			}
			if !event.Simulated {
				s.publish("activity.audit", event)
				if !isSaweriaEvent(event) {
					if s.hostCounter != nil {
						s.hostCounter.GiftFinal(event)
					}
					s.publish("tiktok.audit", event)
				}
			}
			s.observeCatalog(event)
			s.processGoalEvent(event)
			s.processOverlayWidgetEvent(event)
			s.publishRealtimeWidgetEvent(event)
			s.engine.Process(s.ctx, event)
		}
	}
}

func (s *Service) acceptEventRoom(event domain.NormalizedEvent) bool {
	if event.Simulated {
		return true
	}
	if isSaweriaEvent(event) {
		return s.hasAuthorizedSession()
	}
	eventRoomID := strings.TrimSpace(event.SessionID)
	if eventRoomID == "" {
		return false
	}
	s.mu.RLock()
	activeRoomID := strings.TrimSpace(s.sessionID)
	s.mu.RUnlock()
	return activeRoomID != "" && eventRoomID == activeRoomID
}

func (s *Service) Close() error {
	s.stopSaweria()
	s.cancel()
	s.DisconnectLive()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var errs []error
	if s.actionDispatcher != nil {
		if err := s.actionDispatcher.Close(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if s.localAudioPlayer != nil {
		if err := s.localAudioPlayer.Close(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	s.stopBackground()
	if s.cloudRealtime != nil {
		if err := s.cloudRealtime.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if s.hostCounter != nil {
		if err := s.hostCounter.Close(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if s.overlay != nil {
		if err := s.overlay.Close(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if s.store != nil {
		if err := s.store.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) handleLifecycle(lifecycle tiktok.Lifecycle) {
	s.mu.Lock()
	previousSession := s.sessionID
	switch lifecycle.State {
	case "connected":
		s.live = true
		s.sessionID = lifecycle.SessionID
	case "ended", "disconnected", "error":
		s.live = false
		if lifecycle.State == "ended" {
			s.sessionID = ""
		}
	}
	s.mu.Unlock()
	if s.hostCounter != nil {
		s.mu.RLock()
		username := s.liveUsername
		if username == "" {
			username = s.setupUsername
		}
		s.mu.RUnlock()
		switch lifecycle.State {
		case "connected":
			s.hostCounter.SessionStarted(lifecycle.SessionID, username, time.Now().UTC())
		case "ended":
			s.hostCounter.SessionEnded(previousSession, "live_ended", time.Now().UTC())
		case "disconnected", "error", "reconnecting", "connecting":
			s.hostCounter.SetState(lifecycle.State)
		}
	}
	if lifecycle.State == "connected" {
		storedSession, sessionErr := s.store.LiveSessionID(s.ctx)
		if sessionErr != nil {
			s.monitor.Add("goals", "Goal session could not be loaded", sessionErr.Error(), "warning")
		}
		sameSession := lifecycle.SessionID != "" && (previousSession == lifecycle.SessionID || storedSession == lifecycle.SessionID)
		if !sameSession && storedSession == "" && previousSession == "" {
			// Builds before live_session_id was introduced could leave valid progress
			// after an abrupt stop. Adopt it once instead of erasing it on upgrade.
			goals, err := s.store.ListGoals(s.ctx)
			if err != nil {
				s.monitor.Add("goals", "Legacy Goal progress could not be checked", err.Error(), "warning")
			} else {
				for _, goal := range goals {
					if !goal.Metric.IsCustom() && goal.Current > 0 {
						sameSession = true
						break
					}
				}
			}
		}
		if !sameSession {
			s.resetActionSession()
			s.resetGoalTotalSync()
			s.resetLikeGoalBatch()
			s.resetOverlayWidgetStates()
			s.overlay.ClearAll()
			if err := s.store.ResetSessionGoalsAllPresets(s.ctx); err != nil {
				s.monitor.Add("goals", "Goal reset failed", err.Error(), "warning")
			} else {
				s.requestGoalBroadcast()
			}
		} else {
			s.requestGoalBroadcast()
		}
		if err := s.store.SaveLiveSessionID(s.ctx, lifecycle.SessionID); err != nil {
			s.monitor.Add("goals", "Goal session could not be saved", err.Error(), "warning")
		}
		s.mu.RLock()
		realtime := s.cloudRealtime
		overlayID := s.overlayID
		s.mu.RUnlock()
		if realtime != nil {
			realtime.SetRoomID(lifecycle.SessionID)
		}
		if overlayID != "" {
			s.syncRealtimeSession(overlayID)
		}
	} else if lifecycle.State == "ended" {
		s.resetActionSession()
		s.resetGoalTotalSync()
		s.resetLikeGoalBatch()
		s.resetOverlayWidgetStates()
		s.overlay.ClearAll()
		if err := s.store.SaveLiveSessionID(s.ctx, ""); err != nil {
			s.monitor.Add("goals", "Goal session could not be cleared", err.Error(), "warning")
		}
		if err := s.store.ResetAllGoalsAllPresets(s.ctx); err != nil {
			s.monitor.Add("goals", "Goal stream-end reset failed", err.Error(), "warning")
		} else {
			s.requestGoalBroadcast()
			s.endRealtimeRoom(previousSession)
		}
	} else if lifecycle.State == "disconnected" || lifecycle.State == "error" {
		s.requestGoalBroadcast()
	}
	status := "neutral"
	if lifecycle.State == "connected" {
		status = "success"
	} else if lifecycle.State == "error" {
		status = "warning"
	}
	s.monitor.Add("live", "TikTok "+lifecycle.State, lifecycle.Detail, status)
	s.publish("live.status", lifecycle)
}

func (s *Service) ConnectLive(username string) error {
	username = accesscontrol.NormalizeTikTokUsername(username)
	if username == "" {
		return errors.New("tiktok username is required")
	}
	if err := s.requireTikTokUsernameAccess(s.ctx, username); err != nil {
		return err
	}
	s.stopAutoLiveMonitoring(false)
	s.setAutoLivePaused(false)
	s.disconnectLiveConnector()
	s.startAutoLiveMonitoring(0)
	return nil
}

func (s *Service) DisconnectLive() {
	s.stopAutoLiveMonitoring(true)
	s.disconnectLiveConnector()
}

func (s *Service) Status(ctx context.Context) (domain.BackendStatus, error) {
	enabled, err := s.store.ActionsEnabled(ctx)
	if err != nil {
		return domain.BackendStatus{}, err
	}
	s.mu.RLock()
	status := domain.BackendStatus{Ready: true, DatabasePath: s.store.Path(), OverlayAddress: s.overlay.Address(), Live: s.live, LiveUsername: s.liveUsername, SessionID: s.sessionID, ActionsEnabled: enabled, Capabilities: runtimeCapabilities(), IngestQueueSize: len(s.ingest)}
	s.mu.RUnlock()
	s.saweriaMu.Lock()
	status.Saweria = s.saweriaStatus
	s.saweriaMu.Unlock()
	return status, nil
}

func (s *Service) hasAuthorizedSession() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.authRequired && s.authorizedUsername != ""
}

func (s *Service) requireAuthorizedSession() error {
	if !s.hasAuthorizedSession() {
		return errors.New("sign in with an account enabled by Admin first")
	}
	return nil
}

func (s *Service) refreshEngine(ctx context.Context) error {
	s.engineRefreshMu.Lock()
	defer s.engineRefreshMu.Unlock()

	if err := s.engine.Refresh(ctx); err != nil {
		return err
	}
	if !s.hasAuthorizedSession() {
		s.engine.SetEnabled(false)
	}
	return nil
}

func (s *Service) resetActionSession() {
	if s.engine != nil {
		s.engine.ResetSession()
	}
	if s.actionDispatcher != nil {
		s.actionDispatcher.Reset()
	}
}

func (s *Service) ListActions(ctx context.Context) ([]domain.Action, error) {
	return s.store.ListActions(ctx)
}

func (s *Service) ListActionPresets(ctx context.Context) ([]domain.ActionPreset, error) {
	return s.store.ListActionPresets(ctx)
}

func (s *Service) CreateActionPreset(ctx context.Context, name string) (domain.ActionPreset, error) {
	return s.store.CreateActionPreset(ctx, name)
}

func (s *Service) RenameActionPreset(ctx context.Context, id, name string) (domain.ActionPreset, error) {
	return s.store.RenameActionPreset(ctx, id, name)
}

func (s *Service) SelectActionPreset(ctx context.Context, id string) error {
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	if err := s.store.SelectActionPreset(ctx, id); err != nil {
		return err
	}
	return s.refreshActivePreset(ctx)
}

func (s *Service) DeleteActionPreset(ctx context.Context, id string) error {
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	if err := s.store.DeleteActionPreset(ctx, id); err != nil {
		return err
	}
	return s.refreshActivePreset(ctx)
}

func (s *Service) refreshActivePreset(ctx context.Context) error {
	s.resetLikeGoalBatch()
	s.resetActionSession()
	if err := s.refreshEngine(ctx); err != nil {
		return err
	}
	goals, err := s.store.ListGoals(ctx)
	if err != nil {
		return err
	}
	s.setGoalActiveGoals(goals)
	s.resetGoalTotalSync()
	s.publish("preset.changed", true)
	s.requestGoalBroadcast()
	overlayID, realtime := s.overlayIdentity()
	if realtime != nil && overlayID != "" {
		s.runBackground(func() { s.syncRealtimeGoals(overlayID) })
	}
	return nil
}

func (s *Service) EventCatalog() domain.TikTokEventCatalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	catalog := s.eventCatalog
	catalog.Gifts = append([]domain.TikTokCatalogItem(nil), catalog.Gifts...)
	catalog.SubscriberEmotes = append([]domain.TikTokCatalogItem(nil), catalog.SubscriberEmotes...)
	catalog.FanStickers = append([]domain.TikTokCatalogItem(nil), catalog.FanStickers...)
	return catalog
}

func emptyEventCatalog() domain.TikTokEventCatalog {
	return domain.TikTokEventCatalog{
		Gifts: []domain.TikTokCatalogItem{}, SubscriberEmotes: []domain.TikTokCatalogItem{}, FanStickers: []domain.TikTokCatalogItem{},
	}
}

func (s *Service) scheduleGiftCatalogLoad(username string) {
	username = accesscontrol.NormalizeTikTokUsername(username)
	if username == "" {
		return
	}
	s.mu.Lock()
	if s.eventCatalog.Username == username && len(s.eventCatalog.Gifts) > 0 {
		s.mu.Unlock()
		return
	}
	s.catalogVersion++
	version := s.catalogVersion
	s.eventCatalog.Username = username
	s.mu.Unlock()
	// The pinned TikTok catalog resolver does not accept a context. Keep this
	// network-only task outside shutdown tracking so closing the app never waits
	// for its bounded HTTP timeout.
	go s.loadGiftCatalogForUsername(username, version)
}

func (s *Service) loadGiftCatalogForUsername(username string, version uint64) {
	if err := s.requireTikTokUsernameAccess(s.ctx, username); err != nil {
		s.monitor.Add("access", "TikTok username denied", err.Error(), "warning")
		return
	}
	result, err := tiktok.FetchGiftCatalogForUsername(username)
	if err != nil {
		s.monitor.Add("live", "Gift catalog unavailable", err.Error(), "warning")
		return
	}
	result.Gifts = s.localizeGiftImages(s.ctx, result.Gifts)
	s.mu.Lock()
	if s.catalogVersion != version || s.eventCatalog.Username != username {
		s.mu.Unlock()
		return
	}
	s.eventCatalog.Username = result.Username
	s.eventCatalog.RoomID = result.RoomID
	s.eventCatalog.Online = result.Online
	s.eventCatalog.Gifts = result.Gifts
	s.eventCatalog.UpdatedAt = time.Now().UTC()
	catalog := copyEventCatalog(s.eventCatalog)
	s.mu.Unlock()
	state := "offline"
	if result.Online {
		state = "LIVE"
	}
	s.monitor.Add("live", "Gift catalog loaded", fmt.Sprintf("%d gifts for @%s (%s)", len(result.Gifts), result.Username, state), "success")
	s.publish("tiktok.catalog", catalog)
}

// RefreshEventCatalog loads gift metadata using the active username, or the
// username explicitly saved on Setup when disconnected. Incoming events and
// discovered emotes remain memory-only.
func (s *Service) RefreshEventCatalog(ctx context.Context) (domain.TikTokEventCatalog, error) {
	s.mu.Lock()
	s.catalogVersion++
	username := s.liveUsername
	roomID := s.sessionID
	s.mu.Unlock()
	if username == "" {
		settings, err := s.store.SetupSettings(ctx)
		if err != nil {
			return domain.TikTokEventCatalog{}, err
		}
		username = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(settings.TikTokUsername), "@"))
	}
	if username == "" {
		return domain.TikTokEventCatalog{}, errors.New("TikTok username is required: enter and save it on Setup first")
	}
	if err := s.requireTikTokUsernameAccess(ctx, username); err != nil {
		return domain.TikTokEventCatalog{}, err
	}

	var result tiktok.GiftCatalogResult
	if roomID != "" {
		gifts, err := tiktok.FetchGiftCatalog(roomID)
		if err != nil {
			return domain.TikTokEventCatalog{}, err
		}
		result = tiktok.GiftCatalogResult{Username: username, RoomID: roomID, Online: true, Gifts: gifts}
	} else {
		loaded, err := tiktok.FetchGiftCatalogForUsername(username)
		if err != nil {
			return domain.TikTokEventCatalog{}, err
		}
		result = loaded
	}
	result.Gifts = s.localizeGiftImages(ctx, result.Gifts)

	s.mu.Lock()
	s.eventCatalog.Username = result.Username
	s.eventCatalog.RoomID = result.RoomID
	s.eventCatalog.Online = result.Online
	s.eventCatalog.Gifts = result.Gifts
	s.eventCatalog.UpdatedAt = time.Now().UTC()
	catalog := copyEventCatalog(s.eventCatalog)
	s.mu.Unlock()
	s.publish("tiktok.catalog", catalog)
	return catalog, nil
}

func (s *Service) localizeGiftImages(ctx context.Context, gifts []domain.TikTokCatalogItem) []domain.TikTokCatalogItem {
	localized := append([]domain.TikTokCatalogItem(nil), gifts...)
	if len(localized) == 0 {
		return localized
	}
	workers := 8
	if len(localized) < workers {
		workers = len(localized)
	}
	jobs := make(chan int)
	var wait sync.WaitGroup
	var failed atomic.Int64
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := range jobs {
				if localized[index].ImageURL == "" {
					continue
				}
				asset, err := mediaassets.CacheRemoteImage(ctx, localized[index].ImageURL, "gift:"+localized[index].ID, s.giftDirectory)
				if err != nil {
					failed.Add(1)
					continue
				}
				localized[index].ImageURL = "http://" + s.overlay.Address() + "/media/gift/" + url.PathEscape(asset)
			}
		}()
	}
	for index := range localized {
		select {
		case jobs <- index:
		case <-ctx.Done():
			close(jobs)
			wait.Wait()
			return localized
		}
	}
	close(jobs)
	wait.Wait()
	if count := failed.Load(); count > 0 {
		s.monitor.Add("live", "Some gift icons use TikTok CDN", fmt.Sprintf("%d of %d gift icons could not be cached locally", count, len(localized)), "warning")
	}
	return localized
}

func copyEventCatalog(catalog domain.TikTokEventCatalog) domain.TikTokEventCatalog {
	catalog.Gifts = append([]domain.TikTokCatalogItem(nil), catalog.Gifts...)
	catalog.SubscriberEmotes = append([]domain.TikTokCatalogItem(nil), catalog.SubscriberEmotes...)
	catalog.FanStickers = append([]domain.TikTokCatalogItem(nil), catalog.FanStickers...)
	return catalog
}

func (s *Service) observeCatalog(event domain.NormalizedEvent) {
	var kind string
	var item domain.TikTokCatalogItem
	switch event.Trigger {
	case domain.TriggerGiftSpecific:
		if event.GiftID == 0 {
			return
		}
		kind = "gift"
		item = domain.TikTokCatalogItem{ID: strconv.FormatInt(event.GiftID, 10), Name: event.GiftName, ImageURL: event.GiftImageURL}
	case domain.TriggerSubscriberEmote:
		if event.EmoteID == "" {
			return
		}
		kind = "subscriber-emote"
		item = domain.TikTokCatalogItem{ID: event.EmoteID, Name: "Subscriber emote " + event.EmoteID, ImageURL: event.EmoteImageURL}
	case domain.TriggerFanSticker:
		if event.EmoteID == "" {
			return
		}
		kind = "fan-sticker"
		item = domain.TikTokCatalogItem{ID: event.EmoteID, Name: "Fan club sticker " + event.EmoteID, ImageURL: event.EmoteImageURL}
	default:
		return
	}
	s.mu.Lock()
	s.eventCatalog.Online = true
	s.eventCatalog.RoomID = event.SessionID
	s.eventCatalog.UpdatedAt = time.Now().UTC()
	switch kind {
	case "gift":
		s.eventCatalog.Gifts = upsertCatalogItem(s.eventCatalog.Gifts, item)
	case "subscriber-emote":
		s.eventCatalog.SubscriberEmotes = upsertCatalogItem(s.eventCatalog.SubscriberEmotes, item)
	case "fan-sticker":
		s.eventCatalog.FanStickers = upsertCatalogItem(s.eventCatalog.FanStickers, item)
	}
	catalog := copyEventCatalog(s.eventCatalog)
	s.mu.Unlock()
	s.publish("tiktok.catalog", catalog)
}

func upsertCatalogItem(items []domain.TikTokCatalogItem, item domain.TikTokCatalogItem) []domain.TikTokCatalogItem {
	for index := range items {
		if items[index].ID == item.ID {
			if item.Name != "" {
				items[index].Name = item.Name
			}
			if item.Coins > 0 {
				items[index].Coins = item.Coins
			}
			if item.ImageURL != "" {
				items[index].ImageURL = item.ImageURL
			}
			return items
		}
	}
	return append(items, item)
}
func (s *Service) SaveAction(ctx context.Context, action domain.Action) (domain.Action, error) {
	if action.ID == "" {
		action.ID = uuid.NewString()
	}
	if action.EffectSettings == nil {
		action.EffectSettings = make(map[string]interface{})
	} else {
		action.EffectSettings = cloneInterfaceMap(action.EffectSettings)
	}
	if actionHasActiveEffect(action, domain.EffectAudio) {
		sourceURL := settingText(action.EffectSettings, "audioSourceURL")
		asset := settingText(action.EffectSettings, "audioAsset")
		if sourceURL == "" && asset == "" {
			return action, errors.New("choose an audio file from Sound Library before saving")
		}
		if sourceURL != "" && !usableImportedAudioAsset(s.audioDirectory, asset) {
			downloaded, err := s.soundLibrary.Download(ctx, sourceURL, s.audioDirectory)
			if err != nil {
				return action, fmt.Errorf("save audio locally: %w", err)
			}
			action.EffectSettings["audioAsset"] = downloaded
		}
	}
	if actionHasActiveEffect(action, domain.EffectPicture) {
		sourcePath := settingText(action.EffectSettings, "pictureSourcePath")
		asset := settingText(action.EffectSettings, "pictureAsset")
		if sourcePath == "" && asset == "" {
			return action, errors.New("choose a Picture or GIF file before saving")
		}
		if sourcePath != "" {
			copiedAsset, originalName, err := mediaassets.CopyPicture(sourcePath, s.pictureDirectory)
			if err != nil {
				if asset == "" {
					return action, fmt.Errorf("save picture locally: %w", err)
				}
			} else {
				action.EffectSettings["pictureAsset"] = copiedAsset
				action.EffectSettings["pictureName"] = originalName
			}
		}
	}
	if actionHasActiveEffect(action, domain.EffectVideo) {
		sourcePath := settingText(action.EffectSettings, "videoSourcePath")
		asset := settingText(action.EffectSettings, "videoAsset")
		if sourcePath == "" && asset == "" {
			return action, errors.New("choose a video file before saving")
		}
		if sourcePath != "" {
			copiedAsset, originalName, err := mediaassets.CopyVideo(sourcePath, s.videoDirectory)
			if err != nil {
				if asset == "" {
					return action, fmt.Errorf("save video locally: %w", err)
				}
			} else {
				action.EffectSettings["videoAsset"] = copiedAsset
				action.EffectSettings["videoName"] = originalName
			}
		}
	}
	if actionHasActiveEffect(action, domain.EffectAlert) {
		if settingText(action.EffectSettings, "alertText") == "" {
			action.EffectSettings["alertText"] = "Thanks for {giftname}!"
		}
		if settingText(action.EffectSettings, "alertColor") == "" {
			action.EffectSettings["alertColor"] = "#dfdfdf"
		}
	}
	if actionHasActiveEffect(action, domain.EffectWebhook) {
		webhookURL := settingText(action.EffectSettings, "webhook")
		webhookMethod := settingText(action.EffectSettings, "webhookMethod")
		webhookBody := settingText(action.EffectSettings, "webhookBody")
		if err := integrations.ValidateWebhookTemplate(webhookURL, webhookMethod, webhookBody); err != nil {
			return action, fmt.Errorf("invalid webhook configuration: %w", err)
		}
		normalizedMethod, _ := integrations.NormalizeWebhookMethod(webhookMethod)
		action.EffectSettings["webhook"] = webhookURL
		action.EffectSettings["webhookMethod"] = normalizedMethod
		if _, hasBody := action.EffectSettings["webhookBody"]; hasBody {
			action.EffectSettings["webhookBody"] = webhookBody
		}
	}
	if actionHasActiveEffect(action, domain.EffectMinecraft) {
		if err := integrations.ValidateMinecraftCommandTemplate(settingText(action.EffectSettings, "minecraft")); err != nil {
			return action, fmt.Errorf("invalid Minecraft command: %w", err)
		}
	}
	if actionHasActiveEffect(action, domain.EffectKeystroke) {
		normalized, err := integrations.NormalizeKeystroke(settingText(action.EffectSettings, "keystroke"))
		if err != nil {
			return action, fmt.Errorf("invalid keystroke: %w", err)
		}
		holdMilliseconds := settingInt64(action.EffectSettings, "keystrokeHoldMs", integrations.DefaultKeystrokeHoldMS)
		if _, err := integrations.KeystrokeHoldDuration(holdMilliseconds); err != nil {
			return action, err
		}
		pressCount := settingInt64(action.EffectSettings, "keystrokePressCount", integrations.DefaultKeystrokeRepeats)
		if _, err := integrations.KeystrokeRepeatCount(pressCount); err != nil {
			return action, err
		}
		foregroundProcess, err := integrations.NormalizeProcessName(settingText(action.EffectSettings, "keystrokeProcess"))
		if err != nil {
			return action, fmt.Errorf("invalid foreground process: %w", err)
		}
		action.EffectSettings["keystroke"] = normalized
		action.EffectSettings["keystrokeHoldMs"] = holdMilliseconds
		action.EffectSettings["keystrokePressCount"] = pressCount
		action.EffectSettings["keystrokeProcess"] = foregroundProcess
	}
	saved, err := s.store.SaveAction(ctx, action)
	if err == nil {
		err = s.refreshEngine(ctx)
	}
	return saved, err
}

func (s *Service) SearchSoundLibrary(ctx context.Context, query string) ([]domain.SoundLibraryItem, error) {
	return s.soundLibrary.Search(ctx, query)
}

func (s *Service) LoadSoundPreview(ctx context.Context, audioURL string) (string, error) {
	return s.soundLibrary.PreviewDataURL(ctx, audioURL)
}

func actionHasEffect(action domain.Action, wanted domain.EffectType) bool {
	for _, effect := range action.Effects {
		if effect == wanted {
			return true
		}
	}
	return false
}

func actionHasActiveEffect(action domain.Action, wanted domain.EffectType) bool {
	for _, effect := range domain.ActiveActionEffects(action) {
		if effect == wanted {
			return true
		}
	}
	return false
}

func settingText(settings map[string]interface{}, key string) string {
	value, _ := settings[key].(string)
	return strings.TrimSpace(value)
}

func cloneInterfaceMap(source map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
func (s *Service) DeleteAction(ctx context.Context, id string) error {
	if err := s.store.DeleteAction(ctx, id); err != nil {
		return err
	}
	return s.refreshEngine(ctx)
}
func (s *Service) ExecuteAction(ctx context.Context, id string) error {
	return s.ExecuteActionRepeated(ctx, id, 1)
}

func (s *Service) ExecuteActionRepeated(ctx context.Context, id string, count int) error {
	if err := s.requireAuthorizedSession(); err != nil {
		return err
	}
	if err := validateManualTestCount(count); err != nil {
		return err
	}
	if err := s.waitForManualTest(ctx); err != nil {
		return err
	}
	event := domain.NormalizedEvent{
		SessionID:  domain.ActionPreviewSessionID,
		ReceivedAt: time.Now().UTC(),
		Trigger:    domain.TriggerChat,
		Simulated:  true,
		GiftCount:  1,
		User: domain.UserContext{
			ID: "action-preview", UniqueID: "simulated_user", Nickname: "Simulated User",
			Follower: true, Subscriber: true, Moderator: true, Gifter: true, TeamLevel: 50,
		},
	}
	return s.engine.ExecuteActionRepeated(ctx, id, event, count)
}
func (s *Service) SetActionsEnabled(ctx context.Context, enabled bool) error {
	if err := s.requireAuthorizedSession(); err != nil {
		return err
	}
	if err := s.store.SetActionsEnabled(ctx, enabled); err != nil {
		return err
	}
	s.engine.SetEnabled(enabled)
	return nil
}

func (s *Service) SetRepeatGiftComboDelaySeconds(ctx context.Context, presetID string, seconds float64) error {
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	if err := s.requireAuthorizedSession(); err != nil {
		return err
	}
	if err := s.store.SetRepeatGiftComboDelaySeconds(ctx, presetID, seconds); err != nil {
		return err
	}
	return s.refreshEngine(ctx)
}

func (s *Service) ListEventRules(ctx context.Context) ([]domain.EventRule, error) {
	return s.store.ListEventRules(ctx)
}

func (s *Service) EventListBoxSettings(ctx context.Context) (domain.EventListBoxSettings, error) {
	return s.store.EventListBoxSettings(ctx)
}

func (s *Service) SaveEventListBoxSettings(ctx context.Context, settings domain.EventListBoxSettings) (domain.EventListBoxSettings, error) {
	return s.store.SaveEventListBoxSettings(ctx, settings)
}

func (s *Service) ResolveEventListBoxImages(ctx context.Context, sources []string) (map[string]string, error) {
	const maximumImages = 64
	const maximumImageBytes = 10 << 20
	if len(sources) > maximumImages {
		return nil, fmt.Errorf("Event List Box accepts at most %d images per export", maximumImages)
	}
	resolved := make(map[string]string, len(sources))
	address := s.overlay.Address()
	mimeByExtension := map[string]string{
		".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	}
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		source = strings.TrimSpace(source)
		parsed, err := url.Parse(source)
		if err != nil || parsed.Scheme != "http" || parsed.Host != address || !strings.HasPrefix(parsed.Path, "/media/gift/") {
			continue
		}
		name, err := url.PathUnescape(strings.TrimPrefix(parsed.Path, "/media/gift/"))
		if err != nil || name == "" || filepath.Base(name) != name {
			continue
		}
		mimeType, allowed := mimeByExtension[strings.ToLower(filepath.Ext(name))]
		if !allowed {
			continue
		}
		path := filepath.Join(s.giftDirectory, name)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maximumImageBytes {
			continue
		}
		payload, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		resolved[source] = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(payload)
	}
	return resolved, nil
}

func (s *Service) SaveEventRule(ctx context.Context, rule domain.EventRule) (domain.EventRule, error) {
	if rule.ID == "" {
		rule.ID = uuid.NewString()
	}
	saved, err := s.store.SaveEventRule(ctx, rule, runtimeCapabilities())
	if err == nil {
		err = s.refreshEngine(ctx)
	}
	return saved, err
}
func (s *Service) DeleteEventRule(ctx context.Context, id string) error {
	if err := s.store.DeleteEventRule(ctx, id); err != nil {
		return err
	}
	return s.refreshEngine(ctx)
}

func (s *Service) Enqueue(job domain.ExecutionJob) error {
	return s.EnqueueContext(s.ctx, job)
}

func (s *Service) EnqueueContext(ctx context.Context, job domain.ExecutionJob) error {
	if ctx == nil {
		ctx = s.ctx
	}
	if err := s.requireAuthorizedSession(); err != nil {
		return apperrors.Wrap(apperrors.Configuration, "overlay authorization", err)
	}
	s.mu.RLock()
	realtime := s.cloudRealtime
	overlayID := s.overlayID
	s.mu.RUnlock()
	if realtime == nil || overlayID == "" {
		return s.overlay.EnqueueContext(ctx, job)
	}
	queueLimit := 20
	for _, screen := range s.overlay.Screens() {
		if screen.ID == job.Screen {
			queueLimit = screen.QueueLimit
			break
		}
	}
	attempts, err := retryOperational(ctx, overlayRetryDelays, func(parent context.Context) error {
		requestCtx, cancel := context.WithTimeout(parent, 1500*time.Millisecond)
		defer cancel()
		publishErr := realtime.Publish(requestCtx, overlayID, job, queueLimit)
		if errors.Is(publishErr, cloudoverlay.ErrRealtimeUnavailable) {
			return apperrors.Wrap(apperrors.Temporary, "Cloudflare realtime", publishErr)
		}
		return publishErr
	})
	if err != nil {
		classified := apperrors.Wrap(apperrors.KindOf(err), fmt.Sprintf("online overlay delivery after %d attempt(s)", attempts), err)
		s.monitor.Add("overlay", "Online overlay delivery failed", classified.Error(), "warning")
		return classified
	}
	detail := fmt.Sprintf("Overlay %s · Screen %d", overlayID, job.Screen)
	if attempts > 1 {
		detail += fmt.Sprintf(" · recovered after %d attempts", attempts)
	}
	s.monitor.Add("overlay", "Cloud overlay job sent", detail, "success")
	return nil
}

func (s *Service) overlayIdentity() (string, *cloudoverlay.RealtimePublisher) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.overlayID, s.cloudRealtime
}

func (s *Service) ListGoals(ctx context.Context) ([]domain.GoalOverlay, error) {
	goals, err := s.store.ListGoals(ctx)
	if err != nil {
		return nil, err
	}
	overlayID, realtime := s.overlayIdentity()
	if realtime != nil && overlayID != "" {
		for index := range goals {
			goals[index].URL = realtime.GoalURL(overlayID, goals[index].Metric)
		}
	}
	return goals, nil
}

func (s *Service) GoalPresetSnapshot(ctx context.Context) (domain.GoalPresetSnapshot, error) {
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	snapshot, err := s.store.GoalPresetSnapshot(ctx)
	if err != nil {
		return snapshot, err
	}
	overlayID, realtime := s.overlayIdentity()
	if realtime != nil && overlayID != "" {
		for index := range snapshot.Goals {
			snapshot.Goals[index].URL = realtime.GoalURL(overlayID, snapshot.Goals[index].Metric)
		}
	}
	return snapshot, nil
}

func (s *Service) ListOverlayWidgets(ctx context.Context) ([]domain.OverlayWidgetSettings, error) {
	widgets, err := s.store.ListOverlayWidgets(ctx)
	if err != nil {
		return nil, err
	}
	overlayID, realtime := s.overlayIdentity()
	if realtime != nil && overlayID != "" {
		for index := range widgets {
			widgets[index].URL = realtime.WidgetURL(overlayID, widgets[index].Kind)
		}
	}
	return widgets, nil
}

func (s *Service) ListOverlayWidgetStates() []domain.OverlayWidgetState {
	active := s.overlayWidgetActiveSnapshot()
	s.widgets.stateMu.RLock()
	defer s.widgets.stateMu.RUnlock()
	states := make([]domain.OverlayWidgetState, 0, 4)
	for _, kind := range []domain.OverlayWidgetKind{domain.WidgetGiftFeed, domain.WidgetChat, domain.WidgetTopGifter, domain.WidgetTopLiker} {
		states = append(states, domain.OverlayWidgetState{Kind: kind, Active: active[kind], Entries: append([]domain.OverlayWidgetEntry(nil), s.widgets.entries[kind]...)})
	}
	return states
}

func (s *Service) SaveOverlayWidget(ctx context.Context, widget domain.OverlayWidgetSettings) (domain.OverlayWidgetSettings, error) {
	saved, err := s.store.SaveOverlayWidget(ctx, widget)
	if err != nil {
		return saved, err
	}
	s.setWidgetActive(saved.Kind, saved.Active)
	if !saved.Active {
		s.clearOverlayWidgetState(saved.Kind)
	}
	s.publish("widgets.settings", saved)
	s.runBackground(func() { s.publishRealtimeWidgetSetting(saved, true) })
	overlayID, realtime := s.overlayIdentity()
	if realtime != nil && overlayID != "" {
		saved.URL = realtime.WidgetURL(overlayID, saved.Kind)
	}
	return saved, nil
}

func (s *Service) TestOverlayWidget(ctx context.Context, kind domain.OverlayWidgetKind) error {
	if err := s.requireAuthorizedSession(); err != nil {
		return err
	}
	widget, err := s.store.OverlayWidget(ctx, kind)
	if err != nil {
		return err
	}
	if !widget.Active {
		return fmt.Errorf("activate and save %s before testing it", kind)
	}
	overlayID, realtime := s.overlayIdentity()
	if realtime == nil || overlayID == "" {
		return errors.New("an active account session with an overlay ID is required before testing a cloud widget")
	}
	if err := realtime.PublishWidgetTest(ctx, overlayID, kind); err != nil {
		return err
	}
	s.monitor.Add("overlays", "Cloud widget test sent", fmt.Sprintf("Overlay %s · %s", overlayID, kind), "success")
	return nil
}

func (s *Service) SaveGoal(ctx context.Context, goal domain.GoalOverlay) (domain.GoalOverlay, error) {
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	current, err := s.store.Goal(ctx, goal.Metric)
	if err != nil {
		return goal, err
	}
	goal.Label = current.Label
	goal.Unit = current.Unit
	goal.Current = current.Current
	goal.Hidden = current.Hidden
	goal.URL = ""
	saved, err := s.store.SaveGoal(ctx, goal)
	if err != nil {
		return saved, err
	}
	saved, _, err = s.store.AdjustGoal(ctx, domain.GoalAdjustment{PresetID: saved.PresetID, Metric: saved.Metric, Operation: "sync", Value: saved.Current})
	if err != nil {
		return saved, err
	}
	s.setGoalActive(saved.Metric, saved.Active)
	if current.Active != saved.Active {
		s.resetGoalMetricSync(saved.Metric)
	}
	s.requestGoalBroadcast()
	s.runBackground(func() { s.publishRealtimeGoal(saved, true) })
	overlayID, realtime := s.overlayIdentity()
	if realtime != nil && overlayID != "" {
		saved.URL = realtime.GoalURL(overlayID, saved.Metric)
	}
	return saved, nil
}

func (s *Service) GoalSettings(ctx context.Context) (domain.GoalSettings, error) {
	return s.store.GoalSettings(ctx)
}

func (s *Service) SaveGoalSettings(ctx context.Context, settings domain.GoalSettings) (domain.GoalSettings, error) {
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	saved, err := s.store.SaveGoalSettings(ctx, settings)
	if err == nil {
		s.publish("goals.settings", saved)
	}
	return saved, err
}

func (s *Service) AdjustGoal(ctx context.Context, adjustment domain.GoalAdjustment) (domain.GoalOverlay, error) {
	if err := s.requireAuthorizedSession(); err != nil {
		return domain.GoalOverlay{}, err
	}
	event := domain.NormalizedEvent{ReceivedAt: time.Now().UTC(), Simulated: true, User: domain.UserContext{ID: "goal-control", UniqueID: "goal_control", Nickname: "Goal Control"}}
	goal, _, err := s.adjustGoal(ctx, adjustment, event)
	return goal, err
}

func (s *Service) ResetAllGoals(ctx context.Context, expectedPresetID string) ([]domain.GoalOverlay, error) {
	if err := s.requireAuthorizedSession(); err != nil {
		return nil, err
	}
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	snapshot, err := s.store.GoalPresetSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	if expectedPresetID == "" || snapshot.PresetID != expectedPresetID {
		return nil, errors.New("Goals belong to a different active preset; reload Goal Overlays")
	}
	if err := s.store.ResetAllGoals(ctx); err != nil {
		return nil, err
	}
	s.requestGoalBroadcast()
	if overlayID, realtime := s.overlayIdentity(); realtime != nil && overlayID != "" {
		s.runBackground(func() { s.syncRealtimeGoals(overlayID) })
	}
	s.monitor.Add("goals", "All goals reset", "Every Goal Overlay progress value was reset to 0", "success")
	return s.ListGoals(ctx)
}

func (s *Service) TestGoal(ctx context.Context, expectedPresetID string, metric domain.GoalMetric) error {
	if err := s.requireAuthorizedSession(); err != nil {
		return err
	}
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	snapshot, err := s.store.GoalPresetSnapshot(ctx)
	if err != nil {
		return err
	}
	if expectedPresetID == "" || snapshot.PresetID != expectedPresetID {
		return errors.New("Goal belongs to a different active preset; reload Goal Overlays")
	}
	goals := snapshot.Goals
	found := false
	for index := range goals {
		if goals[index].Metric == metric {
			if !goals[index].Active {
				return fmt.Errorf("activate and save %s before testing it", goals[index].Label)
			}
			goals[index].Current = max(int64(1), goals[index].Target*64/100)
			goals[index].Hidden = false
			found = true
		}
	}
	if !found {
		return fmt.Errorf("goal %q was not found", metric)
	}
	overlayID, realtime := s.overlayIdentity()
	if realtime == nil || overlayID == "" {
		return errors.New("an active account session with an overlay ID is required before testing a cloud goal")
	}
	for _, goal := range goals {
		if goal.Metric == metric {
			if err := realtime.PublishGoal(ctx, overlayID, goal); err != nil {
				return err
			}
			break
		}
	}
	s.monitor.Add("goals", "Cloud goal test sent", fmt.Sprintf("Overlay %s · %s", overlayID, metric), "success")
	return nil
}

func (s *Service) processGoalEvent(event domain.NormalizedEvent) {
	switch event.Trigger {
	case domain.TriggerLikes:
		if strings.TrimSpace(event.SessionID) != "" && !event.Simulated {
			s.queueLikeGoal(event)
			return
		}
		if event.LikeTotal > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalLikes, s.goalTotalOperation(domain.GoalLikes), event.LikeTotal, event)
		} else if event.LikeCount > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalLikes, "add", int64(event.LikeCount), event)
		}
	case domain.TriggerShare:
		if event.ShareTotal > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalShares, s.goalTotalOperation(domain.GoalShares), event.ShareTotal, event)
		} else {
			s.adjustGoalFromEvent(s.ctx, domain.GoalShares, "add", 1, event)
		}
		if event.FollowTotal > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalFollows, s.goalTotalOperation(domain.GoalFollows), event.FollowTotal, event)
		}
	case domain.TriggerFollow:
		if event.FollowTotal > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalFollows, s.goalTotalOperation(domain.GoalFollows), event.FollowTotal, event)
		} else {
			s.adjustGoalFromEvent(s.ctx, domain.GoalFollows, "add", 1, event)
		}
		if event.ShareTotal > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalShares, s.goalTotalOperation(domain.GoalShares), event.ShareTotal, event)
		}
	case domain.TriggerSubscribe:
		s.adjustGoalFromEvent(s.ctx, domain.GoalSubscribers, "add", 1, event)
	case domain.TriggerGiftSpecific:
		if event.GiftFinal && event.GiftCoins > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalCoins, "add", event.GiftCoins, event)
		}
	case domain.TriggerViewerCount:
		if event.LikeTotal > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalLikes, s.goalTotalOperation(domain.GoalLikes), event.LikeTotal, event)
		}
		if event.ShareTotal > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalShares, s.goalTotalOperation(domain.GoalShares), event.ShareTotal, event)
		}
		if event.FollowTotal > 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalFollows, s.goalTotalOperation(domain.GoalFollows), event.FollowTotal, event)
		}
		if event.ViewerCount >= 0 {
			s.adjustGoalFromEvent(s.ctx, domain.GoalViewers, s.goalTotalOperation(domain.GoalViewers), int64(event.ViewerCount), event)
		}
	}
}

func (s *Service) queueLikeGoal(event domain.NormalizedEvent) {
	if event.LikeTotal <= 0 && event.LikeCount <= 0 {
		return
	}
	s.goals.likeMu.Lock()
	if event.LikeTotal > 0 {
		s.goals.pending.total = event.LikeTotal
		s.goals.pending.add = 0
		s.goals.pending.hasTotal = true
	} else {
		s.goals.pending.add += int64(event.LikeCount)
	}
	s.goals.pending.event = event
	s.goals.likeMu.Unlock()
}

func (s *Service) flushLikeGoal() {
	s.goals.likeMu.Lock()
	pending := s.goals.pending
	s.goals.pending = pendingLikeGoal{}
	s.goals.likeMu.Unlock()
	if pending.hasTotal {
		s.adjustGoalFromEvent(s.ctx, domain.GoalLikes, s.goalTotalOperation(domain.GoalLikes), pending.total+pending.add, pending.event)
	} else if pending.add > 0 {
		s.adjustGoalFromEvent(s.ctx, domain.GoalLikes, "add", pending.add, pending.event)
	}
}

func (s *Service) resetLikeGoalBatch() {
	s.goals.likeMu.Lock()
	s.goals.pending = pendingLikeGoal{}
	s.goals.likeMu.Unlock()
}

func (s *Service) goalTotalOperation(metric domain.GoalMetric) string {
	if !s.goalIsActive(metric) {
		return ""
	}
	s.goals.syncMu.Lock()
	defer s.goals.syncMu.Unlock()
	if !s.goals.synced[metric] {
		s.goals.synced[metric] = true
		return "sync"
	}
	return "set"
}

func (s *Service) resetGoalTotalSync() {
	s.goals.syncMu.Lock()
	s.goals.synced = make(map[domain.GoalMetric]bool)
	s.goals.syncMu.Unlock()
}

func (s *Service) resetGoalMetricSync(metric domain.GoalMetric) {
	s.goals.syncMu.Lock()
	delete(s.goals.synced, metric)
	s.goals.syncMu.Unlock()
}

func (s *Service) goalIsActive(metric domain.GoalMetric) bool {
	s.goals.activeMu.RLock()
	defer s.goals.activeMu.RUnlock()
	return s.goals.active[metric]
}

func (s *Service) setGoalActive(metric domain.GoalMetric, active bool) {
	s.goals.activeMu.Lock()
	s.goals.active[metric] = active
	s.goals.activeMu.Unlock()
}

func (s *Service) setGoalActiveGoals(goals []domain.GoalOverlay) {
	active := make(map[domain.GoalMetric]bool, len(goals))
	for _, goal := range goals {
		active[goal.Metric] = goal.Active
	}
	s.goals.activeMu.Lock()
	s.goals.active = active
	s.goals.activeMu.Unlock()
}

func (s *Service) adjustGoalFromEvent(ctx context.Context, metric domain.GoalMetric, operation string, value int64, event domain.NormalizedEvent) {
	if operation == "" || !s.goalIsActive(metric) {
		return
	}
	if _, _, err := s.adjustGoal(ctx, domain.GoalAdjustment{Metric: metric, Operation: operation, Value: value}, event); err != nil {
		s.monitor.Add("goals", "Goal update failed", err.Error(), "warning")
	}
}

func (s *Service) adjustGoal(ctx context.Context, adjustment domain.GoalAdjustment, event domain.NormalizedEvent) (domain.GoalOverlay, bool, error) {
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	goal, reached, err := s.store.AdjustGoal(ctx, adjustment)
	if err != nil {
		return goal, false, err
	}
	if reached && goal.Metric.IsCustom() {
		settings, settingsErr := s.store.GoalSettings(ctx)
		if settingsErr != nil {
			return goal, reached, settingsErr
		}
		if settings.PollMode {
			if err := s.store.ResetCustomGoals(ctx); err != nil {
				return goal, reached, err
			}
		}
	}
	s.requestGoalBroadcast()
	s.publishRealtimeGoal(goal, true)
	if reached && goal.ActionID != "" && s.engine != nil {
		if err := s.engine.ExecuteAction(ctx, goal.ActionID, event); err != nil {
			s.monitor.Add("goals", "Goal action failed", err.Error(), "warning")
		}
	}
	if reached {
		s.monitor.Add("goals", "Goal reached", goal.Title, "success")
	}
	return goal, reached, nil
}

func (s *Service) goalBroadcastLoop() {
	initial := time.NewTimer(2 * time.Second)
	defer initial.Stop()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	var debounce *time.Timer
	var debounceChannel <-chan time.Time
	defer func() {
		if debounce != nil {
			debounce.Stop()
		}
	}()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-initial.C:
			s.broadcastGoals(false)
		case <-ticker.C:
			s.broadcastGoals(false)
		case <-s.goals.broadcast:
			if debounceChannel == nil {
				if debounce == nil {
					debounce = time.NewTimer(goalBroadcastDebounce)
				} else {
					debounce.Reset(goalBroadcastDebounce)
				}
				debounceChannel = debounce.C
			}
		case <-debounceChannel:
			s.goals.drainBroadcastRequests()
			debounceChannel = nil
			s.broadcastGoals(true)
		}
	}
}

func (s *Service) requestGoalBroadcast() {
	s.goals.requestBroadcast()
}

func (s *Service) broadcastGoals(reportFailure bool) {
	if s.ctx.Err() != nil {
		return
	}
	goals, err := s.store.ListGoals(s.ctx)
	if err != nil {
		if reportFailure {
			s.monitor.Add("goals", "Goal refresh failed", err.Error(), "warning")
		}
		return
	}
	s.publish("goals.updated", goals)
}

func (s *Service) syncRealtimeSession(overlayID string) {
	if s.ctx.Err() != nil {
		return
	}
	s.mu.RLock()
	realtime := s.cloudRealtime
	activeOverlayID := s.overlayID
	roomID := s.sessionID
	s.mu.RUnlock()
	if realtime == nil || overlayID == "" || overlayID != activeOverlayID {
		return
	}
	if roomID == "" {
		storedRoomID, err := s.store.LiveSessionID(s.ctx)
		if err != nil {
			s.monitor.Add("overlays", "Cloud session could not be loaded", err.Error(), "warning")
			return
		}
		roomID = storedRoomID
	}
	realtime.SetRoomID(roomID)
	goals, err := s.store.ListGoals(s.ctx)
	if err != nil {
		s.monitor.Add("goals", "Goal sync failed", err.Error(), "warning")
		return
	}
	widgets, err := s.store.ListOverlayWidgets(s.ctx)
	if err != nil {
		s.monitor.Add("overlays", "Cloud widget sync failed", err.Error(), "warning")
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	defer cancel()
	if roomID != "" {
		if err := realtime.ActivateRoom(ctx, overlayID, roomID, goals); err != nil {
			s.monitor.Add("overlays", "Cloud LIVE session sync failed", err.Error(), "warning")
			return
		}
	} else if err := realtime.PublishGoals(ctx, overlayID, goals); err != nil {
		s.monitor.Add("goals", "Goal sync failed", err.Error(), "warning")
		return
	}
	if err := realtime.PublishWidgetSettings(ctx, overlayID, widgets); err != nil {
		s.monitor.Add("overlays", "Cloud widget sync failed", err.Error(), "warning")
		return
	}
	for _, snapshot := range s.ListOverlayWidgetStates() {
		if snapshot.Kind != domain.WidgetTopGifter && snapshot.Kind != domain.WidgetTopLiker {
			continue
		}
		if err := realtime.PublishWidgetSnapshot(ctx, overlayID, snapshot); err != nil {
			s.monitor.Add("overlays", "Widget ranking sync failed", err.Error(), "warning")
			return
		}
	}
}

func (s *Service) endRealtimeRoom(roomID string) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" || s.ctx.Err() != nil {
		return
	}
	s.mu.RLock()
	overlayID := s.overlayID
	s.mu.RUnlock()
	s.endRealtimeRoomFor(overlayID, roomID)
}

func (s *Service) endRealtimeRoomFor(overlayID, roomID string) {
	overlayID = cloudoverlay.NormalizeOverlayID(overlayID)
	roomID = strings.TrimSpace(roomID)
	if roomID == "" || overlayID == "" || s.ctx.Err() != nil {
		return
	}
	s.mu.RLock()
	realtime := s.cloudRealtime
	s.mu.RUnlock()
	if realtime == nil {
		return
	}
	defer realtime.SetRoomID("")
	goals, err := s.store.ListGoals(s.ctx)
	if err != nil {
		s.monitor.Add("goals", "Cloud LIVE end sync failed", err.Error(), "warning")
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	defer cancel()
	if err := realtime.EndRoom(ctx, overlayID, roomID, goals); err != nil && s.ctx.Err() == nil {
		s.monitor.Add("overlays", "Cloud LIVE end sync failed", err.Error(), "warning")
	}
}

func (s *Service) syncRealtimeGoals(overlayID string) {
	if s.ctx.Err() != nil {
		return
	}
	s.mu.RLock()
	realtime := s.cloudRealtime
	activeOverlayID := s.overlayID
	s.mu.RUnlock()
	if realtime == nil || overlayID == "" || overlayID != activeOverlayID {
		return
	}
	goals, err := s.store.ListGoals(s.ctx)
	if err != nil {
		s.monitor.Add("goals", "Goal sync failed", err.Error(), "warning")
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	defer cancel()
	if err := realtime.PublishGoals(ctx, overlayID, goals); err != nil {
		s.monitor.Add("goals", "Goal sync failed", err.Error(), "warning")
		return
	}
	s.monitor.Add("goals", "Goals synced", fmt.Sprintf("Overlay %s · %d goals", overlayID, len(goals)), "success")
}

func (s *Service) syncRealtimeWidgets(overlayID string) {
	if s.ctx.Err() != nil {
		return
	}
	s.mu.RLock()
	realtime := s.cloudRealtime
	activeOverlayID := s.overlayID
	s.mu.RUnlock()
	if realtime == nil || overlayID == "" || overlayID != activeOverlayID {
		return
	}
	widgets, err := s.store.ListOverlayWidgets(s.ctx)
	if err != nil {
		s.monitor.Add("overlays", "Cloud widget sync failed", err.Error(), "warning")
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	defer cancel()
	if err := realtime.PublishWidgetSettings(ctx, overlayID, widgets); err != nil {
		s.monitor.Add("overlays", "Cloud widget sync failed", err.Error(), "warning")
	}
}

func (s *Service) publishRealtimeWidgetSetting(widget domain.OverlayWidgetSettings, reportFailure bool) {
	if s.ctx.Err() != nil {
		return
	}
	overlayID, realtime := s.overlayIdentity()
	if realtime == nil || overlayID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	if err := realtime.PublishWidgetSetting(ctx, overlayID, widget); err != nil && reportFailure {
		s.monitor.Add("overlays", "Cloud widget setting failed", err.Error(), "warning")
	}
}

func (s *Service) publishRealtimeWidgetSnapshot(snapshot domain.OverlayWidgetState) {
	if s.ctx.Err() != nil {
		return
	}
	overlayID, realtime := s.overlayIdentity()
	if realtime == nil || overlayID == "" {
		return
	}
	if err := realtime.TryPublishWidgetSnapshot(overlayID, snapshot); err != nil &&
		!errors.Is(err, cloudoverlay.ErrRealtimeUnavailable) && s.ctx.Err() == nil {
		s.monitor.Add("overlays", "Widget ranking sync failed", err.Error(), "warning")
	}
}

func (s *Service) publishRealtimeGoal(goal domain.GoalOverlay, reportFailure bool) {
	if s.ctx.Err() != nil {
		return
	}
	overlayID, realtime := s.overlayIdentity()
	if realtime == nil || overlayID == "" {
		return
	}
	if err := realtime.TryPublishGoal(overlayID, goal); err != nil && reportFailure &&
		!errors.Is(err, cloudoverlay.ErrRealtimeUnavailable) {
		s.monitor.Add("goals", "Goal update failed", err.Error(), "warning")
	}
}

func (s *Service) applyOverlayWidgetSnapshot(snapshot domain.OverlayWidgetState) (domain.OverlayWidgetState, bool) {
	if snapshot.Kind != domain.WidgetTopGifter && snapshot.Kind != domain.WidgetTopLiker {
		return snapshot, false
	}
	if len(s.activeWidgets(snapshot.Kind)) == 0 {
		return snapshot, false
	}
	ranking := make(map[string]domain.OverlayWidgetEntry)
	for _, entry := range snapshot.Entries {
		entry.Username = strings.TrimSpace(entry.Username)
		if entry.Username == "" || entry.Value <= 0 {
			continue
		}
		entry.Nickname = strings.TrimSpace(entry.Nickname)
		if entry.Nickname == "" {
			entry.Nickname = entry.Username
		}
		entry.AvatarURL = strings.TrimSpace(entry.AvatarURL)
		key := "username:" + strings.ToLower(entry.Username)
		if entry.UserID = strings.TrimSpace(entry.UserID); entry.UserID != "" {
			key = "id:" + entry.UserID
		}
		ranking[key] = entry
	}
	candidates := rankedOverlayWidgetCandidates(ranking, 20)
	entries := make([]domain.OverlayWidgetEntry, len(candidates))
	topKeys := make([]string, len(candidates))
	for index := range candidates {
		entries[index] = candidates[index].entry
		topKeys[index] = candidates[index].key
	}
	snapshot = domain.OverlayWidgetState{Kind: snapshot.Kind, Active: true, Entries: entries}
	s.widgets.stateMu.Lock()
	s.widgets.rankings[snapshot.Kind] = ranking
	s.widgets.entries[snapshot.Kind] = append([]domain.OverlayWidgetEntry(nil), entries...)
	s.widgets.topKeys[snapshot.Kind] = topKeys
	s.widgets.stateMu.Unlock()
	s.publish("widgets.updated", snapshot)
	return snapshot, true
}

func (s *Service) processOverlayWidgetEvent(event domain.NormalizedEvent) {
	var kinds []domain.OverlayWidgetKind
	switch event.Trigger {
	case domain.TriggerChat, domain.TriggerCommand:
		if strings.TrimSpace(event.Comment) == "" {
			return
		}
		kinds = s.activeWidgets(domain.WidgetChat)
	case domain.TriggerGiftSpecific:
		if !event.GiftFinal {
			return
		}
		kinds = s.activeWidgets(domain.WidgetGiftFeed, domain.WidgetTopGifter)
	case domain.TriggerLikes:
		if event.LikeCount <= 0 {
			return
		}
		kinds = s.activeWidgets(domain.WidgetTopLiker)
	default:
		return
	}
	if len(kinds) == 0 {
		return
	}

	entry, userKey := overlayWidgetEntry(event)
	s.widgets.stateMu.Lock()
	updated := make([]domain.OverlayWidgetState, 0, len(kinds))
	for _, kind := range kinds {
		switch kind {
		case domain.WidgetChat:
			entry.Text = strings.TrimSpace(event.Comment)
			s.widgets.entries[kind] = prependOverlayWidgetEntry(s.widgets.entries[kind], entry, 40)
		case domain.WidgetGiftFeed:
			entry.GiftName = strings.TrimSpace(event.GiftName)
			entry.GiftCount = max(1, event.GiftCount)
			entry.GiftCoins = max(int64(0), event.GiftCoins)
			entry.GiftImageURL = strings.TrimSpace(event.GiftImageURL)
			s.widgets.entries[kind] = prependOverlayWidgetEntry(s.widgets.entries[kind], entry, 30)
		case domain.WidgetTopGifter:
			legacyKey := "username:" + strings.ToLower(entry.Username)
			current := s.widgets.rankings[kind][userKey]
			if current.ID == "" {
				current = s.widgets.rankings[kind][legacyKey]
			}
			if userKey != legacyKey {
				delete(s.widgets.rankings[kind], legacyKey)
			}
			entry.Value = current.Value + max(int64(0), event.GiftCoins)
			s.widgets.updateRanking(kind, userKey, legacyKey, entry, 20)
		case domain.WidgetTopLiker:
			likerKey := overlayWidgetViewerKey(event.User)
			legacyKey := "username:" + strings.ToLower(entry.Username)
			current := s.widgets.rankings[kind][likerKey]
			if current.ID == "" {
				current = s.widgets.rankings[kind][legacyKey]
			}
			if likerKey != legacyKey {
				delete(s.widgets.rankings[kind], legacyKey)
			}
			entry.Value = current.Value + int64(max(0, event.LikeCount))
			s.widgets.updateRanking(kind, likerKey, legacyKey, entry, 20)
		}
		updated = append(updated, domain.OverlayWidgetState{Kind: kind, Active: true, Entries: append([]domain.OverlayWidgetEntry(nil), s.widgets.entries[kind]...)})
	}
	s.widgets.stateMu.Unlock()
	for _, state := range updated {
		s.publish("widgets.updated", state)
	}
}

func overlayWidgetEntry(event domain.NormalizedEvent) (domain.OverlayWidgetEntry, string) {
	username := strings.TrimSpace(event.User.UniqueID)
	if username == "" {
		username = strings.TrimSpace(event.User.ID)
	}
	if username == "" {
		username = "viewer"
	}
	nickname := strings.TrimSpace(event.User.Nickname)
	if nickname == "" {
		nickname = username
	}
	id := strconv.FormatInt(event.ProviderMessageID, 10)
	if event.ProviderMessageID == 0 {
		id = uuid.NewString()
	}
	receivedAt := event.ReceivedAt
	if receivedAt.IsZero() {
		receivedAt = time.Now().UTC()
	}
	entry := domain.OverlayWidgetEntry{
		ID: id, UserID: strings.TrimSpace(event.User.ID), Username: username, Nickname: nickname,
		AvatarURL: strings.TrimSpace(event.User.AvatarURL), ReceivedAt: receivedAt,
	}
	return entry, overlayWidgetViewerKey(event.User)
}

func overlayWidgetViewerKey(user domain.UserContext) string {
	if id := strings.TrimSpace(user.ID); id != "" {
		return "id:" + id
	}
	username := strings.TrimSpace(strings.TrimPrefix(user.UniqueID, "@"))
	if username == "" {
		return "viewer:unknown"
	}
	return "username:" + strings.ToLower(username)
}

func prependOverlayWidgetEntry(entries []domain.OverlayWidgetEntry, entry domain.OverlayWidgetEntry, limit int) []domain.OverlayWidgetEntry {
	result := make([]domain.OverlayWidgetEntry, 1, min(limit, len(entries)+1))
	result[0] = entry
	result = append(result, entries[:min(len(entries), limit-1)]...)
	return result
}

func (s *Service) overlayWidgetActiveSnapshot() map[domain.OverlayWidgetKind]bool {
	s.widgets.activeMu.RLock()
	defer s.widgets.activeMu.RUnlock()
	active := make(map[domain.OverlayWidgetKind]bool, len(s.widgets.active))
	for kind, enabled := range s.widgets.active {
		active[kind] = enabled
	}
	return active
}

func (s *Service) clearOverlayWidgetState(kind domain.OverlayWidgetKind) {
	s.widgets.stateMu.Lock()
	s.widgets.entries[kind] = nil
	if kind == domain.WidgetTopGifter || kind == domain.WidgetTopLiker {
		s.widgets.rankings[kind] = make(map[string]domain.OverlayWidgetEntry)
		s.widgets.topKeys[kind] = nil
	}
	s.widgets.stateMu.Unlock()
	s.publish("widgets.updated", domain.OverlayWidgetState{Kind: kind, Active: false, Entries: []domain.OverlayWidgetEntry{}})
}

func (s *Service) resetOverlayWidgetStates() {
	active := s.overlayWidgetActiveSnapshot()
	s.widgets.stateMu.Lock()
	s.widgets.entries = make(map[domain.OverlayWidgetKind][]domain.OverlayWidgetEntry)
	s.widgets.rankings = map[domain.OverlayWidgetKind]map[string]domain.OverlayWidgetEntry{
		domain.WidgetTopGifter: {},
		domain.WidgetTopLiker:  {},
	}
	s.widgets.topKeys = make(map[domain.OverlayWidgetKind][]string)
	s.widgets.stateMu.Unlock()
	for _, kind := range []domain.OverlayWidgetKind{domain.WidgetGiftFeed, domain.WidgetChat, domain.WidgetTopGifter, domain.WidgetTopLiker} {
		s.publish("widgets.updated", domain.OverlayWidgetState{Kind: kind, Active: active[kind], Entries: []domain.OverlayWidgetEntry{}})
	}
}

func (s *Service) publishRealtimeWidgetEvent(event domain.NormalizedEvent) {
	var widgets []domain.OverlayWidgetKind
	switch event.Trigger {
	case domain.TriggerChat, domain.TriggerCommand, domain.TriggerLikes, domain.TriggerGiftSpecific:
	default:
		return
	}
	switch event.Trigger {
	case domain.TriggerChat, domain.TriggerCommand:
		widgets = s.activeWidgets(domain.WidgetChat)
	case domain.TriggerGiftSpecific:
		if !event.GiftFinal {
			return
		}
		widgets = s.activeWidgets(domain.WidgetGiftFeed, domain.WidgetTopGifter)
	case domain.TriggerLikes:
		widgets = s.activeWidgets(domain.WidgetTopLiker)
	}
	if len(widgets) == 0 {
		return
	}
	s.mu.RLock()
	realtime := s.cloudRealtime
	username := s.liveUsername
	if username == "" {
		username = s.setupUsername
	}
	s.mu.RUnlock()
	if realtime == nil || username == "" {
		return
	}
	if err := realtime.TryPublishWidgetEvent(username, event, widgets); err != nil &&
		!errors.Is(err, cloudoverlay.ErrRealtimeUnavailable) && s.ctx.Err() == nil {
		s.monitor.Add("overlays", "Widget update failed", err.Error(), "warning")
	}
}

func (s *Service) activeWidgets(kinds ...domain.OverlayWidgetKind) []domain.OverlayWidgetKind {
	s.widgets.activeMu.RLock()
	defer s.widgets.activeMu.RUnlock()
	result := make([]domain.OverlayWidgetKind, 0, len(kinds))
	for _, kind := range kinds {
		if s.widgets.active[kind] {
			result = append(result, kind)
		}
	}
	return result
}

func (s *Service) setWidgetActiveSettings(widgets []domain.OverlayWidgetSettings) {
	active := make(map[domain.OverlayWidgetKind]bool, len(widgets))
	for _, widget := range widgets {
		active[widget.Kind] = widget.Active
	}
	s.widgets.activeMu.Lock()
	s.widgets.active = active
	s.widgets.activeMu.Unlock()
}

func (s *Service) setWidgetActive(kind domain.OverlayWidgetKind, active bool) {
	s.widgets.activeMu.Lock()
	s.widgets.active[kind] = active
	s.widgets.activeMu.Unlock()
}

func (s *Service) ListOverlayScreens() []domain.OverlayScreen {
	screens := s.overlay.Screens()
	for index := range screens {
		screens[index] = s.displayOverlayScreen(screens[index])
	}
	return screens
}

func (s *Service) publishOverlayScreenStatuses() {
	if s.overlay == nil {
		return
	}
	for _, screen := range s.ListOverlayScreens() {
		s.publish("overlay.status", screen)
	}
}

func (s *Service) displayOverlayScreen(screen domain.OverlayScreen) domain.OverlayScreen {
	s.mu.RLock()
	realtime := s.cloudRealtime
	overlayID := s.overlayID
	s.mu.RUnlock()
	if realtime == nil || overlayID == "" {
		return screen
	}
	screen.URL = realtime.ScreenURL(overlayID, screen.ID)
	if !realtime.Connected() {
		screen.Status = "offline"
		screen.QueueDepth = 0
		return screen
	}
	if cloudStatus, ok := realtime.ScreenStatus(screen.ID); ok {
		screen.Status = cloudStatus.Status
		screen.QueueDepth = cloudStatus.QueueDepth
	} else {
		screen.Status = "waiting"
		screen.QueueDepth = 0
	}
	return screen
}

func (s *Service) SetOverlayQueueLimit(ctx context.Context, id, limit int) error {
	if err := s.store.SetOverlayQueueLimit(ctx, id, limit); err != nil {
		return err
	}
	return s.overlay.SetQueueLimit(id, limit)
}

func (s *Service) MonitorItems() []domain.MonitorItem { return s.monitor.List() }

func (s *Service) ActionExecutionRecords() []domain.ActionExecutionRecord {
	return s.executionHistory.List()
}

const maxKeystrokePressesPerMinute = 120

func (s *Service) KeystrokeSafetyStatus() domain.KeystrokeSafetyStatus {
	s.keystrokeSafetyMu.Lock()
	defer s.keystrokeSafetyMu.Unlock()
	return domain.KeystrokeSafetyStatus{
		Stopped: s.keystrokesStopped, Active: len(s.keystrokeCancels), MaxPressesPerMinute: maxKeystrokePressesPerMinute,
	}
}

func (s *Service) SetKeystrokesStopped(stopped bool) domain.KeystrokeSafetyStatus {
	s.keystrokeSafetyMu.Lock()
	s.keystrokesStopped = stopped
	if stopped {
		for _, cancel := range s.keystrokeCancels {
			cancel()
		}
	}
	status := domain.KeystrokeSafetyStatus{
		Stopped: s.keystrokesStopped, Active: len(s.keystrokeCancels), MaxPressesPerMinute: maxKeystrokePressesPerMinute,
	}
	s.keystrokeSafetyMu.Unlock()
	state := "enabled"
	detail := "Keystroke Actions may run"
	level := "success"
	if stopped {
		state = "stopped"
		detail = "Active and queued keystrokes were stopped"
		level = "warning"
	}
	s.monitor.Add("security", "Keystroke safety "+state, detail, level)
	s.publish("keystroke.safety", status)
	return status
}

func (s *Service) runKeystroke(ctx context.Context, value string, hold time.Duration, presses int) error {
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	s.keystrokeSafetyMu.Lock()
	if s.keystrokesStopped {
		s.keystrokeSafetyMu.Unlock()
		return errors.New("keystroke emergency stop is active")
	}
	firstCurrent := 0
	for firstCurrent < len(s.keystrokePresses) && s.keystrokePresses[firstCurrent].Before(cutoff) {
		firstCurrent++
	}
	s.keystrokePresses = append(s.keystrokePresses[:0], s.keystrokePresses[firstCurrent:]...)
	if len(s.keystrokePresses)+presses > maxKeystrokePressesPerMinute {
		s.keystrokeSafetyMu.Unlock()
		return fmt.Errorf("keystroke rate limit exceeded: maximum %d presses per minute", maxKeystrokePressesPerMinute)
	}
	for index := 0; index < presses; index++ {
		s.keystrokePresses = append(s.keystrokePresses, now)
	}
	s.keystrokeSequence++
	id := s.keystrokeSequence
	executionContext, cancel := context.WithCancel(ctx)
	s.keystrokeCancels[id] = cancel
	s.keystrokeSafetyMu.Unlock()
	defer func() {
		cancel()
		s.keystrokeSafetyMu.Lock()
		delete(s.keystrokeCancels, id)
		s.keystrokeSafetyMu.Unlock()
	}()
	if s.keystrokeExecutor == nil {
		return errors.New("keystroke executor is unavailable")
	}
	return s.keystrokeExecutor(executionContext, value, hold, presses)
}

func credentialsFromSetup(settings domain.SetupSettings) localsecrets.IntegrationCredentials {
	return localsecrets.IntegrationCredentials{
		OBSPassword:         strings.TrimSpace(settings.OBSPassword),
		StreamerbotPassword: strings.TrimSpace(settings.StreamerbotPassword),
		MinecraftKey:        strings.TrimSpace(settings.MinecraftKey),
		SaweriaStreamKey:    strings.TrimSpace(settings.SaweriaStreamKey),
	}
}

func clearIntegrationCredentials(settings *domain.SetupSettings) {
	settings.OBSPassword = ""
	settings.StreamerbotPassword = ""
	settings.MinecraftKey = ""
	settings.SaweriaStreamKey = ""
}

func remapImportedArchiveIDs(archive *domain.ConfigArchive) error {
	actionIDs := make(map[string]string, len(archive.Actions))
	for index := range archive.Actions {
		oldID := archive.Actions[index].ID
		if strings.TrimSpace(oldID) == "" {
			return fmt.Errorf("action %d: action id is required", index+1)
		}
		if _, exists := actionIDs[oldID]; exists {
			return fmt.Errorf("duplicate action id %q", oldID)
		}
		actionIDs[oldID] = uuid.NewString()
	}

	eventIDs := make(map[string]string, len(archive.EventRules))
	for index := range archive.EventRules {
		rule := &archive.EventRules[index]
		oldID := rule.ID
		if strings.TrimSpace(oldID) == "" {
			return fmt.Errorf("event rule %d: event rule id is required", index+1)
		}
		if _, exists := eventIDs[oldID]; exists {
			return fmt.Errorf("duplicate event rule id %q", oldID)
		}
		eventIDs[oldID] = uuid.NewString()
		for _, actionID := range append(append([]string{}, rule.AllActionIDs...), rule.RandomActionIDs...) {
			if _, exists := actionIDs[actionID]; !exists {
				return fmt.Errorf("event rule %q references missing action %q", oldID, actionID)
			}
		}
	}

	for index := range archive.Actions {
		archive.Actions[index].ID = actionIDs[archive.Actions[index].ID]
	}
	for index := range archive.EventRules {
		rule := &archive.EventRules[index]
		rule.ID = eventIDs[rule.ID]
		for actionIndex, actionID := range rule.AllActionIDs {
			rule.AllActionIDs[actionIndex] = actionIDs[actionID]
		}
		for actionIndex, actionID := range rule.RandomActionIDs {
			rule.RandomActionIDs[actionIndex] = actionIDs[actionID]
		}
	}
	if archive.FormatVersion >= domain.PresetScopedConfigArchiveFormatVersion {
		for index := range archive.Goals {
			actionID := archive.Goals[index].ActionID
			if actionID == "" {
				continue
			}
			archive.Goals[index].ActionID = actionIDs[actionID]
		}
		hiddenEventIDs := make([]string, 0, len(archive.EventListBox.HiddenEventIDs))
		seen := make(map[string]struct{}, len(archive.EventListBox.HiddenEventIDs))
		for _, eventID := range archive.EventListBox.HiddenEventIDs {
			newID, exists := eventIDs[eventID]
			if !exists {
				continue
			}
			if _, duplicate := seen[newID]; duplicate {
				continue
			}
			seen[newID] = struct{}{}
			hiddenEventIDs = append(hiddenEventIDs, newID)
		}
		archive.EventListBox.HiddenEventIDs = hiddenEventIDs
	}
	return nil
}

func applyIntegrationCredentialStatus(settings *domain.SetupSettings, credentials localsecrets.IntegrationCredentials) {
	clearIntegrationCredentials(settings)
	settings.MinecraftKey = credentials.MinecraftKey
	if settings.MinecraftKey == "" {
		settings.MinecraftKey = domain.DefaultMinecraftKey
	}
	settings.OBSPasswordConfigured = credentials.OBSPassword != ""
	settings.StreamerbotPasswordConfigured = credentials.StreamerbotPassword != ""
	settings.MinecraftKeyConfigured = credentials.MinecraftKey != ""
	settings.SaweriaStreamKeyConfigured = credentials.SaweriaStreamKey != ""
	settings.ClearOBSPassword = false
	settings.ClearStreamerbotPassword = false
	settings.ClearMinecraftKey = false
	settings.ClearSaweriaStreamKey = false
}

func mergedIntegrationCredentials(settings domain.SetupSettings, current localsecrets.IntegrationCredentials) localsecrets.IntegrationCredentials {
	updates := credentialsFromSetup(settings)
	if updates.OBSPassword != "" {
		current.OBSPassword = updates.OBSPassword
	} else if settings.ClearOBSPassword {
		current.OBSPassword = ""
	}
	if updates.StreamerbotPassword != "" {
		current.StreamerbotPassword = updates.StreamerbotPassword
	} else if settings.ClearStreamerbotPassword {
		current.StreamerbotPassword = ""
	}
	if updates.MinecraftKey != "" {
		current.MinecraftKey = updates.MinecraftKey
	} else if settings.ClearMinecraftKey {
		current.MinecraftKey = ""
	}
	if updates.SaweriaStreamKey != "" {
		current.SaweriaStreamKey = updates.SaweriaStreamKey
	} else if settings.ClearSaweriaStreamKey {
		current.SaweriaStreamKey = ""
	}
	return current
}

func migrateIntegrationCredentials(ctx context.Context, repo *store.Store, vault localsecrets.Vault, ownerID string) (localsecrets.IntegrationCredentials, error) {
	credentials, err := vault.Load(ownerID)
	if errors.Is(err, localsecrets.ErrNotFound) {
		credentials = localsecrets.IntegrationCredentials{}
	} else if err != nil {
		return credentials, fmt.Errorf("load integration credentials from Windows Credential Manager: %w", err)
	}
	settings, err := repo.SetupSettings(ctx)
	if err != nil {
		return credentials, err
	}
	legacy := credentialsFromSetup(settings)
	if legacy.Empty() {
		return credentials, nil
	}
	if legacy.OBSPassword != "" {
		credentials.OBSPassword = legacy.OBSPassword
	}
	if legacy.StreamerbotPassword != "" {
		credentials.StreamerbotPassword = legacy.StreamerbotPassword
	}
	if legacy.MinecraftKey != "" {
		credentials.MinecraftKey = legacy.MinecraftKey
	}
	if legacy.SaweriaStreamKey != "" {
		credentials.SaweriaStreamKey = legacy.SaweriaStreamKey
	}
	if err := vault.Save(ownerID, credentials); err != nil {
		return credentials, fmt.Errorf("migrate integration credentials to Windows Credential Manager: %w", err)
	}
	clearIntegrationCredentials(&settings)
	if _, err := repo.SaveSetupSettings(ctx, settings); err != nil {
		return credentials, fmt.Errorf("remove migrated credentials from SQLite: %w", err)
	}
	return credentials, nil
}

func (s *Service) saveSetupSettings(ctx context.Context, settings domain.SetupSettings) (domain.SetupSettings, error) {
	// LIVE monitoring is an authenticated runtime invariant. Keep the legacy
	// field enabled for configuration archive compatibility.
	settings.AutoConnectTikTokLive = true
	settings.ClearMinecraftKey = false
	if strings.TrimSpace(settings.MinecraftKey) == "" {
		settings.MinecraftKey = domain.DefaultMinecraftKey
	}
	if err := settings.Validate(); err != nil {
		return settings, err
	}
	s.credentialMu.RLock()
	ownerID := s.credentialOwner
	currentCredentials := s.integrationSecrets
	s.credentialMu.RUnlock()
	credentials := mergedIntegrationCredentials(settings, currentCredentials)
	if err := s.integrationVault.Save(ownerID, credentials); err != nil {
		return settings, fmt.Errorf("save integration credentials in Windows Credential Manager: %w", err)
	}
	s.credentialMu.Lock()
	s.integrationSecrets = credentials
	s.credentialMu.Unlock()
	redacted := settings
	applyIntegrationCredentialStatus(&redacted, localsecrets.IntegrationCredentials{})
	redacted.MinecraftKey = ""
	saved, err := s.store.SaveSetupSettings(ctx, redacted)
	if err != nil {
		return settings, err
	}
	applyIntegrationCredentialStatus(&saved, credentials)
	return saved, nil
}

func (s *Service) switchIntegrationCredentialOwner(ownerID string, adoptLocal bool) error {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		ownerID = localAccountOwner
	}
	if adoptLocal && ownerID != localAccountOwner {
		localCredentials, err := s.integrationVault.Load(localAccountOwner)
		if err == nil {
			if err := s.integrationVault.Save(ownerID, localCredentials); err != nil {
				return fmt.Errorf("adopt integration credentials for account: %w", err)
			}
			if err := s.integrationVault.Delete(localAccountOwner); err != nil {
				return fmt.Errorf("remove adopted local integration credentials: %w", err)
			}
		} else if !errors.Is(err, localsecrets.ErrNotFound) {
			return fmt.Errorf("load local integration credentials: %w", err)
		}
	}
	credentials, err := s.integrationVault.Load(ownerID)
	if errors.Is(err, localsecrets.ErrNotFound) {
		credentials = localsecrets.IntegrationCredentials{}
	} else if err != nil {
		return fmt.Errorf("load account integration credentials: %w", err)
	}
	s.credentialMu.Lock()
	s.credentialOwner = ownerID
	s.integrationSecrets = credentials
	s.credentialMu.Unlock()
	return nil
}

func (s *Service) reloadAccountScopedRuntime(ctx context.Context) error {
	if err := s.refreshEngine(ctx); err != nil {
		return err
	}
	screens, err := s.store.ListOverlayScreens(ctx)
	if err != nil {
		return err
	}
	for _, screen := range screens {
		if err := s.overlay.SetQueueLimit(screen.ID, screen.QueueLimit); err != nil {
			return err
		}
	}
	goals, err := s.store.ListGoals(ctx)
	if err != nil {
		return err
	}
	s.setGoalActiveGoals(goals)
	s.resetGoalTotalSync()
	widgets, err := s.store.ListOverlayWidgets(ctx)
	if err != nil {
		return err
	}
	s.setWidgetActiveSettings(widgets)
	s.resetOverlayWidgetStates()
	storedRoomID, err := s.store.LiveSessionID(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if !s.live {
		s.sessionID = storedRoomID
	}
	realtime := s.cloudRealtime
	roomID := s.sessionID
	s.mu.Unlock()
	if realtime != nil {
		realtime.SetRoomID(roomID)
	}
	s.requestGoalBroadcast()
	s.publishOverlayScreenStatuses()
	return nil
}

func (s *Service) SetupSettings(ctx context.Context) (domain.SetupSettings, error) {
	settings, err := s.store.SetupSettings(ctx)
	if err != nil {
		return settings, err
	}
	s.credentialMu.RLock()
	secrets := s.integrationSecrets
	s.credentialMu.RUnlock()
	applyIntegrationCredentialStatus(&settings, secrets)
	settings.AutoConnectTikTokLive = true
	return settings, nil
}

func (s *Service) ConfigureCloudAuth(ctx context.Context, accessToken, userID, username, overlayID string) error {
	accessToken = strings.TrimSpace(accessToken)
	userID = strings.TrimSpace(userID)
	username = accesscontrol.NormalizeTikTokUsername(username)
	overlayID = cloudoverlay.NormalizeOverlayID(overlayID)
	if accessToken == "" || userID == "" || username == "" || overlayID == "" {
		return errors.New("authenticated Supabase session, TikTok username, and 8-digit overlay ID are required")
	}
	if s.usernameAccess == nil {
		return errors.New("Supabase authorization verifier is not configured")
	}
	if err := s.usernameAccess.VerifyAuthenticatedAssignment(ctx, accessToken, userID, username, overlayID); err != nil {
		return fmt.Errorf("verify authenticated Supabase assignment: %w", err)
	}
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	s.credentialMu.RLock()
	previousOwner := s.credentialOwner
	s.credentialMu.RUnlock()
	s.mu.RLock()
	previousUsername := s.authorizedUsername
	previousOverlayID := s.overlayID
	s.mu.RUnlock()
	ownerChanged := previousOwner != "" && previousOwner != localAccountOwner && previousOwner != userID
	identityChanged := previousUsername == "" || previousUsername != username || previousOverlayID != overlayID || ownerChanged
	if identityChanged {
		s.resetActionExecutionHistory()
	}
	if ownerChanged || (previousUsername != "" && previousUsername != username) || (previousOverlayID != "" && previousOverlayID != overlayID) {
		s.DisconnectLive()
		s.stopSaweria()
	}

	s.mu.Lock()
	s.authRequired = true
	s.authorizedUsername = username
	s.authAccessToken = accessToken
	s.authUserID = userID
	s.overlayID = overlayID
	s.mu.Unlock()
	configured := false
	defer func() {
		if configured {
			return
		}
		s.mu.Lock()
		s.authorizedUsername = ""
		s.authAccessToken = ""
		s.authUserID = ""
		s.overlayID = ""
		s.mu.Unlock()
		if s.engine != nil {
			s.engine.SetEnabled(false)
		}
		s.stopSaweria()
		_, _ = s.store.SetAccountOwner(ctx, localAccountOwner)
		_ = s.switchIntegrationCredentialOwner(localAccountOwner, false)
		_ = s.reloadAccountScopedRuntime(ctx)
	}()
	adoptedLocal, err := s.store.SetAccountOwner(ctx, userID)
	if err != nil {
		return fmt.Errorf("configure account-scoped storage: %w", err)
	}
	if err := s.switchIntegrationCredentialOwner(userID, adoptedLocal); err != nil {
		return err
	}
	if err := s.reloadAccountScopedRuntime(ctx); err != nil {
		return err
	}
	settings, err := s.SetupSettings(ctx)
	if err != nil {
		return err
	}
	if settings.PublicOverlayURL == "" {
		settings.PublicOverlayURL = cloudoverlay.DefaultBaseURL
	}
	settings.TikTokUsername = username
	saved, err := s.saveSetupSettings(ctx, settings)
	if err != nil {
		return err
	}

	s.cloudConfigMu.Lock()
	defer s.cloudConfigMu.Unlock()
	s.mu.Lock()
	s.setupUsername = username
	realtime := s.cloudRealtime
	s.mu.Unlock()
	if realtime == nil {
		realtime, err = s.newRealtimePublisher(saved.PublicOverlayURL, accessToken)
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.cloudRealtime = realtime
		s.mu.Unlock()
	} else {
		realtime.SetToken(accessToken)
	}
	s.mu.RLock()
	roomID := s.sessionID
	s.mu.RUnlock()
	realtime.SetRoomID(roomID)
	realtime.SetOverlayID(overlayID)
	s.scheduleGiftCatalogLoad(username)
	s.publish("setup.updated", saved)
	for _, screen := range s.ListOverlayScreens() {
		s.publish("overlay.status", screen)
	}
	configured = true
	s.credentialMu.RLock()
	saweriaStreamKey := s.integrationSecrets.SaweriaStreamKey
	s.credentialMu.RUnlock()
	s.configureSaweria(saweriaStreamKey)
	if identityChanged {
		s.resumeAutoLiveMonitoring(0)
	} else {
		s.startAutoLiveMonitoring(0)
	}
	return nil
}

func (s *Service) ClearCloudAuth(ctx context.Context) {
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	s.DisconnectLive()
	s.stopSaweria()
	s.mu.Lock()
	s.authRequired = true
	s.authorizedUsername = ""
	s.authAccessToken = ""
	s.authUserID = ""
	s.overlayID = ""
	realtime := s.cloudRealtime
	s.mu.Unlock()
	s.engine.SetEnabled(false)
	s.resetActionExecutionHistory()
	_, _ = s.store.SetAccountOwner(ctx, localAccountOwner)
	_ = s.switchIntegrationCredentialOwner(localAccountOwner, false)
	_ = s.reloadAccountScopedRuntime(ctx)
	s.cloudConfigMu.Lock()
	defer s.cloudConfigMu.Unlock()
	if realtime != nil {
		realtime.SetRoomID("")
		realtime.SetOverlayID("")
		realtime.SetToken("")
	}
}

func (s *Service) SaveSetupSettings(ctx context.Context, settings domain.SetupSettings) (domain.SetupSettings, error) {
	s.mu.RLock()
	publisherConfigured := s.cloudRealtime != nil
	authRequired := s.authRequired
	authorizedUsername := s.authorizedUsername
	s.mu.RUnlock()
	if publisherConfigured && settings.PublicOverlayURL == "" {
		settings.PublicOverlayURL = cloudoverlay.DefaultBaseURL
	}
	if authRequired {
		settings.TikTokUsername = authorizedUsername
	} else {
		settings.TikTokUsername = accesscontrol.NormalizeTikTokUsername(settings.TikTokUsername)
	}
	if settings.TikTokUsername != "" {
		if err := s.requireTikTokUsernameAccess(ctx, settings.TikTokUsername); err != nil {
			return settings, err
		}
	}
	saved, err := s.saveSetupSettings(ctx, settings)
	if err == nil {
		err = s.refreshEngine(ctx)
	}
	if err == nil {
		s.mu.Lock()
		s.setupUsername = saved.TikTokUsername
		if s.liveUsername == "" && s.eventCatalog.Username != "" && s.eventCatalog.Username != saved.TikTokUsername {
			s.catalogVersion++
			s.eventCatalog = emptyEventCatalog()
		}
		catalog := copyEventCatalog(s.eventCatalog)
		s.mu.Unlock()
		s.publish("tiktok.catalog", catalog)
		s.publish("setup.updated", saved)
		for _, screen := range s.ListOverlayScreens() {
			s.publish("overlay.status", screen)
		}
		s.requestGoalBroadcast()
		s.resumeAutoLiveMonitoring(0)
		s.credentialMu.RLock()
		saweriaStreamKey := s.integrationSecrets.SaweriaStreamKey
		s.credentialMu.RUnlock()
		s.configureSaweria(saweriaStreamKey)
	}
	return saved, err
}

func (s *Service) TikTokProfile(ctx context.Context, username string) (domain.TikTokProfile, error) {
	username = accesscontrol.NormalizeTikTokUsername(username)
	settings, err := s.store.SetupSettings(ctx)
	if err != nil {
		return domain.TikTokProfile{}, err
	}
	if username == "" || accesscontrol.NormalizeTikTokUsername(settings.TikTokUsername) != username {
		return domain.TikTokProfile{}, errors.New("TikTok profile is only available for the username saved on Setup")
	}
	return tiktok.FetchProfile(username)
}

func (s *Service) CheckTikTokUsernameAccess(ctx context.Context, username string) (domain.TikTokUsernameAccessResult, error) {
	username = accesscontrol.NormalizeTikTokUsername(username)
	result := domain.TikTokUsernameAccessResult{Username: username}
	s.mu.RLock()
	authRequired := s.authRequired
	authorizedUsername := s.authorizedUsername
	s.mu.RUnlock()
	if !authRequired || authorizedUsername == "" {
		result.Message = "Sign in with an active account first."
		return result, nil
	}
	result.Allowed = username != "" && username == authorizedUsername
	if result.Allowed {
		result.Message = "This is the current TikTok username for your account."
	} else if username == "" {
		result.Message = "Your account is assigned to @" + authorizedUsername + "."
	} else {
		result.Message = "This account currently uses @" + authorizedUsername + "."
	}
	return result, nil
}

func (s *Service) requireTikTokUsernameAccess(ctx context.Context, username string) error {
	result, err := s.CheckTikTokUsernameAccess(ctx, username)
	if err != nil {
		return err
	}
	if !result.Allowed {
		return fmt.Errorf("TikTok username @%s is not allowed to use LiveFlowStudio", result.Username)
	}
	return nil
}

func (s *Service) TestOBSConnection(ctx context.Context, address string, port int, password string) domain.ConnectionTestResult {
	if strings.TrimSpace(password) == "" {
		s.credentialMu.RLock()
		password = s.integrationSecrets.OBSPassword
		s.credentialMu.RUnlock()
	}
	result := integrations.TestOBS(ctx, address, port, password)
	s.monitor.Add("integration", "OBS connection test", result.Message, connectionStatus(result.Success))
	return result
}

func (s *Service) TestStreamerbotConnection(ctx context.Context, address string, port int, endpoint string) domain.ConnectionTestResult {
	result := integrations.TestStreamerbot(ctx, address, port, endpoint)
	s.monitor.Add("integration", "Streamer.bot connection test", result.Message, connectionStatus(result.Success))
	return result
}

func (s *Service) TestMinecraftConnection(ctx context.Context, address string, port int, password string) domain.ConnectionTestResult {
	if strings.TrimSpace(password) == "" {
		s.credentialMu.RLock()
		password = s.integrationSecrets.MinecraftKey
		s.credentialMu.RUnlock()
	}
	result := integrations.TestMinecraft(ctx, address, port, password)
	if result.Success {
		s.mu.Lock()
		s.minecraftKey = strings.TrimSpace(password)
		s.mu.Unlock()
	}
	s.monitor.Add("integration", "Minecraft connection test", result.Message, connectionStatus(result.Success))
	return result
}

func (s *Service) executeEffects(ctx context.Context, job domain.ExecutionJob) error {
	failures := make([]error, len(job.Effects))
	var workers sync.WaitGroup
	for index, effect := range job.Effects {
		if domain.IsOverlayEffect(effect) {
			continue
		}
		if err := ctx.Err(); err != nil {
			s.publishActionEffect(job, index, effect, domain.ActionExecutionCancelled, "Execution was cancelled")
			failures[index] = err
			continue
		}
		if !isSupportedLocalEffect(effect) {
			err := apperrors.Wrap(apperrors.Configuration, "Action effect", fmt.Errorf("effect %q is not available in this release", effect))
			s.publishActionEffect(job, index, effect, domain.ActionExecutionFailed, err.Error())
			failures[index] = err
			continue
		}

		s.publishActionEffect(job, index, effect, domain.ActionExecutionRunning, "Effect is running")
		workers.Add(1)
		go func(index int, effect domain.EffectType) {
			defer workers.Done()
			effectJob := job
			effectJob.Effects = []domain.EffectType{effect}
			err := s.executeSingleEffect(ctx, effectJob)
			if err != nil {
				status := domain.ActionExecutionFailed
				if errors.Is(err, context.Canceled) {
					status = domain.ActionExecutionCancelled
				}
				s.publishActionEffect(job, index, effect, status, apperrors.Describe(err))
				failures[index] = fmt.Errorf("%s: %w", actionEffectLabel(effect), err)
				return
			}
			s.publishActionEffect(job, index, effect, domain.ActionExecutionSuccess, actionEffectSuccessDetail(effect))
		}(index, effect)
	}
	workers.Wait()
	return errors.Join(failures...)
}

func (s *Service) publishActionEffect(job domain.ExecutionJob, index int, effect domain.EffectType, status domain.ActionExecutionStatus, detail string) {
	item := domain.ActionEffectExecutionItem{
		JobID:       job.ID,
		EffectIndex: index,
		Effect:      effect,
		Label:       actionEffectLabel(effect),
		Status:      status,
		Target:      actionEffectTargetLabel(job, effect),
		Detail:      redact.Diagnostic(detail),
		UpdatedAt:   time.Now().UTC(),
	}
	s.executionPublishMu.Lock()
	defer s.executionPublishMu.Unlock()
	if !s.executionHistory.RecordEffect(item) {
		return
	}
	s.publish("action.effect.execution", item)
}

func isSupportedLocalEffect(effect domain.EffectType) bool {
	switch effect {
	case domain.EffectAudio, domain.EffectWebhook, domain.EffectMinecraft, domain.EffectKeystroke, domain.EffectGoal:
		return true
	default:
		return false
	}
}

func actionEffectSuccessDetail(effect domain.EffectType) string {
	switch effect {
	case domain.EffectAudio:
		return "Playback started by the Windows audio player"
	case domain.EffectWebhook:
		return "Webhook request completed"
	case domain.EffectMinecraft:
		return "Minecraft command execution completed"
	case domain.EffectKeystroke:
		return "Keystroke simulation completed"
	case domain.EffectGoal:
		return "Goal update completed"
	default:
		return "Effect completed"
	}
}

func (s *Service) executeSingleEffect(ctx context.Context, job domain.ExecutionJob) error {
	for _, effect := range job.Effects {
		switch effect {
		case domain.EffectAudio:
			if err := s.playLocalAudio(ctx, job); err != nil {
				return apperrors.Wrap(apperrors.Configuration, "local audio", err)
			}
		case domain.EffectWebhook:
			webhookURL := settingText(job.Settings, "webhook")
			webhookMethod := settingText(job.Settings, "webhookMethod")
			webhookBody := settingText(job.Settings, "webhookBody")
			request, renderErr := integrations.RenderWebhookRequest(webhookURL, webhookMethod, webhookBody, job.Context)
			if renderErr != nil {
				return apperrors.Wrap(apperrors.Configuration, "render webhook request", renderErr)
			}
			statusCode, execErr := integrations.ExecuteWebhook(ctx, request)
			if execErr != nil {
				return execErr
			}
			s.monitor.Add("integration", "Webhook request sent", fmt.Sprintf("%s · HTTP %d · %s", request.Method, statusCode, job.Name), "success")
		case domain.EffectMinecraft:
			rawCommand, ok := job.Settings[string(domain.EffectMinecraft)]
			if !ok {
				rawCommand = job.Settings["minecraft"]
			}
			commandTemplate := strings.TrimSpace(fmt.Sprint(rawCommand))
			if commandTemplate == "" || commandTemplate == "<nil>" {
				return apperrors.Wrap(apperrors.Configuration, "Minecraft command", errors.New("command is empty"))
			}
			commands, renderErr := integrations.RenderMinecraftCommands(commandTemplate, job.Context)
			if renderErr != nil {
				return apperrors.Wrap(apperrors.Configuration, "render Minecraft commands", renderErr)
			}
			settings, err := s.SetupSettings(ctx)
			if err != nil {
				return fmt.Errorf("load Minecraft settings: %w", err)
			}
			s.mu.RLock()
			key := s.minecraftKey
			s.mu.RUnlock()
			if key == "" {
				s.credentialMu.RLock()
				key = s.integrationSecrets.MinecraftKey
				s.credentialMu.RUnlock()
			}
			if key == "" {
				return apperrors.Wrap(apperrors.Configuration, "Minecraft ServerTap key", errors.New("save the key in Setup or test the connection first"))
			}
			for index, command := range commands {
				if _, err := integrations.ExecuteMinecraftCommand(ctx, settings.MinecraftAddress, settings.MinecraftPort, key, command); err != nil {
					return fmt.Errorf("Minecraft command %d failed: %w", index+1, err)
				}
			}
			detail := job.Name
			if len(commands) > 1 {
				detail = fmt.Sprintf("%s (%d commands)", job.Name, len(commands))
			}
			s.monitor.Add("integration", "Minecraft command executed", detail, "success")
		case domain.EffectKeystroke:
			rawKeystroke := settingText(job.Settings, "keystroke")
			normalized, normalizeErr := integrations.NormalizeKeystroke(rawKeystroke)
			if normalizeErr != nil {
				return apperrors.Wrap(apperrors.Configuration, "keystroke", normalizeErr)
			}
			holdMilliseconds := settingInt64(job.Settings, "keystrokeHoldMs", integrations.DefaultKeystrokeHoldMS)
			holdDuration, holdErr := integrations.KeystrokeHoldDuration(holdMilliseconds)
			if holdErr != nil {
				return apperrors.Wrap(apperrors.Configuration, "keystroke duration", holdErr)
			}
			pressCountValue := settingInt64(job.Settings, "keystrokePressCount", integrations.DefaultKeystrokeRepeats)
			pressCount, pressCountErr := integrations.KeystrokeRepeatCount(pressCountValue)
			if pressCountErr != nil {
				return apperrors.Wrap(apperrors.Configuration, "keystroke repeat count", pressCountErr)
			}
			expectedProcess := settingText(job.Settings, "keystrokeProcess")
			execute := func() error {
				actualProcess, matches, processErr := integrations.ForegroundProcessMatches(expectedProcess)
				if processErr != nil {
					return fmt.Errorf("check foreground process: %w", processErr)
				}
				if !matches {
					return apperrors.Wrap(apperrors.Configuration, "keystroke foreground process", fmt.Errorf("current process is %s, expected %s", actualProcess, expectedProcess))
				}
				return s.runKeystroke(ctx, normalized, holdDuration, pressCount)
			}
			s.keystrokeExecution.Lock()
			executeErr := execute()
			s.keystrokeExecution.Unlock()
			if executeErr != nil {
				return fmt.Errorf("simulate keystroke %s: %w", normalized, executeErr)
			}
			s.monitor.Add("integration", "Keystroke simulated", fmt.Sprintf("%s · %d ms · %d press(es) · %s", normalized, holdMilliseconds, pressCount, job.Name), "success")
		case domain.EffectGoal:
			metric := domain.GoalMetric(settingText(job.Settings, "goalMetric"))
			operation := settingText(job.Settings, "goalOperation")
			if metric == "" {
				metric = domain.GoalCustom1
			}
			if operation == "" {
				operation = "add"
			}
			value := settingInt64(job.Settings, "goalValue", 1)
			event := domain.NormalizedEvent{ReceivedAt: time.Now().UTC(), User: domain.UserContext{UniqueID: job.Context["username"], Nickname: job.Context["nickname"]}}
			if _, _, err := s.adjustGoal(ctx, domain.GoalAdjustment{Metric: metric, Operation: operation, Value: value}, event); err != nil {
				return fmt.Errorf("adjust custom goal: %w", err)
			}
		}
	}
	return nil
}

func settingInt64(settings map[string]interface{}, key string, fallback int64) int64 {
	value, ok := settings[key]
	if !ok {
		return fallback
	}
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	case json.Number:
		parsed, err := typed.Int64()
		if err == nil {
			return parsed
		}
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func (s *Service) playLocalAudio(ctx context.Context, job domain.ExecutionJob) error {
	asset := settingText(job.Settings, "audioAsset")
	if asset == "" {
		return errors.New("local audio file is not selected")
	}
	if asset != filepath.Base(asset) {
		return errors.New("local audio file name is invalid")
	}
	extension := strings.ToLower(filepath.Ext(asset))
	if extension != ".mp3" && extension != ".wav" && extension != ".ogg" && extension != ".m4a" {
		return fmt.Errorf("unsupported local audio format %q", extension)
	}
	info, err := os.Stat(filepath.Join(s.audioDirectory, asset))
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("local audio file %q was not found", asset)
	}
	volume := job.Volume
	if volume < 0 {
		volume = 0
	} else if volume > 100 {
		volume = 100
	}
	if s.localAudioPlayer == nil {
		return errors.New("local audio player is unavailable")
	}
	if err := s.localAudioPlayer.Play(ctx, filepath.Join(s.audioDirectory, asset), volume); err != nil {
		return fmt.Errorf("start local audio playback: %w", err)
	}
	s.monitor.Add("audio", "Local audio playback started", job.Name, "success")
	return nil
}

func connectionStatus(success bool) string {
	if success {
		return "success"
	}
	return "warning"
}

func (s *Service) ExportSettings(ctx context.Context, path, appVersion string) (string, error) {
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	return s.exportSettingsLocked(ctx, path, appVersion)
}

func (s *Service) exportSettingsLocked(ctx context.Context, path, appVersion string) (string, error) {
	archive, err := s.store.ExportConfig(ctx)
	if err != nil {
		return "", err
	}
	appVersion = strings.TrimSpace(appVersion)
	if appVersion == "" || len(appVersion) > 64 {
		return "", errors.New("application version is required for configuration export")
	}
	s.prepareArchiveMediaForExport(&archive)
	archive.AppVersion = appVersion
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("export path is required")
	}
	if filepath.Ext(path) == "" {
		path += ".json"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".liveflow-export-*.tmp")
	if err != nil {
		return "", err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return "", err
	}
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(archive); err != nil {
		temporary.Close()
		return "", err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return "", err
	}
	if err := temporary.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return "", err
		}
		if err := os.Rename(temporaryPath, path); err != nil {
			return "", err
		}
	}
	s.monitor.Add("config", "Settings exported", filepath.Base(path), "success")
	return path, nil
}

func (s *Service) Simulate(trigger domain.TriggerType, condition string) error {
	if err := s.requireAuthorizedSession(); err != nil {
		return err
	}
	if !runtimeCapabilities().Supports(trigger) && trigger != domain.TriggerFanSticker && trigger != domain.TriggerShopPurchase {
		return fmt.Errorf("unsupported simulator trigger %q", trigger)
	}
	if trigger == domain.TriggerGiftSpecific {
		if err := s.waitForManualTest(s.ctx); err != nil {
			return err
		}
		return s.simulateGiftCombo(s.ctx, condition, 1)
	}
	id := -s.simulatedID.Add(1)
	event := domain.NormalizedEvent{ProviderMessageID: id, SessionID: "simulator", ReceivedAt: time.Now().UTC(), Trigger: trigger, Simulated: true, User: domain.UserContext{ID: "simulated-user", UniqueID: "simulated_user", Nickname: "Simulated User", Follower: true, Subscriber: true, Moderator: true, Gifter: true, TeamLevel: 50}}
	switch trigger {
	case domain.TriggerLikes:
		event.LikeCount = 15
		if condition != "" {
			if value, err := strconv.Atoi(condition); err == nil {
				event.LikeCount = value
			}
		}
	case domain.TriggerChat:
		event.Comment = condition
	case domain.TriggerCommand:
		event.Trigger = domain.TriggerChat
		event.Comment = strings.TrimSpace(condition)
		if event.Comment == "" {
			event.Comment = "!command"
		}
	case domain.TriggerGiftMinimum:
		event.Trigger = domain.TriggerGiftSpecific
		event.GiftID = 1
		event.GiftName = "Simulated gift"
		event.GiftCoins = 1
		if value, err := strconv.ParseInt(strings.TrimSpace(condition), 10, 64); err == nil && value > 0 {
			event.GiftCoins = value
		}
		event.GiftCount = 1
		event.GiftFinal = true
	case domain.TriggerSubscriberEmote, domain.TriggerFanSticker:
		event.EmoteID = condition
	case domain.TriggerSaweriaDonation, domain.TriggerSaweriaMediaShare:
		event.ProviderEventID = fmt.Sprintf("simulated-saweria-%d", -id)
		event.User = domain.UserContext{ID: "simulated-donator", UniqueID: "Demo Supporter", Nickname: "Demo Supporter"}
		event.SaweriaAmount = 10000
		if value, err := strconv.ParseInt(strings.TrimSpace(condition), 10, 64); err == nil && value >= 0 {
			event.SaweriaAmount = value
		}
		event.SaweriaCurrency = "IDR"
		event.Comment = "Simulated Saweria support"
		if trigger == domain.TriggerSaweriaMediaShare {
			event.MediaType = domain.SimulatedMediaShareType
			event.MediaTitle = domain.SimulatedMediaShareTitle
			event.MediaURL = domain.SimulatedMediaShareURL
		}
	}
	select {
	case s.ingest <- event:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

// SimulateGiftCombo emits one realistic transient combo from the same viewer.
// Gift taps arrive with independently randomized intervals, while the engine
// keeps output Action pacing separate and deterministic.
func (s *Service) SimulateGiftCombo(condition string, count int) error {
	if err := s.requireAuthorizedSession(); err != nil {
		return err
	}
	if !runtimeCapabilities().Supports(domain.TriggerGiftSpecific) {
		return fmt.Errorf("unsupported simulator trigger %q", domain.TriggerGiftSpecific)
	}
	if err := validateManualTestCount(count); err != nil {
		return err
	}
	if err := s.waitForManualTest(s.ctx); err != nil {
		return err
	}
	return s.simulateGiftCombo(s.ctx, condition, count)
}

func (s *Service) simulateGiftCombo(ctx context.Context, condition string, count int) error {
	gift := s.simulatorGift(condition)
	giftID, _ := strconv.ParseInt(gift.ID, 10, 64)
	groupID := s.simulatedID.Add(1)
	base := domain.NormalizedEvent{
		SessionID: "simulator", Trigger: domain.TriggerGiftSpecific, Simulated: true,
		User:   domain.UserContext{ID: "simulated-user", UniqueID: "simulated_user", Nickname: "Simulated User", Follower: true, Subscriber: true, Moderator: true, Gifter: true, TeamLevel: 50},
		GiftID: giftID, GiftName: gift.Name, GiftImageURL: gift.ImageURL,
		GiftCoins: int64(gift.Coins), GiftGroupID: groupID,
	}
	for index := 0; index < count; index++ {
		if index > 0 {
			if err := s.waitForGiftSimulationInterval(ctx); err != nil {
				return err
			}
		}
		event := base
		event.ProviderMessageID = -s.simulatedID.Add(1)
		event.ReceivedAt = time.Now().UTC()
		event.GiftCount = 1
		if err := s.enqueueSimulatedEvent(ctx, event); err != nil {
			return err
		}
	}
	final := base
	final.ProviderMessageID = -s.simulatedID.Add(1)
	final.ReceivedAt = time.Now().UTC()
	final.GiftCount = 0
	final.GiftCoins = int64(gift.Coins) * int64(count)
	final.GiftFinal = true
	return s.enqueueSimulatedEvent(ctx, final)
}

func (s *Service) enqueueSimulatedEvent(ctx context.Context, event domain.NormalizedEvent) error {
	select {
	case s.ingest <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func validateManualTestCount(count int) error {
	if count < 1 || count > manualTestMaximumRepeats {
		return fmt.Errorf("test count must be between 1 and %d", manualTestMaximumRepeats)
	}
	return nil
}

func randomGiftSimulationInterval() time.Duration {
	span := simulatedGiftMaximumInterval - simulatedGiftMinimumInterval
	return simulatedGiftMinimumInterval + time.Duration(rand.Int64N(int64(span)+1))
}

func (s *Service) waitForGiftSimulationInterval(ctx context.Context) error {
	delay := s.giftSimulationInterval()
	if delay <= 0 {
		return nil
	}
	if s.giftSimulationWait != nil {
		return s.giftSimulationWait(ctx, delay)
	}
	if waitForContext(ctx, delay) {
		return nil
	}
	return ctx.Err()
}

func (s *Service) waitForManualTest(ctx context.Context) error {
	if s.manualTestDelay <= 0 {
		return nil
	}
	if s.manualTestWait != nil {
		return s.manualTestWait(ctx, s.manualTestDelay)
	}
	if waitForContext(ctx, s.manualTestDelay) {
		return nil
	}
	return ctx.Err()
}

// simulatorGift resolves the transient TikTok catalog item selected by the UI.
// The catalog is deliberately kept in memory and is never written to SQLite.
func (s *Service) simulatorGift(condition string) domain.TikTokCatalogItem {
	wanted := strings.TrimSpace(condition)
	s.mu.RLock()
	gifts := append([]domain.TikTokCatalogItem(nil), s.eventCatalog.Gifts...)
	s.mu.RUnlock()
	for _, gift := range gifts {
		if gift.ID == wanted || strings.EqualFold(gift.Name, wanted) {
			if gift.Coins <= 0 {
				gift.Coins = 1
			}
			return gift
		}
	}
	if wanted == "" && len(gifts) > 0 {
		gift := gifts[0]
		if gift.Coins <= 0 {
			gift.Coins = 1
		}
		return gift
	}
	if wanted == "" {
		return domain.TikTokCatalogItem{ID: "5655", Name: "Rose", Coins: 1}
	}
	if _, err := strconv.ParseInt(wanted, 10, 64); err == nil {
		return domain.TikTokCatalogItem{ID: wanted, Name: wanted, Coins: 1}
	}
	return domain.TikTokCatalogItem{ID: "5655", Name: wanted, Coins: 1}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
