package domain

import (
	"reflect"
	"testing"
)

func TestOverlayEffectsContainsOnlyWidgetMedia(t *testing.T) {
	all := []EffectType{
		EffectAnimation, EffectPicture, EffectAudio, EffectVideo, EffectYouTube, EffectAlert,
		EffectTTS, EffectChatbot, EffectOBSScene, EffectOBSSource, EffectWebhook, EffectMinecraft,
		EffectKeystroke, EffectThirdParty, EffectGoal, EffectVoicemod, EffectStreamerbot, EffectTimerControl,
	}
	want := []EffectType{EffectAnimation, EffectPicture, EffectVideo, EffectYouTube, EffectAlert}
	if got := OverlayEffects(all); !reflect.DeepEqual(got, want) {
		t.Fatalf("overlay effects = %v, want %v", got, want)
	}
}
