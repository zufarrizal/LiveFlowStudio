package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestStoreCRUDAndNoEventPersistenceTables(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	repo, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	action := domain.Action{ID: "action-1", Name: "Welcome", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 5, Volume: 100, Fade: true, EffectSettings: map[string]interface{}{"alertText": "Welcome"}}
	if _, err := repo.SaveAction(ctx, action); err != nil {
		t.Fatal(err)
	}
	actions, err := repo.ListActions(ctx)
	if err != nil || len(actions) != 1 {
		t.Fatalf("actions=%d err=%v", len(actions), err)
	}
	capabilities := domain.CapabilitySet{domain.TriggerFollow: true}
	rule := domain.EventRule{ID: "rule-1", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}}
	if _, err := repo.SaveEventRule(ctx, rule, capabilities); err != nil {
		t.Fatal(err)
	}
	timer := domain.TimerRule{ID: "timer-1", Active: true, Interval: 5, ActionID: action.ID}
	if _, err := repo.SaveTimer(ctx, timer); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteAction(ctx, action.ID); err == nil {
		t.Fatal("expected referenced action deletion to fail")
	}
	rows, err := repo.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	allowed := map[string]bool{
		"settings": true, "action_presets": true, "actions": true, "event_rules": true,
		"timers": true, "overlay_screens": true, "goal_overlays": true, "event_list_box_settings": true,
		"account_settings": true, "account_goal_overlays": true, "account_overlay_screens": true, "account_widget_overlays": true, "account_timers": true,
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		if !allowed[name] {
			t.Fatalf("unexpected persistence table %q", name)
		}
	}
}

