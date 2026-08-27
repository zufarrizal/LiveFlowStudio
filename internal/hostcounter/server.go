package hostcounter

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/wincredstore"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	DefaultAddress   = "127.0.0.1:18081"
	credentialTarget = "LiveFlowStudio/HostCounterIntegration"
	apiVersion       = 1
	maxReplayEvents  = 4096
)

type Envelope struct {
	Version          int     `json:"version"`
	Type             string  `json:"type"`
	SourceInstanceID string  `json:"sourceInstanceId"`
	Sequence         int64   `json:"sequence"`
	EmittedAt        string  `json:"emittedAt"`
	Data             Payload `json:"data"`
}

type Payload struct {
	LiveState         string `json:"liveState,omitempty"`
	RoomID            string `json:"roomId,omitempty"`
	TikTokUsername    string `json:"tiktokUsername,omitempty"`
	ConnectedAt       string `json:"connectedAt,omitempty"`
	EndedAt           string `json:"endedAt,omitempty"`
	ReceivedAt        string `json:"receivedAt,omitempty"`
	EventID           string `json:"eventId,omitempty"`
	ProviderMessageID string `json:"providerMessageId,omitempty"`
	CoinsDelta        int64  `json:"coinsDelta,omitempty"`
	SessionCoinsTotal int64  `json:"sessionCoinsTotal"`
	GiftFinal         bool   `json:"giftFinal,omitempty"`
	Historical        bool   `json:"historical,omitempty"`
	Simulated         bool   `json:"simulated,omitempty"`
	Reason            string `json:"reason,omitempty"`
	ResyncRequired    bool   `json:"resyncRequired,omitempty"`
}

type client struct {
	connection *websocket.Conn
	writeMu    sync.Mutex
}

func (c *client) write(value interface{}) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.connection.SetWriteDeadline(time.Now().Add(3 * time.Second))
	return c.connection.WriteJSON(value)
}

type Server struct {
	ctx              context.Context
	cancel           context.CancelFunc
	address          string
	token            string
	sourceInstanceID string
	mu               sync.RWMutex
	sequence         int64
	liveState        string
	roomID           string
	username         string
	connectedAt      time.Time
	coinsTotal       int64
	seenEventIDs     map[string]struct{}
	replay           []Envelope
	clients          map[*client]struct{}
	httpServer       *http.Server
	listener         net.Listener
	done             chan struct{}
}

func New(parent context.Context, address string) (*Server, error) {
	token, err := loadOrCreateToken()
	if err != nil {
		return nil, fmt.Errorf("host counter credential: %w", err)
	}
	return newServer(parent, address, token), nil
}

func newServer(parent context.Context, address, token string) *Server {
	if strings.TrimSpace(address) == "" {
		address = DefaultAddress
	}
	ctx, cancel := context.WithCancel(parent)
	return &Server{
		ctx: ctx, cancel: cancel, address: address, token: token,
		sourceInstanceID: uuid.NewString(), liveState: "offline",
		clients: make(map[*client]struct{}), seenEventIDs: make(map[string]struct{}), done: make(chan struct{}),
	}
}

func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/host-counter/v1/snapshot", s.handleSnapshot)
	mux.HandleFunc("/ws/host-counter/v1", s.handleWebSocket)
	s.listener = listener
	s.address = listener.Addr().String()
	s.httpServer = &http.Server{Handler: securityHeaders(mux), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		defer close(s.done)
		_ = s.httpServer.Serve(listener)
	}()
	go s.heartbeatLoop()
	return nil
}

func (s *Server) Address() string { return s.address }

func (s *Server) Close(ctx context.Context) error {
	s.cancel()
	s.mu.Lock()
	for subscriber := range s.clients {
		_ = subscriber.connection.Close()
	}
	s.clients = make(map[*client]struct{})
	server := s.httpServer
	s.mu.Unlock()
	if server == nil {
		return nil
	}
	err := server.Shutdown(ctx)
	select {
	case <-s.done:
	case <-ctx.Done():
	}
	return err
}

