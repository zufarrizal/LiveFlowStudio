package mediaassets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestCacheRemoteImageDownloadsOnceAndReusesLocalGiftIcon(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writer.Header().Set("Content-Type", "image/png")
		_, _ = writer.Write([]byte("\x89PNG\r\n\x1a\nlocal-gift-icon"))
	}))
	defer server.Close()

	directory := t.TempDir()
	first, err := CacheRemoteImage(context.Background(), server.URL+"/gift.png?cdn=first", "gift:5655", directory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := CacheRemoteImage(context.Background(), server.URL+"/gift.png?cdn=rotated", "gift:5655", directory)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || filepath.Ext(first) != ".png" {
		t.Fatalf("unexpected cached names: first=%q second=%q", first, second)
	}
	if requests.Load() != 1 {
		t.Fatalf("expected one download, got %d", requests.Load())
	}
	if info, err := os.Stat(filepath.Join(directory, first)); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		t.Fatalf("gift icon was not saved locally: info=%v err=%v", info, err)
	}
}

func TestCacheRemoteImageRejectsNonImageResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/html")
		_, _ = writer.Write([]byte("<html>not an image</html>"))
	}))
	defer server.Close()
	if _, err := CacheRemoteImage(context.Background(), server.URL, "gift:1", t.TempDir()); err == nil {
		t.Fatal("expected a non-image response to be rejected")
	}
}
