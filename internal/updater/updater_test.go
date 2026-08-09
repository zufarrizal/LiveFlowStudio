package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"LiveFlowStudio/internal/releaseauth"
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

func TestCheckAndDownloadLatestRequiresSignedManifest(t *testing.T) {
	fixture := newUpdateFixture(t, "1.2.0", []byte("verified installer fixture"))
	service := fixture.service(t, "1.1.0", t.TempDir())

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
	if string(data) != string(fixture.installer) {
		t.Fatal("downloaded installer content does not match")
	}
}

func TestCheckRejectsMissingOrInvalidSignature(t *testing.T) {
	t.Run("missing asset", func(t *testing.T) {
		fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
		fixture.release.Assets = []githubAsset{fixture.release.Assets[0], fixture.release.Assets[2]}
		_, err := fixture.service(t, "1.1.0", t.TempDir()).Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), signatureAssetName+" is missing") {
			t.Fatalf("expected missing signature rejection, got %v", err)
		}
	})

	t.Run("tampered manifest", func(t *testing.T) {
		fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
		fixture.manifestBytes = append(fixture.manifestBytes, ' ')
		_, err := fixture.service(t, "1.1.0", t.TempDir()).Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), "signature verification failed") {
			t.Fatalf("expected tampered manifest rejection, got %v", err)
		}
	})

	t.Run("unknown key", func(t *testing.T) {
		fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
		otherPublic, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		service := fixture.service(t, "1.1.0", t.TempDir())
		service.keys = map[string]ed25519.PublicKey{releaseauth.KeyID(otherPublic): otherPublic}
		_, err = service.Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), "does not contain a trusted key") {
			t.Fatalf("expected unknown key rejection, got %v", err)
		}
	})
}

func TestCheckRejectsSignedManifestContractViolations(t *testing.T) {
	t.Run("unknown field", func(t *testing.T) {
		fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
		fixture.manifestBytes = []byte(strings.Replace(string(fixture.manifestBytes), `"schemaVersion":1`, `"schemaVersion":1,"unexpected":true`, 1))
		fixture.resign(t)
		_, err := fixture.service(t, "1.1.0", t.TempDir()).Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("expected strict manifest rejection, got %v", err)
		}
	})

	t.Run("duplicate field", func(t *testing.T) {
		_, err := parseManifestStrict([]byte(`{"schemaVersion":1,"schemaVersion":1}`))
		if err == nil || !strings.Contains(err.Error(), "duplicate JSON object key") {
			t.Fatalf("expected duplicate-field rejection, got %v", err)
		}
	})

	t.Run("wrong tag URL", func(t *testing.T) {
		fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
		fixture.release.Assets[1].BrowserDownloadURL = releaseURL("v9.9.9", signatureAssetName)
		_, err := fixture.service(t, "1.1.0", t.TempDir()).Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), "official LiveFlow Studio release repository") {
			t.Fatalf("expected exact tag URL rejection, got %v", err)
		}
	})

	t.Run("installer size", func(t *testing.T) {
		fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
		fixture.manifest.InstallerSize++
		fixture.encodeAndSign(t)
		service := fixture.service(t, "1.1.0", t.TempDir())
		if _, err := service.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		_, err := service.DownloadLatest(context.Background())
		if err == nil || !strings.Contains(err.Error(), "size does not match") {
			t.Fatalf("expected signed size rejection, got %v", err)
		}
	})

	t.Run("sequence mismatch", func(t *testing.T) {
		fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
		fixture.manifest.Sequence++
		fixture.encodeAndSign(t)
		_, err := fixture.service(t, "1.1.0", t.TempDir()).Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), "sequence does not match") {
			t.Fatalf("expected sequence rejection, got %v", err)
		}
	})

	t.Run("checksum", func(t *testing.T) {
		fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
		fixture.servedInstaller = []byte("installeR")
		service := fixture.service(t, "1.1.0", t.TempDir())
		if _, err := service.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
		_, err := service.DownloadLatest(context.Background())
		if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
			t.Fatalf("expected checksum rejection, got %v", err)
		}
	})
}

