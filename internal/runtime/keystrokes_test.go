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
		EffectSettings: map[string]interface{}{"keystroke": "shift+control+a", "keystrokeHoldMs": 275, "keystrokePressCount": 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if actual := settingText(action.EffectSettings, "keystroke"); actual != "CTRL + SHIFT + A" {
		t.Fatalf("saved keystroke=%q, want normalized chord", actual)
	}
	if actual := settingInt64(action.EffectSettings, "keystrokeHoldMs", -1); actual != 275 {
		t.Fatalf("saved hold duration=%d ms, want 275 ms", actual)
	}
	if actual := settingInt64(action.EffectSettings, "keystrokePressCount", -1); actual != 4 {
		t.Fatalf("saved press count=%d, want 4", actual)
	}
}

func TestSaveActionRejectsInvalidKeystrokeHoldDuration(t *testing.T) {
	service, err := NewWithOptions(context.Background(), nil, Options{
		DatabasePath:   filepath.Join(t.TempDir(), "keystrokes.db"),
		OverlayAddress: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()

	_, err = service.SaveAction(context.Background(), domain.Action{
		Name: "Invalid Hold", Enabled: true, Effects: []domain.EffectType{domain.EffectKeystroke},
		Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"keystroke": "F8", "keystrokeHoldMs": 60_001},
	})
	if err == nil {
		t.Fatal("out-of-range keystroke hold duration unexpectedly saved")
	}
}

func TestSaveActionRejectsInvalidKeystrokePressCount(t *testing.T) {
	service, err := NewWithOptions(context.Background(), nil, Options{
		DatabasePath:   filepath.Join(t.TempDir(), "keystrokes.db"),
		OverlayAddress: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()

	_, err = service.SaveAction(context.Background(), domain.Action{
		Name: "Invalid Press Count", Enabled: true, Effects: []domain.EffectType{domain.EffectKeystroke},
		Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"keystroke": "F8", "keystrokePressCount": 0},
	})
	if err == nil {
		t.Fatal("out-of-range keystroke press count unexpectedly saved")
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
	var receivedHold time.Duration
	var receivedPressCount int
	service.keystrokeExecutor = func(_ context.Context, keystroke string, hold time.Duration, pressCount int) error {
		received = keystroke
		receivedHold = hold
		receivedPressCount = pressCount
		return nil
	}
	if err := service.executeEffects(context.Background(), domain.ExecutionJob{
		Name: "Test Shortcut", Screen: 2, Effects: []domain.EffectType{domain.EffectKeystroke},
		Settings: map[string]interface{}{"keystroke": "ctrl+f8", "keystrokeHoldMs": 180, "keystrokePressCount": 7},
	}); err != nil {
		t.Fatal(err)
	}
	if received != "CTRL + F8" {
		t.Fatalf("executor received %q, want CTRL + F8", received)
	}
	if receivedHold != 180*time.Millisecond {
		t.Fatalf("executor hold duration=%s, want 180ms", receivedHold)
	}
	if receivedPressCount != 7 {
		t.Fatalf("executor press count=%d, want 7", receivedPressCount)
	}
}

func TestKeystrokeEmergencyStopBlocksExecution(t *testing.T) {
	service, err := NewWithOptions(context.Background(), nil, Options{
		DatabasePath: filepath.Join(t.TempDir(), "keystrokes.db"), OverlayAddress: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	executed := false
	service.keystrokeExecutor = func(context.Context, string, time.Duration, int) error {
		executed = true
		return nil
	}
	status := service.SetKeystrokesStopped(true)
	if !status.Stopped {
		t.Fatal("emergency stop did not become active")
	}
	err = service.executeEffects(context.Background(), domain.ExecutionJob{
		Name: "Blocked Shortcut", Screen: 1, Effects: []domain.EffectType{domain.EffectKeystroke},
		Settings: map[string]interface{}{"keystroke": "F8", "keystrokeHoldMs": 10, "keystrokePressCount": 1},
	})
	if err == nil || executed {
		t.Fatalf("emergency stop did not block execution: executed=%v err=%v", executed, err)
	}
}

func TestKeystrokeRateLimitBlocksExcessivePresses(t *testing.T) {
	service, err := NewWithOptions(context.Background(), nil, Options{
		DatabasePath: filepath.Join(t.TempDir(), "keystrokes.db"), OverlayAddress: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	service.keystrokeExecutor = func(context.Context, string, time.Duration, int) error { return nil }
	job := domain.ExecutionJob{
		Name: "Rate Limited Shortcut", Screen: 1, Effects: []domain.EffectType{domain.EffectKeystroke},
		Settings: map[string]interface{}{"keystroke": "F8", "keystrokeHoldMs": 0, "keystrokePressCount": maxKeystrokePressesPerMinute},
	}
	if err := service.executeEffects(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	job.Settings["keystrokePressCount"] = 1
	if err := service.executeEffects(context.Background(), job); err == nil {
		t.Fatal("press above the per-minute safety limit was accepted")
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
	authorizeServiceForTest(t, service)

	type execution struct {
		keystroke string
		hold      time.Duration
		presses   int
	}
	executed := make(chan execution, 1)
	service.keystrokeExecutor = func(_ context.Context, keystroke string, hold time.Duration, pressCount int) error {
		executed <- execution{keystroke: keystroke, hold: hold, presses: pressCount}
		return nil
	}
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Follow Shortcut", Enabled: true, Effects: []domain.EffectType{domain.EffectKeystroke},
		Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"keystroke": "ctrl+shift+f8", "keystrokeHoldMs": 325, "keystrokePressCount": 3},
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
		if actual.keystroke != "CTRL + SHIFT + F8" {
			t.Fatalf("executor received %q, want normalized shortcut", actual.keystroke)
		}
		if actual.hold != 325*time.Millisecond {
			t.Fatalf("executor hold duration=%s, want 325ms", actual.hold)
		}
		if actual.presses != 3 {
			t.Fatalf("executor press count=%d, want 3", actual.presses)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Event Simulator did not execute the keystroke Action")
	}
}
