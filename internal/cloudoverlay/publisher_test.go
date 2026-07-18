package cloudoverlay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"LiveFlowStudio/internal/domain"
)

func TestPublisherBroadcastsJobToUsernameScreenTopic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/realtime/v1/api/broadcast/overlay:waletagensi:screen:3/events/overlay.job" {
			http.Error(writer, "unexpected path", http.StatusBadRequest)
			return
		}
		if request.Header.Get("apikey") != "publishable-test" {
			http.Error(writer, "missing publishable key", http.StatusUnauthorized)
			return
		}
		var payload broadcastPayload
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		if payload.Job.ID != "job-1" || payload.Job.Screen != 3 || payload.QueueLimit != 12 {
			http.Error(writer, "unexpected payload", http.StatusBadRequest)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	publisher, err := New(server.URL, "publishable-test", "https://overlay.example.com")
	if err != nil {
		t.Fatal(err)
	}
	job := domain.ExecutionJob{ID: "job-1", Screen: 3, Effects: []domain.EffectType{domain.EffectAlert}}
	if err := publisher.Publish(context.Background(), "@WaletAgensi", job, 12); err != nil {
		t.Fatal(err)
	}
	if got := publisher.ScreenURL("@WaletAgensi", 3); got != "https://overlay.example.com/waletagensi/screen/3" {
		t.Fatalf("unexpected screen URL: %s", got)
	}
}

func TestPublisherReportsCloudFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "broadcast denied", http.StatusUnauthorized)
	}))
	defer server.Close()
	publisher, err := New(server.URL, "publishable-test", "https://overlay.example.com")
	if err != nil {
		t.Fatal(err)
	}
	err = publisher.Publish(context.Background(), "waletagensi", domain.ExecutionJob{ID: "job", Screen: 1}, 5)
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPublisherBroadcastsAllGoalsToUsernameTopic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/realtime/v1/api/broadcast/goals:waletagensi/events/goals.state" {
			http.Error(writer, "unexpected path", http.StatusBadRequest)
			return
		}
		var payload goalsBroadcastPayload
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		if len(payload.Goals) != 1 || payload.Goals[0].Metric != domain.GoalLikes || payload.Goals[0].Current != 25 {
			http.Error(writer, "unexpected goals", http.StatusBadRequest)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	publisher, err := New(server.URL, "publishable-test", "https://overlay.example.com")
	if err != nil {
		t.Fatal(err)
	}
	goal := domain.DefaultGoalOverlays()[0]
	goal.Current = 25
	if err := publisher.PublishGoals(context.Background(), "@WaletAgensi", []domain.GoalOverlay{goal}); err != nil {
		t.Fatal(err)
	}
	if got := publisher.GoalURL("@WaletAgensi", domain.GoalLikes); got != "https://overlay.example.com/waletagensi/goal/likes" {
		t.Fatalf("unexpected goal URL: %s", got)
	}
}
