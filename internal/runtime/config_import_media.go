package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"LiveFlowStudio/internal/domain"
)

var (
	importedPictureAssetPattern = regexp.MustCompile(`^[a-f0-9]{64}\.(png|jpg|jpeg|gif|webp)$`)
	importedVideoAssetPattern   = regexp.MustCompile(`^[a-f0-9]{64}\.(mp4|webm|ogv|m4v)$`)
)

func (s *Service) prepareArchiveMediaForImport(archive *domain.ConfigArchive) ([]string, int) {
	missing := make([]string, 0)
	disabled := 0
	for index := range archive.Actions {
		action := &archive.Actions[index]
		if action.EffectSettings == nil {
			action.EffectSettings = make(map[string]interface{})
		}
		delete(action.EffectSettings, "pictureSourcePath")
		delete(action.EffectSettings, "videoSourcePath")
		actionMissing := false
		if actionHasEffect(*action, domain.EffectPicture) {
			asset := strings.ToLower(strings.TrimSpace(settingText(action.EffectSettings, "pictureAsset")))
			if !usableImportedMediaAsset(s.pictureDirectory, asset, importedPictureAssetPattern, 25<<20) {
				actionMissing = true
				missing = append(missing, fmt.Sprintf("%s - Picture / GIF", action.Name))
			}
		}
		if actionHasEffect(*action, domain.EffectVideo) {
			asset := strings.ToLower(strings.TrimSpace(settingText(action.EffectSettings, "videoAsset")))
			if !usableImportedMediaAsset(s.videoDirectory, asset, importedVideoAssetPattern, 2<<30) {
				actionMissing = true
				missing = append(missing, fmt.Sprintf("%s - Video", action.Name))
			}
		}
		if actionMissing {
			action.Enabled = false
			disabled++
		}
	}
	return missing, disabled
}

func (s *Service) prepareArchiveMediaForExport(archive *domain.ConfigArchive) {
	for index := range archive.Actions {
		settings := archive.Actions[index].EffectSettings
		if settings == nil {
			continue
		}
		delete(settings, "pictureSourcePath")
		delete(settings, "videoSourcePath")
		if !actionHasEffect(archive.Actions[index], domain.EffectAudio) {
			continue
		}
		asset := strings.TrimSpace(settingText(settings, "audioAsset"))
		if !usableImportedAudioAsset(s.audioDirectory, asset) {
			continue
		}
		if checksum, err := audioFileSHA256(filepath.Join(s.audioDirectory, asset)); err == nil {
			settings["audioSHA256"] = checksum
		}
	}
}

func usableImportedMediaAsset(directory, asset string, pattern *regexp.Regexp, maximumSize int64) bool {
	if asset == "" || asset != filepath.Base(asset) || !pattern.MatchString(asset) {
		return false
	}
	info, err := os.Lstat(filepath.Join(directory, asset))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= maximumSize
}