func (s *Server) SessionStarted(roomID, username string, connectedAt time.Time) {
	roomID, username = strings.TrimSpace(roomID), strings.TrimSpace(strings.TrimPrefix(username, "@"))
	if roomID == "" {
		return
	}
	if connectedAt.IsZero() {
		connectedAt = time.Now().UTC()
	}
	s.mu.Lock()
	// Reconnecting to the same TikTok room must preserve the cumulative total.
	if s.roomID == roomID {
		s.username = username
		s.liveState = "connected"
		envelope := s.snapshotLocked(false)
		s.mu.Unlock()
		s.broadcast(envelope)
		return
	}
	s.roomID, s.username, s.connectedAt, s.coinsTotal, s.liveState = roomID, username, connectedAt.UTC(), 0, "connected"
	s.seenEventIDs = make(map[string]struct{})
	envelope := s.nextLocked("session.started", Payload{LiveState: "connected", RoomID: roomID, TikTokUsername: username, ConnectedAt: formatTime(connectedAt)}, true)
	s.mu.Unlock()
	s.broadcast(envelope)
}

func (s *Server) GiftFinal(event domain.NormalizedEvent) {
	if event.Trigger != domain.TriggerGiftSpecific || !event.GiftFinal || event.GiftCoins <= 0 || event.Historical || event.Simulated {
		return
	}
	s.mu.Lock()
	if s.liveState != "connected" || s.roomID == "" || strings.TrimSpace(event.SessionID) != s.roomID {
		s.mu.Unlock()
		return
	}
	nextSequence := s.sequence + 1
	eventID, providerID := "", ""
	if event.ProviderMessageID > 0 {
		providerID = fmt.Sprintf("%d", event.ProviderMessageID)
		eventID = "tiktok:" + providerID
	} else if strings.TrimSpace(event.ProviderEventID) != "" {
		providerID = strings.TrimSpace(event.ProviderEventID)
		eventID = "tiktok:" + providerID
	} else {
		eventID = fmt.Sprintf("source:%s:%d", s.sourceInstanceID, nextSequence)
	}
	if _, duplicate := s.seenEventIDs[eventID]; duplicate {
		s.mu.Unlock()
		return
	}
	s.seenEventIDs[eventID] = struct{}{}
	s.coinsTotal += event.GiftCoins
	receivedAt := event.ReceivedAt
	if receivedAt.IsZero() {
		receivedAt = time.Now().UTC()
	}
	envelope := s.nextLocked("gift.finalized", Payload{
		RoomID: s.roomID, TikTokUsername: s.username, EventID: eventID, ProviderMessageID: providerID,
		ReceivedAt: formatTime(receivedAt), CoinsDelta: event.GiftCoins, SessionCoinsTotal: s.coinsTotal,
		GiftFinal: true,
	}, true)
	s.mu.Unlock()
	s.broadcast(envelope)
}

func (s *Server) SessionEnded(roomID, reason string, endedAt time.Time) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return
	}
	if endedAt.IsZero() {
		endedAt = time.Now().UTC()
	}
	s.mu.Lock()
	if s.roomID != roomID {
		s.mu.Unlock()
		return
	}
	envelope := s.nextLocked("session.ended", Payload{LiveState: "ended", RoomID: roomID, TikTokUsername: s.username, EndedAt: formatTime(endedAt), SessionCoinsTotal: s.coinsTotal, Reason: strings.TrimSpace(reason)}, true)
	s.liveState, s.roomID, s.connectedAt = "ended", "", time.Time{}
	s.mu.Unlock()
	s.broadcast(envelope)
}

func (s *Server) SetState(state string) {
	state = strings.TrimSpace(state)
	if state == "" {
		return
	}
	s.mu.Lock()
	s.liveState = state
	envelope := s.snapshotLocked(false)
	s.mu.Unlock()
	s.broadcast(envelope)
}

func (s *Server) handleSnapshot(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authorized(request) {
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return
	}
	s.mu.RLock()
	envelope := s.snapshotLocked(false)
	s.mu.RUnlock()
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(envelope)
}

var upgrader = websocket.Upgrader{CheckOrigin: func(request *http.Request) bool {
	origin := strings.TrimSpace(request.Header.Get("Origin"))
	return origin == "" || strings.HasPrefix(origin, "http://127.0.0.1") || strings.HasPrefix(origin, "http://localhost") || strings.HasPrefix(origin, "wails://")
}}

