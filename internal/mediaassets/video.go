package mediaassets

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxVideoSize int64 = 2 << 30

func CopyVideo(sourcePath, destinationDirectory string) (string, string, error) {
	sourcePath = filepath.Clean(strings.TrimSpace(sourcePath))
	if sourcePath == "." || sourcePath == "" {
		return "", "", errors.New("video file is required")
	}
	ext := strings.ToLower(filepath.Ext(sourcePath))
	switch ext {
	case ".mp4", ".webm", ".ogv", ".m4v":
	default:
		return "", "", errors.New("video must be MP4, WebM, OGV, or M4V")
	}
	info, err := os.Stat(sourcePath)
	if err != nil {
		return "", "", fmt.Errorf("open video: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", "", errors.New("video path is not a file")
	}
	if info.Size() <= 0 {
		return "", "", errors.New("video file is empty")
	}
	if info.Size() > maxVideoSize {
		return "", "", errors.New("video file is larger than 2 GB")
	}
	if err := os.MkdirAll(destinationDirectory, 0o700); err != nil {
		return "", "", fmt.Errorf("create video directory: %w", err)
	}

	source, err := os.Open(sourcePath)
	if err != nil {
		return "", "", fmt.Errorf("read video: %w", err)
	}
	defer source.Close()
	temporary, err := os.CreateTemp(destinationDirectory, ".video-*")
	if err != nil {
		return "", "", fmt.Errorf("create local video: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(temporary, hash), source)
	closeErr := temporary.Close()
	if copyErr != nil {
		return "", "", fmt.Errorf("save local video: %w", copyErr)
	}
	if closeErr != nil {
		return "", "", fmt.Errorf("close local video: %w", closeErr)
	}
	if written != info.Size() {
		return "", "", errors.New("local video copy is incomplete")
	}

	assetName := hex.EncodeToString(hash.Sum(nil)) + ext
	destination := filepath.Join(destinationDirectory, assetName)
	if existing, statErr := os.Stat(destination); statErr == nil && existing.Mode().IsRegular() && existing.Size() == written {
		return assetName, filepath.Base(sourcePath), nil
	}
	if err := os.Rename(temporaryPath, destination); err != nil {
		return "", "", fmt.Errorf("finish local video: %w", err)
	}
	return assetName, filepath.Base(sourcePath), nil
}
