package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/soundlibrary"
)

type importSoundLibrary struct {
	mu        sync.Mutex
	downloads int
	fail      bool
	block     bool
	started   chan struct{}
}

func (library *importSoundLibrary) Search(context.Context, string) ([]domain.SoundLibraryItem, error) {
	return nil, nil
}

func (library *importSoundLibrary) PreviewDataURL(context.Context, string) (string, error) {
	return "", nil
}

func (library *importSoundLibrary) Download(ctx context.Context, rawURL, directory string) (string, error) {
	library.mu.Lock()
	library.downloads++
	library.mu.Unlock()
	if library.fail {
		return "", errors.New("simulated MyInstants outage")
	}
	if library.block {
		if library.started != nil {
			close(library.started)
		}
		<-ctx.Done()
		return "", ctx.Err()
	}
	if !strings.Contains(rawURL, "/media/sounds/") {
		return "", errors.New("unexpected audio URL")
	}
	const asset = "restored-audio.mp3"
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(directory, asset), []byte("ID3-restored-audio"), 0o600); err != nil {
		return "", err
	}
	return asset, nil
}

func (library *importSoundLibrary) ValidateAudioURL(rawURL string) error {
	if !strings.HasPrefix(rawURL, "https://www.myinstants.com/media/sounds/") {
		return errors.New("audio URL must use the official MyInstants domain")
	}
	return nil
}

func (library *importSoundLibrary) count() int {
	library.mu.Lock()
	defer library.mu.Unlock()
	return library.downloads
}

func TestImportSettingsDownloadsMissingMyInstantsAudioOnce(t *testing.T) {
	library := &importSoundLibrary{}
	var progressMu sync.Mutex
	var progress []domain.ImportProgress
	service := newTestService(t, func(topic string, payload interface{}) {
		if topic != "config.import.progress" {
			return
		}
		item, ok := payload.(domain.ImportProgress)
		if !ok {
			return
		}
		progressMu.Lock()
		progress = append(progress, item)
		progressMu.Unlock()
	}, func(options *Options) {
		options.SoundLibrary = library
	})

	archive := validImportArchive(t, service)
	const sourceURL = "https://www.myinstants.com/media/sounds/shared.mp3"
	archive.Actions = []domain.Action{
		importedAudioAction("audio-one", "First audio", sourceURL, "missing-one.mp3"),
		importedAudioAction("audio-two", "Second audio", sourceURL, "missing-two.mp3"),
	}
	path := writeImportArchive(t, archive)
	result, err := service.ImportSettings(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if result.AudioDownloaded != 1 || result.AudioReused != 0 || library.count() != 1 {
		t.Fatalf("unexpected audio recovery result: result=%+v downloads=%d", result, library.count())
	}
	if !result.ConfigurationApplied || !result.RuntimeReady || result.BackupPath == "" {
		t.Fatalf("import did not report its commit, runtime, and backup state: %+v", result)
	}
	backup, err := os.ReadFile(result.BackupPath)
	if err != nil {
		t.Fatalf("automatic backup was not created: %v", err)
	}
	if strings.Contains(string(backup), "ID3-restored-audio") {
		t.Fatal("automatic JSON backup embedded audio bytes")
	}
	enabled, err := service.store.ActionsEnabled(context.Background())
	if err != nil || enabled {
		t.Fatalf("global Actions must remain disabled after import: enabled=%v err=%v", enabled, err)
	}
	if _, err := os.Stat(filepath.Join(service.audioDirectory, "restored-audio.mp3")); err != nil {
		t.Fatalf("restored audio was not installed: %v", err)
	}
	actions, err := service.ListActions(context.Background())
	if err != nil || len(actions) != 2 {
		t.Fatalf("imported actions=%+v err=%v", actions, err)
	}
	for _, action := range actions {
		if settingText(action.EffectSettings, "audioAsset") != "restored-audio.mp3" || settingText(action.EffectSettings, "audioSourceURL") != sourceURL {
			t.Fatalf("imported action did not receive restored audio: %+v", action)
		}
	}
	exportPath, err := service.ExportSettings(context.Background(), filepath.Join(t.TempDir(), "export.json"), "1.2.0-test")
	if err != nil {
		t.Fatal(err)
	}
	exported, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exported), sourceURL) || strings.Contains(string(exported), "ID3-restored-audio") {
		t.Fatalf("export must retain the MyInstants URL without embedding audio bytes: %s", exported)
	}
	progressMu.Lock()
	defer progressMu.Unlock()
	if len(progress) < 4 || progress[0].Stage != "validating" || progress[len(progress)-1].Stage != "complete" {
		t.Fatalf("unexpected import progress: %+v", progress)
	}
}

