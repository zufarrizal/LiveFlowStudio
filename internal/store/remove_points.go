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

const removedPointsSystemMarker = "removed_points_system_v1"

// migrateRemovedPointsSystem removes the retired Points feature while keeping
// all unrelated Actions, Events, presets, timers, Goals, and Setup values.
func (s *Store) migrateRemovedPointsSystem(ctx context.Context) error {
	var marker string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, removedPointsSystemMarker).Scan(&marker)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	actionsHavePoints, err := s.tableHasColumn(ctx, "actions", "points_add")
	if err != nil {
		return err
	}
	eventsHavePoints, err := s.tableHasColumn(ctx, "event_rules", "points_level")
	if err != nil {
		return err
	}

	if actionsHavePoints || eventsHavePoints {
		if _, err := s.db.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
			return err
		}
		restoreForeignKeys := func() { _, _ = s.db.ExecContext(ctx, `PRAGMA foreign_keys=ON`) }
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			restoreForeignKeys()
			return err
		}
		rollback := func(cause error) error {
			_ = tx.Rollback()
			restoreForeignKeys()
			return cause
		}

		if actionsHavePoints {
			for _, statement := range []string{
				`CREATE TABLE actions_without_points (
					id TEXT PRIMARY KEY, preset_id TEXT NOT NULL, name TEXT NOT NULL COLLATE NOCASE, description TEXT NOT NULL,
					enabled INTEGER NOT NULL, effects_json TEXT NOT NULL, screen INTEGER NOT NULL CHECK(screen BETWEEN 1 AND 8),
					duration INTEGER NOT NULL CHECK(duration > 0), volume INTEGER NOT NULL CHECK(volume BETWEEN 0 AND 100),
					global_cooldown INTEGER NOT NULL CHECK(global_cooldown >= 0), user_cooldown INTEGER NOT NULL CHECK(user_cooldown >= 0),
					fade INTEGER NOT NULL, repeat_gift_combo INTEGER NOT NULL, skip_on_next INTEGER NOT NULL,
					effect_settings_json TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
					UNIQUE(preset_id, name), FOREIGN KEY(preset_id) REFERENCES action_presets(id) ON DELETE CASCADE
				)`,
				`INSERT INTO actions_without_points(id,preset_id,name,description,enabled,effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,skip_on_next,effect_settings_json,created_at,updated_at)
				 SELECT id,preset_id,name,description,enabled,effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,skip_on_next,effect_settings_json,created_at,updated_at FROM actions`,
				`DROP TABLE actions`,
				`ALTER TABLE actions_without_points RENAME TO actions`,
			} {
				if _, err := tx.ExecContext(ctx, statement); err != nil {
					return rollback(fmt.Errorf("remove Action points fields: %w", err))
				}
			}
		}

		if eventsHavePoints {
			for _, statement := range []string{
				`CREATE TABLE event_rules_without_points (
					id TEXT PRIMARY KEY, preset_id TEXT NOT NULL, active INTEGER NOT NULL, audience TEXT NOT NULL, audience_value TEXT NOT NULL,
					trigger TEXT NOT NULL, condition_value TEXT NOT NULL, all_action_ids_json TEXT NOT NULL,
					random_action_ids_json TEXT NOT NULL, team_level INTEGER NOT NULL CHECK(team_level >= 0),
					priority INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
					FOREIGN KEY(preset_id) REFERENCES action_presets(id) ON DELETE CASCADE
				)`,
				`INSERT INTO event_rules_without_points(id,preset_id,active,audience,audience_value,trigger,condition_value,all_action_ids_json,random_action_ids_json,team_level,priority,created_at,updated_at)
				 SELECT id,preset_id,active,audience,audience_value,trigger,condition_value,all_action_ids_json,random_action_ids_json,team_level,priority,created_at,updated_at FROM event_rules`,
				`DROP TABLE event_rules`,
				`ALTER TABLE event_rules_without_points RENAME TO event_rules`,
			} {
				if _, err := tx.ExecContext(ctx, statement); err != nil {
					return rollback(fmt.Errorf("remove Event points field: %w", err))
				}
			}
		}

		for _, statement := range []string{
			`CREATE INDEX IF NOT EXISTS idx_actions_preset ON actions(preset_id, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_event_rules_preset ON event_rules(preset_id, priority, created_at)`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return rollback(err)
			}
		}
		if err := tx.Commit(); err != nil {
			restoreForeignKeys()
			return err
		}
		restoreForeignKeys()
	}

	for _, statement := range []string{
		`DELETE FROM goal_overlays WHERE metric='points'`,
		`DELETE FROM account_goal_overlays WHERE metric='points'`,
		`DROP TABLE IF EXISTS points_balances`,
	} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("remove Points storage: %w", err)
		}
	}

	if err := s.removePointsFromStoredSetup(ctx); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES(?,?,?)`, removedPointsSystemMarker, "complete", stamp(time.Now()))
	return err
}

func (s *Store) removePointsFromStoredSetup(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT owner_id,value FROM account_settings WHERE key='setup_settings'`)
	if err != nil {
		return err
	}
	type storedSetup struct {
		ownerID string
		value   string
	}
	setups := make([]storedSetup, 0)
	for rows.Next() {
		var item storedSetup
		if err := rows.Scan(&item.ownerID, &item.value); err != nil {
			rows.Close()
			return err
		}
		setups = append(setups, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range setups {
		settings := domain.DefaultSetupSettings()
		if err := json.Unmarshal([]byte(item.value), &settings); err != nil {
			return fmt.Errorf("decode Setup settings for points removal: %w", err)
		}
		value, err := marshal(settings)
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE account_settings SET value=?,updated_at=? WHERE owner_id=? AND key='setup_settings'`, value, stamp(time.Now()), item.ownerID); err != nil {
			return err
		}
	}
	return nil
}
