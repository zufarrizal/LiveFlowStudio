package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/releaseauth"
)

const (
	defaultAPIURL       = "https://api.github.com/repos/zufarrizal/LiveFlowStudio-Releases/releases/latest"
	releaseDownloadPath = "/zufarrizal/LiveFlowStudio-Releases/releases/download/"
	manifestAssetName   = "release-manifest.json"
	signatureAssetName  = "release-manifest-signatures.json"
	maxMetadataBytes    = 2 << 20
	maxInstallerBytes   = 512 << 20
	manifestSchema      = 1
	trustStateSchema    = 1
)

// Info is the update state exposed to the Wails frontend. Download URLs stay
// private to this package so the frontend cannot ask the app to execute an
// arbitrary file.
type Info struct {
	Available      bool   `json:"available"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	Name           string `json:"name"`
	Notes          string `json:"notes"`
	PublishedAt    string `json:"publishedAt"`
	WebURL         string `json:"webUrl"`
	InstallerName  string `json:"installerName"`
	Downloaded     bool   `json:"downloaded"`
}

type releaseState struct {
	info              Info
	installerURL      string
	sha256            string
	installerSize     int64
	downloadPath      string
	manifest          releaseManifest
	manifestBytes     []byte
	signatureEnvelope []byte
	manifestDigest    string
	verified          bool
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type releaseManifest struct {
	SchemaVersion      int    `json:"schemaVersion"`
	Product            string `json:"product"`
	Channel            string `json:"channel"`
	Version            string `json:"version"`
	Sequence           uint64 `json:"sequence"`
	Platform           string `json:"platform"`
	Architecture       string `json:"architecture"`
	Installer          string `json:"installer"`
	InstallerSize      int64  `json:"installerSize"`
	SHA256             string `json:"sha256"`
	Portable           string `json:"portable"`
	PortableSize       int64  `json:"portableSize"`
	PortableSHA256     string `json:"portableSha256"`
	AuthenticodeSigned *bool  `json:"authenticodeSigned"`
	BuiltAtUTC         string `json:"builtAtUtc"`
}

type persistedTrustState struct {
	SchemaVersion  int    `json:"schemaVersion"`
	Sequence       uint64 `json:"sequence"`
	Version        string `json:"version"`
	ManifestSHA256 string `json:"manifestSha256"`
}

type Service struct {
	mu             sync.Mutex
	trustMu        sync.Mutex
	cleanupMu      sync.Mutex
	cleanupDone    bool
	currentVersion string
	apiURL         string
	client         *http.Client
	cacheRoot      string
	trustStatePath string
	keys           map[string]ed25519.PublicKey
	latest         releaseState
}

func New(currentVersion string) *Service {
	cacheRoot, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(cacheRoot) == "" {
		cacheRoot = os.TempDir()
	}
	return newService(currentVersion, defaultAPIURL, filepath.Join(cacheRoot, "LiveFlow Studio", "updates"), nil)
}

func newService(currentVersion, apiURL, cacheRoot string, client *http.Client) *Service {
	return newServiceWithKeys(currentVersion, apiURL, cacheRoot, client, releaseauth.ProductionKeys())
}

func newServiceWithKeys(currentVersion, apiURL, cacheRoot string, client *http.Client, keys map[string]ed25519.PublicKey) *Service {
	if client == nil {
		client = &http.Client{
			Timeout: 15 * time.Minute,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("too many update download redirects")
				}
				if !allowedDownloadHost(req.URL.Hostname()) {
					return fmt.Errorf("update redirect host is not trusted: %s", req.URL.Hostname())
				}
				return nil
			},
		}
	}
	return &Service{
		currentVersion: strings.TrimSpace(currentVersion),
		apiURL:         apiURL,
		client:         client,
		cacheRoot:      cacheRoot,
		trustStatePath: filepath.Join(filepath.Dir(cacheRoot), "update-trust-state.json"),
		keys:           cloneKeys(keys),
	}
}

func (s *Service) Check(ctx context.Context) (Info, error) {
	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var release githubRelease
	if err := s.getJSON(checkCtx, s.apiURL, &release); err != nil {
		return Info{}, fmt.Errorf("check GitHub release: %w", err)
	}
	if release.Draft || release.Prerelease {
		return Info{}, errors.New("the latest GitHub release is not a stable public release")
	}

	latestVersion := normalizeVersion(release.TagName)
	comparison, err := compareVersions(latestVersion, s.currentVersion)
	if err != nil {
		return Info{}, fmt.Errorf("compare release versions: %w", err)
	}
	info := Info{
		Available:      comparison > 0,
		CurrentVersion: s.currentVersion,
		LatestVersion:  latestVersion,
		Name:           strings.TrimSpace(release.Name),
		Notes:          strings.TrimSpace(release.Body),
		PublishedAt:    release.PublishedAt,
		WebURL:         release.HTMLURL,
	}
	if !info.Available {
		s.mu.Lock()
		s.latest = releaseState{info: info}
		s.mu.Unlock()
		return info, nil
	}
	if release.TagName != "v"+latestVersion {
		return Info{}, errors.New("latest release tag must exactly match v<major.minor.patch>")
	}

	manifestAsset, err := findUniqueAsset(release.Assets, manifestAssetName)
	if err != nil {
		return Info{}, err
	}
	if err := validateReleaseAssetURL(manifestAsset.BrowserDownloadURL, release.TagName, manifestAssetName); err != nil {
		return Info{}, fmt.Errorf("invalid manifest download URL: %w", err)
	}
	signatureAsset, err := findUniqueAsset(release.Assets, signatureAssetName)
	if err != nil {
		return Info{}, err
	}
	if err := validateReleaseAssetURL(signatureAsset.BrowserDownloadURL, release.TagName, signatureAssetName); err != nil {
		return Info{}, fmt.Errorf("invalid signature download URL: %w", err)
	}

	manifestBytes, err := s.getBytes(checkCtx, manifestAsset.BrowserDownloadURL)
	if err != nil {
		return Info{}, fmt.Errorf("download release manifest: %w", err)
	}
	signatureEnvelope, err := s.getBytes(checkCtx, signatureAsset.BrowserDownloadURL)
	if err != nil {
		return Info{}, fmt.Errorf("download release manifest signatures: %w", err)
	}
	if err := releaseauth.Verify(manifestBytes, signatureEnvelope, s.keys); err != nil {
		return Info{}, fmt.Errorf("verify release manifest signature: %w", err)
	}
	manifest, err := parseManifestStrict(manifestBytes)
	if err != nil {
		return Info{}, err
	}
	if err := validateManifest(manifest, latestVersion); err != nil {
		return Info{}, err
	}
	manifestDigest := sha256Hex(manifestBytes)
	installerAsset, err := findUniqueAsset(release.Assets, manifest.Installer)
	if err != nil {
		return Info{}, err
	}
	if err := validateReleaseAssetURL(installerAsset.BrowserDownloadURL, release.TagName, manifest.Installer); err != nil {
		return Info{}, fmt.Errorf("invalid installer download URL: %w", err)
	}
	portableAsset, err := findUniqueAsset(release.Assets, manifest.Portable)
	if err != nil {
		return Info{}, err
	}
	if err := validateReleaseAssetURL(portableAsset.BrowserDownloadURL, release.TagName, manifest.Portable); err != nil {
		return Info{}, fmt.Errorf("invalid portable download URL: %w", err)
	}

	downloadPath, err := s.downloadPath(latestVersion, manifest.Installer)
	if err != nil {
		return Info{}, err
	}
	if err := s.acceptTrustState(manifest, manifestDigest); err != nil {
		return Info{}, err
	}
	info.InstallerName = manifest.Installer
	state := releaseState{
		info: info, installerURL: installerAsset.BrowserDownloadURL,
		sha256: manifest.SHA256, installerSize: manifest.InstallerSize, downloadPath: downloadPath,
		manifest: manifest, manifestBytes: append([]byte(nil), manifestBytes...),
		signatureEnvelope: append([]byte(nil), signatureEnvelope...), manifestDigest: manifestDigest, verified: true,
	}
	if s.validateCachedInstallerState(state) == nil {
		info.Downloaded = true
		state.info.Downloaded = true
	}
	s.mu.Lock()
	s.latest = state
	s.mu.Unlock()
	return info, nil
}

func (s *Service) DownloadLatest(ctx context.Context) (Info, error) {
	s.mu.Lock()
	state := s.latest
	s.mu.Unlock()
	if !state.info.Available || state.installerURL == "" {
		if _, err := s.Check(ctx); err != nil {
			return Info{}, err
		}
		s.mu.Lock()
		state = s.latest
		s.mu.Unlock()
	}
	if !state.info.Available {
		return state.info, errors.New("no newer LiveFlow Studio release is available")
	}
	if err := s.verifyReleaseState(state); err != nil {
		return Info{}, err
	}
	if s.validateCachedInstallerState(state) == nil {
		state.info.Downloaded = true
		s.storeState(state)
		return state.info, nil
	}

	if err := os.MkdirAll(filepath.Dir(state.downloadPath), 0o700); err != nil {
		return Info{}, fmt.Errorf("create update directory: %w", err)
	}
	temporaryPath := state.downloadPath + ".download"
	_ = os.Remove(temporaryPath)
	defer os.Remove(temporaryPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, state.installerURL, nil)
	if err != nil {
		return Info{}, err
	}
	setRequestHeaders(req)
	response, err := s.client.Do(req)
	if err != nil {
		return Info{}, fmt.Errorf("download installer: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Info{}, fmt.Errorf("download installer: GitHub returned HTTP %d", response.StatusCode)
	}
	if response.ContentLength >= 0 && response.ContentLength != state.installerSize {
		return Info{}, errors.New("installer response size does not match the signed release manifest")
	}

	file, err := os.OpenFile(temporaryPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Info{}, fmt.Errorf("create temporary installer: %w", err)
	}
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, state.installerSize+1))
	closeErr := file.Close()
	if copyErr != nil {
		return Info{}, fmt.Errorf("save installer: %w", copyErr)
	}
	if closeErr != nil {
		return Info{}, fmt.Errorf("close installer: %w", closeErr)
	}
	if written != state.installerSize {
		return Info{}, errors.New("downloaded installer size does not match the signed release manifest")
	}
	actualSHA256 := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(actualSHA256, state.sha256) {
		return Info{}, fmt.Errorf("installer checksum mismatch: expected %s, received %s", state.sha256, actualSHA256)
	}
	if err := os.Remove(state.downloadPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Info{}, fmt.Errorf("replace previous installer: %w", err)
	}
	if err := os.Rename(temporaryPath, state.downloadPath); err != nil {
		return Info{}, fmt.Errorf("finish installer download: %w", err)
	}
	if err := s.validateCachedInstallerState(state); err != nil {
		_ = os.Remove(state.downloadPath)
		return Info{}, err
	}
	state.info.Downloaded = true
	s.storeState(state)
	return state.info, nil
}

func (s *Service) StartInstaller() error {
	s.mu.Lock()
	state := s.latest
	s.mu.Unlock()
	if !state.info.Available || !state.info.Downloaded || state.downloadPath == "" {
		return errors.New("download and verify the latest update first")
	}
	if err := s.validateCachedInstallerState(state); err != nil {
		return err
	}
	if err := exec.Command(state.downloadPath).Start(); err != nil {
		return fmt.Errorf("start update installer: %w", err)
	}
	return nil
}

// CleanupAfterSuccessfulLogin removes installers left by an older application
// version. A marker outside the update cache ensures each installed version
// performs this check only once, and only after authorization has succeeded.
func (s *Service) CleanupAfterSuccessfulLogin() error {
	s.cleanupMu.Lock()
	defer s.cleanupMu.Unlock()
	if s.cleanupDone {
		return nil
	}

	version := normalizeVersion(s.currentVersion)
	if _, err := parseVersion(version); err != nil {
		return fmt.Errorf("clean update cache: %w", err)
	}
	markerPath := filepath.Join(filepath.Dir(s.cacheRoot), "update-cleanup-version")
	if marker, err := os.ReadFile(markerPath); err == nil && strings.TrimSpace(string(marker)) == version {
		s.cleanupDone = true
		return nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read update cleanup marker: %w", err)
	}

	entries, err := os.ReadDir(s.cacheRoot)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read update cache: %w", err)
	}
	for _, entry := range entries {
		child := filepath.Join(s.cacheRoot, entry.Name())
		relative, relativeErr := filepath.Rel(s.cacheRoot, child)
		if relativeErr != nil || relative == "." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || relative == ".." {
			return errors.New("refusing to remove an update path outside the cache directory")
		}
		if err := os.RemoveAll(child); err != nil {
			return fmt.Errorf("remove old update %q: %w", entry.Name(), err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(markerPath), 0o700); err != nil {
		return fmt.Errorf("create update cleanup marker directory: %w", err)
	}
	temporaryMarker := markerPath + ".tmp"
	_ = os.Remove(temporaryMarker)
	defer os.Remove(temporaryMarker)
	if err := os.WriteFile(temporaryMarker, []byte(version+"\n"), 0o600); err != nil {
		return fmt.Errorf("write update cleanup marker: %w", err)
	}
	if err := os.Remove(markerPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace update cleanup marker: %w", err)
	}
	if err := os.Rename(temporaryMarker, markerPath); err != nil {
		return fmt.Errorf("finish update cleanup marker: %w", err)
	}

	s.mu.Lock()
	s.latest.info.Downloaded = false
	s.mu.Unlock()
	s.cleanupDone = true
	return nil
}

func (s *Service) getJSON(ctx context.Context, rawURL string, target interface{}) error {
	data, err := s.getBytes(ctx, rawURL)
	if err != nil {
		return err
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if err := json.Unmarshal(data, target); err != nil {
		return err
	}
	return nil
}

func (s *Service) getBytes(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	setRequestHeaders(req)
	response, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxMetadataBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxMetadataBytes {
		return nil, errors.New("GitHub metadata response is too large")
	}
	return data, nil
}

func (s *Service) downloadPath(version, installer string) (string, error) {
	installer = filepath.Base(strings.TrimSpace(installer))
	if installer == "." || installer == "" || !strings.EqualFold(filepath.Ext(installer), ".exe") {
		return "", errors.New("release manifest contains an invalid installer filename")
	}
	version = normalizeVersion(version)
	if _, err := parseVersion(version); err != nil {
		return "", err
	}
	return filepath.Join(s.cacheRoot, version, installer), nil
}

func (s *Service) validateCachedInstallerState(state releaseState) error {
	if err := s.verifyReleaseState(state); err != nil {
		return err
	}
	path := state.downloadPath
	absoluteRoot, err := filepath.Abs(s.cacheRoot)
	if err != nil {
		return err
	}
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(absoluteRoot, absolutePath)
	if err != nil || relative == "." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || relative == ".." {
		return errors.New("downloaded installer is outside the LiveFlow Studio update directory")
	}
	if !strings.EqualFold(filepath.Ext(absolutePath), ".exe") {
		return errors.New("downloaded update is not a Windows installer")
	}
	stat, err := os.Stat(absolutePath)
	if err != nil || !stat.Mode().IsRegular() {
		return errors.New("downloaded installer is not a regular file")
	}
	if stat.Size() != state.installerSize {
		return errors.New("downloaded installer failed signed size verification")
	}
	if !fileMatchesSHA256(absolutePath, state.sha256) {
		return errors.New("downloaded installer failed checksum verification")
	}
	return nil
}

func (s *Service) verifyReleaseState(state releaseState) error {
	if !state.verified || len(state.manifestBytes) == 0 || len(state.signatureEnvelope) == 0 {
		return errors.New("update metadata has not passed signature verification")
	}
	if err := releaseauth.Verify(state.manifestBytes, state.signatureEnvelope, s.keys); err != nil {
		return fmt.Errorf("verify cached release manifest signature: %w", err)
	}
	manifest, err := parseManifestStrict(state.manifestBytes)
	if err != nil {
		return err
	}
	if sha256Hex(state.manifestBytes) != state.manifestDigest || !manifestsEqual(manifest, state.manifest) ||
		manifest.SHA256 != state.sha256 || manifest.InstallerSize != state.installerSize || manifest.Installer != state.info.InstallerName {
		return errors.New("verified update metadata changed unexpectedly")
	}
	if err := s.verifyTrustStateExact(manifest, state.manifestDigest); err != nil {
		return err
	}
	return nil
}

func (s *Service) storeState(state releaseState) {
	s.mu.Lock()
	s.latest = state
	s.mu.Unlock()
}

func findUniqueAsset(assets []githubAsset, name string) (githubAsset, error) {
	var found githubAsset
	count := 0
	for _, asset := range assets {
		if asset.Name == name {
			found = asset
			count++
		}
	}
	if count == 0 {
		return githubAsset{}, fmt.Errorf("%s is missing from the latest release", name)
	}
	if count != 1 {
		return githubAsset{}, fmt.Errorf("latest release contains duplicate %s assets", name)
	}
	return found, nil
}

func validateManifest(manifest releaseManifest, expectedVersion string) error {
	if manifest.SchemaVersion != manifestSchema {
		return errors.New("release manifest schema is not supported")
	}
	if manifest.Product != "LiveFlow Studio" {
		return errors.New("release manifest is for a different product")
	}
	if normalizeVersion(manifest.Version) != expectedVersion {
		return errors.New("release manifest version does not match the GitHub release")
	}
	if manifest.Version != expectedVersion || manifest.Channel != "stable" || manifest.Sequence == 0 {
		return errors.New("release manifest has an invalid stable channel, version, or sequence")
	}
	expectedSequence, err := sequenceForVersion(manifest.Version)
	if err != nil || manifest.Sequence != expectedSequence {
		return errors.New("release manifest sequence does not match its semantic version")
	}
	if !strings.EqualFold(manifest.Platform, "windows") || !strings.EqualFold(manifest.Architecture, "amd64") {
		return errors.New("release manifest does not contain a Windows x64 installer")
	}
	if filepath.Base(manifest.Installer) != manifest.Installer || !strings.EqualFold(filepath.Ext(manifest.Installer), ".exe") {
		return errors.New("release manifest contains an invalid installer filename")
	}
	expectedInstaller := "LiveFlowStudio-Setup-" + expectedVersion + "-x64.exe"
	if manifest.Installer != expectedInstaller {
		return errors.New("release manifest installer name does not match the release version")
	}
	if manifest.InstallerSize <= 0 || manifest.InstallerSize > maxInstallerBytes {
		return errors.New("release manifest contains an invalid installer size")
	}
	if len(manifest.SHA256) != sha256.Size*2 {
		return errors.New("release manifest contains an invalid SHA-256 checksum")
	}
	if _, err := hex.DecodeString(manifest.SHA256); err != nil {
		return errors.New("release manifest contains an invalid SHA-256 checksum")
	}
	if manifest.SHA256 != strings.ToLower(manifest.SHA256) {
		return errors.New("release manifest SHA-256 must be lowercase")
	}
	expectedPortable := "LiveFlowStudio-" + expectedVersion + "-windows-x64.zip"
	if manifest.Portable != expectedPortable || filepath.Base(manifest.Portable) != manifest.Portable {
		return errors.New("release manifest portable name does not match the release version")
	}
	if manifest.PortableSize <= 0 || manifest.PortableSize > maxInstallerBytes {
		return errors.New("release manifest contains an invalid portable size")
	}
	if len(manifest.PortableSHA256) != sha256.Size*2 {
		return errors.New("release manifest contains an invalid portable SHA-256 checksum")
	}
	if _, err := hex.DecodeString(manifest.PortableSHA256); err != nil || manifest.PortableSHA256 != strings.ToLower(manifest.PortableSHA256) {
		return errors.New("release manifest contains an invalid portable SHA-256 checksum")
	}
	if manifest.AuthenticodeSigned == nil {
		return errors.New("release manifest is missing authenticodeSigned")
	}
	builtAt, err := time.Parse(time.RFC3339, manifest.BuiltAtUTC)
	_, offset := builtAt.Zone()
	if err != nil || offset != 0 {
		return errors.New("release manifest builtAtUtc must use RFC3339 UTC time")
	}
	return nil
}

func parseManifestStrict(data []byte) (releaseManifest, error) {
	var manifest releaseManifest
	if err := releaseauth.ValidateJSON(data); err != nil {
		return manifest, fmt.Errorf("parse signed release manifest: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("parse signed release manifest: %w", err)
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return manifest, errors.New("signed release manifest contains trailing JSON data")
		}
		return manifest, fmt.Errorf("parse signed release manifest: %w", err)
	}
	return manifest, nil
}

func manifestsEqual(left, right releaseManifest) bool {
	if left.AuthenticodeSigned == nil || right.AuthenticodeSigned == nil {
		return left.AuthenticodeSigned == nil && right.AuthenticodeSigned == nil
	}
	return left.SchemaVersion == right.SchemaVersion && left.Product == right.Product && left.Channel == right.Channel &&
		left.Version == right.Version && left.Sequence == right.Sequence && left.Platform == right.Platform &&
		left.Architecture == right.Architecture && left.Installer == right.Installer && left.InstallerSize == right.InstallerSize &&
		left.SHA256 == right.SHA256 && left.Portable == right.Portable && left.PortableSize == right.PortableSize &&
		left.PortableSHA256 == right.PortableSHA256 && *left.AuthenticodeSigned == *right.AuthenticodeSigned && left.BuiltAtUTC == right.BuiltAtUTC
}

func (s *Service) acceptTrustState(manifest releaseManifest, digest string) error {
	s.trustMu.Lock()
	defer s.trustMu.Unlock()

	candidate := persistedTrustState{SchemaVersion: trustStateSchema, Sequence: manifest.Sequence, Version: manifest.Version, ManifestSHA256: digest}
	current, err := s.loadTrustState()
	if errors.Is(err, os.ErrNotExist) {
		return s.writeTrustState(candidate)
	}
	if err != nil {
		return err
	}
	if candidate.Sequence < current.Sequence {
		return errors.New("signed update sequence is older than the trusted high-water mark")
	}
	versionComparison, err := compareVersions(candidate.Version, current.Version)
	if err != nil {
		return fmt.Errorf("compare update trust versions: %w", err)
	}
	if candidate.Sequence == current.Sequence {
		if candidate.Version != current.Version || candidate.ManifestSHA256 != current.ManifestSHA256 {
			return errors.New("signed update conflicts with the trusted high-water mark")
		}
		return nil
	}
	if versionComparison <= 0 {
		return errors.New("signed update version did not advance with its sequence")
	}
	return s.writeTrustState(candidate)
}

func (s *Service) verifyTrustStateExact(manifest releaseManifest, digest string) error {
	s.trustMu.Lock()
	defer s.trustMu.Unlock()
	current, err := s.loadTrustState()
	if err != nil {
		return fmt.Errorf("read update trust high-water mark: %w", err)
	}
	if current.Sequence != manifest.Sequence || current.Version != manifest.Version || current.ManifestSHA256 != digest {
		return errors.New("verified update does not match the trusted high-water mark")
	}
	return nil
}

func (s *Service) loadTrustState() (persistedTrustState, error) {
	var state persistedTrustState
	data, err := os.ReadFile(s.trustStatePath)
	if err != nil {
		return state, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&state); err != nil {
		return state, fmt.Errorf("parse update trust high-water mark: %w", err)
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return state, errors.New("update trust high-water mark contains trailing data")
	}
	if state.SchemaVersion != trustStateSchema || state.Sequence == 0 || len(state.ManifestSHA256) != sha256.Size*2 {
		return state, errors.New("update trust high-water mark is invalid")
	}
	if _, err := parseVersion(state.Version); err != nil {
		return state, errors.New("update trust high-water mark contains an invalid version")
	}
	if _, err := hex.DecodeString(state.ManifestSHA256); err != nil || state.ManifestSHA256 != strings.ToLower(state.ManifestSHA256) {
		return state, errors.New("update trust high-water mark contains an invalid digest")
	}
	return state, nil
}

func (s *Service) writeTrustState(state persistedTrustState) error {
	if err := os.MkdirAll(filepath.Dir(s.trustStatePath), 0o700); err != nil {
		return fmt.Errorf("create update trust directory: %w", err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	temporaryPath := s.trustStatePath + ".tmp"
	_ = os.Remove(temporaryPath)
	defer os.Remove(temporaryPath)
	if err := os.WriteFile(temporaryPath, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write update trust high-water mark: %w", err)
	}
	if err := replaceFileAtomically(temporaryPath, s.trustStatePath); err != nil {
		return fmt.Errorf("finish update trust high-water mark: %w", err)
	}
	return nil
}

func validateReleaseAssetURL(rawURL, tag, assetName string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), "github.com") {
		return errors.New("asset is not hosted by GitHub over HTTPS")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("release asset URL contains unexpected components")
	}
	expectedPath := releaseDownloadPath + url.PathEscape(tag) + "/" + url.PathEscape(assetName)
	if parsed.EscapedPath() != expectedPath {
		return errors.New("asset is not from the official LiveFlow Studio release repository")
	}
	return nil
}

func allowedDownloadHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "github.com" || host == "objects.githubusercontent.com" || host == "release-assets.githubusercontent.com"
}

func setRequestHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "LiveFlow-Studio-Updater")
}

func normalizeVersion(version string) string {
	return strings.TrimPrefix(strings.TrimSpace(version), "v")
}

func compareVersions(left, right string) (int, error) {
	leftParts, err := parseVersion(left)
	if err != nil {
		return 0, fmt.Errorf("invalid latest version %q: %w", left, err)
	}
	rightParts, err := parseVersion(right)
	if err != nil {
		return 0, fmt.Errorf("invalid current version %q: %w", right, err)
	}
	for index := range leftParts {
		if leftParts[index] > rightParts[index] {
			return 1, nil
		}
		if leftParts[index] < rightParts[index] {
			return -1, nil
		}
	}
	return 0, nil
}

func parseVersion(version string) ([3]int, error) {
	var parsed [3]int
	version = normalizeVersion(version)
	if strings.ContainsAny(version, "+-") {
		return parsed, errors.New("pre-release and build metadata are not supported")
	}
	parts := strings.Split(version, ".")
	if len(parts) != len(parsed) {
		return parsed, errors.New("version must use major.minor.patch")
	}
	for index, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return parsed, errors.New("version contains a non-numeric component")
		}
		parsed[index] = value
	}
	return parsed, nil
}

func sequenceForVersion(version string) (uint64, error) {
	parts, err := parseVersion(version)
	if err != nil {
		return 0, err
	}
	for _, part := range parts {
		if part > 999 {
			return 0, errors.New("version components must not exceed 999")
		}
	}
	sequence := uint64(parts[0])*1_000_000 + uint64(parts[1])*1_000 + uint64(parts[2])
	if sequence == 0 {
		return 0, errors.New("version must be greater than 0.0.0")
	}
	return sequence, nil
}

func fileMatchesSHA256(path, expected string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return false
	}
	return strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected)
}

func sha256Hex(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func cloneKeys(keys map[string]ed25519.PublicKey) map[string]ed25519.PublicKey {
	cloned := make(map[string]ed25519.PublicKey, len(keys))
	for keyID, publicKey := range keys {
		cloned[keyID] = append(ed25519.PublicKey(nil), publicKey...)
	}
	return cloned
}