func TestImportSettingsReusesExistingAudioWithoutDownload(t *testing.T) {
	library := &importSoundLibrary{}
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = library })
	if err := os.MkdirAll(service.audioDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service.audioDirectory, "existing.mp3"), []byte("ID3-existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := validImportArchive(t, service)
	archive.Actions = []domain.Action{importedAudioAction("audio-existing", "Existing audio", "https://www.myinstants.com/media/sounds/existing.mp3", "existing.mp3")}
	result, err := service.ImportSettings(context.Background(), writeImportArchive(t, archive))
	if err != nil {
		t.Fatal(err)
	}
	if result.AudioDownloaded != 0 || result.AudioReused != 1 || library.count() != 0 {
		t.Fatalf("existing audio was not reused: result=%+v downloads=%d", result, library.count())
	}
}

func TestSaveActionInlineChangeDoesNotRedownloadAvailableAudio(t *testing.T) {
	library := &importSoundLibrary{}
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = library })
	if err := os.MkdirAll(service.audioDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service.audioDirectory, "inline.mp3"), []byte("ID3-inline"), 0o600); err != nil {
		t.Fatal(err)
	}
	action := importedAudioAction("inline-audio", "Inline audio", "https://www.myinstants.com/media/sounds/inline.mp3", "inline.mp3")
	action.Duration = 12
	saved, err := service.SaveAction(context.Background(), action)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Duration != 12 || library.count() != 0 {
		t.Fatalf("inline save redownloaded available audio: action=%+v downloads=%d", saved, library.count())
	}
}

func TestImportSettingsRollsBackDownloadedAudioAndConfigurationOnValidationFailure(t *testing.T) {
	library := &importSoundLibrary{}
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = library })
	existing, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Existing configuration", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	archive := validImportArchive(t, service)
	archive.Actions = []domain.Action{
		importedAudioAction("duplicate-one", "Duplicate name", "https://www.myinstants.com/media/sounds/rollback.mp3", "missing.mp3"),
		{ID: "duplicate-two", Name: "Duplicate name", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100},
	}
	_, err = service.ImportSettings(context.Background(), writeImportArchive(t, archive))
	if err == nil || !strings.Contains(err.Error(), "duplicate action name") {
		t.Fatalf("expected validation failure, got %v", err)
	}
	if library.count() != 0 {
		t.Fatalf("audio was downloaded before the entire archive passed validation: %d downloads", library.count())
	}
	if _, statErr := os.Stat(filepath.Join(service.audioDirectory, "restored-audio.mp3")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("staged audio survived failed import: %v", statErr)
	}
	actions, listErr := service.ListActions(context.Background())
	if listErr != nil || len(actions) != 1 || actions[0].ID != existing.ID {
		t.Fatalf("existing configuration changed after failed import: actions=%+v err=%v", actions, listErr)
	}
}

func TestPreviewSettingsImportDoesNotDownloadAudio(t *testing.T) {
	library := &importSoundLibrary{}
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = library })
	if err := os.MkdirAll(service.audioDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service.audioDirectory, "existing.mp3"), []byte("ID3-existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := validImportArchive(t, service)
	archive.Actions = []domain.Action{
		importedAudioAction("download", "Download audio", "https://www.myinstants.com/media/sounds/download.mp3", "missing.mp3"),
		importedAudioAction("reuse", "Reuse audio", "https://www.myinstants.com/media/sounds/existing.mp3", "existing.mp3"),
	}
	preview, err := service.PreviewSettingsImport(context.Background(), writeImportArchive(t, archive))
	if err != nil {
		t.Fatal(err)
	}
	if preview.AudioToDownload != 1 || preview.AudioReused != 1 || preview.Actions != 2 || library.count() != 0 || len(preview.FileSHA256) != 64 {
		t.Fatalf("unexpected preflight result: preview=%+v downloads=%d", preview, library.count())
	}
}

