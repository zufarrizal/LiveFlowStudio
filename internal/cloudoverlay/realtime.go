package cloudoverlay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/redact"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var (
	ErrRealtimeUnavailable = errors.New("Cloudflare realtime publisher is unavailable")
	ErrRealtimeQueueFull   = errors.New("Cloudflare realtime publisher queue is full")
)

const publisherReauthorizationInterval = 4 * time.Minute

type RealtimeStatus struct {
	Connected bool
	Username  string
	Detail    string
}

type ScreenStatus struct {
	Type        string `json:"type"`
	Screen      int    `json:"screen"`
	Status      string `json:"status"`
	QueueDepth  int    `json:"queueDepth"`
	Subscribers int    `json:"subscribers"`
}

type realtimeRequest struct {
	ctx      context.Context
	username string
	roomID   string
	payload  interface{}
	result   chan error
}

type RealtimePublisher struct {
	ctx                context.Context
	cancel             context.CancelFunc
	baseURL            string
	token              string
	deviceToken        string
	dialer             *websocket.Dialer
	requests           chan realtimeRequest
	wake               chan struct{}
	done               chan struct{}
	publisherSessionID string
	sequence           atomic.Uint64
	onStatus           func(RealtimeStatus)
	onConnected        func(string)
	mediaHandler       MediaHandler
	onScreenStatus     func(ScreenStatus)

	mu                sync.RWMutex
	username          string
	roomID            string
	credentialVersion uint64
	connected         bool
	statusReported    bool
	screenStatuses    map[int]ScreenStatus
}

func NewRealtimePublisher(parent context.Context, baseURL, token string, onStatus func(RealtimeStatus), onConnected func(string)) (*RealtimePublisher, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	token = strings.TrimSpace(token)
	if err := validateHTTPSOrLocal(baseURL, "cloud overlay URL"); err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errors.New("Cloudflare publisher token is required")
	}
	ctx, cancel := context.WithCancel(parent)
	publisher := &RealtimePublisher{
		ctx: ctx, cancel: cancel, baseURL: baseURL, token: token,
		dialer: websocket.DefaultDialer, requests: make(chan realtimeRequest, 256),
		wake: make(chan struct{}, 1), done: make(chan struct{}), publisherSessionID: uuid.NewString(),
		onStatus: onStatus, onConnected: onConnected, screenStatuses: make(map[int]ScreenStatus, 8),
	}
	go publisher.run()
	return publisher, nil
}

// SetRoomID sets the TikTok LIVE room represented by subsequent realtime
// messages. It deliberately does not change the public username-based URL.
func (p *RealtimePublisher) SetRoomID(roomID string) {
	p.mu.Lock()
	p.roomID = strings.TrimSpace(roomID)
	p.mu.Unlock()
}

func (p *RealtimePublisher) RoomID() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.roomID
}

