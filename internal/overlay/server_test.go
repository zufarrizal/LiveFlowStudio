package overlay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestOverlayServerRunsLocallyAndKeepsQueueInMemory(t *testing.T) {
	server, err := New("127.0.0.1:0", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Close(context.Background())
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(server.URL(1))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "WebSocket") {
		t.Fatalf("status=%d body=%s", response.StatusCode, string(body))
	}
	invalid, err := client.Get("http://" + server.Address() + "/widget/myactions?screen=0")
	if err != nil {
		t.Fatal(err)
	}
	invalid.Body.Close()
	if invalid.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected bad request, got %d", invalid.StatusCode)
	}
	job := domain.ExecutionJob{ID: "job", ActionID: "action", Name: "Alert", Screen: 1, Duration: 1, Effects: []domain.EffectType{domain.EffectAlert}, CreatedAt: time.Now()}
	if err := server.Enqueue(job); err != nil {
		t.Fatal(err)
	}
	screens := server.Screens()
	if screens[0].QueueDepth != 1 || screens[0].Status != "offline" {
		t.Fatalf("unexpected screen: %+v", screens[0])
	}
	server.ClearAll()
	if cleared := server.Screens()[0]; cleared.QueueDepth != 0 || cleared.Status != "offline" {
		t.Fatalf("ClearAll did not remove the previous room queue: %+v", cleared)
	}
}

func TestOverlayEnqueueContextWaitsForCapacityWithoutDroppingJob(t *testing.T) {
	server, err := NewConfigured("127.0.0.1:0", []domain.OverlayScreen{{ID: 1, QueueLimit: 1}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	first := domain.ExecutionJob{ID: "first", Screen: 1}
	second := domain.ExecutionJob{ID: "second", Screen: 1}
	if err := server.Enqueue(first); err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() { result <- server.EnqueueContext(context.Background(), second) }()
	select {
	case err := <-result:
		t.Fatalf("second job did not wait for capacity: %v", err)
	case <-time.After(30 * time.Millisecond):
	}

	server.ClearAll()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("second job was not accepted after capacity became available")
	}
	if screen := server.Screens()[0]; screen.QueueDepth != 1 {
		t.Fatalf("queue depth=%d, want retained second job", screen.QueueDepth)
	}

	waitCtx, cancel := context.WithCancel(context.Background())
	result = make(chan error, 1)
	go func() { result <- server.EnqueueContext(waitCtx, domain.ExecutionJob{ID: "third", Screen: 1}) }()
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled enqueue error=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled enqueue remained blocked")
	}
}