func (s *Server) handleWebSocket(writer http.ResponseWriter, request *http.Request) {
	if !s.authorized(request) {
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return
	}
	connection, err := upgrader.Upgrade(writer, request, nil)
	if err != nil {
		return
	}
	subscriber := &client{connection: connection}
	defer func() {
		s.mu.Lock()
		delete(s.clients, subscriber)
		s.mu.Unlock()
		_ = connection.Close()
	}()
	var hello struct {
		LastSourceInstanceID string `json:"lastSourceInstanceId"`
		LastSequence         int64  `json:"lastSequence"`
	}
	_ = connection.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := connection.ReadJSON(&hello); err != nil {
		return
	}
	_ = connection.SetReadDeadline(time.Time{})
	s.mu.Lock()
	replay := s.replayAfterLocked(hello.LastSourceInstanceID, hello.LastSequence)
	snapshot := s.snapshotLocked(len(replay) == 0 && hello.LastSequence > 0)
	s.clients[subscriber] = struct{}{}
	s.mu.Unlock()
	if len(replay) == 0 {
		if err := subscriber.write(snapshot); err != nil {
			return
		}
	} else {
		for _, envelope := range replay {
			if err := subscriber.write(envelope); err != nil {
				return
			}
		}
	}
	for {
		if _, _, err := connection.ReadMessage(); err != nil {
			return
		}
	}
}

func (s *Server) replayAfterLocked(source string, sequence int64) []Envelope {
	if source != s.sourceInstanceID || sequence <= 0 {
		return nil
	}
	result := make([]Envelope, 0)
	for _, envelope := range s.replay {
		if envelope.Sequence > sequence {
			result = append(result, envelope)
		}
	}
	return result
}

func (s *Server) snapshotLocked(resync bool) Envelope {
	return Envelope{Version: apiVersion, Type: "status.snapshot", SourceInstanceID: s.sourceInstanceID, Sequence: s.sequence, EmittedAt: formatTime(time.Now()), Data: Payload{
		LiveState: s.liveState, RoomID: s.roomID, TikTokUsername: s.username, ConnectedAt: formatTime(s.connectedAt), SessionCoinsTotal: s.coinsTotal, ResyncRequired: resync,
	}}
}

func (s *Server) nextLocked(kind string, payload Payload, replay bool) Envelope {
	s.sequence++
	envelope := Envelope{Version: apiVersion, Type: kind, SourceInstanceID: s.sourceInstanceID, Sequence: s.sequence, EmittedAt: formatTime(time.Now()), Data: payload}
	if replay {
		s.replay = append(s.replay, envelope)
		if len(s.replay) > maxReplayEvents {
			s.replay = append([]Envelope(nil), s.replay[len(s.replay)-maxReplayEvents:]...)
		}
	}
	return envelope
}

func (s *Server) broadcast(envelope Envelope) {
	s.mu.RLock()
	clients := make([]*client, 0, len(s.clients))
	for subscriber := range s.clients {
		clients = append(clients, subscriber)
	}
	s.mu.RUnlock()
	for _, subscriber := range clients {
		if err := subscriber.write(envelope); err != nil {
			_ = subscriber.connection.Close()
		}
	}
}

func (s *Server) heartbeatLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			s.mu.RLock()
			heartbeat := Envelope{Version: apiVersion, Type: "heartbeat", SourceInstanceID: s.sourceInstanceID, Sequence: s.sequence, EmittedAt: formatTime(now), Data: Payload{LiveState: s.liveState, RoomID: s.roomID, TikTokUsername: s.username, SessionCoinsTotal: s.coinsTotal}}
			s.mu.RUnlock()
			s.broadcast(heartbeat)
		}
	}
}

func (s *Server) authorized(request *http.Request) bool {
	provided := strings.TrimSpace(strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer "))
	if len(provided) != len(s.token) || len(provided) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(s.token)) == 1
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(writer, request)
	})
}

func loadOrCreateToken() (string, error) {
	stored, err := wincredstore.Load(credentialTarget)
	if err == nil {
		token := strings.TrimSpace(string(stored.Value))
		if token != "" {
			return token, nil
		}
	}
	if err != nil && !errors.Is(err, wincredstore.ErrNotFound) {
		return "", err
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	if err := wincredstore.Save(credentialTarget, "Host Coins Counter", "Local Host Counter integration token", []byte(token)); err != nil {
		return "", err
	}
	return token, nil
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}