func TestCheckEnforcesSignedHighWaterMark(t *testing.T) {
	fixture := newUpdateFixture(t, "1.3.0", []byte("installer"))
	cacheRoot := t.TempDir()
	service := fixture.service(t, "1.1.0", cacheRoot)
	if _, err := service.Check(context.Background()); err != nil {
		t.Fatal(err)
	}

	fixture.setVersion(t, "1.2.0")
	_, err := service.Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "older than the trusted high-water mark") {
		t.Fatalf("expected replay rejection, got %v", err)
	}
}

func TestWriteTrustStateAtomicallyReplacesExistingState(t *testing.T) {
	cacheRoot := t.TempDir()
	service := newServiceWithKeys("1.0.0", "https://example.invalid", cacheRoot, nil, map[string]ed25519.PublicKey{"test": make(ed25519.PublicKey, ed25519.PublicKeySize)})
	first := persistedTrustState{SchemaVersion: trustStateSchema, Sequence: 1_001_000, Version: "1.1.0", ManifestSHA256: strings.Repeat("a", sha256.Size*2)}
	second := persistedTrustState{SchemaVersion: trustStateSchema, Sequence: 1_002_000, Version: "1.2.0", ManifestSHA256: strings.Repeat("b", sha256.Size*2)}
	if err := service.writeTrustState(first); err != nil {
		t.Fatal(err)
	}
	if err := service.writeTrustState(second); err != nil {
		t.Fatal(err)
	}
	loaded, err := service.loadTrustState()
	if err != nil {
		t.Fatal(err)
	}
	if loaded != second {
		t.Fatalf("trust state replacement mismatch: got %+v want %+v", loaded, second)
	}
}

func TestCheckRejectsConflictingManifestAtSameSequence(t *testing.T) {
	fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
	service := fixture.service(t, "1.1.0", t.TempDir())
	if _, err := service.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	fixture.manifest.BuiltAtUTC = "2026-08-09T07:00:00Z"
	fixture.encodeAndSign(t)
	_, err := service.Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "conflicts with the trusted high-water mark") {
		t.Fatalf("expected same-sequence conflict rejection, got %v", err)
	}
}

