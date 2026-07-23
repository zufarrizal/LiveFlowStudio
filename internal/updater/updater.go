package updater

import (
	"bytes"
	"context"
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
)

const (
	defaultAPIURL       = "https://api.github.com/repos/zufarrizal/LiveFlowStudio-Releases/releases/latest"
	releaseDownloadPath = "/zufarrizal/LiveFlowStudio-Releases/releases/download/"
	maxMetadataBytes    = 2 << 20
	maxInstallerBytes   = 512 << 20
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
	info         Info
	installerURL string
	sha256       string
	downloadPath string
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
	Product      string `json:"product"`
	Version      string `json:"version"`
	Platform     string `json:"platform"`
	Architecture string `json:"architecture"`
	Installer    string `json:"installer"`
	SHA256       string `json:"sha256"`
}

type Service struct {
	mu             sync.Mutex
	cleanupMu      sync.Mutex
	cleanupDone    bool
	currentVersion string
	apiURL         string
	client         *http.Client
	cacheRoot      string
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

	manifestAsset, ok := findAsset(release.Assets, "release-manifest.json")
	if !ok {
		return Info{}, errors.New("release-manifest.json is missing from the latest release")
	}
	if err := validateReleaseAssetURL(manifestAsset.BrowserDownloadURL); err != nil {
		return Info{}, fmt.Errorf("invalid manifest download URL: %w", err)
	}

	var manifest releaseManifest
	if err := s.getJSON(checkCtx, manifestAsset.BrowserDownloadURL, &manifest); err != nil {
		return Info{}, fmt.Errorf("download release manifest: %w", err)
	}
	if err := validateManifest(manifest, latestVersion); err != nil {
		return Info{}, err
	}
	installerAsset, ok := findAsset(release.Assets, manifest.Installer)
	if !ok {
		return Info{}, fmt.Errorf("installer %q is missing from the latest release", manifest.Installer)
	}
	if err := validateReleaseAssetURL(installerAsset.BrowserDownloadURL); err != nil {
		return Info{}, fmt.Errorf("invalid installer download URL: %w", err)
	}

	downloadPath, err := s.downloadPath(latestVersion, manifest.Installer)
	if err != nil {
		return Info{}, err
	}
	info.InstallerName = manifest.Installer
	if fileMatchesSHA256(downloadPath, manifest.SHA256) {
		info.Downloaded = true
	}
	state := releaseState{
		info:         info,
		installerURL: installerAsset.BrowserDownloadURL,
		sha256:       strings.ToLower(manifest.SHA256),
		downloadPath: downloadPath,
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
	if fileMatchesSHA256(state.downloadPath, state.sha256) {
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
	if response.ContentLength > maxInstallerBytes {
		return Info{}, errors.New("installer is larger than the allowed update size")
	}

	file, err := os.OpenFile(temporaryPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Info{}, fmt.Errorf("create temporary installer: %w", err)
	}
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, maxInstallerBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		return Info{}, fmt.Errorf("save installer: %w", copyErr)
	}
	if closeErr != nil {
		return Info{}, fmt.Errorf("close installer: %w", closeErr)
	}
	if written > maxInstallerBytes {
		return Info{}, errors.New("installer is larger than the allowed update size")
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
	if err := s.validateCachedInstaller(state.downloadPath, state.sha256); err != nil {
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	setRequestHeaders(req)
	response, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxMetadataBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxMetadataBytes {
		return errors.New("GitHub metadata response is too large")
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if err := json.Unmarshal(data, target); err != nil {
		return err
	}
	return nil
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

func (s *Service) validateCachedInstaller(path, expectedSHA256 string) error {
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
	if !fileMatchesSHA256(absolutePath, expectedSHA256) {
		return errors.New("downloaded installer failed checksum verification")
	}
	return nil
}

func (s *Service) storeState(state releaseState) {
	s.mu.Lock()
	s.latest = state
	s.mu.Unlock()
}

func findAsset(assets []githubAsset, name string) (githubAsset, bool) {
	for _, asset := range assets {
		if asset.Name == name {
			return asset, true
		}
	}
	return githubAsset{}, false
}

func validateManifest(manifest releaseManifest, expectedVersion string) error {
	if manifest.Product != "LiveFlow Studio" {
		return errors.New("release manifest is for a different product")
	}
	if normalizeVersion(manifest.Version) != expectedVersion {
		return errors.New("release manifest version does not match the GitHub release")
	}
	if !strings.EqualFold(manifest.Platform, "windows") || !strings.EqualFold(manifest.Architecture, "amd64") {
		return errors.New("release manifest does not contain a Windows x64 installer")
	}
	if filepath.Base(manifest.Installer) != manifest.Installer || !strings.EqualFold(filepath.Ext(manifest.Installer), ".exe") {
		return errors.New("release manifest contains an invalid installer filename")
	}
	if len(manifest.SHA256) != sha256.Size*2 {
		return errors.New("release manifest contains an invalid SHA-256 checksum")
	}
	if _, err := hex.DecodeString(manifest.SHA256); err != nil {
		return errors.New("release manifest contains an invalid SHA-256 checksum")
	}
	return nil
}

func validateReleaseAssetURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), "github.com") {
		return errors.New("asset is not hosted by GitHub over HTTPS")
	}
	if !strings.HasPrefix(parsed.EscapedPath(), releaseDownloadPath) {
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
