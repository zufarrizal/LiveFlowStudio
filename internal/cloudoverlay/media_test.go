package cloudoverlay

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadVideoAssetServesBoundedByteRange(t *testing.T) {
	directory := t.TempDir()
	asset := strings.Repeat("a", 64) + ".mp4"
	data := bytes.Repeat([]byte{1, 2, 3, 4}, 600_000)
	if err := os.WriteFile(filepath.Join(directory, asset), data, 0o600); err != nil {
		t.Fatal(err)
	}
	response := ReadVideoAsset(MediaRequest{
		Type: "media.request", RequestID: "request-1", Kind: "video", AssetID: asset,
		Range: "bytes=100-", MaxBytes: 1 << 20,
	}, directory)
	if response.Status != http.StatusPartialContent || response.ContentRange != "bytes 100-1048675/2400000" {
		t.Fatalf("unexpected range response: %+v", response)
	}
	if len(response.Data) != 1<<20 || !bytes.Equal(response.Data, data[100:1048676]) {
		t.Fatalf("unexpected video chunk length=%d", len(response.Data))
	}
}

func TestReadVideoAssetRejectsTraversalAndMissingFiles(t *testing.T) {
	invalid := ReadVideoAsset(MediaRequest{RequestID: "bad", Kind: "video", AssetID: "../movie.mp4"}, t.TempDir())
	if invalid.Status != http.StatusBadRequest {
		t.Fatalf("expected bad request, got %+v", invalid)
	}
	missing := ReadVideoAsset(MediaRequest{
		RequestID: "missing", Kind: "video", AssetID: strings.Repeat("b", 64) + ".mp4",
	}, t.TempDir())
	if missing.Status != http.StatusNotFound {
		t.Fatalf("expected not found, got %+v", missing)
	}
}

func TestReadPictureAssetServesGIFChunks(t *testing.T) {
	directory := t.TempDir()
	asset := strings.Repeat("c", 64) + ".gif"
	data := bytes.Repeat([]byte{0x47, 0x49, 0x46, 0x38}, 400_000)
	if err := os.WriteFile(filepath.Join(directory, asset), data, 0o600); err != nil {
		t.Fatal(err)
	}
	response := ReadPictureAsset(MediaRequest{
		Type: "media.request", RequestID: "picture-1", Kind: "picture", AssetID: asset,
		Range: "bytes=1048576-", MaxBytes: 1 << 20,
	}, directory)
	if response.Status != http.StatusPartialContent || response.ContentRange != "bytes 1048576-1599999/1600000" {
		t.Fatalf("unexpected picture response: %+v", response)
	}
	if response.ContentType != "image/gif" || !bytes.Equal(response.Data, data[1048576:]) {
		t.Fatalf("unexpected GIF chunk type=%q length=%d", response.ContentType, len(response.Data))
	}
}

func TestReadPictureAssetRejectsWrongKindAndExtension(t *testing.T) {
	directory := t.TempDir()
	wrongKind := ReadPictureAsset(MediaRequest{
		RequestID: "wrong-kind", Kind: "video", AssetID: strings.Repeat("d", 64) + ".png",
	}, directory)
	if wrongKind.Status != http.StatusBadRequest {
		t.Fatalf("expected bad request for wrong kind, got %+v", wrongKind)
	}
	wrongExtension := ReadPictureAsset(MediaRequest{
		RequestID: "wrong-extension", Kind: "picture", AssetID: strings.Repeat("e", 64) + ".svg",
	}, directory)
	if wrongExtension.Status != http.StatusBadRequest {
		t.Fatalf("expected bad request for unsupported extension, got %+v", wrongExtension)
	}
}