func TestActionDisabledEffectsPersist(t *testing.T) {
	ctx := context.Background()
	repo, err := Open(filepath.Join(t.TempDir(), "disabled-effects.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	action := domain.Action{
		ID: "mixed-effects", Name: "Mixed effects", Enabled: true,
		Effects:         []domain.EffectType{domain.EffectPicture, domain.EffectAudio},
		DisabledEffects: []domain.EffectType{domain.EffectPicture},
		Screen:          1, Duration: 9, Volume: 100,
	}
	if _, err := repo.SaveAction(ctx, action); err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.GetAction(ctx, action.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.DisabledEffects, action.DisabledEffects) || loaded.Duration != 9 {
		t.Fatalf("inline-edit fields did not persist: %+v", loaded)
	}
	archive, err := repo.ExportConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	archive.AppVersion = "1.2.0-test"
	archive.Actions[0].Duration = 14
	if err := repo.ImportConfig(ctx, archive, domain.CapabilitySet{}); err != nil {
		t.Fatal(err)
	}
	imported, err := repo.GetAction(ctx, action.ID)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Duration != 14 || !reflect.DeepEqual(imported.DisabledEffects, action.DisabledEffects) {
		t.Fatalf("export/import did not retain inline-edit fields: %+v", imported)
	}
}

func TestEventListBoxSettingsPersistPerPreset(t *testing.T) {
	ctx := context.Background()
	repo, err := Open(filepath.Join(t.TempDir(), "event-list-box.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	action := domain.Action{ID: "list-action", Name: "Spawn TNT", Enabled: true, Effects: []domain.EffectType{domain.EffectMinecraft}, Screen: 1, Duration: 1, Volume: 100, EffectSettings: map[string]interface{}{"minecraft": "summon tnt"}}
	if _, err := repo.SaveAction(ctx, action); err != nil {
		t.Fatal(err)
	}
	rule := domain.EventRule{ID: "list-event", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}}
	if _, err := repo.SaveEventRule(ctx, rule, domain.CapabilitySet{domain.TriggerFollow: true}); err != nil {
		t.Fatal(err)
	}
	defaults, err := repo.EventListBoxSettings(ctx)
	if err != nil || defaults.ItemsPerRow != 5 || len(defaults.HiddenEventIDs) != 0 {
		t.Fatalf("unexpected defaults: settings=%+v err=%v", defaults, err)
	}
	saved, err := repo.SaveEventListBoxSettings(ctx, domain.EventListBoxSettings{HiddenEventIDs: []string{rule.ID, "missing", rule.ID}, ItemsPerRow: 7, DarkBackground: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.HiddenEventIDs) != 1 || saved.HiddenEventIDs[0] != rule.ID {
		t.Fatalf("hidden IDs were not normalized: %+v", saved.HiddenEventIDs)
	}
	loaded, err := repo.EventListBoxSettings(ctx)
	if err != nil || loaded.ItemsPerRow != 7 || !loaded.DarkBackground || !reflect.DeepEqual(loaded.HiddenEventIDs, []string{rule.ID}) {
		t.Fatalf("settings did not persist: settings=%+v err=%v", loaded, err)
	}
	second, err := repo.CreateActionPreset(ctx, "Second")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SelectActionPreset(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	other, err := repo.EventListBoxSettings(ctx)
	if err != nil || other.ItemsPerRow != 5 || other.DarkBackground || len(other.HiddenEventIDs) != 0 {
		t.Fatalf("preset settings leaked: settings=%+v err=%v", other, err)
	}
}

func TestGoalOverlaysPersistAndApplyCompletionBehavior(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "goals.db")
	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	goals, err := repo.ListGoals(ctx)
	if err != nil || len(goals) != 9 {
		t.Fatalf("goals=%d err=%v", len(goals), err)
	}
	goal := goals[0]
	goal.Title = "Road to 100 likes"
	goal.Target = 100
	goal.InitialTarget = 100
	goal.WhenReached = domain.GoalIncrease
	goal.IncreaseBy = 25
	goal.Style = 4
	goal.Active = false
	if _, err := repo.SaveGoal(ctx, goal); err != nil {
		t.Fatal(err)
	}
	updated, reached, err := repo.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "add", Value: 100})
	if err != nil || !reached || updated.Current != 100 || updated.Target != 125 {
		t.Fatalf("unexpected adjusted goal: goal=%+v reached=%v err=%v", updated, reached, err)
	}
	settings := domain.GoalSettings{ResetCustomOnConnect: false, PollMode: true}
	if _, err := repo.SaveGoalSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err = Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	loaded, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil || loaded.Title != goal.Title || loaded.Style != 4 || loaded.Current != 100 || loaded.Target != 125 || loaded.Active {
		t.Fatalf("goal did not persist: goal=%+v err=%v", loaded, err)
	}
	loadedSettings, err := repo.GoalSettings(ctx)
	if err != nil || !loadedSettings.PollMode || loadedSettings.ResetCustomOnConnect {
		t.Fatalf("goal settings did not persist: settings=%+v err=%v", loadedSettings, err)
	}
}

func TestOverlayWidgetSettingsPersist(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "widgets.db")
	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	widgets, err := repo.ListOverlayWidgets(ctx)
	if err != nil || len(widgets) != 4 {
		t.Fatalf("widgets=%d err=%v", len(widgets), err)
	}
	chat, err := repo.OverlayWidget(ctx, domain.WidgetChat)
	if err != nil {
		t.Fatal(err)
	}
	chat.Active = false
	chat.TextColor = "#abcdef"
	chat.MaxItems = 12
	chat.URL = "https://must-not-be-persisted.example"
	if _, err := repo.SaveOverlayWidget(ctx, chat); err != nil {
		t.Fatal(err)
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}

	repo, err = Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	loaded, err := repo.OverlayWidget(ctx, domain.WidgetChat)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Active || loaded.TextColor != "#abcdef" || loaded.MaxItems != 12 || loaded.URL != "" {
		t.Fatalf("widget settings did not persist correctly: %+v", loaded)
	}
}

