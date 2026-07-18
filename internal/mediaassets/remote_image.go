package mediaassets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxRemoteImageSize int64 = 10 << 20

var remoteImageExtensions = []string{".png", ".jpg", ".gif", ".webp"}

// CacheRemoteImage downloads an HTTP image once and returns its deterministic
// local asset name. The key should be stable even when TikTok rotates CDN URLs.
func CacheRemoteImage(ctx context.Context, sourceURL, key, destinationDirectory string) (string, error) {
	sourceURL = strings.TrimSpace(sourceURL)
	key = strings.TrimSpace(key)
	if sourceURL == "" || key == "" {
		return "", errors.New("remote image URL and cache key are required")
	}
	parsed, err := url.Parse(sourceURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("remote image URL must use HTTP or HTTPS")
	}
	if err := os.MkdirAll(destinationDirectory, 0o700); err != nil {
		return "", fmt.Errorf("create remote image directory: %w", err)
	}

	hash := sha256.Sum256([]byte(key))
	baseName := hex.EncodeToString(hash[:])
	for _, extension := range remoteImageExtensions {
		assetName := baseName + extension
		if info, statErr := os.Stat(filepath.Join(destinationDirectory, assetName)); statErr == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return assetName, nil
		}
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return "", fmt.Errorf("create remote image request: %w", err)
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 LiveFlowStudio/1.0")
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("download remote image: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("download remote image: HTTP %d", response.StatusCode)
	}
	if response.ContentLength > maxRemoteImageSize {
		return "", errors.New("remote image is larger than 10 MB")
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxRemoteImageSize+1))
	if err != nil {
		return "", fmt.Errorf("read remote image: %w", err)
	}
	if len(data) == 0 {
		return "", errors.New("remote image is empty")
	}
	if int64(len(data)) > maxRemoteImageSize {
		return "", errors.New("remote image is larger than 10 MB")
	}
	extension, err := remoteImageExtension(response.Header.Get("Content-Type"), data)
	if err != nil {
		return "", err
	}
	assetName := baseName + extension
	destination := filepath.Join(destinationDirectory, assetName)
	temporary, err := os.CreateTemp(destinationDirectory, ".remote-image-*")
	if err != nil {
		return "", fmt.Errorf("create local remote image: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return "", fmt.Errorf("secure local remote image: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return "", fmt.Errorf("save local remote image: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", fmt.Errorf("close local remote image: %w", err)
	}
	if err := os.Rename(temporaryPath, destination); err != nil {
		if info, statErr := os.Stat(destination); statErr == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return assetName, nil
		}
		return "", fmt.Errorf("finish local remote image: %w", err)
	}
	return assetName, nil
}

func remoteImageExtension(contentType string, data []byte) (string, error) {
	contentType, _, _ = mime.ParseMediaType(contentType)
	detected := http.DetectContentType(data)
	if detected != "application/octet-stream" {
		contentType = detected
	}
	switch strings.ToLower(contentType) {
	case "image/png":
		return ".png", nil
	case "image/jpeg":
		return ".jpg", nil
	case "image/gif":
		return ".gif", nil
	case "image/webp":
		return ".webp", nil
	default:
		return "", fmt.Errorf("unsupported remote image type %q", contentType)
	}
}