func (p *RealtimePublisher) SetUsername(username string) {
	username = NormalizeUsername(username)
	p.mu.Lock()
	changed := p.username != username
	p.username = username
	p.mu.Unlock()
	if changed {
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
}

func (p *RealtimePublisher) SetToken(token string) {
	token = strings.TrimSpace(token)
	p.mu.Lock()
	changed := p.token != token
	if changed {
		p.token = token
		p.credentialVersion++
	}
	p.mu.Unlock()
	if changed {
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
}

func (p *RealtimePublisher) SetDeviceToken(deviceToken string) {
	deviceToken = strings.TrimSpace(deviceToken)
	p.mu.Lock()
	changed := p.deviceToken != deviceToken
	if changed {
		p.deviceToken = deviceToken
		p.credentialVersion++
	}
	p.mu.Unlock()
	if changed {
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
}

func (p *RealtimePublisher) SetMediaHandler(handler MediaHandler) {
	p.mu.Lock()
	p.mediaHandler = handler
	p.mu.Unlock()
}

func (p *RealtimePublisher) SetScreenStatusHandler(handler func(ScreenStatus)) {
	p.mu.Lock()
	p.onScreenStatus = handler
	p.mu.Unlock()
}

func (p *RealtimePublisher) ScreenStatus(screen int) (ScreenStatus, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	status, ok := p.screenStatuses[screen]
	return status, ok
}

func (p *RealtimePublisher) Connected() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.connected
}

func (p *RealtimePublisher) ScreenURL(username string, screen int) string {
	username = NormalizeUsername(username)
	if username == "" || screen < 1 || screen > 8 {
		return ""
	}
	return p.baseURL + "/" + url.PathEscape(username) + "/screen/" + fmt.Sprint(screen)
}

func (p *RealtimePublisher) GoalURL(username string, metric domain.GoalMetric) string {
	username = NormalizeUsername(username)
	if username == "" || !validGoalMetric(metric) {
		return ""
	}
	return p.baseURL + "/" + url.PathEscape(username) + "/goal/" + url.PathEscape(string(metric))
}

func (p *RealtimePublisher) WidgetURL(username string, kind domain.OverlayWidgetKind) string {
	username = NormalizeUsername(username)
	if p == nil || p.baseURL == "" || username == "" || strings.TrimSpace(string(kind)) == "" {
		return ""
	}
	return p.baseURL + "/" + url.PathEscape(username) + "/widget/" + url.PathEscape(string(kind))
}

func (p *RealtimePublisher) Close() error {
	p.cancel()
	select {
	case <-p.done:
		return nil
	case <-time.After(3 * time.Second):
		return errors.New("timeout closing Cloudflare realtime publisher")
	}
}

func (p *RealtimePublisher) PublishGoals(ctx context.Context, username string, goals []domain.GoalOverlay) error {
	indexed := make(map[string]domain.GoalOverlay, len(goals))
	for _, goal := range goals {
		if validGoalMetric(goal.Metric) {
			indexed[string(goal.Metric)] = goal
		}
	}
	return p.publish(ctx, username, map[string]interface{}{"type": "goals.sync", "goals": indexed})
}

// ActivateRoom makes roomID the authoritative LIVE session for this username.
// Re-activating the same room preserves its progress; activating a different
// room lets the Worker discard the previous room's transient state.
func (p *RealtimePublisher) ActivateRoom(ctx context.Context, username, roomID string, goals []domain.GoalOverlay) error {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return errors.New("TikTok room ID is required to activate a realtime session")
	}
	indexed := make(map[string]domain.GoalOverlay, len(goals))
	for _, goal := range goals {
		if validGoalMetric(goal.Metric) {
			indexed[string(goal.Metric)] = goal
		}
	}
	p.SetRoomID(roomID)
	return p.publish(ctx, username, map[string]interface{}{"type": "stream.activate", "goals": indexed})
}

// EndRoom clears transient cloud state only when roomID is still the active
// room, preventing a delayed end signal from erasing a newer LIVE session.
func (p *RealtimePublisher) EndRoom(ctx context.Context, username, roomID string, goals []domain.GoalOverlay) error {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return errors.New("TikTok room ID is required to end a realtime session")
	}
	indexed := make(map[string]domain.GoalOverlay, len(goals))
	for _, goal := range goals {
		if validGoalMetric(goal.Metric) {
			indexed[string(goal.Metric)] = goal
		}
	}
	p.SetRoomID(roomID)
	if err := p.publish(ctx, username, map[string]interface{}{"type": "stream.end", "goals": indexed}); err != nil {
		return err
	}
	p.SetRoomID("")
	return nil
}

func (p *RealtimePublisher) PublishGoal(ctx context.Context, username string, goal domain.GoalOverlay) error {
	if !validGoalMetric(goal.Metric) {
		return fmt.Errorf("unsupported cloud goal metric %q", goal.Metric)
	}
	return p.publish(ctx, username, map[string]interface{}{"type": "goal.update", "metric": goal.Metric, "goal": goal})
}

func (p *RealtimePublisher) TryPublishGoal(username string, goal domain.GoalOverlay) error {
	if !validGoalMetric(goal.Metric) {
		return fmt.Errorf("unsupported cloud goal metric %q", goal.Metric)
	}
	return p.tryPublish(username, map[string]interface{}{"type": "goal.update", "metric": goal.Metric, "goal": goal})
}

func (p *RealtimePublisher) PublishWidgetEvent(ctx context.Context, username string, event domain.NormalizedEvent, widgets []domain.OverlayWidgetKind) error {
	if len(widgets) == 0 {
		return nil
	}
	return p.publish(ctx, username, map[string]interface{}{"type": "widget.event", "event": event, "widgets": widgets})
}

func (p *RealtimePublisher) TryPublishWidgetEvent(username string, event domain.NormalizedEvent, widgets []domain.OverlayWidgetKind) error {
	if len(widgets) == 0 {
		return nil
	}
	return p.tryPublish(username, map[string]interface{}{"type": "widget.event", "event": event, "widgets": widgets})
}

func (p *RealtimePublisher) PublishWidgetSnapshot(ctx context.Context, username string, snapshot domain.OverlayWidgetState) error {
	return p.publish(ctx, username, map[string]interface{}{"type": "widget.snapshot", "snapshot": snapshot})
}

func (p *RealtimePublisher) TryPublishWidgetSnapshot(username string, snapshot domain.OverlayWidgetState) error {
	return p.tryPublish(username, map[string]interface{}{"type": "widget.snapshot", "snapshot": snapshot})
}

