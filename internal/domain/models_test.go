package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestDefaultSetupSettingsUsesServerTapDefaultKey(t *testing.T) {
	settings := DefaultSetupSettings()
	if DefaultMinecraftKey != "change_me" {
		t.Fatalf("DefaultMinecraftKey = %q, want change_me", DefaultMinecraftKey)
	}
	if settings.MinecraftKey != DefaultMinecraftKey {
		t.Fatalf("Minecraft key = %q, want %q", settings.MinecraftKey, DefaultMinecraftKey)
	}
}

func TestOverlayEffectsContainsOnlyWidgetMedia(t *testing.T) {
	all := []EffectType{
		EffectAnimation, EffectPicture, EffectAudio, EffectVideo, EffectYouTube, EffectAlert,
		EffectTTS, EffectChatbot, EffectOBSScene, EffectOBSSource, EffectWebhook, EffectMinecraft,
		EffectKeystroke, EffectThirdParty, EffectGoal, EffectVoicemod, EffectStreamerbot,
	}
	want := []EffectType{EffectAnimation, EffectPicture, EffectVideo, EffectYouTube, EffectAlert}
	if got := OverlayEffects(all); !reflect.DeepEqual(got, want) {
		t.Fatalf("overlay effects = %v, want %v", got, want)
	}
}

func TestActionValidateAndActiveEffectsSupportTemporarilyDisabledEffects(t *testing.T) {
	action := Action{
		ID: "mixed", Name: "Mixed effects", Enabled: true,
		Effects:         []EffectType{EffectPicture, EffectAudio, EffectMinecraft},
		DisabledEffects: []EffectType{EffectPicture, EffectMinecraft},
		Screen:          1, Duration: 5, Volume: 100,
	}
	if err := action.Validate(); err != nil {
		t.Fatal(err)
	}
	if active := ActiveActionEffects(action); !reflect.DeepEqual(active, []EffectType{EffectAudio}) {
		t.Fatalf("active effects=%v, want audio only", active)
	}
	action.DisabledEffects = append(action.DisabledEffects, EffectAudio)
	if err := action.Validate(); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Fatalf("all disabled effects should be rejected: %v", err)
	}
	action.DisabledEffects = []EffectType{EffectVideo}
	if err := action.Validate(); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("unconfigured disabled effect should be rejected: %v", err)
	}
}

func TestEveryProductionEffectCanBeTheOnlyActiveEffect(t *testing.T) {
	for _, effect := range []EffectType{
		EffectAnimation, EffectPicture, EffectAudio, EffectVideo, EffectYouTube,
		EffectAlert, EffectWebhook, EffectMinecraft, EffectKeystroke, EffectGoal,
	} {
		t.Run(string(effect), func(t *testing.T) {
			action := Action{
				ID: "single-" + string(effect), Name: "Single " + string(effect), Enabled: true,
				Effects: []EffectType{effect}, Screen: 1, Duration: 1, Volume: 100,
			}
			if err := action.Validate(); err != nil {
				t.Fatalf("single-effect Action was rejected: %v", err)
			}
			if active := ActiveActionEffects(action); !reflect.DeepEqual(active, []EffectType{effect}) {
				t.Fatalf("active effects=%v, want only %v", active, effect)
			}
		})
	}
}

func TestEventRuleValidateRejectsInvalidNumericConditions(t *testing.T) {
	tests := []struct {
		name      string
		trigger   TriggerType
		condition string
		want      string
	}{
		{name: "Likes text", trigger: TriggerLikes, condition: "many", want: "Likes threshold"},
		{name: "Likes zero", trigger: TriggerLikes, condition: "0", want: "Likes threshold"},
		{name: "minimum coins text", trigger: TriggerGiftMinimum, condition: "ten", want: "minimum coin value"},
		{name: "minimum coins negative", trigger: TriggerGiftMinimum, condition: "-10", want: "minimum coin value"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rule := EventRule{ID: "rule", Active: true, Audience: AudienceEveryone, Trigger: test.trigger, Condition: test.condition}
			err := rule.Validate(CapabilitySet{test.trigger: true})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() error=%v, want text %q", err, test.want)
			}
		})
	}
}

func TestEventRuleValidateKeepsCompatibleNumericDefaults(t *testing.T) {
	for _, trigger := range []TriggerType{TriggerLikes, TriggerGiftMinimum} {
		rule := EventRule{ID: "rule", Active: true, Audience: AudienceEveryone, Trigger: trigger}
		if err := rule.Validate(CapabilitySet{trigger: true}); err != nil {
			t.Fatalf("blank %s condition should retain its compatible default: %v", trigger, err)
		}
	}
}

func TestEventRuleValidateSaweriaAmountConditions(t *testing.T) {
	for _, condition := range []string{"alert|any", "mediashare|exact:25000", "alert+mediashare|range:10000:50000"} {
		rule := EventRule{ID: "rule", Active: true, Audience: AudienceEveryone, Trigger: TriggerSaweria, Condition: condition}
		if err := rule.Validate(CapabilitySet{TriggerSaweria: true}); err != nil {
			t.Fatalf("combined condition %q rejected: %v", condition, err)
		}
	}
	for _, condition := range []string{"any", "minimum:10000", "exact:25000", "range:10000:50000"} {
		rule := EventRule{ID: "rule", Active: true, Audience: AudienceEveryone, Trigger: TriggerSaweriaDonation, Condition: condition}
		if err := rule.Validate(CapabilitySet{TriggerSaweriaDonation: true}); err != nil {
			t.Fatalf("condition %q rejected: %v", condition, err)
		}
	}
	for _, condition := range []string{"minimum:-1", "range:50000:10000", "unknown:1"} {
		rule := EventRule{ID: "rule", Active: true, Audience: AudienceEveryone, Trigger: TriggerSaweriaMediaShare, Condition: condition}
		if err := rule.Validate(CapabilitySet{TriggerSaweriaMediaShare: true}); err == nil {
			t.Fatalf("condition %q should be rejected", condition)
		}
	}
	invalidSource := EventRule{ID: "rule", Active: true, Audience: AudienceEveryone, Trigger: TriggerSaweria, Condition: "alert+other|any"}
	if err := invalidSource.Validate(CapabilitySet{TriggerSaweria: true}); err == nil {
		t.Fatal("unknown Saweria source should be rejected")
	}
}
