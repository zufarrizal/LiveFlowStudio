package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
)

const (
	accountScopeSchemaMarker = "account_scope_schema_v1"
	accountScopeAdoptedOwner = "account_scope_adopted_owner"
)

func normalizeOwnerID(ownerID string) string {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return localPresetOwner
	}
	return ownerID
}

func (s *Store) migrateAccountScopedTables(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS account_settings (
			owner_id TEXT NOT NULL, key TEXT NOT NULL, value TEXT NOT NULL, updated_at TEXT NOT NULL,
			PRIMARY KEY(owner_id,key)
		)`,
		`CREATE TABLE IF NOT EXISTS account_goal_overlays (
			owner_id TEXT NOT NULL, metric TEXT NOT NULL, label TEXT NOT NULL, unit TEXT NOT NULL, title TEXT NOT NULL,
			current_value INTEGER NOT NULL CHECK(current_value >= 0), target_value INTEGER NOT NULL CHECK(target_value > 0), initial_target INTEGER NOT NULL CHECK(initial_target > 0), active INTEGER NOT NULL,
			when_reached TEXT NOT NULL, increase_by INTEGER NOT NULL CHECK(increase_by >= 0), action_id TEXT NOT NULL,
			style INTEGER NOT NULL CHECK(style BETWEEN 1 AND 7), appearance_json TEXT NOT NULL,
			hidden INTEGER NOT NULL, updated_at TEXT NOT NULL, PRIMARY KEY(owner_id,metric)
		)`,
		`CREATE TABLE IF NOT EXISTS account_overlay_screens (
			owner_id TEXT NOT NULL, id INTEGER NOT NULL CHECK(id BETWEEN 1 AND 8),
			queue_limit INTEGER NOT NULL CHECK(queue_limit BETWEEN 0 AND 1000), updated_at TEXT NOT NULL,
			PRIMARY KEY(owner_id,id)
		)`,
		`CREATE TABLE IF NOT EXISTS account_widget_overlays (
			owner_id TEXT NOT NULL, kind TEXT NOT NULL, active INTEGER NOT NULL,
			font TEXT NOT NULL, font_size INTEGER NOT NULL CHECK(font_size BETWEEN 12 AND 64),
			text_color TEXT NOT NULL, background_color TEXT NOT NULL, accent_color TEXT NOT NULL,
			max_items INTEGER NOT NULL CHECK(max_items BETWEEN 1 AND 20), updated_at TEXT NOT NULL,
			PRIMARY KEY(owner_id,kind)
		)`,
		`CREATE TABLE IF NOT EXISTS account_timers (
			owner_id TEXT NOT NULL, id TEXT NOT NULL, active INTEGER NOT NULL,
			interval_minutes INTEGER NOT NULL CHECK(interval_minutes > 0), action_id TEXT NOT NULL,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL, PRIMARY KEY(owner_id,id),
			FOREIGN KEY(action_id) REFERENCES actions(id) ON DELETE RESTRICT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_account_timers_owner ON account_timers(owner_id,created_at)`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("create account-scoped storage: %w", err)
		}
	}
	hasInitialTarget, err := s.tableHasColumn(ctx, "account_goal_overlays", "initial_target")
	if err != nil {
		return err
	}
	if !hasInitialTarget {
		if _, err := s.db.ExecContext(ctx, `ALTER TABLE account_goal_overlays ADD COLUMN initial_target INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("add initial Goal target: %w", err)
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE account_goal_overlays SET initial_target=target_value`); err != nil {
			return fmt.Errorf("initialize Goal target: %w", err)
		}
	}
	hasActive, err := s.tableHasColumn(ctx, "account_goal_overlays", "active")
	if err != nil {
		return err
	}
	if !hasActive {
		if _, err := s.db.ExecContext(ctx, `ALTER TABLE account_goal_overlays ADD COLUMN active INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("add Goal active state: %w", err)
		}
	}

	var marker string
	err = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, accountScopeSchemaMarker).Scan(&marker)
	if err == nil {
		return s.ensureAccountOwnerDefaults(ctx, localPresetOwner)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	legacyCopies := []string{
		`INSERT OR IGNORE INTO account_settings(owner_id,key,value,updated_at)
		 SELECT 'local',key,value,updated_at FROM settings WHERE key IN ('setup_settings','goal_settings')`,
		`INSERT OR IGNORE INTO account_goal_overlays(owner_id,metric,label,unit,title,current_value,target_value,initial_target,active,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at)
		 SELECT 'local',metric,label,unit,title,current_value,target_value,target_value,1,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at FROM goal_overlays`,
		`INSERT OR IGNORE INTO account_overlay_screens(owner_id,id,queue_limit,updated_at)
		 SELECT 'local',id,queue_limit,updated_at FROM overlay_screens`,
		`INSERT OR IGNORE INTO account_timers(owner_id,id,active,interval_minutes,action_id,created_at,updated_at)
		 SELECT 'local',id,active,interval_minutes,action_id,created_at,updated_at FROM timers`,
	}
	for _, statement := range legacyCopies {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate legacy account data: %w", err)
		}
	}
	// Legacy timers would keep foreign-key references to Actions even though
	// the runtime no longer reads that table. Setup is removed so credentials
	// cannot remain in an obsolete unscoped row after vault migration.
	if _, err := tx.ExecContext(ctx, `DELETE FROM timers`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key='setup_settings'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES(?,?,?)`, accountScopeSchemaMarker, "complete", stamp(time.Now())); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.ensureAccountOwnerDefaults(ctx, localPresetOwner)
}

func (s *Store) ensureAccountOwnerDefaults(ctx context.Context, ownerID string) error {
	ownerID = normalizeOwnerID(ownerID)
	now := stamp(time.Now())
	presetScopedGoals, err := s.tableHasColumn(ctx, "account_goal_overlays", "preset_id")
	if err != nil {
		return err
	}
	if presetScopedGoals {
		presetID, err := s.ensureOwnerPreset(ctx, ownerID)
		if err != nil {
			return err
		}
		if err := ensurePresetGoalDefaults(ctx, s.db, ownerID, presetID); err != nil {
			return err
		}
	} else {
		goalSettings, err := marshal(domain.DefaultGoalSettings())
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO account_settings(owner_id,key,value,updated_at) VALUES(?,?,?,?)`, ownerID, "goal_settings", goalSettings, now); err != nil {
			return err
		}
		for _, goal := range domain.DefaultGoalOverlays() {
			appearance, err := marshal(goal.Appearance)
			if err != nil {
				return err
			}
			if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO account_goal_overlays(owner_id,metric,label,unit,title,current_value,target_value,initial_target,active,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				ownerID, goal.Metric, goal.Label, goal.Unit, goal.Title, goal.Current, goal.Target, goal.InitialTarget, boolInt(goal.Active), goal.WhenReached, goal.IncreaseBy, goal.ActionID, goal.Style, appearance, boolInt(goal.Hidden), now); err != nil {
				return err
			}
		}
	}
	for id := 1; id <= 8; id++ {
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO account_overlay_screens(owner_id,id,queue_limit,updated_at) VALUES(?,?,5,?)`, ownerID, id, now); err != nil {
			return err
		}
	}
	for _, widget := range domain.DefaultOverlayWidgetSettings() {
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO account_widget_overlays(owner_id,kind,active,font,font_size,text_color,background_color,accent_color,max_items,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			ownerID, widget.Kind, boolInt(widget.Active), "Arial", 22, widget.TextColor, widget.BackgroundColor, widget.AccentColor, widget.MaxItems, now); err != nil {
			return err
		}
	}
	return nil
}

// SetAccountOwner switches every account-scoped local setting to the
// authenticated Supabase user ID. The first authenticated account adopts the
// legacy local workspace so upgrades do not lose existing configuration.
func (s *Store) SetAccountOwner(ctx context.Context, ownerID string) (bool, error) {
	ownerID = normalizeOwnerID(ownerID)
	adopted := false
	if ownerID != localPresetOwner {
		var ownerGoals int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_goal_overlays WHERE owner_id=?`, ownerID).Scan(&ownerGoals); err != nil {
			return false, err
		}
		var adoptedOwner string
		err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, accountScopeAdoptedOwner).Scan(&adoptedOwner)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if ownerGoals == 0 && adoptedOwner == "" {
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				return false, err
			}
			defer tx.Rollback()
			// Preset-scoped Goals follow action_presets through their composite
			// ON UPDATE CASCADE relationship below.
			for _, table := range []string{"account_settings", "account_overlay_screens", "account_widget_overlays", "account_timers"} {
				if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET owner_id=? WHERE owner_id=?`, ownerID, localPresetOwner); err != nil {
					return false, err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE action_presets SET owner_id=?,updated_at=? WHERE owner_id=?`, ownerID, stamp(time.Now()), localPresetOwner); err != nil {
				return false, err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, accountScopeAdoptedOwner, ownerID, stamp(time.Now())); err != nil {
				return false, err
			}
			if err := tx.Commit(); err != nil {
				return false, err
			}
			adopted = true
		}
	}
	if err := s.SetActionPresetOwner(ctx, ownerID); err != nil {
		return false, err
	}
	if err := s.ensureAccountOwnerDefaults(ctx, ownerID); err != nil {
		return false, err
	}
	return adopted, nil
}
