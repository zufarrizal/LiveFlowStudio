package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		left, right string
		want        int
	}{
		{"1.1.0", "1.0.0", 1},
		{"v1.1.0", "1.1.0", 0},
		{"1.0.9", "1.1.0", -1},
	}
	for _, test := range tests {
		got, err := compareVersions(test.left, test.right)
		if err != nil {
			t.Fatalf("compareVersions(%q, %q): %v", test.left, test.right, err)
		}
		if got != test.want {
			t.Fatalf("compareVersions(%q, %q) = %d, want %d", test.left, test.right, got, test.want)
		}
	}
}

func TestCheckAndDownloadLatest(t *testing.T) {
	installer := []byte("verified installer fixture")
	sum := sha256.Sum256(installer)
	checksum := hex.EncodeToString(sum[:])
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/latest":
			_ = json.NewEncoder(response).Encode(githubRelease{
				TagName: "v1.2.0", Name: "LiveFlow Studio 1.2.0", Body: "Release notes", HTMLURL: "https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/tag/v1.2.0",
				Assets: []githubAsset{
					{Name: "release-manifest.json", BrowserDownloadURL: "https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/download/v1.2.0/release-manifest.json"},
					{Name: "LiveFlowStudio-Setup-1.2.0-x64.exe", BrowserDownloadURL: "https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/download/v1.2.0/LiveFlowStudio-Setup-1.2.0-x64.exe"},
				},
			})
		case "/manifest":
			_ = json.NewEncoder(response).Encode(releaseManifest{Product: "LiveFlow Studio", Version: "1.2.0", Platform: "windows", Architecture: "amd64", Installer: "LiveFlowStudio-Setup-1.2.0-x64.exe", SHA256: checksum})
		case "/installer":
			_, _ = response.Write(installer)
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	client := server.Client()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.Transport = rewriteTransport{base: client.Transport, target: target}
	service := newService("1.1.0", server.URL+"/latest", t.TempDir(), client)

	info, err := service.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || info.LatestVersion != "1.2.0" || info.Downloaded {
		t.Fatalf("unexpected update info: %+v", info)
	}
	info, err = service.DownloadLatest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !info.Downloaded {
		t.Fatalf("download was not marked complete: %+v", info)
	}
	data, err := os.ReadFile(filepath.Join(service.cacheRoot, "1.2.0", info.InstallerName))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(installer) {
		t.Fatal("downloaded installer content does not match")
	}
}

func TestDownloadRejectsChecksumMismatch(t *testing.T) {
	service := newService("1.1.0", "", t.TempDir(), &http.Client{})
	path := filepath.Join(service.cacheRoot, "1.2.0", "LiveFlowStudio-Setup-1.2.0-x64.exe")
	service.latest = releaseState{
		info:         Info{Available: true, CurrentVersion: "1.1.0", LatestVersion: "1.2.0", InstallerName: filepath.Base(path)},
		installerURL: "https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/download/v1.2.0/LiveFlowStudio-Setup-1.2.0-x64.exe",
		sha256:       strings.Repeat("0", 64), downloadPath: path,
	}
	service.client = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: ioNopCloser{strings.NewReader("wrong")}, Header: make(http.Header), Request: request}, nil
	})}
	if _, err := service.DownloadLatest(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch, got %v", err)
	}
}

func TestCleanupAfterSuccessfulLoginRunsOnlyOncePerInstalledVersion(t *testing.T) {
	parent := t.TempDir()
	cacheRoot := filepath.Join(parent, "updates")
	oldInstaller := filepath.Join(cacheRoot, "1.1.1", "LiveFlowStudio-Setup-1.1.1-x64.exe")
	if err := os.MkdirAll(filepath.Dir(oldInstaller), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldInstaller, []byte("old installer"), 0o600); err != nil {
		t.Fatal(err)
	}

	service := newService("1.1.2", "", cacheRoot, &http.Client{})
	if err := service.CleanupAfterSuccessfulLogin(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldInstaller); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old installer was not removed: %v", err)
	}
	markerPath := filepath.Join(parent, "update-cleanup-version")
	marker, err := os.ReadFile(markerPath)
	if err != nil || strings.TrimSpace(string(marker)) != "1.1.2" {
		t.Fatalf("unexpected cleanup marker: %q err=%v", marker, err)
	}

	sameVersionInstaller := filepath.Join(cacheRoot, "1.1.3", "LiveFlowStudio-Setup-1.1.3-x64.exe")
	if err := os.MkdirAll(filepath.Dir(sameVersionInstaller), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sameVersionInstaller, []byte("next update"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := service.CleanupAfterSuccessfulLogin(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sameVersionInstaller); err != nil {
		t.Fatalf("same application version checked the cache twice: %v", err)
	}

	nextVersion := newService("1.1.3", "", cacheRoot, &http.Client{})
	if err := nextVersion.CleanupAfterSuccessfulLogin(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sameVersionInstaller); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("next installed version did not remove the cached installer: %v", err)
	}
}

type rewriteTransport struct {
	base   http.RoundTripper
	target *url.URL
}

func (transport rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.URL.Scheme = transport.target.Scheme
	clone.URL.Host = transport.target.Host
	if strings.Contains(request.URL.Path, "release-manifest.json") {
		clone.URL.Path = "/manifest"
	} else if strings.HasSuffix(request.URL.Path, ".exe") {
		clone.URL.Path = "/installer"
	}
	return transport.base.RoundTrip(clone)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

type ioNopCloser struct{ *strings.Reader }

func (ioNopCloser) Close() error { return nil }
