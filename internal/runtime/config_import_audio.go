package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"LiveFlowStudio/internal/domain"
)

const (
	maxImportedAudioSize     = 12 << 20
	maxImportAudioDownloads  = 100
	maxImportAudioTotalBytes = 256 << 20
)

type importedAudioReference struct {
	actionIndex int
	actionName  string
}

type importAudioPlan struct {
	missingBySource   map[string][]importedAudioReference
	availableBySource map[string]string
	expectedBySource  map[string]string
	reusedAssets      map[string]struct{}
}

type importAudioRecovery struct {
	stagingDir string
	assets     map[string]string
	checksums  map[string]string
	downloaded int
	reused     int
}

type installedAudioChange struct {
	destination string
	backup      string
}

func (s *Service) inspectImportedAudio(archive *domain.ConfigArchive) (*importAudioPlan, error) {
	plan := &importAudioPlan{
		missingBySource:   make(map[string][]importedAudioReference),
		availableBySource: make(map[string]string),
		expectedBySource:  make(map[string]string),
		reusedAssets:      make(map[string]struct{}),
	}
	for actionIndex := range archive.Actions {
		action := &archive.Actions[actionIndex]
		if !actionHasEffect(*action, domain.EffectAudio) {
			continue
		}
		if action.EffectSettings == nil {
			return plan, fmt.Errorf("audio for action %q cannot be restored: MyInstants source URL is missing", action.Name)
		}
		sourceURL := strings.TrimSpace(settingText(action.EffectSettings, "audioSourceURL"))
		asset := strings.TrimSpace(settingText(action.EffectSettings, "audioAsset"))
		expectedChecksum, err := normalizeAudioChecksum(settingText(action.EffectSettings, "audioSHA256"))
		if err != nil {
			return plan, fmt.Errorf("audio for action %q cannot be restored: %w", action.Name, err)
		}
		if sourceURL != "" {
			if err := s.soundLibrary.ValidateAudioURL(sourceURL); err != nil {
				return plan, fmt.Errorf("audio for action %q cannot be restored: %w", action.Name, err)
			}
			if existing := plan.expectedBySource[sourceURL]; existing != "" && expectedChecksum != "" && existing != expectedChecksum {
				return plan, fmt.Errorf("audio for action %q cannot be restored: conflicting checksums for the same MyInstants source", action.Name)
			}
			if expectedChecksum != "" {
				plan.expectedBySource[sourceURL] = expectedChecksum
			}
		}

		actualChecksum := ""
		if usableImportedAudioAsset(s.audioDirectory, asset) {
			actualChecksum, err = audioFileSHA256(filepath.Join(s.audioDirectory, asset))
			if err != nil {
				return plan, fmt.Errorf("inspect audio for action %q: %w", action.Name, err)
			}
		}
		if actualChecksum != "" && (expectedChecksum == "" || actualChecksum == expectedChecksum) {
			action.EffectSettings["audioSHA256"] = actualChecksum
			plan.reusedAssets[asset] = struct{}{}
			if sourceURL != "" {
				plan.availableBySource[sourceURL] = asset
				if plan.expectedBySource[sourceURL] == "" {
					plan.expectedBySource[sourceURL] = actualChecksum
				}
			}
			continue
		}
		if sourceURL == "" {
			if actualChecksum != "" {
				return plan, fmt.Errorf("audio for action %q cannot be restored: local audio checksum does not match the configuration", action.Name)
			}
			return plan, fmt.Errorf("audio for action %q cannot be restored: MyInstants source URL is missing", action.Name)
		}
		plan.missingBySource[sourceURL] = append(plan.missingBySource[sourceURL], importedAudioReference{actionIndex: actionIndex, actionName: action.Name})
	}

	for sourceURL, references := range plan.missingBySource {
		asset := plan.availableBySource[sourceURL]
		if asset == "" {
			continue
		}
		checksum, err := audioFileSHA256(filepath.Join(s.audioDirectory, asset))
		if err != nil {
			return plan, err
		}
		for _, reference := range references {
			archive.Actions[reference.actionIndex].EffectSettings["audioAsset"] = asset
			archive.Actions[reference.actionIndex].EffectSettings["audioSHA256"] = checksum
		}
		delete(plan.missingBySource, sourceURL)
	}
	if len(plan.missingBySource) > maxImportAudioDownloads {
		return plan, fmt.Errorf("configuration requires %d audio downloads; the limit is %d", len(plan.missingBySource), maxImportAudioDownloads)
	}
	return plan, nil
}

