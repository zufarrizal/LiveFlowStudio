package soundlibrary

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
)

const (
	officialBaseURL = "https://www.myinstants.com"
	maxDownloadSize = 12 << 20
)

var soundButtonPattern = regexp.MustCompile(`(?is)<button\s+class="small-button"\s+onclick="play\('([^']+)'[^\"]*\)"\s+title="Play\s+([^\"]+?)\s+sound"`)

type Client struct {
	baseURL *url.URL
	http    *http.Client
}

func New() *Client {
	base, _ := url.Parse(officialBaseURL)
	return &Client{baseURL: base, http: &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if req.URL.Scheme != base.Scheme || !strings.EqualFold(req.URL.Hostname(), base.Hostname()) || req.URL.Port() != base.Port() {
				return errors.New("MyInstants redirected to an untrusted domain")
			}
			return nil
		},
	}}
}

func (c *Client) Search(ctx context.Context, query string) ([]domain.SoundLibraryItem, error) {
	query = strings.TrimSpace(query)
	if query != "" && len([]rune(query)) < 2 {
		return []domain.SoundLibraryItem{}, nil
	}
	endpoint := c.baseURL.ResolveReference(&url.URL{Path: "/"})
	if query != "" {
		endpoint = c.baseURL.ResolveReference(&url.URL{Path: "/en/search/"})
		values := endpoint.Query()
		values.Set("name", query)
		endpoint.RawQuery = values.Encode()
	}

	body, pageURL, status, err := c.fetchPage(ctx, endpoint)
	if err != nil {
		return nil, fmt.Errorf("search MyInstants: %w", err)
	}
	if status == http.StatusNotFound && query != "" {
		return []domain.SoundLibraryItem{}, nil
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("search MyInstants is temporarily unavailable (HTTP %d)", status)
	}
	matches := soundButtonPattern.FindAllStringSubmatch(string(body), 100)
	items := make([]domain.SoundLibraryItem, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))
	for _, match := range matches {
		if len(match) < 3 {
			continue
		}
		audioURL, err := c.resolveAudioURL(html.UnescapeString(match[1]))
		if err != nil {
			continue
		}
		if _, ok := seen[audioURL]; ok {
			continue
		}
		seen[audioURL] = struct{}{}
		name := strings.TrimSpace(html.UnescapeString(match[2]))
		hash := sha256.Sum256([]byte(audioURL))
		items = append(items, domain.SoundLibraryItem{
			ID:       hex.EncodeToString(hash[:8]),
			Name:     name,
			AudioURL: audioURL,
			PageURL:  pageURL,
		})
	}
	return items, nil
}

func (c *Client) PreviewDataURL(ctx context.Context, rawURL string) (string, error) {
	data, contentType, err := c.fetchAudio(ctx, rawURL)
	if err != nil {
		return "", fmt.Errorf("load sound preview: %w", err)
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func (c *Client) Download(ctx context.Context, rawURL, directory string) (string, error) {
	audioURL, err := c.resolveAudioURL(rawURL)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(path.Ext(audioURL))
	switch ext {
	case ".mp3", ".wav", ".ogg", ".m4a":
	default:
		return "", errors.New("unsupported MyInstants audio format")
	}
	hash := sha256.Sum256([]byte(audioURL))
	assetName := hex.EncodeToString(hash[:]) + ext
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("create local audio directory: %w", err)
	}
	destination := filepath.Join(directory, assetName)
	if info, err := os.Stat(destination); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		return assetName, nil
	}

	data, _, err := c.fetchAudio(ctx, audioURL)
	if err != nil {
		return "", fmt.Errorf("download MyInstants audio: %w", err)
	}

	temp, err := os.CreateTemp(directory, ".audio-*")
	if err != nil {
		return "", fmt.Errorf("create local audio file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	written, copyErr := temp.Write(data)
	closeErr := temp.Close()
	if copyErr != nil {
		return "", fmt.Errorf("save local audio: %w", copyErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("close local audio: %w", closeErr)
	}
	if written > maxDownloadSize {
		return "", errors.New("MyInstants audio is larger than 12 MB")
	}
	if written == 0 {
		return "", errors.New("MyInstants returned an empty audio file")
	}
	if err := os.Rename(tempName, destination); err != nil {
		return "", fmt.Errorf("finish local audio download: %w", err)
	}
	return assetName, nil
}

func (c *Client) ValidateAudioURL(rawURL string) error {
	_, err := c.resolveAudioURL(rawURL)
	return err
}

func (c *Client) fetchPage(ctx context.Context, endpoint *url.URL) ([]byte, string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, "", 0, err
	}
	setRequestHeaders(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", resp.StatusCode, err
	}
	return body, resp.Request.URL.String(), resp.StatusCode, nil
}

func (c *Client) fetchAudio(ctx context.Context, rawURL string) ([]byte, string, error) {
	audioURL, err := c.resolveAudioURL(rawURL)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, audioURL, nil)
	if err != nil {
		return nil, "", err
	}
	setRequestHeaders(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxDownloadSize {
		return nil, "", errors.New("MyInstants audio is larger than 12 MB")
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = "audio/mpeg"
	}
	if !strings.HasPrefix(contentType, "audio/") {
		return nil, "", fmt.Errorf("MyInstants returned non-audio content type %q", contentType)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadSize+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxDownloadSize {
		return nil, "", errors.New("MyInstants audio is larger than 12 MB")
	}
	if len(data) == 0 {
		return nil, "", errors.New("MyInstants returned an empty audio file")
	}
	return data, contentType, nil
}

func setRequestHeaders(req *http.Request) {
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/138 Safari/537.36 LiveFlowStudio/1.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,audio/*;q=0.8,*/*;q=0.7")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
}

func (c *Client) resolveAudioURL(rawURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", errors.New("invalid MyInstants audio URL")
	}
	resolved := c.baseURL.ResolveReference(parsed)
	if resolved.Scheme != c.baseURL.Scheme || !strings.EqualFold(resolved.Hostname(), c.baseURL.Hostname()) || resolved.Port() != c.baseURL.Port() {
		return "", errors.New("audio URL must use the official MyInstants domain")
	}
	if !strings.HasPrefix(path.Clean(resolved.Path), "/media/sounds/") {
		return "", errors.New("audio URL must point to MyInstants media")
	}
	resolved.RawQuery = ""
	resolved.Fragment = ""
	return resolved.String(), nil
}
