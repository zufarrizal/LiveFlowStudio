package runtime

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestExecuteEffectsRejectsMinecraftCommandWhenMediaURLIsMissing(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)
	job := domain.ExecutionJob{
		ID:      "missing-media-url",
		Name:    "PopChat MediaShare",
		Effects: []domain.EffectType{domain.EffectMinecraft},
		Settings: map[string]interface{}{
			"minecraft": "popchat media * {donator} {currency} {amount} {message} {mediaurl} 90",
		},
		Context: map[string]string{
			"donator": "Someguy", "currency": "IDR", "amount": "69420", "message": "Play this",
		},
	}

	err := service.executeEffects(context.Background(), job)
	if err == nil || !strings.Contains(err.Error(), "{mediaurl} is empty") {
		t.Fatalf("error = %v, want missing mediaurl render error", err)
	}
}

func TestExecuteEffectsReportsEachResultAndContinuesAfterFailure(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)
	updates := make(chan domain.ActionEffectExecutionItem, 4)
	service.emit = func(topic string, value interface{}) {
		if topic != "action.effect.execution" {
			return
		}
		item, ok := value.(domain.ActionEffectExecutionItem)
		if ok {
			updates <- item
		}
	}

	job := domain.ExecutionJob{
		ID:      "mixed-job",
		Name:    "Mixed Action",
		Effects: []domain.EffectType{domain.EffectAudio, domain.EffectGoal},
		Settings: map[string]interface{}{
			"goalMetric":    string(domain.GoalCustom1),
			"goalOperation": "add",
			"goalValue":     float64(1),
		},
	}
	if err := service.executeEffects(context.Background(), job); err == nil {
		t.Fatal("missing audio should make the job fail")
	}

	statuses := make(map[domain.EffectType][]domain.ActionExecutionStatus)
	for index := 0; index < 4; index++ {
		item := <-updates
		if item.JobID != job.ID {
			t.Fatalf("update %d has job ID %q, want %q", index, item.JobID, job.ID)
		}
		statuses[item.Effect] = append(statuses[item.Effect], item.Status)
	}
	assertEffectStatuses(t, statuses[domain.EffectAudio], domain.ActionExecutionRunning, domain.ActionExecutionFailed)
	assertEffectStatuses(t, statuses[domain.EffectGoal], domain.ActionExecutionRunning, domain.ActionExecutionSuccess)
}

func TestExecuteEffectsStartsAudioWithoutWaitingForMinecraft(t *testing.T) {
	minecraftStarted := make(chan struct{}, 1)
	releaseMinecraft := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseMinecraft) }) }
	t.Cleanup(release)

	minecraftServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/server/exec" {
			http.NotFound(writer, request)
			return
		}
		minecraftStarted <- struct{}{}
		<-releaseMinecraft
		_, _ = writer.Write([]byte("ok"))
	}))
	defer minecraftServer.Close()
	parsed, err := url.Parse(minecraftServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	host, portText, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}

	player := newRecordingAudioPlayer()
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.LocalAudioPlayer = player
	})
	settings := domain.DefaultSetupSettings()
	settings.MinecraftAddress = host
	settings.MinecraftPort = port
	settings.MinecraftKey = "test-key"
	if _, err := service.SaveSetupSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(service.audioDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service.audioDirectory, "parallel.mp3"), []byte("ID3-parallel-audio"), 0o600); err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() {
		result <- service.executeEffects(context.Background(), domain.ExecutionJob{
			ID:      "parallel-effects",
			Name:    "Parallel sound and command",
			Effects: []domain.EffectType{domain.EffectMinecraft, domain.EffectAudio},
			Volume:  100,
			Settings: map[string]interface{}{
				"minecraft":  "say parallel",
				"audioAsset": "parallel.mp3",
			},
		})
	}()

	select {
	case <-minecraftStarted:
	case <-time.After(time.Second):
		t.Fatal("Minecraft effect did not start")
	}
	select {
	case <-player.requests:
	case <-time.After(time.Second):
		t.Fatal("audio waited for the blocked Minecraft effect")
	}
	select {
	case err := <-result:
		t.Fatalf("Action finished before Minecraft was released: %v", err)
	default:
	}

	release()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("parallel Action did not finish after Minecraft was released")
	}
}

func TestExecuteEffectsRunsWebhookWithEventVariables(t *testing.T) {
	type receivedWebhook struct {
		method      string
		contentType string
		query       string
		body        map[string]interface{}
	}
	requests := make(chan receivedWebhook, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		var decoded map[string]interface{}
		_ = json.Unmarshal(raw, &decoded)
		requests <- receivedWebhook{
			method:      request.Method,
			contentType: request.Header.Get("Content-Type"),
			query:       request.URL.RawQuery,
			body:        decoded,
		}
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	service := newAuthorizedTestService(t, nil, nil)
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name:    "Webhook Notification",
		Enabled: true,
		Effects: []domain.EffectType{domain.EffectWebhook},
		EffectSettings: map[string]interface{}{
			"webhook":       server.URL + "/notify?user={username}&gift={giftname}",
			"webhookMethod": "POST",
			"webhookBody":   `{"username":"{username}","nickname":"{nickname}","comment":"{comment}","donator":"{donator}","amount":"{amount}","currency":"{currency}","message":"{message}","mediatype":"{mediatype}","mediatitle":"{mediatitle}","mediaurl":"{mediaurl}","giftname":"{giftname}","giftcount":{giftcount}}`,
		},
		Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}

	job := domain.ExecutionJob{
		ID:       "webhook-job",
		Name:     action.Name,
		Effects:  action.Effects,
		Settings: action.EffectSettings,
		Context: map[string]string{
			"username":   "viewer_id",
			"nickname":   `Viewer "Pro"`,
			"comment":    "Nice stream!",
			"donator":    "Supporter",
			"amount":     "50000",
			"currency":   "IDR",
			"message":    "Keep going!",
			"mediatype":  "yt",
			"mediatitle": "Clip Title",
			"mediaurl":   "https://www.youtube.com/watch?v=xyz123",
			"giftname":   "Rose",
			"giftcount":  "5",
		},
	}
	if err := service.executeEffects(context.Background(), job); err != nil {
		t.Fatalf("executeEffects failed: %v", err)
	}

	select {
	case got := <-requests:
		if got.method != http.MethodPost || got.contentType != "application/json" {
			t.Fatalf("unexpected method/content-type: %+v", got)
		}
		if got.query != "user=viewer_id&gift=Rose" {
			t.Fatalf("query = %q, want user=viewer_id&gift=Rose", got.query)
		}
		if got.body["nickname"] != `Viewer "Pro"` || got.body["giftcount"] != float64(5) || got.body["mediaurl"] != "https://www.youtube.com/watch?v=xyz123" {
			t.Fatalf("unexpected webhook JSON body: %+v", got.body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("webhook request was not delivered")
	}
}

func assertEffectStatuses(t *testing.T, got []domain.ActionExecutionStatus, want ...domain.ActionExecutionStatus) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("effect statuses=%v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("effect statuses=%v, want %v", got, want)
		}
	}
}