func (s *Service) stageImportedAudio(ctx context.Context, archive *domain.ConfigArchive, plan *importAudioPlan) (*importAudioRecovery, error) {
	recovery := &importAudioRecovery{assets: make(map[string]string), checksums: make(map[string]string), reused: len(plan.reusedAssets)}
	if len(plan.missingBySource) == 0 {
		s.publish("config.import.progress", domain.ImportProgress{Stage: "audio", Detail: "All imported audio is already available locally."})
		return recovery, nil
	}
	if err := os.MkdirAll(filepath.Dir(s.audioDirectory), 0o700); err != nil {
		return recovery, fmt.Errorf("prepare audio import: %w", err)
	}
	stagingDir, err := os.MkdirTemp(filepath.Dir(s.audioDirectory), ".audio-import-*")
	if err != nil {
		return recovery, fmt.Errorf("prepare temporary audio import: %w", err)
	}
	recovery.stagingDir = stagingDir

	sources := make([]string, 0, len(plan.missingBySource))
	for sourceURL := range plan.missingBySource {
		sources = append(sources, sourceURL)
	}
	sort.Strings(sources)
	var totalBytes int64
	for index, sourceURL := range sources {
		if err := ctx.Err(); err != nil {
			return recovery, err
		}
		references := plan.missingBySource[sourceURL]
		name := references[0].actionName
		s.publish("config.import.progress", domain.ImportProgress{Stage: "audio", Current: index, Total: len(sources), Detail: fmt.Sprintf("Downloading audio for %s...", name)})
		asset, downloadErr := s.soundLibrary.Download(ctx, sourceURL, stagingDir)
		if downloadErr != nil {
			return recovery, fmt.Errorf("download MyInstants audio for action %q: %w", name, downloadErr)
		}
		if asset != filepath.Base(asset) || !usableImportedAudioAsset(stagingDir, asset) {
			return recovery, fmt.Errorf("download MyInstants audio for action %q: downloaded file is invalid", name)
		}
		path := filepath.Join(stagingDir, asset)
		info, err := os.Lstat(path)
		if err != nil {
			return recovery, fmt.Errorf("inspect downloaded audio for action %q: %w", name, err)
		}
		totalBytes, err = addImportedAudioBytes(totalBytes, info.Size())
		if err != nil {
			return recovery, errors.New("imported audio is larger than the 256 MB total limit")
		}
		checksum, err := audioFileSHA256(path)
		if err != nil {
			return recovery, fmt.Errorf("verify downloaded audio for action %q: %w", name, err)
		}
		if expected := plan.expectedBySource[sourceURL]; expected != "" && checksum != expected {
			return recovery, fmt.Errorf("download MyInstants audio for action %q: checksum does not match the exported configuration", name)
		}
		recovery.assets[sourceURL] = asset
		recovery.checksums[sourceURL] = checksum
		for _, reference := range references {
			archive.Actions[reference.actionIndex].EffectSettings["audioAsset"] = asset
			archive.Actions[reference.actionIndex].EffectSettings["audioSHA256"] = checksum
		}
		s.publish("config.import.progress", domain.ImportProgress{Stage: "audio", Current: index + 1, Total: len(sources), Detail: fmt.Sprintf("Downloaded audio for %s.", name)})
	}
	recovery.downloaded = len(recovery.assets)
	return recovery, nil
}

func addImportedAudioBytes(current, next int64) (int64, error) {
	if current < 0 || next < 0 || next > maxImportAudioTotalBytes-current {
		return current, errors.New("imported audio exceeds the total size limit")
	}
	return current + next, nil
}

func (r *importAudioRecovery) install(audioDirectory string) ([]installedAudioChange, error) {
	if len(r.assets) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(audioDirectory, 0o700); err != nil {
		return nil, fmt.Errorf("create local audio directory: %w", err)
	}
	changes := make([]installedAudioChange, 0, len(r.assets))
	seen := make(map[string]struct{}, len(r.assets))
	for sourceURL, asset := range r.assets {
		if _, exists := seen[asset]; exists {
			continue
		}
		seen[asset] = struct{}{}
		destination := filepath.Join(audioDirectory, asset)
		if checksum, err := audioFileSHA256(destination); err == nil && checksum == r.checksums[sourceURL] {
			continue
		}
		change := installedAudioChange{destination: destination}
		if _, err := os.Lstat(destination); err == nil {
			backup, backupErr := reserveAudioBackupPath(audioDirectory)
			if backupErr != nil {
				rollbackImportedAudio(changes)
				return nil, backupErr
			}
			if err := os.Rename(destination, backup); err != nil {
				rollbackImportedAudio(changes)
				return nil, fmt.Errorf("stage existing audio %q for replacement: %w", asset, err)
			}
			change.backup = backup
		}
		if err := os.Rename(filepath.Join(r.stagingDir, asset), destination); err != nil {
			if change.backup != "" {
				_ = os.Rename(change.backup, destination)
			}
			rollbackImportedAudio(changes)
			return nil, fmt.Errorf("install imported audio %q: %w", asset, err)
		}
		changes = append(changes, change)
	}
	return changes, nil
}

func (r *importAudioRecovery) cleanup() {
	if r != nil && r.stagingDir != "" {
		_ = os.RemoveAll(r.stagingDir)
	}
}

func rollbackImportedAudio(changes []installedAudioChange) {
	for index := len(changes) - 1; index >= 0; index-- {
		change := changes[index]
		_ = os.Remove(change.destination)
		if change.backup != "" {
			_ = os.Rename(change.backup, change.destination)
		}
	}
}

func finalizeImportedAudio(changes []installedAudioChange) {
	for _, change := range changes {
		if change.backup != "" {
			_ = os.Remove(change.backup)
		}
	}
}

func reserveAudioBackupPath(directory string) (string, error) {
	file, err := os.CreateTemp(directory, ".audio-import-backup-*")
	if err != nil {
		return "", fmt.Errorf("reserve audio rollback file: %w", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	if err := os.Remove(path); err != nil {
		return "", err
	}
	return path, nil
}

func usableImportedAudioAsset(directory, asset string) bool {
	if asset == "" || asset != filepath.Base(asset) {
		return false
	}
	switch strings.ToLower(filepath.Ext(asset)) {
	case ".mp3", ".wav", ".ogg", ".m4a":
	default:
		return false
	}
	info, err := os.Lstat(filepath.Join(directory, asset))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= maxImportedAudioSize
}

func normalizeAudioChecksum(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "", nil
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		return "", errors.New("audio SHA-256 checksum is invalid")
	}
	return value, nil
}

func audioFileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