func TestOverlayServerCanCloseImmediatelyAfterStart(t *testing.T) {
	for index := 0; index < 50; index++ {
		server, err := New("127.0.0.1:0", nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := server.Start(); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if err := server.Close(ctx); err != nil {
			cancel()
			t.Fatal(err)
		}
		cancel()
	}
}

func TestOverlayURLAlwaysUsesLocalServerAndSameOrigin(t *testing.T) {
	server, err := NewConfigured("127.0.0.1:18080", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := server.URL(3); got != "http://127.0.0.1:18080/widget/myactions?screen=3" {
		t.Fatalf("unexpected local overlay URL: %s", got)
	}
	if strings.Contains(server.URL(3), "token") || strings.Contains(widgetHTML, "token") {
		t.Fatal("local overlay still exposes token parameters")
	}
	if !strings.Contains(widgetHTML, "location.protocol==='https:'?'wss:':'ws:'") {
		t.Fatal("widget does not switch to secure WebSockets on HTTPS")
	}
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18080/ws", nil)
	request.Header.Set("Origin", "http://127.0.0.1:18080")
	if !upgrader.CheckOrigin(request) {
		t.Fatal("same-origin local WebSocket request was rejected")
	}
	request.Header.Set("Origin", "https://attacker.example")
	if upgrader.CheckOrigin(request) {
		t.Fatal("cross-origin local WebSocket request was accepted")
	}
}

func TestAudioAssetIsServedFromLocalOverlayWithoutToken(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "sound.mp3"), []byte("ID3-local-audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := NewConfigured("127.0.0.1:0", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	server.SetAudioDirectory(directory)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Close(context.Background())

	assetURL := "http://" + server.Address() + "/media/audio/sound.mp3"
	response, err := http.Get(assetURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "ID3-local-audio" {
		t.Fatalf("status=%d body=%q", response.StatusCode, body)
	}
	if strings.Contains(widgetHTML, "hasEffect(job,'audio')") || strings.Contains(widgetHTML, "audio.play()") {
		t.Fatal("overlay widget still contains the local app audio player")
	}
}

func TestPictureAssetIsServedFromLocalOverlayWithoutToken(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "picture.gif"), []byte("GIF89a-local-picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := NewConfigured("127.0.0.1:0", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	server.SetPictureDirectory(directory)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Close(context.Background())

	assetURL := "http://" + server.Address() + "/media/picture/picture.gif"
	response, err := http.Get(assetURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "GIF89a-local-picture" {
		t.Fatalf("status=%d body=%q", response.StatusCode, body)
	}
	if !strings.Contains(widgetHTML, "s.pictureAsset") || !strings.Contains(widgetHTML, "/media/picture/") {
		t.Fatal("widget does not render saved local pictures")
	}
}

func TestGiftIconIsServedFromLocalMediaCache(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "gift.webp"), []byte("RIFFxxxxWEBP-local-gift"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := NewConfigured("127.0.0.1:0", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	server.SetGiftDirectory(directory)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Close(context.Background())

	response, err := http.Get("http://" + server.Address() + "/media/gift/gift.webp")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "RIFFxxxxWEBP-local-gift" {
		t.Fatalf("status=%d body=%q", response.StatusCode, body)
	}
	if !strings.Contains(response.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("gift icon is not cacheable: %q", response.Header.Get("Cache-Control"))
	}
	if response.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("gift icon cannot be used by local canvas: %q", response.Header.Get("Access-Control-Allow-Origin"))
	}

	invalid, err := http.Get("http://" + server.Address() + "/media/gift/not-an-image.exe")
	if err != nil {
		t.Fatal(err)
	}
	invalid.Body.Close()
	if invalid.StatusCode != http.StatusNotFound {
		t.Fatalf("expected invalid gift asset to be rejected, got %d", invalid.StatusCode)
	}
}

func TestVideoAssetIsServedFromLocalOverlay(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "video.mp4"), []byte("local-video"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := NewConfigured("127.0.0.1:0", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	server.SetVideoDirectory(directory)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Close(context.Background())

	assetURL := "http://" + server.Address() + "/media/video/video.mp4"
	response, err := http.Get(assetURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "local-video" {
		t.Fatalf("status=%d body=%q", response.StatusCode, body)
	}
	if !strings.Contains(widgetHTML, "settings.videoAsset") || !strings.Contains(widgetHTML, "/media/video/") {
		t.Fatal("widget does not render saved local videos")
	}
}

func TestWidgetRendersOnlyExplicitOverlayEffects(t *testing.T) {
	for _, effect := range []string{"animation", "picture", "video", "youtube", "alert"} {
		if !strings.Contains(widgetHTML, "hasEffect(job,'"+effect+"')") {
			t.Fatalf("widget is missing the %s overlay renderer", effect)
		}
	}
	for _, localEffect := range []string{"audio", "tts", "chatbot", "obs-scene", "obs-source", "webhook", "minecraft", "keystroke", "third-party", "goal", "voicemod", "streamerbot"} {
		if strings.Contains(widgetHTML, "hasEffect(job,'"+localEffect+"')") {
			t.Fatalf("PC-only effect %s is rendered by the overlay", localEffect)
		}
	}
	if strings.Contains(widgetHTML, "else if(!j.effects.includes('audio')") {
		t.Fatal("widget still contains the generic Action-card fallback")
	}
	if strings.Contains(widgetHTML, "settings.alertText||job.name") || strings.Contains(widgetHTML, "job.name||'Alert'") {
		t.Fatal("widget still uses the Action title as visible Alert content")
	}
	for _, expected := range []string{"onAutoplayBlocked", "retryYouTubeMuted", "mute=1", "strict-origin-when-cross-origin"} {
		if !strings.Contains(widgetHTML, expected) {
			t.Fatalf("widget is missing YouTube autoplay fallback %q", expected)
		}
	}
}
