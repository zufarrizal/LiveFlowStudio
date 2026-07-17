package soundlibrary

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func testClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &Client{baseURL: base, http: server.Client()}
}

func TestSearchParsesMyInstantsButtons(t *testing.T) {
	client := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/en/search/" || r.URL.Query().Get("name") != "buzzer" {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`<button class="small-button" onclick="play('/media/sounds/buzzer.mp3', 'loader-1', 'buzzer-1')" title="Play Buzzer &amp; Bell sound"></button>`))
	}))
	items, err := client.Search(context.Background(), "buzzer")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "Buzzer & Bell" || items[0].AudioURL == "" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestEmptySearchLoadsTrendingHomepage(t *testing.T) {
	client := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Fatalf("unexpected trending request: %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`<button class="small-button" onclick="play('/media/sounds/vine-boom.mp3', 'loader-1', 'vine-boom')" title="Play VINE BOOM sound"></button>`))
	}))
	items, err := client.Search(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "VINE BOOM" {
		t.Fatalf("unexpected trending items: %+v", items)
	}
}

func TestSearchTreatsNotFoundAsNoResults(t *testing.T) {
	client := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	}))
	items, err := client.Search(context.Background(), "zz-no-result")
	if err != nil || len(items) != 0 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}

func TestDownloadStoresAudioLocallyAndReusesIt(t *testing.T) {
	requests := 0
	client := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3-test-audio"))
	}))
	directory := filepath.Join(t.TempDir(), "media", "audio")
	asset, err := client.Download(context.Background(), "/media/sounds/test.mp3", directory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(directory, asset)); err != nil {
		t.Fatal(err)
	}
	second, err := client.Download(context.Background(), "/media/sounds/test.mp3", directory)
	if err != nil || second != asset || requests != 1 {
		t.Fatalf("asset=%q second=%q requests=%d err=%v", asset, second, requests, err)
	}
}

func TestPreviewReturnsPlayableDataURLWithoutSavingFile(t *testing.T) {
	client := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3-preview"))
	}))
	preview, err := client.PreviewDataURL(context.Background(), "/media/sounds/preview.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if want := "data:audio/mpeg;base64,"; len(preview) <= len(want) || preview[:len(want)] != want {
		t.Fatalf("unexpected preview URL: %q", preview)
	}
}

func TestDownloadRejectsNonMediaURL(t *testing.T) {
	client := New()
	if _, err := client.Download(context.Background(), "https://example.com/file.mp3", t.TempDir()); err == nil {
		t.Fatal("expected external URL to be rejected")
	}
}