func (p *RealtimePublisher) PublishWidgetSettings(ctx context.Context, username string, widgets []domain.OverlayWidgetSettings) error {
	return p.publish(ctx, username, map[string]interface{}{"type": "widgets.config", "widgets": widgets})
}

func (p *RealtimePublisher) PublishWidgetSetting(ctx context.Context, username string, widget domain.OverlayWidgetSettings) error {
	return p.publish(ctx, username, map[string]interface{}{"type": "widget.config", "widget": widget})
}

func (p *RealtimePublisher) PublishWidgetTest(ctx context.Context, username string, kind domain.OverlayWidgetKind) error {
	return p.publish(ctx, username, map[string]interface{}{"type": "widget.test", "widget": kind})
}

func (p *RealtimePublisher) ResetWidgets(ctx context.Context, username, streamSessionID string) error {
	return p.publish(ctx, username, map[string]interface{}{"type": "widgets.reset", "streamSessionId": strings.TrimSpace(streamSessionID)})
}

func (p *RealtimePublisher) Publish(ctx context.Context, username string, job domain.ExecutionJob, queueLimit int) error {
	if err := validateScreenTarget(username, job.Screen); err != nil {
		return err
	}
	queueLimit = max(0, min(1000, queueLimit))
	return p.publish(ctx, username, map[string]interface{}{
		"type": "overlay.job", "screen": job.Screen, "job": job, "queueLimit": queueLimit,
	})
}

func (p *RealtimePublisher) Clear(ctx context.Context, username string, screen int) error {
	if err := validateScreenTarget(username, screen); err != nil {
		return err
	}
	return p.publish(ctx, username, map[string]interface{}{"type": "overlay.clear", "screen": screen})
}

func (p *RealtimePublisher) publish(ctx context.Context, username string, payload map[string]interface{}) error {
	username = NormalizeUsername(username)
	if username == "" {
		return errors.New("TikTok username is required for Cloudflare realtime")
	}
	p.SetUsername(username)
	p.mu.RLock()
	roomID := p.roomID
	p.mu.RUnlock()
	request := realtimeRequest{ctx: ctx, username: username, roomID: roomID, payload: payload, result: make(chan error, 1)}
	select {
	case p.requests <- request:
	case <-ctx.Done():
		return ctx.Err()
	case <-p.ctx.Done():
		return ErrRealtimeUnavailable
	}
	select {
	case err := <-request.result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-p.ctx.Done():
		return ErrRealtimeUnavailable
	}
}

func (p *RealtimePublisher) tryPublish(username string, payload map[string]interface{}) error {
	username = NormalizeUsername(username)
	if username == "" {
		return errors.New("TikTok username is required for Cloudflare realtime")
	}
	p.SetUsername(username)
	p.mu.RLock()
	roomID := p.roomID
	connected := p.connected
	p.mu.RUnlock()
	if !connected {
		return ErrRealtimeUnavailable
	}
	request := realtimeRequest{
		ctx: p.ctx, username: username, roomID: roomID, payload: payload,
		result: make(chan error, 1),
	}
	select {
	case p.requests <- request:
		return nil
	case <-p.ctx.Done():
		return ErrRealtimeUnavailable
	default:
		return ErrRealtimeQueueFull
	}
}

func (p *RealtimePublisher) run() {
	defer close(p.done)
	backoff := time.Second
	for {
		username, token, deviceToken, credentialVersion, ok := p.waitForCredentials()
		if !ok {
			return
		}
		connection, _, err := p.dialer.DialContext(p.ctx, p.publisherURL(username), http.Header{
			"Authorization": []string{"Bearer " + token},
			"X-LiveFlow-Device": []string{deviceToken},
			"User-Agent":    []string{"LiveFlowStudio/1.0"},
		})
		if err != nil {
			p.setConnectionStatus(false, username, err.Error())
			if !p.waitRetry(backoff) {
				return
			}
			backoff = min(30*time.Second, backoff*2)
			continue
		}

		backoff = time.Second
		p.setConnectionStatus(true, username, "Connected to Cloudflare realtime")
		if p.onConnected != nil {
			go p.onConnected(username)
		}
		err = p.serveConnection(connection, username, credentialVersion)
		_ = connection.Close()
		if p.ctx.Err() != nil {
			return
		}
		p.setConnectionStatus(false, username, err.Error())
	}
}

func (p *RealtimePublisher) waitForCredentials() (string, string, string, uint64, bool) {
	for {
		p.mu.RLock()
		username := p.username
		token := p.token
		deviceToken := p.deviceToken
		version := p.credentialVersion
		p.mu.RUnlock()
		if username != "" && token != "" && deviceToken != "" {
			return username, token, deviceToken, version, true
		}
		select {
		case <-p.ctx.Done():
			return "", "", "", 0, false
		case <-p.wake:
		}
	}
}