func TestEveryGoalAndWidgetActiveStatePersistsAcrossReopen(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "all-overlay-active-states.db")
	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	wantGoals := make(map[domain.GoalMetric]bool)
	goals, err := repo.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for index, goal := range goals {
		goal.Active = index%2 == 0
		wantGoals[goal.Metric] = goal.Active
		if _, err := repo.SaveGoal(ctx, goal); err != nil {
			t.Fatal(err)
		}
	}
	wantWidgets := make(map[domain.OverlayWidgetKind]bool)
	widgets, err := repo.ListOverlayWidgets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for index, widget := range widgets {
		widget.Active = index%2 != 0
		wantWidgets[widget.Kind] = widget.Active
		if _, err := repo.SaveOverlayWidget(ctx, widget); err != nil {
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
	loadedGoals, err := repo.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range loadedGoals {
		if goal.Active != wantGoals[goal.Metric] {
			t.Fatalf("goal %s active=%v want=%v", goal.Metric, goal.Active, wantGoals[goal.Metric])
		}
	}
	loadedWidgets, err := repo.ListOverlayWidgets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, widget := range loadedWidgets {
		if widget.Active != wantWidgets[widget.Kind] {
			t.Fatalf("widget %s active=%v want=%v", widget.Kind, widget.Active, wantWidgets[widget.Kind])
		}
	}
}

func TestGoalInitialSyncSkipsHistoricalMilestonesAndCatchesUpTarget(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "goal-initial-sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	goal, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	goal.Target = 100_000
	goal.WhenReached = domain.GoalIncrease
	goal.IncreaseBy = 100_000
	if _, err := repo.SaveGoal(ctx, goal); err != nil {
		t.Fatal(err)
	}

	updated, reached, err := repo.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "sync", Value: 1_000_000})
	if err != nil || reached || updated.Current != 1_000_000 || updated.Target != 1_100_000 {
		t.Fatalf("initial sync did not catch up correctly: goal=%+v reached=%v err=%v", updated, reached, err)
	}

	updated, reached, err = repo.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "set", Value: 1_100_000})
	if err != nil || !reached || updated.Current != 1_100_000 || updated.Target != 1_200_000 {
		t.Fatalf("next live milestone did not advance normally: goal=%+v reached=%v err=%v", updated, reached, err)
	}
}

func TestResetAllGoalsResetsBuiltInAndCustomProgress(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "reset-all-goals.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	for _, metric := range []domain.GoalMetric{domain.GoalLikes, domain.GoalCustom1} {
		if _, _, err := repo.AdjustGoal(ctx, domain.GoalAdjustment{Metric: metric, Operation: "set", Value: 23}); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.ResetAllGoals(ctx); err != nil {
		t.Fatal(err)
	}
	goals, err := repo.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range goals {
		if goal.Current != 0 || goal.Hidden {
			t.Fatalf("goal was not reset: %+v", goal)
		}
	}
}

