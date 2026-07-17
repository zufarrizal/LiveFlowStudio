package mediaassets

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyPictureStoresContentAddressedAsset(t *testing.T) {
	source := filepath.Join(t.TempDir(), "alert.GIF")
	if err := os.WriteFile(source, []byte("GIF89a-test"), 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "media", "pictures")
	asset, name, err := CopyPicture(source, destination)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(asset) != ".gif" || name != "alert.GIF" {
		t.Fatalf("asset=%q name=%q", asset, name)
	}
	if _, err := os.Stat(filepath.Join(destination, asset)); err != nil {
		t.Fatal(err)
	}
	second, _, err := CopyPicture(source, destination)
	if err != nil || second != asset {
		t.Fatalf("second=%q err=%v", second, err)
	}
}

func TestCopyPictureRejectsUnsupportedFile(t *testing.T) {
	source := filepath.Join(t.TempDir(), "payload.exe")
	if err := os.WriteFile(source, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CopyPicture(source, t.TempDir()); err == nil {
		t.Fatal("expected unsupported extension to fail")
	}
}
