package mediaassets

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxPictureSize = 25 << 20

func CopyPicture(sourcePath, destinationDirectory string) (string, string, error) {
	sourcePath = filepath.Clean(strings.TrimSpace(sourcePath))
	if sourcePath == "." || sourcePath == "" {
		return "", "", errors.New("picture file is required")
	}
	ext := strings.ToLower(filepath.Ext(sourcePath))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
	default:
		return "", "", errors.New("picture must be PNG, JPG, GIF, or WebP")
	}
	info, err := os.Stat(sourcePath)
	if err != nil {
		return "", "", fmt.Errorf("open picture: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", "", errors.New("picture path is not a file")
	}
	if info.Size() <= 0 {
		return "", "", errors.New("picture file is empty")
	}
	if info.Size() > maxPictureSize {
		return "", "", errors.New("picture file is larger than 25 MB")
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return "", "", fmt.Errorf("read picture: %w", err)
	}
	hash := sha256.Sum256(data)
	assetName := hex.EncodeToString(hash[:]) + ext
	if err := os.MkdirAll(destinationDirectory, 0o700); err != nil {
		return "", "", fmt.Errorf("create picture directory: %w", err)
	}
	destination := filepath.Join(destinationDirectory, assetName)
	if existing, err := os.Stat(destination); err == nil && existing.Mode().IsRegular() && existing.Size() == int64(len(data)) {
		return assetName, filepath.Base(sourcePath), nil
	}
	temporary, err := os.CreateTemp(destinationDirectory, ".picture-*")
	if err != nil {
		return "", "", fmt.Errorf("create local picture: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return "", "", fmt.Errorf("save local picture: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", "", fmt.Errorf("close local picture: %w", err)
	}
	if err := os.Rename(temporaryPath, destination); err != nil {
		return "", "", fmt.Errorf("finish local picture: %w", err)
	}
	return assetName, filepath.Base(sourcePath), nil
}