func TestResetAllGoalsRestoresEveryInitialTarget(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "reset-goal-targets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	goals, err := repo.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := make(map[domain.GoalMetric]int64, len(goals))
	for index, goal := range goals {
		goal.InitialTarget = int64(10_000 + index)
		goal.Target = 1_000_000 + int64(index)
		goal.Current = 999_999
		goal.Hidden = true
		want[goal.Metric] = goal.InitialTarget
		if _, err := repo.SaveGoal(ctx, goal); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.ResetAllGoals(ctx); err != nil {
		t.Fatal(err)
	}
	reset, err := repo.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range reset {
		if goal.Current != 0 || goal.Target != want[goal.Metric] || goal.InitialTarget != want[goal.Metric] || goal.Hidden {
			t.Fatalf("goal was not restored to its initial state: %+v", goal)
		}
	}
}

func TestUnsupportedActiveTriggerRejected(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	rule := domain.EventRule{ID: "shop", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerShopPurchase}
	if _, err := repo.SaveEventRule(context.Background(), rule, domain.CapabilitySet{}); err == nil {
		t.Fatal("expected unsupported active trigger to be rejected")
	}
}

func TestActionPresetsIsolateActionsEventsAndEnabledState(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "presets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	if err := repo.SetActionPresetOwner(ctx, "supabase-user-1"); err != nil {
		t.Fatal(err)
	}
	presets, err := repo.ListActionPresets(ctx)
	if err != nil || len(presets) != 1 || !presets[0].Active {
		t.Fatalf("initial presets=%+v err=%v", presets, err)
	}
	firstID := presets[0].ID
	firstAction := domain.Action{ID: "first-action", Name: "Welcome", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 5, Volume: 100, EffectSettings: map[string]interface{}{"alertText": "Hello"}}
	if _, err := repo.SaveAction(ctx, firstAction); err != nil {
		t.Fatal(err)
	}
	firstEvent := domain.EventRule{ID: "first-event", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{firstAction.ID}}
	if _, err := repo.SaveEventRule(ctx, firstEvent, domain.CapabilitySet{domain.TriggerFollow: true}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetActionsEnabled(ctx, false); err != nil {
		t.Fatal(err)
	}
	second, err := repo.CreateActionPreset(ctx, "Gaming")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SelectActionPreset(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	actions, err := repo.ListActions(ctx)
	if err != nil || len(actions) != 0 {
		t.Fatalf("second preset actions=%+v err=%v", actions, err)
	}
	enabled, err := repo.ActionsEnabled(ctx)
	if err != nil || !enabled {
		t.Fatalf("second preset enabled=%v err=%v", enabled, err)
	}
	secondAction := firstAction
	secondAction.ID = "second-action"
	if _, err := repo.SaveAction(ctx, secondAction); err != nil {
		t.Fatalf("same action name should be valid in another preset: %v", err)
	}
	if err := repo.SelectActionPreset(ctx, firstID); err != nil {
		t.Fatal(err)
	}
	actions, err = repo.ListActions(ctx)
	if err != nil || len(actions) != 1 || actions[0].ID != firstAction.ID {
		t.Fatalf("first preset actions=%+v err=%v", actions, err)
	}
	events, err := repo.ListEventRules(ctx)
	if err != nil || len(events) != 1 || events[0].ID != firstEvent.ID {
		t.Fatalf("first preset events=%+v err=%v", events, err)
	}
	enabled, err = repo.ActionsEnabled(ctx)
	if err != nil || enabled {
		t.Fatalf("first preset enabled=%v err=%v", enabled, err)
	}
}

func TestActionPresetLimitIsTenPerOwner(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "preset-limit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	if err := repo.SetActionPresetOwner(ctx, "supabase-user-limit"); err != nil {
		t.Fatal(err)
	}
	for index := 2; index <= 10; index++ {
		if _, err := repo.CreateActionPreset(ctx, fmt.Sprintf("Preset %d", index)); err != nil {
			t.Fatalf("create preset %d: %v", index, err)
		}
	}
	if _, err := repo.CreateActionPreset(ctx, "Preset 11"); err == nil {
		t.Fatal("expected the eleventh preset to be rejected")
	}
	presets, err := repo.ListActionPresets(ctx)
	if err != nil || len(presets) != 10 {
		t.Fatalf("presets=%d err=%v", len(presets), err)
	}
}

func TestLiveSessionIDIsScopedPerAccount(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "live-session.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()

	if _, err := repo.SetAccountOwner(ctx, "user-1"); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveLiveSessionID(ctx, "room-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetAccountOwner(ctx, "user-2"); err != nil {
		t.Fatal(err)
	}
	if sessionID, err := repo.LiveSessionID(ctx); err != nil || sessionID != "" {
		t.Fatalf("second account inherited session %q: %v", sessionID, err)
	}
	if err := repo.SaveLiveSessionID(ctx, "room-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetAccountOwner(ctx, "user-1"); err != nil {
		t.Fatal(err)
	}
	if sessionID, err := repo.LiveSessionID(ctx); err != nil || sessionID != "room-1" {
		t.Fatalf("first account session=%q err=%v", sessionID, err)
	}
	if err := repo.SaveLiveSessionID(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if sessionID, err := repo.LiveSessionID(ctx); err != nil || sessionID != "" {
		t.Fatalf("cleared session=%q err=%v", sessionID, err)
	}
}

func TestAccountScopeIsolatesSetupGoalsScreensTimersAndPresets(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "account-scope.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()

	legacySetup := domain.DefaultSetupSettings()
	legacySetup.MinecraftAddress = "127.0.0.11"
	if _, err := repo.SaveSetupSettings(ctx, legacySetup); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "set", Value: 11}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetOverlayQueueLimit(ctx, 1, 7); err != nil {
		t.Fatal(err)
	}
	actionOne, err := repo.SaveAction(ctx, domain.Action{ID: "account-one-action", Name: "Account One Action", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveTimer(ctx, domain.TimerRule{ID: "account-one-timer", Active: true, Interval: 5, ActionID: actionOne.ID}); err != nil {
		t.Fatal(err)
	}

	adopted, err := repo.SetAccountOwner(ctx, "supabase-user-1")
	if err != nil || !adopted {
		t.Fatalf("first account did not adopt legacy workspace: adopted=%v err=%v", adopted, err)
	}
	assertAccountScope(t, repo, "127.0.0.11", 11, 7, "account-one-action", "account-one-timer")

	adopted, err = repo.SetAccountOwner(ctx, "supabase-user-2")
	if err != nil || adopted {
		t.Fatalf("second account unexpectedly adopted legacy workspace: adopted=%v err=%v", adopted, err)
	}
	assertAccountScope(t, repo, "127.0.0.1", 0, 5, "", "")
	setupTwo := domain.DefaultSetupSettings()
	setupTwo.MinecraftAddress = "127.0.0.12"
	if _, err := repo.SaveSetupSettings(ctx, setupTwo); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "set", Value: 22}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetOverlayQueueLimit(ctx, 1, 9); err != nil {
		t.Fatal(err)
	}
	actionTwo, err := repo.SaveAction(ctx, domain.Action{ID: "account-two-action", Name: "Account Two Action", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveTimer(ctx, domain.TimerRule{ID: "account-two-timer", Active: true, Interval: 6, ActionID: actionTwo.ID}); err != nil {
		t.Fatal(err)
	}
	assertAccountScope(t, repo, "127.0.0.12", 22, 9, "account-two-action", "account-two-timer")

	if _, err := repo.SetAccountOwner(ctx, "supabase-user-1"); err != nil {
		t.Fatal(err)
	}
	assertAccountScope(t, repo, "127.0.0.11", 11, 7, "account-one-action", "account-one-timer")
}

func TestAccountScopeMigrationPreservesLegacySetupForFirstAccount(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "legacy-account-scope.db")
	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	legacy := domain.DefaultSetupSettings()
	legacy.MinecraftAddress = "127.0.0.9"
	encoded, err := marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO settings(key,value,updated_at) VALUES('setup_settings',?,?)`, encoded, stamp(time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	local, err := repo.SetupSettings(ctx)
	if err != nil || local.MinecraftAddress != "127.0.0.9" {
		t.Fatalf("legacy Setup was not copied into scoped storage: %+v err=%v", local, err)
	}
	var legacyRows int
	if err := repo.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings WHERE key='setup_settings'`).Scan(&legacyRows); err != nil {
		t.Fatal(err)
	}
	if legacyRows != 0 {
		t.Fatal("obsolete unscoped Setup row was not removed")
	}
	adopted, err := repo.SetAccountOwner(ctx, "first-auth-user")
	if err != nil || !adopted {
		t.Fatalf("legacy workspace was not adopted: adopted=%v err=%v", adopted, err)
	}
	first, err := repo.SetupSettings(ctx)
	if err != nil || first.MinecraftAddress != "127.0.0.9" {
		t.Fatalf("first account lost legacy Setup: %+v err=%v", first, err)
	}
	if _, err := repo.SetAccountOwner(ctx, "second-auth-user"); err != nil {
		t.Fatal(err)
	}
	second, err := repo.SetupSettings(ctx)
	if err != nil || second.MinecraftAddress != "127.0.0.1" {
		t.Fatalf("second account inherited legacy Setup: %+v err=%v", second, err)
	}
}

func assertAccountScope(t *testing.T, repo *Store, minecraftAddress string, likes int64, queueLimit int, actionID, timerID string) {
	t.Helper()
	ctx := context.Background()
	settings, err := repo.SetupSettings(ctx)
	if err != nil || settings.MinecraftAddress != minecraftAddress {
		t.Fatalf("unexpected scoped Setup: %+v err=%v", settings, err)
	}
	goal, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil || goal.Current != likes {
		t.Fatalf("unexpected scoped Goal: %+v err=%v", goal, err)
	}
	screens, err := repo.ListOverlayScreens(ctx)
	if err != nil || len(screens) != 8 || screens[0].QueueLimit != queueLimit {
		t.Fatalf("unexpected scoped Screens: %+v err=%v", screens, err)
	}
	actions, err := repo.ListActions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if actionID == "" {
		if len(actions) != 0 {
			t.Fatalf("expected no scoped Actions, got %+v", actions)
		}
	} else if len(actions) != 1 || actions[0].ID != actionID {
		t.Fatalf("unexpected scoped Actions: %+v", actions)
	}
	timers, err := repo.ListTimers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if timerID == "" {
		if len(timers) != 0 {
			t.Fatalf("expected no scoped Timers, got %+v", timers)
		}
	} else if len(timers) != 1 || timers[0].ID != timerID {
		t.Fatalf("unexpected scoped Timers: %+v", timers)
	}
}

func TestActionPresetMigrationPreservesLegacyActionsAndEvents(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	legacyStatements := []string{
		`CREATE TABLE actions (id TEXT PRIMARY KEY, name TEXT NOT NULL COLLATE NOCASE UNIQUE, description TEXT NOT NULL, enabled INTEGER NOT NULL, effects_json TEXT NOT NULL, screen INTEGER NOT NULL, duration INTEGER NOT NULL, points_add INTEGER NOT NULL, points_remove INTEGER NOT NULL, volume INTEGER NOT NULL, global_cooldown INTEGER NOT NULL, user_cooldown INTEGER NOT NULL, fade INTEGER NOT NULL, repeat_gift_combo INTEGER NOT NULL, skip_on_next INTEGER NOT NULL, effect_settings_json TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE event_rules (id TEXT PRIMARY KEY, active INTEGER NOT NULL, audience TEXT NOT NULL, audience_value TEXT NOT NULL, trigger TEXT NOT NULL, condition_value TEXT NOT NULL, all_action_ids_json TEXT NOT NULL, random_action_ids_json TEXT NOT NULL, team_level INTEGER NOT NULL, points_level INTEGER NOT NULL, priority INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE points_balances (user_id TEXT PRIMARY KEY, balance INTEGER NOT NULL, level INTEGER NOT NULL, version INTEGER NOT NULL, updated_at TEXT NOT NULL)`,
		`INSERT INTO actions VALUES('legacy-action','Legacy Action','',1,'["alert"]',1,5,0,0,100,0,0,1,0,0,'{"alertText":"Legacy"}','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`,
		`INSERT INTO event_rules VALUES('legacy-event',1,'everyone','','follow','','["legacy-action"]','[]',0,0,0,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`,
		`INSERT INTO points_balances VALUES('legacy-viewer',50,2,1,'2026-01-01T00:00:00Z')`,
	}
	for _, statement := range legacyStatements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	actions, err := repo.ListActions(ctx)
	if err != nil || len(actions) != 1 || actions[0].ID != "legacy-action" {
		t.Fatalf("legacy actions=%+v err=%v", actions, err)
	}
	events, err := repo.ListEventRules(ctx)
	if err != nil || len(events) != 1 || events[0].ID != "legacy-event" {
		t.Fatalf("legacy events=%+v err=%v", events, err)
	}
	if has, err := repo.tableHasColumn(ctx, "actions", "points_add"); err != nil || has {
		t.Fatalf("legacy Action points column was not removed: has=%v err=%v", has, err)
	}
	if has, err := repo.tableHasColumn(ctx, "event_rules", "points_level"); err != nil || has {
		t.Fatalf("legacy Event points column was not removed: has=%v err=%v", has, err)
	}
	var retiredTables int
	if err := repo.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='points_balances'`).Scan(&retiredTables); err != nil || retiredTables != 0 {
		t.Fatalf("retired points table still exists: count=%d err=%v", retiredTables, err)
	}
}

func TestPointsRemovalMigrationPreservesCurrentPresetData(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "retired-points.db")
	ctx := context.Background()
	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	action, err := repo.SaveAction(ctx, domain.Action{ID: "kept-action", Name: "Kept Action", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 2, Volume: 80})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveEventRule(ctx, domain.EventRule{ID: "kept-event", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}}, domain.CapabilitySet{domain.TriggerFollow: true}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`ALTER TABLE actions ADD COLUMN points_add INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE actions ADD COLUMN points_remove INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE event_rules ADD COLUMN points_level INTEGER NOT NULL DEFAULT 0`,
		`CREATE TABLE points_balances (user_id TEXT PRIMARY KEY, balance INTEGER NOT NULL, level INTEGER NOT NULL, version INTEGER NOT NULL, updated_at TEXT NOT NULL)`,
		`INSERT INTO points_balances VALUES('legacy-viewer',25,1,1,'2026-01-01T00:00:00Z')`,
		`DELETE FROM settings WHERE key='removed_points_system_v1'`,
	} {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	repo, err = Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	actions, err := repo.ListActions(ctx)
	if err != nil || len(actions) != 1 || actions[0].ID != action.ID {
		t.Fatalf("Action was not preserved: actions=%+v err=%v", actions, err)
	}
	events, err := repo.ListEventRules(ctx)
	if err != nil || len(events) != 1 || events[0].ID != "kept-event" {
		t.Fatalf("Event was not preserved: events=%+v err=%v", events, err)
	}
	if has, _ := repo.tableHasColumn(ctx, "actions", "points_add"); has {
		t.Fatal("retired Action column still exists")
	}
	if has, _ := repo.tableHasColumn(ctx, "event_rules", "points_level"); has {
		t.Fatal("retired Event column still exists")
	}
}

func TestSetupSettingsRequireExplicitSave(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	settings, err := repo.SetupSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if settings.OBSAddress != "127.0.0.1" || settings.OBSPort != 4455 {
		t.Fatalf("unexpected defaults: %+v", settings)
	}
	settings.TikTokUsername = "@creator"
	settings.OBSAddress = "localhost"
	saved, err := repo.SaveSetupSettings(ctx, settings)
	if err != nil {
		t.Fatal(err)
	}
	if saved.TikTokUsername != "creator" {
		t.Fatalf("username was not normalized: %q", saved.TikTokUsername)
	}
	loaded, err := repo.SetupSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.OBSAddress != "localhost" || loaded.TikTokUsername != "creator" {
		t.Fatalf("saved settings not loaded: %+v", loaded)
	}
}

func TestOverlayTokenPersistsInSQLite(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	first, err := repo.OverlayToken(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) < 24 {
		t.Fatalf("overlay token is unexpectedly short: %q", first)
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	second, err := reopened.OverlayToken(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Fatalf("overlay token changed after reopen: %q != %q", second, first)
	}
}

func TestSetupSettingsRoundTripsEveryFrontendField(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	settings := domain.SetupSettings{
		TikTokUsername:          "creator",
		OBSAddress:              "localhost",
		OBSPort:                 4456,
		OBSPassword:             "obs-secret", // secret-scan: allow-test-fixture
		StreamerbotAddress:      "127.0.0.1",
		StreamerbotPort:         8081,
		StreamerbotEndpoint:     "/ws",
		StreamerbotPassword:     "streamer-secret", // secret-scan: allow-test-fixture
		MinecraftPlayer:         "@p",
		MinecraftAddress:        "localhost",
		MinecraftPort:           4568,
		MinecraftKey:            "server-tap-secret",
		PublicOverlayURL:        "https://overlay.example.com",
		UseLocalizedGiftNames:   false,
		UseDisplayNames:         false,
		ProcessFirstEmoteOnly:   false,
		QueueKeystrokesByScreen: false,
		TikTokLanguage:          "id-ID",
	}
	saved, err := repo.SaveSetupSettings(ctx, settings)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.SetupSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, saved) {
		t.Fatalf("setup settings round trip mismatch:\nsaved:  %+v\nloaded: %+v", saved, loaded)
	}
}

func TestConfigArchiveRoundTripAndValidation(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	action := domain.Action{ID: "action", Name: "Alert", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 2, Volume: 100}
	if _, err := repo.SaveAction(ctx, action); err != nil {
		t.Fatal(err)
	}
	rule := domain.EventRule{ID: "rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}}
	capabilities := domain.CapabilitySet{domain.TriggerFollow: true}
	if _, err := repo.SaveEventRule(ctx, rule, capabilities); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveTimer(ctx, domain.TimerRule{ID: "timer", Active: true, Interval: 5, ActionID: action.ID}); err != nil {
		t.Fatal(err)
	}
	archive, err := repo.ExportConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if archive.FormatVersion != domain.CurrentConfigArchiveFormatVersion || len(archive.Actions) != 1 || len(archive.EventRules) != 1 || len(archive.Timers) != 1 || len(archive.Screens) != 8 || len(archive.Goals) != 9 || len(archive.OverlayWidgets) != 4 {
		t.Fatalf("unexpected archive: %+v", archive)
	}
	archive.AppVersion = "1.1.5-test"
	invalid := archive
	invalid.Actions = nil
	if err := repo.ImportConfig(ctx, invalid, capabilities); err == nil {
		t.Fatal("expected missing action reference to reject import")
	}
	actions, _ := repo.ListActions(ctx)
	if len(actions) != 1 {
		t.Fatal("invalid import changed existing configuration")
	}
	unsupported := archive
	unsupported.Actions = append([]domain.Action(nil), archive.Actions...)
	unsupported.Actions[0].Effects = []domain.EffectType{domain.EffectWebhook}
	if err := repo.ImportConfig(ctx, unsupported, capabilities); err == nil {
		t.Fatal("expected unavailable action effect to reject import")
	}
	archive.Setup.OBSAddress = "localhost"
	if err := repo.ImportConfig(ctx, archive, capabilities); err != nil {
		t.Fatal(err)
	}
	settings, _ := repo.SetupSettings(ctx)
	if settings.OBSAddress != "localhost" {
		t.Fatalf("round trip lost settings: settings=%+v", settings)
	}
}