func TestStartInstallerRechecksCachedInstaller(t *testing.T) {
	fixture := newUpdateFixture(t, "1.2.0", []byte("verified installer fixture"))
	service := fixture.service(t, "1.1.0", t.TempDir())
	if _, err := service.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	info, err := service.DownloadLatest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(service.cacheRoot, "1.2.0", info.InstallerName)
	if err := os.WriteFile(path, []byte("tampered installer fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := service.StartInstaller(); err == nil || !strings.Contains(err.Error(), "verification") {
		t.Fatalf("expected cached installer tamper rejection, got %v", err)
	}
}

func TestCurrentUnsignedReleaseDoesNotRequireUpdateSignature(t *testing.T) {
	fixture := newUpdateFixture(t, "1.2.0", []byte("installer"))
	fixture.release.Assets = nil
	info, err := fixture.service(t, "1.2.0", t.TempDir()).Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Available {
		t.Fatalf("current version was reported as an update: %+v", info)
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

type updateFixture struct {
	t                 *testing.T
	installer         []byte
	servedInstaller   []byte
	manifest          releaseManifest
	manifestBytes     []byte
	signatureEnvelope []byte
	release           githubRelease
	publicKey         ed25519.PublicKey
	privateKey        ed25519.PrivateKey
}

func newUpdateFixture(t *testing.T, version string, installer []byte) *updateFixture {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authenticodeSigned := false
	checksum := sha256.Sum256(installer)
	portableChecksum := sha256.Sum256([]byte("portable-" + version))
	fixture := &updateFixture{
		t: t, installer: append([]byte(nil), installer...),
		publicKey: publicKey, privateKey: privateKey,
		manifest: releaseManifest{
			SchemaVersion: manifestSchema, Product: "LiveFlow Studio", Channel: "stable", Version: version,
			Sequence: sequenceForTestVersion(t, version), Platform: "windows", Architecture: "amd64",
			Installer: "LiveFlowStudio-Setup-" + version + "-x64.exe", InstallerSize: int64(len(installer)),
			SHA256: hex.EncodeToString(checksum[:]), Portable: "LiveFlowStudio-" + version + "-windows-x64.zip",
			PortableSize: int64(len(version) + len("portable-")), PortableSHA256: hex.EncodeToString(portableChecksum[:]),
			AuthenticodeSigned: &authenticodeSigned,
			BuiltAtUTC:         "2026-08-09T06:00:00Z",
		},
	}
	fixture.encodeAndSign(t)
	return fixture
}

func (f *updateFixture) encodeAndSign(t *testing.T) {
	t.Helper()
	manifestBytes, err := json.Marshal(f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	f.manifestBytes = manifestBytes
	f.resign(t)
	f.refreshRelease()
}

func (f *updateFixture) resign(t *testing.T) {
	t.Helper()
	envelope, err := releaseauth.Sign(f.manifestBytes, releaseauth.KeyID(f.publicKey), f.privateKey)
	if err != nil {
		t.Fatal(err)
	}
	f.signatureEnvelope = envelope
}

func (f *updateFixture) setVersion(t *testing.T, version string) {
	t.Helper()
	f.manifest.Version = version
	f.manifest.Sequence = sequenceForTestVersion(t, version)
	f.manifest.Installer = "LiveFlowStudio-Setup-" + version + "-x64.exe"
	f.manifest.Portable = "LiveFlowStudio-" + version + "-windows-x64.zip"
	portableChecksum := sha256.Sum256([]byte("portable-" + version))
	f.manifest.PortableSize = int64(len(version) + len("portable-"))
	f.manifest.PortableSHA256 = hex.EncodeToString(portableChecksum[:])
	f.encodeAndSign(t)
}

func (f *updateFixture) refreshRelease() {
	tag := "v" + f.manifest.Version
	f.release = githubRelease{
		TagName: tag, Name: "LiveFlow Studio " + f.manifest.Version, Body: "Release notes",
		HTMLURL: "https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/tag/" + tag,
		Assets: []githubAsset{
			{Name: manifestAssetName, BrowserDownloadURL: releaseURL(tag, manifestAssetName)},
			{Name: signatureAssetName, BrowserDownloadURL: releaseURL(tag, signatureAssetName)},
			{Name: f.manifest.Installer, BrowserDownloadURL: releaseURL(tag, f.manifest.Installer)},
			{Name: f.manifest.Portable, BrowserDownloadURL: releaseURL(tag, f.manifest.Portable)},
		},
	}
}

func (f *updateFixture) service(t *testing.T, currentVersion, cacheRoot string) *Service {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/latest":
			_ = json.NewEncoder(response).Encode(f.release)
		case "/manifest":
			_, _ = response.Write(f.manifestBytes)
		case "/signature":
			_, _ = response.Write(f.signatureEnvelope)
		case "/installer":
			value := f.servedInstaller
			if value == nil {
				value = f.installer
			}
			response.Header().Set("Content-Length", strconv.FormatInt(int64(len(value)), 10))
			_, _ = response.Write(value)
		default:
			http.NotFound(response, request)
		}
	}))
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.Transport = rewriteTransport{base: client.Transport, target: target}
	keyID := releaseauth.KeyID(f.publicKey)
	return newServiceWithKeys(currentVersion, server.URL+"/latest", cacheRoot, client, map[string]ed25519.PublicKey{keyID: f.publicKey})
}

func sequenceForTestVersion(t *testing.T, version string) uint64 {
	t.Helper()
	parts, err := parseVersion(version)
	if err != nil {
		t.Fatal(err)
	}
	return uint64(parts[0])*1_000_000 + uint64(parts[1])*1_000 + uint64(parts[2])
}

func releaseURL(tag, asset string) string {
	return "https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/download/" + tag + "/" + asset
}

type rewriteTransport struct {
	base   http.RoundTripper
	target *url.URL
}

func (transport rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.URL.Scheme = transport.target.Scheme
	clone.URL.Host = transport.target.Host
	switch {
	case strings.HasSuffix(request.URL.Path, "/"+signatureAssetName):
		clone.URL.Path = "/signature"
	case strings.HasSuffix(request.URL.Path, "/"+manifestAssetName):
		clone.URL.Path = "/manifest"
	case strings.HasSuffix(request.URL.Path, ".exe"):
		clone.URL.Path = "/installer"
	}
	return transport.base.RoundTrip(clone)
}