func TestImportSettingsDisablesActionWithMissingLocalMedia(t *testing.T) {
	service := newTestService(t, nil, nil)
	archive := validImportArchive(t, service)
	archive.Actions = []domain.Action{{
		ID: "missing-picture", Name: "Missing picture", Enabled: true,
		Effects: []domain.EffectType{domain.EffectPicture}, Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{
			"pictureAsset": strings.Repeat("a", 64) + ".png", "pictureSourcePath": `C:\private\source.png`,
		},
	}}
	path := writeImportArchive(t, archive)
	preview, err := service.PreviewSettingsImport(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if preview.MediaActionsDisabled != 1 || len(preview.MissingMedia) != 1 {
		t.Fatalf("missing media was not reported: %+v", preview)
	}
	result, err := service.ImportSettings(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if result.MediaActionsDisabled != 1 {
		t.Fatalf("unexpected import result: %+v", result)
	}
	actions, err := service.ListActions(context.Background())
	if err != nil || len(actions) != 1 || actions[0].Enabled {
		t.Fatalf("Action with missing media was not disabled: actions=%+v err=%v", actions, err)
	}
	if _, exists := actions[0].EffectSettings["pictureSourcePath"]; exists {
		t.Fatal("source computer picture path survived import")
	}
}

func TestImportSettingsRejectsAudioChecksumMismatch(t *testing.T) {
	library := &importSoundLibrary{}
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = library })
	archive := validImportArchive(t, service)
	action := importedAudioAction("checksum", "Checksum audio", "https://www.myinstants.com/media/sounds/checksum.mp3", "missing.mp3")
	action.EffectSettings["audioSHA256"] = strings.Repeat("0", 64)
	archive.Actions = []domain.Action{action}
	_, err := service.ImportSettings(context.Background(), writeImportArchive(t, archive))
	if err == nil || !strings.Contains(err.Error(), "checksum does not match") {
		t.Fatalf("expected checksum mismatch, got %v", err)
	}
}

func TestPreviewSettingsImportRejectsTooManyAudioDownloads(t *testing.T) {
	library := &importSoundLibrary{}
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = library })
	archive := validImportArchive(t, service)
	for index := 0; index <= maxImportAudioDownloads; index++ {
		archive.Actions = append(archive.Actions, importedAudioAction(
			fmt.Sprintf("audio-%d", index), fmt.Sprintf("Audio %d", index),
			fmt.Sprintf("https://www.myinstants.com/media/sounds/%d.mp3", index), "missing.mp3",
		))
	}
	_, err := service.PreviewSettingsImport(context.Background(), writeImportArchive(t, archive))
	if err == nil || !strings.Contains(err.Error(), "audio downloads") || library.count() != 0 {
		t.Fatalf("expected download-count limit before network access, got err=%v downloads=%d", err, library.count())
	}
}

func TestImportSettingsCancellationLeavesConfigurationUntouched(t *testing.T) {
	library := &importSoundLibrary{block: true, started: make(chan struct{})}
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = library })
	existing, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Keep after cancellation", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	archive := validImportArchive(t, service)
	archive.Actions = []domain.Action{importedAudioAction("cancel", "Cancel audio", "https://www.myinstants.com/media/sounds/cancel.mp3", "missing.mp3")}
	path := writeImportArchive(t, archive)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, importErr := service.ImportSettings(ctx, path)
		done <- importErr
	}()
	select {
	case <-library.started:
	case <-time.After(3 * time.Second):
		t.Fatal("audio download did not start")
	}
	cancel()
	select {
	case importErr := <-done:
		if !errors.Is(importErr, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", importErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled import did not stop")
	}
	actions, listErr := service.ListActions(context.Background())
	if listErr != nil || len(actions) != 1 || actions[0].ID != existing.ID {
		t.Fatalf("configuration changed after cancellation: actions=%+v err=%v", actions, listErr)
	}
}

