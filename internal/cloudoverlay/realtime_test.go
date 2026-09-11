package cloudoverlay

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
	"github.com/gorilla/websocket"
)

const testOverlayID = "48372615"

func TestRealtimePublisherAuthenticatesAndSendsGoalAndScreenMessages(t *testing.T) {
	messages := make(chan map[string]interface{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/ws/overlays/"+testOverlayID+"/publisher" {
			http.Error(writer, "unexpected path", http.StatusNotFound)
			return
		}
		if request.URL.Query().Get("publisherSessionId") == "" {
			http.Error(writer, "missing publisher session ID", http.StatusBadRequest)
			return
		}
		if request.Header.Get("Authorization") != "Bearer publisher-secret" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		if err := connection.WriteJSON(map[string]string{"type": "publisher.ready"}); err != nil {
			return
		}
		for {
			var message map[string]interface{}
			if err := connection.ReadJSON(&message); err != nil {
				return
			}
			messages <- message
		}
	}))
	defer server.Close()

	publisher, err := NewRealtimePublisher(context.Background(), server.URL, "publisher-secret", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	publisher.SetRoomID("room-42")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	goal := domain.DefaultGoalOverlays()[0]
	goal.Current = 64
	if err := publisher.PublishGoal(ctx, testOverlayID, goal); err != nil {
		t.Fatal(err)
	}
	job := domain.ExecutionJob{ID: "job-1", Screen: 3, Effects: []domain.EffectType{domain.EffectAlert}}
	if err := publisher.Publish(ctx, testOverlayID, job, 12); err != nil {
		t.Fatal(err)
	}

	goalMessage := receiveRealtimeMessage(t, messages)
	if goalMessage["type"] != "goal.update" || goalMessage["metric"] != "likes" {
		t.Fatalf("unexpected goal message: %+v", goalMessage)
	}
	if goalMessage["sessionId"] == "" || goalMessage["sequence"] != float64(1) {
		t.Fatalf("goal message has no ordering metadata: %+v", goalMessage)
	}
	if goalMessage["roomId"] != "room-42" || goalMessage["publisherSessionId"] != goalMessage["sessionId"] {
		t.Fatalf("goal message has incorrect room metadata: %+v", goalMessage)
	}
	screenMessage := receiveRealtimeMessage(t, messages)
	if screenMessage["type"] != "overlay.job" || screenMessage["screen"] != float64(3) || screenMessage["queueLimit"] != float64(12) {
		t.Fatalf("unexpected screen message: %+v", screenMessage)
	}
	if screenMessage["sessionId"] != goalMessage["sessionId"] || screenMessage["sequence"] != float64(2) {
		t.Fatalf("screen message ordering metadata is inconsistent: %+v", screenMessage)
	}
	if screenMessage["roomId"] != "room-42" {
		t.Fatalf("screen message was not scoped to the active room: %+v", screenMessage)
	}
}

