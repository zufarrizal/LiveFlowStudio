package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"LiveFlowStudio/internal/domain"
)

type goalPresetExecer interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
}

func (s *Store) GoalPresetSnapshot(ctx context.Context) (domain.GoalPresetSnapshot, error) {
	snapshot := domain.GoalPresetSnapshot{
		Goals:   make([]domain.GoalOverlay, 0, len(domain.DefaultGoalOverlays())),
		Actions: make([]domain.Action, 0),
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return snapshot, err
	}
	defer tx.Rollback()
	ownerID := s.presetOwnerID()
	if err := tx.QueryRowContext(ctx, `SELECT id FROM action_presets WHERE owner_id=? AND active=1 LIMIT 1`, ownerID).Scan(&snapshot.PresetID); err != nil {
		return snapshot, err
	}

	goalRows, err := tx.QueryContext(ctx, selectGoalSQL+` WHERE owner_id=? AND preset_id=? ORDER BY CASE metric WHEN 'likes' THEN 1 WHEN 'shares' THEN 2 WHEN 'follows' THEN 3 WHEN 'viewers' THEN 4 WHEN 'coins' THEN 5 WHEN 'subscribers' THEN 6 WHEN 'custom1' THEN 7 WHEN 'custom2' THEN 8 WHEN 'custom3' THEN 9 ELSE 99 END`, ownerID, snapshot.PresetID)
	if err != nil {
		return snapshot, err
	}
	for goalRows.Next() {
		goal, err := scanGoal(goalRows)
		if err != nil {
			goalRows.Close()
			return snapshot, err
		}
		snapshot.Goals = append(snapshot.Goals, goal)
	}
	if err := goalRows.Close(); err != nil {
		return snapshot, err
	}

	actionRows, err := tx.QueryContext(ctx, `SELECT id,name,description,enabled,effects_json,disabled_effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,repeat_gift_combo_delay,skip_on_next,effect_settings_json,created_at,updated_at FROM actions WHERE preset_id=? ORDER BY created_at`, snapshot.PresetID)
	if err != nil {
		return snapshot, err
	}
	for actionRows.Next() {
		action, err := scanAction(actionRows)
		if err != nil {
			actionRows.Close()
			return snapshot, err
		}
		snapshot.Actions = append(snapshot.Actions, action)
	}
	if err := actionRows.Close(); err != nil {
		return snapshot, err
	}

	snapshot.Settings = domain.DefaultGoalSettings()
	var settingsJSON string
	err = tx.QueryRowContext(ctx, `SELECT value FROM preset_goal_settings WHERE owner_id=? AND preset_id=?`, ownerID, snapshot.PresetID).Scan(&settingsJSON)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return snapshot, err
	}
	if err == nil {
		if err := json.Unmarshal([]byte(settingsJSON), &snapshot.Settings); err != nil {
			return snapshot, fmt.Errorf("decode Goal settings: %w", err)
		}
	}
	snapshot.Settings.PresetID = snapshot.PresetID
	if err := tx.Commit(); err != nil {
		return snapshot, err
	}
	return snapshot, nil
}

