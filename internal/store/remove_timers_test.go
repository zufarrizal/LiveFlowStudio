package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"LiveFlowStudio/internal/domain"
)

func TestRetiredTimerMigrationDropsStorageAndSanitizesReferences(t *testing.T) {
	ctx := context.Background()
	databasePath := filepath.Join(t.TempDir(), "retired-timers.db")
	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}

	mixed, err := repo.SaveAction(ctx, domain.Action{
		ID: "mixed-action", Name: "Mixed Action", Enabled: true,
		Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"alertText": "keep"},
	})
	if err != nil {
		t.Fatal(err)
	}
	timerOnly, err := repo.SaveAction(ctx, domain.Action{
		ID: "timer-only-action", Name: "Timer Only", Enabled: true,
		Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	capabilities := domain.CapabilitySet{domain.TriggerFollow: true}
	if _, err := repo.SaveEventRule(ctx, domain.EventRule{
		ID: "inactive-mixed-event", Active: false, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow,
		AllActionIDs: []string{mixed.ID, timerOnly.ID},
	}, capabilities); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveEventRule(ctx, domain.EventRule{
		ID: "timer-only-event", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow,
		AllActionIDs: []string{timerOnly.ID},
	}, capabilities); err != nil {
		t.Fatal(err)
	}
	goals, err := repo.ListGoals(ctx)
	if err != nil || len(goals) == 0 {
		t.Fatalf("load Goals: count=%d err=%v", len(goals), err)
	}
	goals[0].ActionID = timerOnly.ID
	if _, err := repo.SaveGoal(ctx, goals[0]); err != nil {
		t.Fatal(err)
	}

	legacyStatements := []string{
		`UPDATE actions SET effects_json='["alert","timer-control"]',disabled_effects_json='["alert","timer-control"]',effect_settings_json='{"alertText":"keep","timer-control":{"operation":"start"}}' WHERE id='mixed-action'`,
		`UPDATE actions SET effects_json='["timer-control"]',disabled_effects_json='[]',effect_settings_json='{"timer-control":{"operation":"start"}}' WHERE id='timer-only-action'`,
		`CREATE TABLE timers (id TEXT PRIMARY KEY)`,
		`CREATE TABLE account_timers (owner_id TEXT NOT NULL, id TEXT NOT NULL, PRIMARY KEY(owner_id,id))`,
		`DELETE FROM settings WHERE key='removed_timer_rules_v1'`,
	}
	for _, statement := range legacyStatements {
		if _, err := repo.db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}

	repo, err = Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	for _, table := range []string{"timers", "account_timers"} {
		var count int
		if err := repo.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("retired table %q still exists", table)
		}
	}

	actions, err := repo.ListActions(ctx)
	if err != nil || len(actions) != 1 {
		t.Fatalf("unexpected Actions after migration: actions=%+v err=%v", actions, err)
	}
	if actions[0].ID != mixed.ID || actions[0].Enabled || !reflect.DeepEqual(actions[0].Effects, []domain.EffectType{domain.EffectAlert}) || len(actions[0].DisabledEffects) != 0 {
		t.Fatalf("mixed Action was not sanitized safely: %+v", actions[0])
	}
	if _, exists := actions[0].EffectSettings["timer-control"]; exists {
		t.Fatalf("retired effect settings survived: %+v", actions[0].EffectSettings)
	}

	rules, err := repo.ListEventRules(ctx)
	if err != nil || len(rules) != 2 {
		t.Fatalf("unexpected Events after migration: rules=%+v err=%v", rules, err)
	}
	byID := make(map[string]domain.EventRule, len(rules))
	for _, rule := range rules {
		byID[rule.ID] = rule
	}
	if byID["inactive-mixed-event"].Active || !reflect.DeepEqual(byID["inactive-mixed-event"].AllActionIDs, []string{mixed.ID}) {
		t.Fatalf("inactive Event state/reference changed incorrectly: %+v", byID["inactive-mixed-event"])
	}
	if byID["timer-only-event"].Active || len(byID["timer-only-event"].AllActionIDs) != 0 {
		t.Fatalf("empty Event was not disabled: %+v", byID["timer-only-event"])
	}
	goal, err := repo.Goal(ctx, goals[0].Metric)
	if err != nil || goal.ActionID != "" {
		t.Fatalf("Goal retained removed Timer-only Action: goal=%+v err=%v", goal, err)
	}
}
