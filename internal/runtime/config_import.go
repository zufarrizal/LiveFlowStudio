package runtime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
)

const maxImportConfigurationSize = 16 << 20

type preparedConfigImport struct {
	archive              domain.ConfigArchive
	audio                *importAudioPlan
	fileSHA256           string
	missingMedia         []string
	mediaActionsDisabled int
}

func readConfigArchive(path string) (domain.ConfigArchive, string, error) {
	var archive domain.ConfigArchive
	path = strings.TrimSpace(path)
	if path == "" {
		return archive, "", errors.New("configuration path is required")
	}
	file, err := os.Open(path)
	if err != nil {
		return archive, "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxImportConfigurationSize+1))
	if err != nil {
		return archive, "", fmt.Errorf("read configuration: %w", err)
	}
	if len(data) > maxImportConfigurationSize {
		return archive, "", errors.New("configuration file is larger than 16 MB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&archive); err != nil {
		return archive, "", fmt.Errorf("decode configuration: %w", err)
	}
	var trailing interface{}
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return archive, "", errors.New("configuration file contains trailing data")
	}
	sum := sha256.Sum256(data)
	return archive, hex.EncodeToString(sum[:]), nil
}

func (s *Service) prepareConfigImport(ctx context.Context, path string) (*preparedConfigImport, error) {
	archive, fingerprint, err := readConfigArchive(path)
	if err != nil {
		return nil, err
	}
	currentSetup, err := s.store.SetupSettings(ctx)
	if err != nil {
		return nil, err
	}
	archive.Setup.TikTokUsername = currentSetup.TikTokUsername
	archive.Setup.PublicOverlayURL = currentSetup.PublicOverlayURL
	clearIntegrationCredentials(&archive.Setup)
	archive.ActionsEnabled = false
	for index := range archive.Actions {
		if actionHasEffect(archive.Actions[index], domain.EffectKeystroke) || actionHasEffect(archive.Actions[index], domain.EffectMinecraft) {
			archive.Actions[index].Enabled = false
		}
	}
	missingMedia, disabled := s.prepareArchiveMediaForImport(&archive)
	if err := s.store.ValidateImportConfig(ctx, archive, runtimeCapabilities()); err != nil {
		return nil, err
	}
	if err := remapImportedArchiveIDs(&archive); err != nil {
		return nil, fmt.Errorf("prepare configuration import: %w", err)
	}
	audio, err := s.inspectImportedAudio(&archive)
	if err != nil {
		return nil, err
	}
	return &preparedConfigImport{
		archive: archive, audio: audio, fileSHA256: fingerprint,
		missingMedia: missingMedia, mediaActionsDisabled: disabled,
	}, nil
}

func (s *Service) PreviewSettingsImport(ctx context.Context, path string) (domain.ImportPreview, error) {
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	presetID, err := s.store.ActiveActionPresetID(ctx)
	if err != nil {
		return domain.ImportPreview{Path: path, FileName: filepath.Base(path)}, err
	}
	prepared, err := s.prepareConfigImport(ctx, path)
	if err != nil {
		return domain.ImportPreview{Path: path, FileName: filepath.Base(path)}, err
	}
	archive := prepared.archive
	return domain.ImportPreview{
		Path: path, FileName: filepath.Base(path), FileSHA256: prepared.fileSHA256,
		PresetID:      presetID,
		FormatVersion: archive.FormatVersion, AppVersion: archive.AppVersion,
		Actions: len(archive.Actions), EventRules: len(archive.EventRules), Timers: len(archive.Timers),
		AudioToDownload: len(prepared.audio.missingBySource), AudioReused: len(prepared.audio.reusedAssets),
		MediaActionsDisabled: prepared.mediaActionsDisabled, MissingMedia: prepared.missingMedia,
	}, nil
}

func (s *Service) createAutomaticImportBackup(ctx context.Context, appVersion string) (string, error) {
	directory := filepath.Join(filepath.Dir(s.store.Path()), "backups", "automatic")
	name := fmt.Sprintf("liveflow-before-import-%s.json", time.Now().UTC().Format("20060102-150405.000000000"))
	path, err := s.exportSettingsLocked(ctx, filepath.Join(directory, name), appVersion)
	if err != nil {
		return "", fmt.Errorf("create automatic backup: %w", err)
	}
	return path, nil
}

func (s *Service) reloadImportedRuntime(ctx context.Context, setup domain.SetupSettings) string {
	warnings := make([]string, 0)
	if err := s.refreshEngine(ctx); err != nil {
		warnings = append(warnings, "Actions: "+err.Error())
	}
	s.mu.Lock()
	s.setupUsername = setup.TikTokUsername
	realtime := s.cloudRealtime
	activeUsername := s.liveUsername
	s.mu.Unlock()
	if realtime != nil && activeUsername == "" {
		realtime.SetUsername(setup.TikTokUsername)
	}
	if err := s.timers.Reload(ctx); err != nil {
		warnings = append(warnings, "Timers: "+err.Error())
	}
	screens, err := s.store.ListOverlayScreens(ctx)
	if err != nil {
		warnings = append(warnings, "Overlay screens: "+err.Error())
	} else {
		for _, screen := range screens {
			if err := s.overlay.SetQueueLimit(screen.ID, screen.QueueLimit); err != nil {
				warnings = append(warnings, fmt.Sprintf("Overlay screen %d: %v", screen.ID, err))
			}
		}
	}
	return strings.Join(warnings, "; ")
}

func (s *Service) ImportSettings(ctx context.Context, path string) (domain.ImportResult, error) {
	return s.ImportSettingsVerified(ctx, path, "", "test", "")
}

func (s *Service) ImportSettingsVerified(ctx context.Context, path, expectedSHA256, appVersion, expectedPresetID string) (domain.ImportResult, error) {
	result := domain.ImportResult{Path: path}
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	activePresetID, err := s.store.ActiveActionPresetID(ctx)
	if err != nil {
		return result, err
	}
	if expectedPresetID != "" && expectedPresetID != activePresetID {
		return result, errors.New("the active preset changed after preflight; choose and review the configuration file again")
	}
	s.publish("config.import.progress", domain.ImportProgress{Stage: "validating", Detail: "Validating configuration..."})
	prepared, err := s.prepareConfigImport(ctx, path)
	if err != nil {
		return result, err
	}
	if expected := strings.ToLower(strings.TrimSpace(expectedSHA256)); expected != "" && expected != prepared.fileSHA256 {
		return result, errors.New("the selected configuration file changed after preflight; choose it again")
	}
	archive := prepared.archive
	result.FormatVersion = archive.FormatVersion
	result.AppVersion = archive.AppVersion
	result.MediaActionsDisabled = prepared.mediaActionsDisabled
	previousEnabled, err := s.store.ActionsEnabled(ctx)
	if err != nil {
		return result, err
	}
	s.engine.SetEnabled(false)
	s.resetActionSession()
	restoreEngine := true
	defer func() {
		if restoreEngine {
			s.engine.SetEnabled(previousEnabled)
		}
	}()
	recovery, err := s.stageImportedAudio(ctx, &archive, prepared.audio)
	if err != nil {
		recovery.cleanup()
		return result, err
	}
	defer recovery.cleanup()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	backupPath, err := s.createAutomaticImportBackup(ctx, appVersion)
	if err != nil {
		return result, err
	}
	result.BackupPath = backupPath
	installed, err := recovery.install(s.audioDirectory)
	if err != nil {
		return result, err
	}
	committed := false
	defer func() {
		if !committed {
			rollbackImportedAudio(installed)
		}
	}()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	s.publish("config.import.progress", domain.ImportProgress{Stage: "applying", Detail: "Applying configuration..."})
	if err := s.store.ImportConfig(ctx, archive, runtimeCapabilities()); err != nil {
		return result, err
	}
	committed = true
	restoreEngine = false
	result.ConfigurationApplied = true
	finalizeImportedAudio(installed)
	result.Actions = len(archive.Actions)
	result.EventRules = len(archive.EventRules)
	result.Timers = len(archive.Timers)
	result.Screens = len(archive.Screens)
	result.Goals = len(archive.Goals)
	result.OverlayWidgets = len(archive.OverlayWidgets)
	result.EventListBox = archive.FormatVersion >= domain.CurrentConfigArchiveFormatVersion
	result.AudioDownloaded = recovery.downloaded
	result.AudioReused = recovery.reused
	result.RuntimeWarning = s.reloadImportedRuntime(ctx, archive.Setup)
	result.RuntimeReady = result.RuntimeWarning == ""
	detail := "Configuration imported successfully. Actions remain disabled until you enable them."
	stage := "complete"
	status := "success"
	if !result.RuntimeReady {
		detail = "Configuration was saved, but part of the runtime could not reload: " + result.RuntimeWarning
		stage = "warning"
		status = "warning"
	}
	s.publish("config.import.progress", domain.ImportProgress{Stage: stage, Current: recovery.downloaded, Total: recovery.downloaded, Detail: detail})
	s.monitor.Add("config", "Settings imported", filepath.Base(path), status)
	return result, nil
}
