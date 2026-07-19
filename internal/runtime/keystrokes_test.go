package runtime

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestSaveActionNormalizesKeystroke(t *testing.T) {
	service, err := NewWithOptions(context.Background(), nil, Options{
		DatabasePath:   filepath.Join(t.TempDir(), "keystrokes.db"),
		OverlayAddress: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()

	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Shortcut", Enabled: true, Effects: []domain.EffectType{domain.EffectKeystroke},
		Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"keystroke": "shift+control+a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if actual := settingText(action.EffectSettings, "keystroke"); actual != "CTRL + SHIFT + A" {
		t.Fatalf("saved keystroke=%q, want normalized chord", actual)
	}
}

func TestSaveActionRejectsInvalidKeystroke(t *testing.T) {
	service, err := NewWithOptions(context.Background(), nil, Options{
		DatabasePath:   filepath.Join(t.TempDir(), "keystrokes.db"),
		OverlayAddress: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()

	_, err = service.SaveAction(context.Background(), domain.Action{
		Name: "Broken Shortcut", Enabled: true, Effects: []domain.EffectType{domain.EffectKeystroke},
		Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"keystroke": "CTRL"},
	})
	if err == nil {
		t.Fatal("invalid modifier-only keystroke unexpectedly saved")
	}
}

func TestExecuteEffectsSimulatesKeystroke(t *testing.T) {
	service, err := NewWithOptions(context.Background(), nil, Options{
		DatabasePath:   filepath.Join(t.TempDir(), "keystrokes.db"),
		OverlayAddress: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()

	var received string
	service.keystrokeExecutor = func(_ context.Context, keystroke string) error {
		received = keystroke
		return nil
	}
	if err := service.executeEffects(context.Background(), domain.ExecutionJob{
		Name: "Test Shortcut", Screen: 2, Effects: []domain.EffectType{domain.EffectKeystroke},
		Settings: map[string]interface{}{"keystroke": "ctrl+f8"},
	}); err != nil {
		t.Fatal(err)
	}
	if received != "CTRL + F8" {
		t.Fatalf("executor received %q, want CTRL + F8", received)
	}
}

func TestSimulatedEventExecutesKeystrokeActionEndToEnd(t *testing.T) {
	service, err := NewWithOptions(context.Background(), nil, Options{
		DatabasePath:   filepath.Join(t.TempDir(), "keystrokes.db"),
		OverlayAddress: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()

	executed := make(chan string, 1)
	service.keystrokeExecutor = func(_ context.Context, keystroke string) error {
		executed <- keystroke
		return nil
	}
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Follow Shortcut", Enabled: true, Effects: []domain.EffectType{domain.EffectKeystroke},
		Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"keystroke": "ctrl+shift+f8"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEventRule(context.Background(), domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow,
		AllActionIDs: []string{action.ID},
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.Simulate(domain.TriggerFollow, ""); err != nil {
		t.Fatal(err)
	}

	select {
	case actual := <-executed:
		if actual != "CTRL + SHIFT + F8" {
			t.Fatalf("executor received %q, want normalized shortcut", actual)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Event Simulator did not execute the keystroke Action")
	}
}