func (p *RealtimePublisher) waitRetry(delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-p.ctx.Done():
		return false
	case <-p.wake:
		return true
	case <-timer.C:
		return true
	}
}

func (p *RealtimePublisher) serveConnection(connection *websocket.Conn, username string, credentialVersion uint64) error {
	readErrors := make(chan error, 1)
	incoming := make(chan []byte, 8)
	go func() {
		for {
			_, message, err := connection.ReadMessage()
			if err != nil {
				readErrors <- err
				return
			}
			select {
			case incoming <- message:
			case <-p.ctx.Done():
				return
			}
		}
	}()

	heartbeat := time.NewTicker(20 * time.Second)
	reauthorize := time.NewTimer(publisherReauthorizationInterval)
	defer heartbeat.Stop()
	defer reauthorize.Stop()
	for {
		select {
		case <-p.ctx.Done():
			return p.ctx.Err()
		case <-p.wake:
			p.mu.RLock()
			changed := p.username != username || p.credentialVersion != credentialVersion
			p.mu.RUnlock()
			if changed {
				return errors.New("publisher username changed")
			}
		case <-reauthorize.C:
			return errors.New("publisher authorization refresh required")
		case err := <-readErrors:
			return err
		case message := <-incoming:
			var envelope struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(message, &envelope); err != nil {
				continue
			}
			if envelope.Type == "screen.status" {
				var screenStatus ScreenStatus
				if err := json.Unmarshal(message, &screenStatus); err != nil || screenStatus.Screen < 1 || screenStatus.Screen > 8 || !validScreenRuntimeStatus(screenStatus.Status) {
					continue
				}
				screenStatus.QueueDepth = max(0, min(1000, screenStatus.QueueDepth))
				screenStatus.Subscribers = max(0, screenStatus.Subscribers)
				p.mu.Lock()
				p.screenStatuses[screenStatus.Screen] = screenStatus
				handler := p.onScreenStatus
				p.mu.Unlock()
				if handler != nil {
					handler(screenStatus)
				}
				continue
			}
			if envelope.Type != "media.request" {
				continue
			}
			var mediaRequest MediaRequest
			if err := json.Unmarshal(message, &mediaRequest); err != nil {
				continue
			}
			p.mu.RLock()
			handler := p.mediaHandler
			p.mu.RUnlock()
			response := MediaResponse{Type: "media.response", RequestID: mediaRequest.RequestID, Status: http.StatusServiceUnavailable, Error: "local media handler is unavailable"}
			if handler != nil {
				response = handler(mediaRequest)
				response.Type = "media.response"
				response.RequestID = mediaRequest.RequestID
			}
			_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := connection.WriteJSON(response); err != nil {
				return err
			}
		case request := <-p.requests:
			if request.ctx.Err() != nil {
				request.result <- request.ctx.Err()
				continue
			}
			if request.username != username {
				request.result <- errors.New("publisher username changed before delivery")
				continue
			}
			payload, ok := request.payload.(map[string]interface{})
			if !ok {
				request.result <- errors.New("invalid Cloudflare realtime payload")
				continue
			}
			message := make(map[string]interface{}, len(payload)+4)
			for key, value := range payload {
				message[key] = value
			}
			message["sessionId"] = p.publisherSessionID
			message["publisherSessionId"] = p.publisherSessionID
			message["roomId"] = request.roomID
			message["sequence"] = p.sequence.Add(1)
			_ = connection.SetWriteDeadline(time.Now().Add(5 * time.Second))
			err := connection.WriteJSON(message)
			request.result <- err
			if err != nil {
				return err
			}
		case <-heartbeat.C:
			_ = connection.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := connection.WriteJSON(map[string]string{"type": "ping"}); err != nil {
				return err
			}
		}
	}
}

func (p *RealtimePublisher) publisherURL(username string) string {
	parsed, _ := url.Parse(p.baseURL)
	if parsed.Scheme == "https" {
		parsed.Scheme = "wss"
	} else {
		parsed.Scheme = "ws"
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/ws/users/" + url.PathEscape(username) + "/publisher"
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

func (p *RealtimePublisher) setConnectionStatus(connected bool, username, detail string) {
	detail = redact.Diagnostic(detail)
	p.mu.Lock()
	changed := !p.statusReported || p.connected != connected
	p.connected = connected
	p.statusReported = true
	if !connected {
		clear(p.screenStatuses)
	}
	p.mu.Unlock()
	if changed && p.onStatus != nil {
		p.onStatus(RealtimeStatus{Connected: connected, Username: username, Detail: detail})
	}
}

func validScreenRuntimeStatus(status string) bool {
	switch status {
	case "waiting", "ready", "queued", "playing":
		return true
	default:
		return false
	}
}
