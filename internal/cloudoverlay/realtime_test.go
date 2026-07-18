package cloudoverlay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
	"github.com/gorilla/websocket"
)

func TestRealtimePublisherAuthenticatesAndSendsGoalAndScreenMessages(t *testing.T) {
	messages := make(chan map[string]interface{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/ws/users/waletagensi/publisher" {
			http.Error(writer, "unexpected path", http.StatusNotFound)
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

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	goal := domain.DefaultGoalOverlays()[0]
	goal.Current = 64
	if err := publisher.PublishGoal(ctx, "@WaletAgensi", goal); err != nil {
		t.Fatal(err)
	}
	job := domain.ExecutionJob{ID: "job-1", Screen: 3, Effects: []domain.EffectType{domain.EffectAlert}}
	if err := publisher.Publish(ctx, "waletagensi", job, 12); err != nil {
		t.Fatal(err)
	}

	goalMessage := receiveRealtimeMessage(t, messages)
	if goalMessage["type"] != "goal.update" || goalMessage["metric"] != "likes" {
		t.Fatalf("unexpected goal message: %+v", goalMessage)
	}
	if goalMessage["sessionId"] == "" || goalMessage["sequence"] != float64(1) {
		t.Fatalf("goal message has no ordering metadata: %+v", goalMessage)
	}
	screenMessage := receiveRealtimeMessage(t, messages)
	if screenMessage["type"] != "overlay.job" || screenMessage["screen"] != float64(3) || screenMessage["queueLimit"] != float64(12) {
		t.Fatalf("unexpected screen message: %+v", screenMessage)
	}
	if screenMessage["sessionId"] != goalMessage["sessionId"] || screenMessage["sequence"] != float64(2) {
		t.Fatalf("screen message ordering metadata is inconsistent: %+v", screenMessage)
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
	if err := publisher.PublishGoals(ctx, "waletagensi", goals); err != nil {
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
