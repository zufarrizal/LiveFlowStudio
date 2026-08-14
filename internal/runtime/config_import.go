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
	if err := applyActionImportDefaults(data, &archive); err != nil {
		return archive, "", fmt.Errorf("decode Action defaults: %w", err)
	}
	var trailing interface{}
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return archive, "", errors.New("configuration file contains trailing data")
	}
	sum := sha256.Sum256(data)
	return archive, hex.EncodeToString(sum[:]), nil
}

func applyActionImportDefaults(data []byte, archive *domain.ConfigArchive) error {
	var fields struct {
		Actions []struct {
			RepeatGiftComboDelay *bool `json:"repeatGiftComboDelay"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if len(fields.Actions) != len(archive.Actions) {
		return errors.New("Action field count does not match decoded configuration")
	}
	for index := range archive.Actions {
		if fields.Actions[index].RepeatGiftComboDelay == nil {
			archive.Actions[index].RepeatGiftComboDelay = false
			continue
		}
		archive.Actions[index].RepeatGiftComboDelay = *fields.Actions[index].RepeatGiftComboDelay
	}
	return nil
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
	removeRetiredTimerArtifacts(&archive)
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

func removeRetiredTimerArtifacts(archive *domain.ConfigArchive) {
	const retiredEffect = domain.EffectType("timer-control")
	removedActionIDs := make(map[string]struct{})
	actions := make([]domain.Action, 0, len(archive.Actions))
	for _, action := range archive.Actions {
		effects := make([]domain.EffectType, 0, len(action.Effects))
		for _, effect := range action.Effects {
			if effect != retiredEffect {
				effects = append(effects, effect)
			}
		}
		if len(effects) == len(action.Effects) {
			actions = append(actions, action)
			continue
		}
		if len(effects) == 0 {
			removedActionIDs[action.ID] = struct{}{}
			continue
		}
		disabled := make([]domain.EffectType, 0, len(action.DisabledEffects))
		for _, effect := range action.DisabledEffects {
			if effect != retiredEffect {
				disabled = append(disabled, effect)
			}
		}
		if len(disabled) == len(effects) {
			action.Enabled = false
			disabled = disabled[1:]
		}
		action.Effects = effects
		action.DisabledEffects = disabled
		delete(action.EffectSettings, string(retiredEffect))
		actions = append(actions, action)
	}
	archive.Actions = actions
	archive.RetiredTimers = nil
	if len(removedActionIDs) == 0 {
		return
	}
	for index := range archive.EventRules {
		rule := &archive.EventRules[index]
		rule.AllActionIDs = removeRetiredActionIDs(rule.AllActionIDs, removedActionIDs)
		rule.RandomActionIDs = removeRetiredActionIDs(rule.RandomActionIDs, removedActionIDs)
		if len(rule.AllActionIDs) == 0 && len(rule.RandomActionIDs) == 0 {
			rule.Active = false
		}
	}
	for index := range archive.Goals {
		if _, removed := removedActionIDs[archive.Goals[index].ActionID]; removed {
			archive.Goals[index].ActionID = ""
		}
	}
}

func removeRetiredActionIDs(values []string, removed map[string]struct{}) []string {
	filtered := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := removed[value]; !exists {
			filtered = append(filtered, value)
		}
	}
	return filtered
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
		Actions: len(archive.Actions), EventRules: len(archive.EventRules),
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
	widgets, err := s.store.ListOverlayWidgets(ctx)
	if err != nil {
		warnings = append(warnings, "Overlay widgets: "+err.Error())
	} else {
		s.setWidgetActiveSettings(widgets)
		s.resetOverlayWidgetStates()
		username, realtime := s.goalUsername()
		if realtime != nil && username != "" {
			s.runBackground(func() { s.syncRealtimeWidgets(username) })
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
	result.Screens = len(archive.Screens)
	result.Goals = len(archive.Goals)
	result.OverlayWidgets = len(archive.OverlayWidgets)
	result.EventListBox = archive.FormatVersion >= domain.PresetScopedConfigArchiveFormatVersion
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
