package mediaassets

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyVideoStoresContentAddressedAsset(t *testing.T) {
	source := filepath.Join(t.TempDir(), "alert.MP4")
	if err := os.WriteFile(source, []byte("local-video-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "media", "videos")
	asset, name, err := CopyVideo(source, destination)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(asset) != ".mp4" || name != "alert.MP4" {
		t.Fatalf("asset=%q name=%q", asset, name)
	}
	if _, err := os.Stat(filepath.Join(destination, asset)); err != nil {
		t.Fatal(err)
	}
	second, _, err := CopyVideo(source, destination)
	if err != nil || second != asset {
		t.Fatalf("second=%q err=%v", second, err)
	}
}

func TestCopyVideoRejectsUnsupportedFile(t *testing.T) {
	source := filepath.Join(t.TempDir(), "payload.exe")
	if err := os.WriteFile(source, []byte("not a video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CopyVideo(source, t.TempDir()); err == nil {
		t.Fatal("expected unsupported extension to fail")
	}
}