func TestPrepareArchiveMediaForExportStripsSourcePathsAndAddsAudioChecksum(t *testing.T) {
	service := newTestService(t, nil, nil)
	if err := os.MkdirAll(service.audioDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service.audioDirectory, "exported.mp3"), []byte("ID3-exported"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := validImportArchive(t, service)
	archive.Actions = []domain.Action{{
		ID: "portable", Name: "Portable media", Enabled: true,
		Effects: []domain.EffectType{domain.EffectPicture, domain.EffectVideo, domain.EffectAudio}, Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{
			"pictureSourcePath": `C:\private\picture.png`, "videoSourcePath": `C:\private\video.mp4`, "audioAsset": "exported.mp3",
		},
	}}
	service.prepareArchiveMediaForExport(&archive)
	settings := archive.Actions[0].EffectSettings
	if _, exists := settings["pictureSourcePath"]; exists {
		t.Fatal("picture source path was exported")
	}
	if _, exists := settings["videoSourcePath"]; exists {
		t.Fatal("video source path was exported")
	}
	if checksum := settingText(settings, "audioSHA256"); len(checksum) != 64 {
		t.Fatalf("audio checksum was not exported: %q", checksum)
	}
}

func TestAddImportedAudioBytesEnforcesAggregateLimit(t *testing.T) {
	if total, err := addImportedAudioBytes(maxImportAudioTotalBytes-1, 1); err != nil || total != maxImportAudioTotalBytes {
		t.Fatalf("exact limit should be accepted: total=%d err=%v", total, err)
	}
	if _, err := addImportedAudioBytes(maxImportAudioTotalBytes, 1); err == nil {
		t.Fatal("aggregate audio above the limit was accepted")
	}
}

func TestImportSettingsVerifiedRejectsFileChangedAfterPreflight(t *testing.T) {
	service := newTestService(t, nil, nil)
	archive := validImportArchive(t, service)
	path := writeImportArchive(t, archive)
	preview, err := service.PreviewSettingsImport(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	archive.Actions = []domain.Action{{
		ID: "changed", Name: "Changed after preview", Enabled: true,
		Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
	}}
	data, err := json.Marshal(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = service.ImportSettingsVerified(context.Background(), path, preview.FileSHA256, "1.2.0-test", preview.PresetID)
	if err == nil || !strings.Contains(err.Error(), "changed after preflight") {
		t.Fatalf("changed file was accepted: %v", err)
	}
}

func TestImportSettingsLeavesConfigurationUntouchedWhenAudioDownloadFails(t *testing.T) {
	library := &importSoundLibrary{fail: true}
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = library })
	existing, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Keep this action", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	archive := validImportArchive(t, service)
	archive.Actions = []domain.Action{importedAudioAction("audio-failure", "Unavailable audio", "https://www.myinstants.com/media/sounds/unavailable.mp3", "missing.mp3")}
	_, err = service.ImportSettings(context.Background(), writeImportArchive(t, archive))
	if err == nil || !strings.Contains(err.Error(), "simulated MyInstants outage") {
		t.Fatalf("expected audio download failure, got %v", err)
	}
	actions, listErr := service.ListActions(context.Background())
	if listErr != nil || len(actions) != 1 || actions[0].ID != existing.ID {
		t.Fatalf("existing configuration changed after download failure: actions=%+v err=%v", actions, listErr)
	}
	entries, readErr := os.ReadDir(filepath.Dir(service.audioDirectory))
	if readErr == nil {
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".audio-import-") {
				t.Fatalf("temporary audio directory was not cleaned: %s", entry.Name())
			}
		}
	}
}

func TestImportSettingsRejectsAudioOutsideOfficialMyInstantsDomain(t *testing.T) {
	service := newTestService(t, nil, func(options *Options) { options.SoundLibrary = soundlibrary.New() })
	if err := os.MkdirAll(service.audioDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service.audioDirectory, "existing.mp3"), []byte("ID3-existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := validImportArchive(t, service)
	archive.Actions = []domain.Action{importedAudioAction("external-audio", "External audio", "https://example.com/media/sounds/untrusted.mp3", "existing.mp3")}
	_, err := service.ImportSettings(context.Background(), writeImportArchive(t, archive))
	if err == nil || !strings.Contains(err.Error(), "official MyInstants domain") {
		t.Fatalf("external audio source was not rejected: %v", err)
	}
}

func validImportArchive(t *testing.T, service *Service) domain.ConfigArchive {
	t.Helper()
	archive, err := service.store.ExportConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	archive.AppVersion = "1.2.0-test"
	archive.Actions = nil
	archive.EventRules = nil
	archive.Timers = nil
	return archive
}

func importedAudioAction(id, name, sourceURL, asset string) domain.Action {
	return domain.Action{
		ID: id, Name: name, Enabled: true, Effects: []domain.EffectType{domain.EffectAudio}, Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"audioName": name, "audioSourceURL": sourceURL, "audioAsset": asset},
	}
}

func writeImportArchive(t *testing.T, archive domain.ConfigArchive) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	data, err := json.Marshal(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