func TestRealtimePublisherActivatesAndEndsTikTokRoom(t *testing.T) {
	messages := make(chan map[string]interface{}, 2)
	server := newRealtimeTestServer(t, messages)
	defer server.Close()
	publisher, err := NewRealtimePublisher(context.Background(), server.URL, "publisher-secret", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	goals := domain.DefaultGoalOverlays()[:1]
	if err := publisher.ActivateRoom(ctx, testOverlayID, "room-77", goals); err != nil {
		t.Fatal(err)
	}
	activated := receiveRealtimeMessage(t, messages)
	if activated["type"] != "stream.activate" || activated["roomId"] != "room-77" || publisher.RoomID() != "room-77" {
		t.Fatalf("unexpected room activation: message=%+v active=%q", activated, publisher.RoomID())
	}
	if err := publisher.EndRoom(ctx, testOverlayID, "room-77", goals); err != nil {
		t.Fatal(err)
	}
	ended := receiveRealtimeMessage(t, messages)
	if ended["type"] != "stream.end" || ended["roomId"] != "room-77" || publisher.RoomID() != "" {
		t.Fatalf("unexpected room end: message=%+v active=%q", ended, publisher.RoomID())
	}
}

func TestRealtimePublisherSendsFullGoalSync(t *testing.T) {
	messages := make(chan map[string]interface{}, 1)
	server := newRealtimeTestServer(t, messages)
	defer server.Close()
	publisher, err := NewRealtimePublisher(context.Background(), server.URL, "publisher-secret", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	goals := domain.DefaultGoalOverlays()[:2]
	if err := publisher.PublishGoals(ctx, testOverlayID, goals); err != nil {
		t.Fatal(err)
	}
	message := receiveRealtimeMessage(t, messages)
	encoded, _ := json.Marshal(message["goals"])
	var indexed map[string]domain.GoalOverlay
	if err := json.Unmarshal(encoded, &indexed); err != nil {
		t.Fatal(err)
	}
	if message["type"] != "goals.sync" || len(indexed) != 2 || indexed["likes"].Metric != domain.GoalLikes {
		t.Fatalf("unexpected goals sync: %+v", message)
	}
}

func TestRealtimePublisherTryMethodsPreserveEnqueueOrder(t *testing.T) {
	messages := make(chan map[string]interface{}, 2)
	server := newRealtimeTestServer(t, messages)
	defer server.Close()
	publisher, err := NewRealtimePublisher(context.Background(), server.URL, "publisher-secret", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	publisher.SetRoomID("room-ordered")
	publisher.SetOverlayID(testOverlayID)
	deadline := time.Now().Add(3 * time.Second)
	for !publisher.Connected() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !publisher.Connected() {
		t.Fatal("publisher did not connect")
	}
	first := domain.DefaultGoalOverlays()[0]
	first.Current = 10
	second := first
	second.Current = 20
	if err := publisher.TryPublishGoal(testOverlayID, first); err != nil {
		t.Fatal(err)
	}
	if err := publisher.TryPublishGoal(testOverlayID, second); err != nil {
		t.Fatal(err)
	}
	firstMessage := receiveRealtimeMessage(t, messages)
	secondMessage := receiveRealtimeMessage(t, messages)
	firstGoal := firstMessage["goal"].(map[string]interface{})
	secondGoal := secondMessage["goal"].(map[string]interface{})
	if firstGoal["current"] != float64(10) || secondGoal["current"] != float64(20) ||
		firstMessage["sequence"].(float64) >= secondMessage["sequence"].(float64) {
		t.Fatalf("try-published goals were reordered: first=%+v second=%+v", firstMessage, secondMessage)
	}
}

func TestRealtimePublisherBuildsShortWidgetURL(t *testing.T) {
	publisher, err := NewRealtimePublisher(context.Background(), "https://liveflow-overlay.liveflowstudio.workers.dev", "publisher-secret", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	got := publisher.WidgetURL(testOverlayID, domain.WidgetGiftFeed)
	want := "https://liveflow-overlay.liveflowstudio.workers.dev/48372615/widget/gift-feed"
	if got != want {
		t.Fatalf("WidgetURL()=%q want %q", got, want)
	}
}

func TestRealtimePublisherAnswersMediaRequest(t *testing.T) {
	responses := make(chan MediaResponse, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		if err := connection.WriteJSON(MediaRequest{
			Type: "media.request", RequestID: "media-1", Kind: "video",
			AssetID: strings.Repeat("a", 64) + ".mp4", Range: "bytes=0-", MaxBytes: 1024,
		}); err != nil {
			return
		}
		var response MediaResponse
		if err := connection.ReadJSON(&response); err == nil {
			responses <- response
		}
	}))
	defer server.Close()

	publisher, err := NewRealtimePublisher(context.Background(), server.URL, "publisher-secret", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	publisher.SetMediaHandler(func(request MediaRequest) MediaResponse {
		return MediaResponse{Status: http.StatusPartialContent, ContentType: "video/mp4", ContentRange: "bytes 0-2/3", Data: []byte{1, 2, 3}}
	})
	publisher.SetOverlayID(testOverlayID)

	select {
	case response := <-responses:
		if response.Type != "media.response" || response.RequestID != "media-1" || response.Status != http.StatusPartialContent || !bytes.Equal(response.Data, []byte{1, 2, 3}) {
			t.Fatalf("unexpected media response: %+v", response)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for media response")
	}
}

func TestRealtimePublisherTracksScreenStatus(t *testing.T) {
	updates := make(chan ScreenStatus, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		_ = connection.WriteJSON(ScreenStatus{Type: "screen.status", Screen: 4, Status: "playing", QueueDepth: 2, Subscribers: 1})
		for {
			if _, _, err := connection.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	publisher, err := NewRealtimePublisher(context.Background(), server.URL, "publisher-secret", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	publisher.SetScreenStatusHandler(func(status ScreenStatus) { updates <- status })
	publisher.SetOverlayID(testOverlayID)

	select {
	case update := <-updates:
		if update.Screen != 4 || update.Status != "playing" || update.QueueDepth != 2 || update.Subscribers != 1 {
			t.Fatalf("unexpected Screen status: %+v", update)
		}
		stored, ok := publisher.ScreenStatus(4)
		if !ok || stored != update {
			t.Fatalf("Screen status was not retained: %+v %v", stored, ok)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Screen status")
	}
}

func TestRealtimePublisherNotifiesWhenLoginIsReplaced(t *testing.T) {
	replaced := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		_ = connection.WriteJSON(map[string]string{"type": "publisher.ready"})
		_ = connection.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(4001, "This login was replaced by a newer session."),
			time.Now().Add(time.Second),
		)
	}))
	defer server.Close()

	publisher, err := NewRealtimePublisher(context.Background(), server.URL, "replaced-token", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	publisher.SetSessionReplacedHandler(func() {
		select {
		case replaced <- struct{}{}:
		default:
		}
	})
	publisher.SetOverlayID(testOverlayID)

	select {
	case <-replaced:
	case <-time.After(3 * time.Second):
		t.Fatal("publisher did not report the superseded login")
	}
}

func newRealtimeTestServer(t *testing.T, messages chan<- map[string]interface{}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer publisher-secret" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		_ = connection.WriteJSON(map[string]string{"type": "publisher.ready"})
		for {
			var message map[string]interface{}
			if err := connection.ReadJSON(&message); err != nil {
				return
			}
			messages <- message
		}
	}))
}

func receiveRealtimeMessage(t *testing.T, messages <-chan map[string]interface{}) map[string]interface{} {
	t.Helper()
	select {
	case message := <-messages:
		return message
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for realtime message")
		return nil
	}
}
