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
		"overlay_screens": true, "goal_overlays": true, "event_list_box_settings": true,
		"account_settings": true, "account_goal_overlays": true, "preset_goal_settings": true, "account_overlay_screens": true, "account_widget_overlays": true,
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

func TestRepeatGiftComboDelayAppliesToEveryActionInActivePreset(t *testing.T) {
	ctx := context.Background()
	repo, err := Open(filepath.Join(t.TempDir(), "repeat-combo-delay.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	presetID, err := repo.ActiveActionPresetID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []domain.Action{
		{ID: "first-repeat", Name: "First repeat", Enabled: true, Effects: []domain.EffectType{domain.EffectMinecraft}, Screen: 1, Duration: 1, Volume: 100, RepeatGiftCombo: true, RepeatGiftComboDelay: true},
		{ID: "second-repeat", Name: "Second repeat", Enabled: true, Effects: []domain.EffectType{domain.EffectMinecraft}, Screen: 1, Duration: 1, Volume: 100, RepeatGiftCombo: true},
	} {
		if saved, err := repo.SaveAction(ctx, action); err != nil {
			t.Fatal(err)
		} else if saved.RepeatGiftComboDelay {
			t.Fatal("per-Action delay overrode the disabled preset default")
		}
	}
	if err := repo.SetRepeatGiftComboDelay(ctx, presetID, true); err != nil {
		t.Fatal(err)
	}
	enabled, err := repo.RepeatGiftComboDelay(ctx)
	if err != nil || !enabled {
		t.Fatalf("preset delay enabled=%v err=%v", enabled, err)
	}
	actions, err := repo.ListActions(ctx)
	if err != nil || len(actions) != 2 {
		t.Fatalf("actions=%+v err=%v", actions, err)
	}
	for _, action := range actions {
		if !action.RepeatGiftComboDelay {
			t.Fatalf("global delay was not applied to %s", action.Name)
		}
	}
	archive, err := repo.ExportConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range archive.Actions {
		if !action.RepeatGiftComboDelay {
			t.Fatalf("exported global repeat delay was not retained: %+v", archive.Actions)
		}
	}
	archive.AppVersion = "global-delay-test"
	emptyArchive := archive
	emptyArchive.Actions = []domain.Action{}
	emptyArchive.EventRules = []domain.EventRule{}
	if err := repo.ImportConfig(ctx, emptyArchive, domain.CapabilitySet{}); err != nil {
		t.Fatal(err)
	}
	emptyExport, err := repo.ExportConfig(ctx)
	if err != nil || !emptyExport.RepeatGiftComboDelay || len(emptyExport.Actions) != 0 {
		t.Fatalf("empty preset export lost global delay: archive=%+v err=%v", emptyExport, err)
	}
	if err := repo.SetRepeatGiftComboDelay(ctx, presetID, false); err != nil {
		t.Fatal(err)
	}
	actions, err = repo.ListActions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range actions {
		if action.RepeatGiftComboDelay {
			t.Fatalf("disabled global delay remained active for %s", action.Name)
		}
	}
	archive.FormatVersion = domain.PresetScopedConfigArchiveFormatVersion
	archive.RepeatGiftComboDelay = false
	if err := repo.ImportConfig(ctx, archive, domain.CapabilitySet{}); err != nil {
		t.Fatal(err)
	}
	enabled, err = repo.RepeatGiftComboDelay(ctx)
	if err != nil || !enabled {
		t.Fatalf("legacy v2 imported preset delay enabled=%v err=%v", enabled, err)
	}
}

func TestRepeatGiftComboDelayMigrationPromotesLegacyPerActionSettingToPreset(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "legacy-per-action-delay.db")
	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE TABLE action_presets (id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, name TEXT NOT NULL COLLATE NOCASE, active INTEGER NOT NULL DEFAULT 0, actions_enabled INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE(owner_id,name))`,
		`CREATE TABLE actions (id TEXT PRIMARY KEY, preset_id TEXT NOT NULL, name TEXT NOT NULL COLLATE NOCASE, description TEXT NOT NULL, enabled INTEGER NOT NULL, effects_json TEXT NOT NULL, disabled_effects_json TEXT NOT NULL DEFAULT '[]', screen INTEGER NOT NULL, duration INTEGER NOT NULL, volume INTEGER NOT NULL, global_cooldown INTEGER NOT NULL, user_cooldown INTEGER NOT NULL, fade INTEGER NOT NULL, repeat_gift_combo INTEGER NOT NULL, repeat_gift_combo_delay INTEGER NOT NULL DEFAULT 0, skip_on_next INTEGER NOT NULL, effect_settings_json TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE(preset_id,name), FOREIGN KEY(preset_id) REFERENCES action_presets(id) ON DELETE CASCADE)`,
		`CREATE TABLE event_rules (id TEXT PRIMARY KEY, preset_id TEXT NOT NULL, active INTEGER NOT NULL, audience TEXT NOT NULL, audience_value TEXT NOT NULL, trigger TEXT NOT NULL, condition_value TEXT NOT NULL, all_action_ids_json TEXT NOT NULL, random_action_ids_json TEXT NOT NULL, team_level INTEGER NOT NULL, priority INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, FOREIGN KEY(preset_id) REFERENCES action_presets(id) ON DELETE CASCADE)`,
		`INSERT INTO action_presets(id,owner_id,name,active,actions_enabled,created_at,updated_at) VALUES('legacy-preset','local','Default',1,1,'2026-08-14T00:00:00Z','2026-08-14T00:00:00Z')`,
		`INSERT INTO actions VALUES('paced','legacy-preset','Paced','',1,'["minecraft"]','[]',1,1,100,0,0,1,1,1,0,'{}','2026-08-14T00:00:00Z','2026-08-14T00:00:00Z')`,
		`INSERT INTO actions VALUES('immediate','legacy-preset','Immediate','',1,'["minecraft"]','[]',1,1,100,0,0,1,1,0,0,'{}','2026-08-14T00:00:00Z','2026-08-14T00:00:00Z')`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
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
	enabled, err := repo.RepeatGiftComboDelay(ctx)
	if err != nil || !enabled {
		t.Fatalf("migrated preset delay enabled=%v err=%v", enabled, err)
	}
	actions, err := repo.ListActions(ctx)
	if err != nil || len(actions) != 2 {
		t.Fatalf("migrated actions=%+v err=%v", actions, err)
	}
	for _, action := range actions {
		if !action.RepeatGiftComboDelay {
			t.Fatalf("legacy delay was not normalized globally for %s", action.Name)
		}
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
	if err != nil || defaults.ItemsPerRow != 5 || defaults.HideBoxes || defaults.HideText || len(defaults.HiddenEventIDs) != 0 {
		t.Fatalf("unexpected defaults: settings=%+v err=%v", defaults, err)
	}
	saved, err := repo.SaveEventListBoxSettings(ctx, domain.EventListBoxSettings{
		HiddenEventIDs: []string{rule.ID, "missing", rule.ID}, ItemsPerRow: 7, DarkBackground: true, HideBoxes: true, HideText: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.HiddenEventIDs) != 1 || saved.HiddenEventIDs[0] != rule.ID {
		t.Fatalf("hidden IDs were not normalized: %+v", saved.HiddenEventIDs)
	}
	loaded, err := repo.EventListBoxSettings(ctx)
	if err != nil || loaded.ItemsPerRow != 7 || !loaded.DarkBackground || !loaded.HideBoxes || !loaded.HideText || !reflect.DeepEqual(loaded.HiddenEventIDs, []string{rule.ID}) {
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
	if err != nil || other.ItemsPerRow != 5 || other.DarkBackground || other.HideBoxes || other.HideText || len(other.HiddenEventIDs) != 0 {
		t.Fatalf("preset settings leaked: settings=%+v err=%v", other, err)
	}
}

func TestEventListBoxSettingsMigrationAddsVisibilityColumns(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "legacy-event-list-box.db")
	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE TABLE action_presets (id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, name TEXT NOT NULL COLLATE NOCASE, active INTEGER NOT NULL DEFAULT 0, actions_enabled INTEGER NOT NULL DEFAULT 1, repeat_gift_combo_delay INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE(owner_id,name))`,
		`INSERT INTO action_presets(id,owner_id,name,active,actions_enabled,repeat_gift_combo_delay,created_at,updated_at) VALUES('legacy-preset','local','Default',1,1,0,'2026-08-21T00:00:00Z','2026-08-21T00:00:00Z')`,
		`CREATE TABLE event_list_box_settings (preset_id TEXT PRIMARY KEY, hidden_event_ids_json TEXT NOT NULL, items_per_row INTEGER NOT NULL CHECK(items_per_row BETWEEN 4 AND 8), dark_background INTEGER NOT NULL, updated_at TEXT NOT NULL, FOREIGN KEY(preset_id) REFERENCES action_presets(id) ON DELETE CASCADE)`,
		`INSERT INTO event_list_box_settings(preset_id,hidden_event_ids_json,items_per_row,dark_background,updated_at) VALUES('legacy-preset','[]',6,1,'2026-08-21T00:00:00Z')`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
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
	settings, err := repo.EventListBoxSettings(context.Background())
	if err != nil || settings.ItemsPerRow != 6 || !settings.DarkBackground || settings.HideBoxes || settings.HideText {
		t.Fatalf("legacy Event List Box settings were not migrated safely: settings=%+v err=%v", settings, err)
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
	settings, err := repo.GoalSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.ResetCustomOnConnect = false
	settings.PollMode = true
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
	if _, err := repo.SetAccountOwner(ctx, "supabase-user-1"); err != nil {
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
	if err := repo.SetRepeatGiftComboDelay(ctx, firstID, true); err != nil {
		t.Fatal(err)
	}
	firstGoal, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	firstGoal.Title = "First preset Likes"
	firstGoal.ActionID = firstAction.ID
	if _, err := repo.SaveGoal(ctx, firstGoal); err != nil {
		t.Fatal(err)
	}
	firstSettings, err := repo.GoalSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	firstSettings.ResetCustomOnConnect = false
	firstSettings.PollMode = true
	if _, err := repo.SaveGoalSettings(ctx, firstSettings); err != nil {
		t.Fatal(err)
	}
	second, err := repo.CreateActionPreset(ctx, "Gaming")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SelectActionPreset(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetRepeatGiftComboDelay(ctx, firstID, false); err == nil {
		t.Fatal("stale preset changed the active preset repeat delay")
	}
	actions, err := repo.ListActions(ctx)
	if err != nil || len(actions) != 0 {
		t.Fatalf("second preset actions=%+v err=%v", actions, err)
	}
	enabled, err := repo.ActionsEnabled(ctx)
	if err != nil || !enabled {
		t.Fatalf("second preset enabled=%v err=%v", enabled, err)
	}
	repeatDelay, err := repo.RepeatGiftComboDelay(ctx)
	if err != nil || repeatDelay {
		t.Fatalf("second preset repeat delay=%v err=%v", repeatDelay, err)
	}
	secondGoal, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil || secondGoal.Title == firstGoal.Title || secondGoal.ActionID != "" {
		t.Fatalf("second preset inherited first Goal: %+v err=%v", secondGoal, err)
	}
	staleFirstGoal := firstGoal
	staleFirstGoal.Title = "Stale first preset write"
	if _, err := repo.SaveGoal(ctx, staleFirstGoal); err == nil {
		t.Fatal("stale Goal snapshot was written into the newly active preset")
	}
	staleFirstSettings := firstSettings
	staleFirstSettings.PollMode = false
	if _, err := repo.SaveGoalSettings(ctx, staleFirstSettings); err == nil {
		t.Fatal("stale Goal settings were written into the newly active preset")
	}
	secondGoal.Title = "Second preset Likes"
	if _, err := repo.SaveGoal(ctx, secondGoal); err != nil {
		t.Fatal(err)
	}
	secondSettings, err := repo.GoalSettings(ctx)
	if err != nil || !secondSettings.ResetCustomOnConnect || secondSettings.PollMode {
		t.Fatalf("second preset inherited Goal settings: %+v err=%v", secondSettings, err)
	}
	secondGoal.ActionID = firstAction.ID
	if _, err := repo.SaveGoal(ctx, secondGoal); err == nil {
		t.Fatal("Goal accepted an Action from another preset")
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
	repeatDelay, err = repo.RepeatGiftComboDelay(ctx)
	if err != nil || !repeatDelay {
		t.Fatalf("first preset repeat delay=%v err=%v", repeatDelay, err)
	}
	loadedGoal, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil || loadedGoal.Title != firstGoal.Title || loadedGoal.ActionID != firstAction.ID {
		t.Fatalf("first preset Goal was not restored: %+v err=%v", loadedGoal, err)
	}
	loadedSettings, err := repo.GoalSettings(ctx)
	if err != nil || loadedSettings.ResetCustomOnConnect || !loadedSettings.PollMode {
		t.Fatalf("first preset Goal settings were not restored: %+v err=%v", loadedSettings, err)
	}
	if err := repo.SelectActionPreset(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteActionPreset(ctx, firstID); err != nil {
		t.Fatal(err)
	}
	for tableName, query := range map[string]string{
		"Goals":         `SELECT COUNT(*) FROM account_goal_overlays WHERE preset_id=?`,
		"Goal settings": `SELECT COUNT(*) FROM preset_goal_settings WHERE preset_id=?`,
	} {
		var count int
		if err := repo.db.QueryRowContext(ctx, query, firstID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("deleted preset retained %s rows: %d", tableName, count)
		}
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

func TestPresetGoalMigrationClonesLegacySettingsAndClearsCrossPresetAction(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "legacy-preset-goals.db")
	ctx := context.Background()
	repo, err := Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetAccountOwner(ctx, "migration-owner"); err != nil {
		t.Fatal(err)
	}
	presets, err := repo.ListActionPresets(ctx)
	if err != nil || len(presets) != 1 {
		t.Fatalf("initial presets=%+v err=%v", presets, err)
	}
	firstID := presets[0].ID
	action, err := repo.SaveAction(ctx, domain.Action{ID: "legacy-goal-action", Name: "Legacy Goal Action", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100})
	if err != nil {
		t.Fatal(err)
	}
	goal, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	goal.Title = "Migrated preset Goal"
	goal.ActionID = action.ID
	if _, err := repo.SaveGoal(ctx, goal); err != nil {
		t.Fatal(err)
	}
	settings, err := repo.GoalSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.ResetCustomOnConnect = false
	settings.PollMode = true
	if _, err := repo.SaveGoalSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	second, err := repo.CreateActionPreset(ctx, "Second")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	legacyStatements := []string{
		`INSERT INTO account_settings(owner_id,key,value,updated_at) SELECT owner_id,'goal_settings',value,updated_at FROM preset_goal_settings WHERE preset_id='` + firstID + `'`,
		`DROP TABLE preset_goal_settings`,
		`CREATE TABLE account_goal_overlays_legacy (
			owner_id TEXT NOT NULL, metric TEXT NOT NULL, label TEXT NOT NULL, unit TEXT NOT NULL, title TEXT NOT NULL,
			current_value INTEGER NOT NULL, target_value INTEGER NOT NULL, initial_target INTEGER NOT NULL, active INTEGER NOT NULL,
			when_reached TEXT NOT NULL, increase_by INTEGER NOT NULL, action_id TEXT NOT NULL, style INTEGER NOT NULL,
			appearance_json TEXT NOT NULL, hidden INTEGER NOT NULL, updated_at TEXT NOT NULL, PRIMARY KEY(owner_id,metric))`,
		`INSERT INTO account_goal_overlays_legacy(owner_id,metric,label,unit,title,current_value,target_value,initial_target,active,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at)
		 SELECT owner_id,metric,label,unit,title,current_value,target_value,initial_target,active,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at
		 FROM account_goal_overlays WHERE preset_id='` + firstID + `'`,
		`DROP TABLE account_goal_overlays`,
		`ALTER TABLE account_goal_overlays_legacy RENAME TO account_goal_overlays`,
	}
	for _, statement := range legacyStatements {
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
	if err := repo.SetActionPresetOwner(ctx, "migration-owner"); err != nil {
		t.Fatal(err)
	}
	if err := repo.SelectActionPreset(ctx, firstID); err != nil {
		t.Fatal(err)
	}
	firstGoal, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil || firstGoal.Title != goal.Title || firstGoal.ActionID != action.ID {
		t.Fatalf("legacy Goal not preserved for original preset: %+v err=%v", firstGoal, err)
	}
	if err := repo.SelectActionPreset(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	secondGoal, err := repo.Goal(ctx, domain.GoalLikes)
	if err != nil || secondGoal.Title != goal.Title || secondGoal.ActionID != "" {
		t.Fatalf("legacy Goal was not safely cloned: %+v err=%v", secondGoal, err)
	}
	secondSettings, err := repo.GoalSettings(ctx)
	if err != nil || secondSettings.ResetCustomOnConnect || !secondSettings.PollMode {
		t.Fatalf("legacy Goal settings were not cloned: %+v err=%v", secondSettings, err)
	}
}

func TestNewSessionResetsEveryPresetUsingItsOwnGoalSettings(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "preset-session-reset.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	if _, err := repo.SetAccountOwner(ctx, "session-owner"); err != nil {
		t.Fatal(err)
	}
	presets, err := repo.ListActionPresets(ctx)
	if err != nil || len(presets) != 1 {
		t.Fatalf("initial presets=%+v err=%v", presets, err)
	}
	firstID := presets[0].ID
	firstSettings, _ := repo.GoalSettings(ctx)
	firstSettings.ResetCustomOnConnect = false
	if _, err := repo.SaveGoalSettings(ctx, firstSettings); err != nil {
		t.Fatal(err)
	}
	for _, metric := range []domain.GoalMetric{domain.GoalLikes, domain.GoalCustom1} {
		if _, _, err := repo.AdjustGoal(ctx, domain.GoalAdjustment{PresetID: firstID, Metric: metric, Operation: "set", Value: 31}); err != nil {
			t.Fatal(err)
		}
	}
	second, err := repo.CreateActionPreset(ctx, "Second")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SelectActionPreset(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	for _, metric := range []domain.GoalMetric{domain.GoalLikes, domain.GoalCustom1} {
		if _, _, err := repo.AdjustGoal(ctx, domain.GoalAdjustment{PresetID: second.ID, Metric: metric, Operation: "set", Value: 47}); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.ResetSessionGoalsAllPresets(ctx); err != nil {
		t.Fatal(err)
	}
	secondLike, _ := repo.Goal(ctx, domain.GoalLikes)
	secondCustom, _ := repo.Goal(ctx, domain.GoalCustom1)
	if secondLike.Current != 0 || secondCustom.Current != 0 {
		t.Fatalf("second preset was not reset: like=%d custom=%d", secondLike.Current, secondCustom.Current)
	}
	if err := repo.SelectActionPreset(ctx, firstID); err != nil {
		t.Fatal(err)
	}
	firstLike, _ := repo.Goal(ctx, domain.GoalLikes)
	firstCustom, _ := repo.Goal(ctx, domain.GoalCustom1)
	if firstLike.Current != 0 || firstCustom.Current != 31 {
		t.Fatalf("first preset reset ignored its settings: like=%d custom=%d", firstLike.Current, firstCustom.Current)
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

func TestAccountScopeIsolatesSetupGoalsScreensAndPresets(t *testing.T) {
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
	_, err = repo.SaveAction(ctx, domain.Action{ID: "account-one-action", Name: "Account One Action", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100})
	if err != nil {
		t.Fatal(err)
	}
	adopted, err := repo.SetAccountOwner(ctx, "supabase-user-1")
	if err != nil || !adopted {
		t.Fatalf("first account did not adopt legacy workspace: adopted=%v err=%v", adopted, err)
	}
	assertAccountScope(t, repo, "127.0.0.11", 11, 7, "account-one-action")

	adopted, err = repo.SetAccountOwner(ctx, "supabase-user-2")
	if err != nil || adopted {
		t.Fatalf("second account unexpectedly adopted legacy workspace: adopted=%v err=%v", adopted, err)
	}
	assertAccountScope(t, repo, "127.0.0.1", 0, 5, "")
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
	_, err = repo.SaveAction(ctx, domain.Action{ID: "account-two-action", Name: "Account Two Action", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100})
	if err != nil {
		t.Fatal(err)
	}
	assertAccountScope(t, repo, "127.0.0.12", 22, 9, "account-two-action")

	if _, err := repo.SetAccountOwner(ctx, "supabase-user-1"); err != nil {
		t.Fatal(err)
	}
	assertAccountScope(t, repo, "127.0.0.11", 11, 7, "account-one-action")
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

func assertAccountScope(t *testing.T, repo *Store, minecraftAddress string, likes int64, queueLimit int, actionID string) {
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
	if actions[0].RepeatGiftComboDelay {
		t.Fatal("legacy Action did not receive the default disabled repeat gift combo delay")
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
	archive, err := repo.ExportConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if archive.FormatVersion != domain.CurrentConfigArchiveFormatVersion || len(archive.Actions) != 1 || len(archive.EventRules) != 1 || len(archive.Screens) != 8 || len(archive.Goals) != 9 || len(archive.OverlayWidgets) != 4 {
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
