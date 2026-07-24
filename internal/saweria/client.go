package saweria

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
	"github.com/gorilla/websocket"
)

const defaultEndpoint = "wss://events.saweria.co/stream"

type StatusFunc func(state, detail string)

type Client struct {
	endpoint string
	dialer   *websocket.Dialer
}

func New() *Client { return &Client{endpoint: defaultEndpoint, dialer: websocket.DefaultDialer} }

func NewConfigured(endpoint string, dialer *websocket.Dialer) *Client {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = defaultEndpoint
	}
	if dialer == nil {
		dialer = websocket.DefaultDialer
	}
	return &Client{endpoint: endpoint, dialer: dialer}
}

// Run keeps one Saweria stream open and normalizes both Alert donations and
// MediaShare items from that same connection. Incoming activity stays in
// memory and is sent directly to the runtime event pipeline.
func (c *Client) Run(ctx context.Context, streamKey string, out chan<- domain.NormalizedEvent, status StatusFunc) error {
	streamKey = strings.TrimSpace(streamKey)
	if streamKey == "" {
		return errors.New("Saweria stream key is required")
	}
	sessionID := streamSessionID(streamKey)
	backoff := time.Second
	for ctx.Err() == nil {
		if status != nil {
			status("connecting", "Connecting to Saweria Alert and MediaShare...")
		}
		err := c.readConnection(ctx, streamKey, sessionID, out, status)
		if ctx.Err() != nil {
			return nil
		}
		if status != nil {
			status("reconnecting", "Saweria connection was interrupted; retrying automatically.")
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
		if backoff < 30*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
		_ = err // Connection details may contain the secret URL and are never logged.
	}
	return nil
}

func (c *Client) readConnection(ctx context.Context, streamKey, sessionID string, out chan<- domain.NormalizedEvent, status StatusFunc) error {
	endpoint, err := url.Parse(c.endpoint)
	if err != nil {
		return errors.New("invalid Saweria realtime endpoint")
	}
	query := endpoint.Query()
	query.Set("streamKey", streamKey)
	endpoint.RawQuery = query.Encode()
	header := http.Header{}
	header.Set("Origin", "https://saweria.co")
	connection, response, err := c.dialer.DialContext(ctx, endpoint.String(), header)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		return errors.New("Saweria WebSocket connection failed")
	}
	defer connection.Close()
	if status != nil {
		status("connected", "Saweria Alert and MediaShare are listening.")
	}
	connection.SetPongHandler(func(string) error { return connection.SetReadDeadline(time.Now().Add(90 * time.Second)) })
	_ = connection.SetReadDeadline(time.Now().Add(90 * time.Second))

	closed := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = connection.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
			_ = connection.Close()
		case <-closed:
		}
	}()
	defer close(closed)
	pingDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = connection.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
			case <-pingDone:
				return
			}
		}
	}()
	defer close(pingDone)

	for {
		_, payload, err := connection.ReadMessage()
		if err != nil {
			return err
		}
		_ = connection.SetReadDeadline(time.Now().Add(90 * time.Second))
		for _, event := range ParseMessage(payload, sessionID, time.Now().UTC()) {
			select {
			case out <- event:
			case <-ctx.Done():
				return nil
			}
		}
	}
}

type streamEnvelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func ParseMessage(payload []byte, sessionID string, receivedAt time.Time) []domain.NormalizedEvent {
	var envelope streamEnvelope
	if json.Unmarshal(payload, &envelope) != nil {
		return nil
	}
	messageType := strings.ToLower(strings.TrimSpace(envelope.Type))
	if messageType == "action" || messageType == "queue" || len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return nil
	}
	var items []json.RawMessage
	if envelope.Data[0] == '[' {
		if json.Unmarshal(envelope.Data, &items) != nil {
			return nil
		}
	} else {
		items = []json.RawMessage{envelope.Data}
	}
	result := make([]domain.NormalizedEvent, 0, len(items))
	for _, raw := range items {
		if event, ok := normalizeItem(raw, sessionID, receivedAt); ok {
			result = append(result, event)
		}
	}
	return result
}

func normalizeItem(raw json.RawMessage, sessionID string, receivedAt time.Time) (domain.NormalizedEvent, bool) {
	var item map[string]interface{}
	if json.Unmarshal(raw, &item) != nil || boolValue(item["is_replay"]) || item["game_voucher"] != nil || item["mabar"] != nil {
		return domain.NormalizedEvent{}, false
	}
	amount := int64Value(firstValue(item, "amount", "amount_raw"))
	if amount < 0 {
		amount = 0
	}
	donator := stringValue(firstValue(item, "donator", "donator_name", "name"))
	if donator == "" {
		donator = "Saweria supporter"
	}
	providerID := stringValue(firstValue(item, "id", "donation_id", "transaction_id"))
	if providerID == "" {
		hash := sha256.Sum256(raw)
		providerID = "payload-" + hex.EncodeToString(hash[:12])
	}
	userID := stringValue(firstValue(item, "donator_id", "user_id"))
	if userID == "" {
		userID = "donator:" + strings.ToLower(strings.TrimSpace(donator))
	}
	event := domain.NormalizedEvent{
		ProviderEventID: providerID, SessionID: sessionID, ReceivedAt: receivedAt,
		Trigger: domain.TriggerSaweriaDonation,
		User:    domain.UserContext{ID: userID, UniqueID: donator, Nickname: donator},
		Comment: stringValue(firstValue(item, "message", "comment")), SaweriaAmount: amount,
		SaweriaCurrency: stringValue(firstValue(item, "currency")),
	}
	if event.SaweriaCurrency == "" {
		event.SaweriaCurrency = "IDR"
	}
	if media, ok := item["media"].(map[string]interface{}); ok {
		event.MediaType = strings.ToLower(stringValue(firstValue(media, "type", "tag", "kind")))
		if event.MediaType != "" {
			event.Trigger = domain.TriggerSaweriaMediaShare
			event.MediaTitle = stringValue(firstValue(media, "title", "name"))
			event.MediaURL = mediaURL(media)
		}
	}
	return event, true
}

func firstValue(values map[string]interface{}, keys ...string) interface{} {
	for _, key := range keys {
		if value, exists := values[key]; exists && value != nil {
			return value
		}
	}
	return nil
}
func stringValue(value interface{}) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return ""
	}
}
func int64Value(value interface{}) int64 {
	text := strings.ReplaceAll(stringValue(value), ",", "")
	if text != "" {
		if parsed, err := strconv.ParseFloat(text, 64); err == nil {
			return int64(parsed)
		}
	}
	if number, ok := value.(float64); ok {
		return int64(number)
	}
	return 0
}
func boolValue(value interface{}) bool { result, _ := value.(bool); return result }
func mediaURL(media map[string]interface{}) string {
	for _, key := range []string{"url", "tiktok_url", "yt_url", "src"} {
		switch typed := media[key].(type) {
		case string:
			if strings.TrimSpace(typed) != "" {
				return strings.TrimSpace(typed)
			}
		case []interface{}:
			for _, candidate := range typed {
				if text := stringValue(candidate); text != "" {
					return text
				}
			}
		}
	}
	return ""
}
func streamSessionID(streamKey string) string {
	hash := sha256.Sum256([]byte(streamKey))
	return fmt.Sprintf("saweria:%s", hex.EncodeToString(hash[:8]))
}