func (s *Store) ResetSessionGoalsAllPresets(ctx context.Context) error {
	ownerID := s.presetOwnerID()
	rows, err := s.db.QueryContext(ctx, `SELECT preset_id,value FROM preset_goal_settings WHERE owner_id=?`, ownerID)
	if err != nil {
		return err
	}
	resetCustom := make([]string, 0)
	for rows.Next() {
		var presetID, value string
		if err := rows.Scan(&presetID, &value); err != nil {
			rows.Close()
			return err
		}
		settings := domain.DefaultGoalSettings()
		if err := json.Unmarshal([]byte(value), &settings); err != nil {
			rows.Close()
			return fmt.Errorf("decode Goal settings for preset %q: %w", presetID, err)
		}
		if settings.ResetCustomOnConnect {
			resetCustom = append(resetCustom, presetID)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := stamp(time.Now())
	if _, err := tx.ExecContext(ctx, `UPDATE account_goal_overlays SET current_value=0,target_value=initial_target,hidden=0,updated_at=? WHERE owner_id=? AND metric IN ('likes','shares','follows','viewers','coins','subscribers')`, now, ownerID); err != nil {
		return err
	}
	for _, presetID := range resetCustom {
		if _, err := tx.ExecContext(ctx, `UPDATE account_goal_overlays SET current_value=0,target_value=initial_target,hidden=0,updated_at=? WHERE owner_id=? AND preset_id=? AND metric IN ('custom1','custom2','custom3')`, now, ownerID, presetID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ResetAllGoalsAllPresets(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE account_goal_overlays SET current_value=0,target_value=initial_target,hidden=0,updated_at=? WHERE owner_id=?`, stamp(time.Now()), s.presetOwnerID())
	return err
}

func (s *Store) migratePresetScopedGoals(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT owner_id FROM account_goal_overlays`)
	if err != nil {
		return err
	}
	owners := make([]string, 0)
	for rows.Next() {
		var ownerID string
		if err := rows.Scan(&ownerID); err != nil {
			rows.Close()
			return err
		}
		owners = append(owners, ownerID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, ownerID := range owners {
		if _, err := s.ensureOwnerPreset(ctx, ownerID); err != nil {
			return err
		}
	}

	hasPresetID, err := s.tableHasColumn(ctx, "account_goal_overlays", "preset_id")
	if err != nil {
		return err
	}
	if !hasPresetID {
		if _, err := s.db.ExecContext(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS idx_action_presets_owner_id ON action_presets(owner_id,id)`); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		rollback := func(cause error) error {
			_ = tx.Rollback()
			_, _ = s.db.ExecContext(ctx, `PRAGMA foreign_keys=ON`)
			return cause
		}
		statements := []string{
			`CREATE TABLE account_goal_overlays_v2 (
				owner_id TEXT NOT NULL, preset_id TEXT NOT NULL, metric TEXT NOT NULL,
				label TEXT NOT NULL, unit TEXT NOT NULL, title TEXT NOT NULL,
				current_value INTEGER NOT NULL CHECK(current_value >= 0),
				target_value INTEGER NOT NULL CHECK(target_value > 0),
				initial_target INTEGER NOT NULL CHECK(initial_target > 0), active INTEGER NOT NULL,
				when_reached TEXT NOT NULL, increase_by INTEGER NOT NULL CHECK(increase_by >= 0), action_id TEXT NOT NULL,
				style INTEGER NOT NULL CHECK(style BETWEEN 1 AND 7), appearance_json TEXT NOT NULL,
				hidden INTEGER NOT NULL, updated_at TEXT NOT NULL,
				PRIMARY KEY(owner_id,preset_id,metric),
				FOREIGN KEY(owner_id,preset_id) REFERENCES action_presets(owner_id,id) ON UPDATE CASCADE ON DELETE CASCADE
			)`,
			`INSERT INTO account_goal_overlays_v2(owner_id,preset_id,metric,label,unit,title,current_value,target_value,initial_target,active,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at)
			 SELECT g.owner_id,p.id,g.metric,g.label,g.unit,g.title,g.current_value,g.target_value,g.initial_target,g.active,g.when_reached,g.increase_by,
			 CASE WHEN EXISTS(SELECT 1 FROM actions a WHERE a.id=g.action_id AND a.preset_id=p.id) THEN g.action_id ELSE '' END,
			 g.style,g.appearance_json,g.hidden,g.updated_at
			 FROM account_goal_overlays g JOIN action_presets p ON p.owner_id=g.owner_id`,
			`DROP TABLE account_goal_overlays`,
			`ALTER TABLE account_goal_overlays_v2 RENAME TO account_goal_overlays`,
		}
		for _, statement := range statements {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return rollback(fmt.Errorf("migrate preset-scoped Goals: %w", err))
			}
		}
		if err := tx.Commit(); err != nil {
			return rollback(err)
		}
		if _, err := s.db.ExecContext(ctx, `PRAGMA foreign_keys=ON`); err != nil {
			return err
		}
	}

	for _, statement := range []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_action_presets_owner_id ON action_presets(owner_id,id)`,
		`CREATE INDEX IF NOT EXISTS idx_account_goals_preset ON account_goal_overlays(owner_id,preset_id)`,
		`CREATE TABLE IF NOT EXISTS preset_goal_settings (
			owner_id TEXT NOT NULL, preset_id TEXT NOT NULL, value TEXT NOT NULL, updated_at TEXT NOT NULL,
			PRIMARY KEY(owner_id,preset_id),
			FOREIGN KEY(owner_id,preset_id) REFERENCES action_presets(owner_id,id) ON UPDATE CASCADE ON DELETE CASCADE
		)`,
		`INSERT OR IGNORE INTO preset_goal_settings(owner_id,preset_id,value,updated_at)
		 SELECT p.owner_id,p.id,s.value,s.updated_at FROM action_presets p
		 JOIN account_settings s ON s.owner_id=p.owner_id AND s.key='goal_settings'`,
	} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate preset Goal settings: %w", err)
		}
	}

	presets, err := s.db.QueryContext(ctx, `SELECT owner_id,id FROM action_presets`)
	if err != nil {
		return err
	}
	type presetScope struct{ ownerID, presetID string }
	scopes := make([]presetScope, 0)
	for presets.Next() {
		var scope presetScope
		if err := presets.Scan(&scope.ownerID, &scope.presetID); err != nil {
			presets.Close()
			return err
		}
		scopes = append(scopes, scope)
	}
	if err := presets.Close(); err != nil {
		return err
	}
	for _, scope := range scopes {
		if err := ensurePresetGoalDefaults(ctx, s.db, scope.ownerID, scope.presetID); err != nil {
			return err
		}
	}
	var presetCount, settingsCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_presets`).Scan(&presetCount); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM preset_goal_settings`).Scan(&settingsCount); err != nil {
		return err
	}
	if settingsCount != presetCount {
		return fmt.Errorf("preset Goal settings migration incomplete: copied %d of %d presets", settingsCount, presetCount)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM account_settings WHERE key='goal_settings'`); err != nil {
		return err
	}
	foreignKeyRows, err := s.db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer foreignKeyRows.Close()
	if foreignKeyRows.Next() {
		return errors.New("preset Goal migration failed foreign-key validation")
	}
	return foreignKeyRows.Err()
}

func ensurePresetGoalDefaults(ctx context.Context, executor goalPresetExecer, ownerID, presetID string) error {
	now := stamp(time.Now())
	settings, err := marshal(domain.DefaultGoalSettings())
	if err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `INSERT OR IGNORE INTO preset_goal_settings(owner_id,preset_id,value,updated_at) VALUES(?,?,?,?)`, ownerID, presetID, settings, now); err != nil {
		return err
	}
	for _, goal := range domain.DefaultGoalOverlays() {
		appearance, err := marshal(goal.Appearance)
		if err != nil {
			return err
		}
		if _, err := executor.ExecContext(ctx, `INSERT OR IGNORE INTO account_goal_overlays(owner_id,preset_id,metric,label,unit,title,current_value,target_value,initial_target,active,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			ownerID, presetID, goal.Metric, goal.Label, goal.Unit, goal.Title, goal.Current, goal.Target, goal.InitialTarget, boolInt(goal.Active), goal.WhenReached, goal.IncreaseBy, goal.ActionID, goal.Style, appearance, boolInt(goal.Hidden), now); err != nil {
			return err
		}
	}
	return nil
}
