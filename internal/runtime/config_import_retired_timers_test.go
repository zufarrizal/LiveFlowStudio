package runtime

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"LiveFlowStudio/internal/domain"
)

func TestApplyActionImportDefaultsDisablesMissingRepeatComboDelay(t *testing.T) {
	archive := domain.ConfigArchive{Actions: []domain.Action{{Name: "Legacy"}, {Name: "Immediate"}, {Name: "Paced"}}}
	data := []byte(`{"actions":[{}, {"repeatGiftComboDelay":false}, {"repeatGiftComboDelay":true}]}`)
	if err := applyActionImportDefaults(data, &archive); err != nil {
		t.Fatal(err)
	}
	want := []bool{false, false, true}
	for index, action := range archive.Actions {
		if action.LegacyRepeatGiftComboDelay != want[index] {
			t.Fatalf("Action %d legacy repeat gift combo delay=%v, want %v", index+1, action.LegacyRepeatGiftComboDelay, want[index])
		}
	}
}

func TestImportAcceptsOldTimerFieldAndRemovesRetiredArtifacts(t *testing.T) {
	service := newTestService(t, nil, nil)
	archive := validImportArchive(t, service)
	archive.RetiredTimers = json.RawMessage(`[{"id":"old-timer","active":true,"interval":5,"actionId":"timer-only"}]`)
	archive.Actions = []domain.Action{
		{
			ID: "mixed", Name: "Mixed", Enabled: true,
			Effects: []domain.EffectType{domain.EffectAlert, "timer-control"}, Screen: 1, Duration: 1, Volume: 100,
			EffectSettings: map[string]interface{}{"alertText": "keep", "timer-control": map[string]interface{}{"operation": "start"}},
		},
		{
			ID: "timer-only", Name: "Timer Only", Enabled: true,
			Effects: []domain.EffectType{"timer-control"}, Screen: 1, Duration: 1, Volume: 100,
		},
	}
	archive.EventRules = []domain.EventRule{{
		ID: "old-event", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow,
		AllActionIDs: []string{"mixed", "timer-only"},
	}}
	archive.Goals[0].ActionID = "timer-only"

	path := writeImportArchive(t, archive)
	result, err := service.ImportSettings(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if result.Actions != 1 || result.EventRules != 1 {
		t.Fatalf("unexpected import result: %+v", result)
	}
	actions, err := service.ListActions(context.Background())
	if err != nil || len(actions) != 1 {
		t.Fatalf("unexpected Actions: actions=%+v err=%v", actions, err)
	}
	if !reflect.DeepEqual(actions[0].Effects, []domain.EffectType{domain.EffectAlert}) {
		t.Fatalf("retired effect survived import: %+v", actions[0])
	}
	if _, exists := actions[0].EffectSettings["timer-control"]; exists {
		t.Fatalf("retired settings survived import: %+v", actions[0].EffectSettings)
	}
	rules, err := service.ListEventRules(context.Background())
	if err != nil || len(rules) != 1 || !reflect.DeepEqual(rules[0].AllActionIDs, []string{actions[0].ID}) {
		t.Fatalf("Event references were not sanitized/remapped: rules=%+v err=%v", rules, err)
	}
	goals, err := service.ListGoals(context.Background())
	if err != nil || len(goals) == 0 || goals[0].ActionID != "" {
		t.Fatalf("Goal retained removed Timer-only Action: goals=%+v err=%v", goals, err)
	}
}

func TestExportOmitsRetiredTimersField(t *testing.T) {
	service := newTestService(t, nil, nil)
	archive, err := service.store.ExportConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(archive)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, exists := fields["timers"]; exists {
		t.Fatalf("new export still contains retired timers field: %s", data)
	}
}
