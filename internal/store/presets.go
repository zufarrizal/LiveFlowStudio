package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
)

const maxActionPresets = 10

func newActionPresetID() (string, error) {
	buffer := make([]byte, 18)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return "preset-" + base64.RawURLEncoding.EncodeToString(buffer), nil
}

func validateActionPresetName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("preset name is required")
	}
	if len([]rune(name)) > 50 {
		return "", errors.New("preset name must be 50 characters or fewer")
	}
	return name, nil
}

func (s *Store) presetOwnerID() string {
	s.presetMu.RLock()
	defer s.presetMu.RUnlock()
	if s.presetOwner == "" {
		return localPresetOwner
	}
	return s.presetOwner
}

func (s *Store) setPresetOwnerID(ownerID string) {
	s.presetMu.Lock()
	s.presetOwner = ownerID
	s.presetMu.Unlock()
}

func (s *Store) tableHasColumn(ctx context.Context, table, column string) (bool, error) {
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, dataType string
		var defaultValue interface{}
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) migrateActionPresetTables(ctx context.Context) error {
	hasPresetID, err := s.tableHasColumn(ctx, "actions", "preset_id")
	if err != nil {
		return err
	}
	defaultPresetID, err := s.ensureOwnerPreset(ctx, localPresetOwner)
	if err != nil {
		return err
	}
	if !hasPresetID {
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
			`CREATE TABLE actions_v2 (
				id TEXT PRIMARY KEY, preset_id TEXT NOT NULL, name TEXT NOT NULL COLLATE NOCASE, description TEXT NOT NULL,
				enabled INTEGER NOT NULL, effects_json TEXT NOT NULL, screen INTEGER NOT NULL CHECK(screen BETWEEN 1 AND 8),
				duration INTEGER NOT NULL CHECK(duration > 0), volume INTEGER NOT NULL CHECK(volume BETWEEN 0 AND 100),
				global_cooldown INTEGER NOT NULL CHECK(global_cooldown >= 0), user_cooldown INTEGER NOT NULL CHECK(user_cooldown >= 0),
				fade INTEGER NOT NULL, repeat_gift_combo INTEGER NOT NULL, skip_on_next INTEGER NOT NULL,
				effect_settings_json TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
				UNIQUE(preset_id, name), FOREIGN KEY(preset_id) REFERENCES action_presets(id) ON DELETE CASCADE
			)`,
			`INSERT INTO actions_v2(id,preset_id,name,description,enabled,effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,skip_on_next,effect_settings_json,created_at,updated_at)
			 SELECT id,?,name,description,enabled,effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,skip_on_next,effect_settings_json,created_at,updated_at FROM actions`,
			`CREATE TABLE event_rules_v2 (
				id TEXT PRIMARY KEY, preset_id TEXT NOT NULL, active INTEGER NOT NULL, audience TEXT NOT NULL, audience_value TEXT NOT NULL,
				trigger TEXT NOT NULL, condition_value TEXT NOT NULL, all_action_ids_json TEXT NOT NULL,
				random_action_ids_json TEXT NOT NULL, team_level INTEGER NOT NULL CHECK(team_level >= 0),
				priority INTEGER NOT NULL DEFAULT 0,
				created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
				FOREIGN KEY(preset_id) REFERENCES action_presets(id) ON DELETE CASCADE
			)`,
			`INSERT INTO event_rules_v2(id,preset_id,active,audience,audience_value,trigger,condition_value,all_action_ids_json,random_action_ids_json,team_level,priority,created_at,updated_at)
			 SELECT id,?,active,audience,audience_value,trigger,condition_value,all_action_ids_json,random_action_ids_json,team_level,priority,created_at,updated_at FROM event_rules`,
			`DROP TABLE event_rules`,
			`DROP TABLE actions`,
			`ALTER TABLE actions_v2 RENAME TO actions`,
			`ALTER TABLE event_rules_v2 RENAME TO event_rules`,
		}
		for index, statement := range statements {
			var execErr error
			if index == 1 || index == 3 {
				_, execErr = tx.ExecContext(ctx, statement, defaultPresetID)
			} else {
				_, execErr = tx.ExecContext(ctx, statement)
			}
			if execErr != nil {
				return rollback(fmt.Errorf("migrate action presets: %w", execErr))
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
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_action_presets_active_owner ON action_presets(owner_id) WHERE active=1`,
		`CREATE INDEX IF NOT EXISTS idx_actions_preset ON actions(preset_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_event_rules_preset ON event_rules(preset_id, priority, created_at)`,
	} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureOwnerPreset(ctx context.Context, ownerID string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM action_presets WHERE owner_id=? AND active=1 LIMIT 1`, ownerID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	err = s.db.QueryRowContext(ctx, `SELECT id FROM action_presets WHERE owner_id=? ORDER BY created_at LIMIT 1`, ownerID).Scan(&id)
	if err == nil {
		_, err = s.db.ExecContext(ctx, `UPDATE action_presets SET active=CASE WHEN id=? THEN 1 ELSE 0 END,updated_at=? WHERE owner_id=?`, id, stamp(time.Now()), ownerID)
		return id, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	id, err = newActionPresetID()
	if err != nil {
		return "", err
	}
	var legacyEnabled string
	_ = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='actions_enabled'`).Scan(&legacyEnabled)
	enabled := legacyEnabled != "false"
	now := stamp(time.Now())
	_, err = s.db.ExecContext(ctx, `INSERT INTO action_presets(id,owner_id,name,active,actions_enabled,created_at,updated_at) VALUES(?,?,?,1,?,?,?)`, id, ownerID, "Default", boolInt(enabled), now, now)
	return id, err
}

func (s *Store) activePresetID(ctx context.Context) (string, error) {
	return s.ensureOwnerPreset(ctx, s.presetOwnerID())
}

func (s *Store) ActiveActionPresetID(ctx context.Context) (string, error) {
	return s.activePresetID(ctx)
}

// SetActionPresetOwner switches preset scope to the authenticated Supabase user.
// Legacy local data is adopted by the first authenticated account that has no presets.
func (s *Store) SetActionPresetOwner(ctx context.Context, ownerID string) error {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		ownerID = localPresetOwner
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_presets WHERE owner_id=?`, ownerID).Scan(&count); err != nil {
		return err
	}
	if count == 0 && ownerID != localPresetOwner {
		if _, err := s.db.ExecContext(ctx, `UPDATE action_presets SET owner_id=?,updated_at=? WHERE owner_id=?`, ownerID, stamp(time.Now()), localPresetOwner); err != nil {
			return err
		}
	}
	presetID, err := s.ensureOwnerPreset(ctx, ownerID)
	if err != nil {
		return err
	}
	s.setPresetOwnerID(ownerID)
	presetScopedGoals, err := s.tableHasColumn(ctx, "account_goal_overlays", "preset_id")
	if err != nil {
		return err
	}
	if presetScopedGoals {
		return ensurePresetGoalDefaults(ctx, s.db, ownerID, presetID)
	}
	return nil
}

func (s *Store) ListActionPresets(ctx context.Context) ([]domain.ActionPreset, error) {
	ownerID := s.presetOwnerID()
	if _, err := s.ensureOwnerPreset(ctx, ownerID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.id,p.name,p.active,p.actions_enabled,
		(SELECT COUNT(*) FROM actions a WHERE a.preset_id=p.id),
		(SELECT COUNT(*) FROM event_rules e WHERE e.preset_id=p.id),p.created_at,p.updated_at
		FROM action_presets p WHERE p.owner_id=? ORDER BY p.created_at,p.name`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.ActionPreset, 0)
	for rows.Next() {
		var preset domain.ActionPreset
		var active, enabled int
		var created, updated string
		if err := rows.Scan(&preset.ID, &preset.Name, &active, &enabled, &preset.ActionCount, &preset.EventCount, &created, &updated); err != nil {
			return nil, err
		}
		preset.Active = active != 0
		preset.ActionsEnabled = enabled != 0
		preset.CreatedAt, preset.UpdatedAt = parseStamp(created), parseStamp(updated)
		result = append(result, preset)
	}
	return result, rows.Err()
}

func (s *Store) CreateActionPreset(ctx context.Context, name string) (domain.ActionPreset, error) {
	name, err := validateActionPresetName(name)
	if err != nil {
		return domain.ActionPreset{}, err
	}
	ownerID := s.presetOwnerID()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ActionPreset{}, err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_presets WHERE owner_id=?`, ownerID).Scan(&count); err != nil {
		return domain.ActionPreset{}, err
	}
	if count >= maxActionPresets {
		return domain.ActionPreset{}, fmt.Errorf("a user can have at most %d presets", maxActionPresets)
	}
	id, err := newActionPresetID()
	if err != nil {
		return domain.ActionPreset{}, err
	}
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO action_presets(id,owner_id,name,active,actions_enabled,created_at,updated_at) VALUES(?,?,?,0,1,?,?)`, id, ownerID, name, stamp(now), stamp(now))
	if err != nil {
		return domain.ActionPreset{}, fmt.Errorf("create preset: %w", err)
	}
	if err := ensurePresetGoalDefaults(ctx, tx, ownerID, id); err != nil {
		return domain.ActionPreset{}, fmt.Errorf("create preset Goal defaults: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return domain.ActionPreset{}, err
	}
	return domain.ActionPreset{ID: id, Name: name, ActionsEnabled: true, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *Store) RenameActionPreset(ctx context.Context, id, name string) (domain.ActionPreset, error) {
	name, err := validateActionPresetName(name)
	if err != nil {
		return domain.ActionPreset{}, err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE action_presets SET name=?,updated_at=? WHERE id=? AND owner_id=?`, name, stamp(time.Now()), id, s.presetOwnerID())
	if err != nil {
		return domain.ActionPreset{}, fmt.Errorf("rename preset: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return domain.ActionPreset{}, sql.ErrNoRows
	}
	presets, err := s.ListActionPresets(ctx)
	if err != nil {
		return domain.ActionPreset{}, err
	}
	for _, preset := range presets {
		if preset.ID == id {
			return preset, nil
		}
	}
	return domain.ActionPreset{}, sql.ErrNoRows
}

func (s *Store) SelectActionPreset(ctx context.Context, id string) error {
	ownerID := s.presetOwnerID()
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_presets WHERE id=? AND owner_id=?`, id, ownerID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return sql.ErrNoRows
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := stamp(time.Now())
	if _, err := tx.ExecContext(ctx, `UPDATE action_presets SET active=0,updated_at=? WHERE owner_id=? AND active=1`, now, ownerID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE action_presets SET active=1,updated_at=? WHERE id=? AND owner_id=?`, now, id, ownerID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteActionPreset(ctx context.Context, id string) error {
	ownerID := s.presetOwnerID()
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_presets WHERE owner_id=?`, ownerID).Scan(&count); err != nil {
		return err
	}
	if count <= 1 {
		return errors.New("the last preset cannot be deleted")
	}
	var active int
	if err := s.db.QueryRowContext(ctx, `SELECT active FROM action_presets WHERE id=? AND owner_id=?`, id, ownerID).Scan(&active); err != nil {
		return err
	}
	var timerRefs int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_timers WHERE owner_id=? AND action_id IN (SELECT id FROM actions WHERE preset_id=?)`, ownerID, id).Scan(&timerRefs); err != nil {
		return err
	}
	if timerRefs > 0 {
		return errors.New("preset contains an action referenced by a timer")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM action_presets WHERE id=? AND owner_id=?`, id, ownerID); err != nil {
		return err
	}
	if active != 0 {
		var nextID string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM action_presets WHERE owner_id=? ORDER BY created_at LIMIT 1`, ownerID).Scan(&nextID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE action_presets SET active=1,updated_at=? WHERE id=?`, stamp(time.Now()), nextID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
