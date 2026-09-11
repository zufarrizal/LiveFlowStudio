package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
	_ "modernc.org/sqlite"
)

type Store struct {
	db          *sql.DB
	path        string
	presetMu    sync.RWMutex
	presetOwner string
}

const localPresetOwner = "local"

func DefaultPath() (string, error) {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		var err error
		root, err = os.UserCacheDir()
		if err != nil {
			return "", err
		}
	}
	dir := filepath.Join(root, "LiveFlowStudio")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "app.db"), nil
}

func Open(path string) (*Store, error) {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, path: path, presetOwner: localPresetOwner}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Path() string { return s.path }
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	statements := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA foreign_keys=ON`,
		`PRAGMA busy_timeout=5000`,
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS action_presets (
			id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, name TEXT NOT NULL COLLATE NOCASE,
			active INTEGER NOT NULL DEFAULT 0, actions_enabled INTEGER NOT NULL DEFAULT 1,
			repeat_gift_combo_delay INTEGER NOT NULL DEFAULT 0,
			repeat_gift_combo_delay_seconds REAL NOT NULL DEFAULT 0.125,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE(owner_id, name)
		)`,
		`CREATE TABLE IF NOT EXISTS actions (
			id TEXT PRIMARY KEY, name TEXT NOT NULL COLLATE NOCASE UNIQUE, description TEXT NOT NULL,
			enabled INTEGER NOT NULL, effects_json TEXT NOT NULL, screen INTEGER NOT NULL CHECK(screen BETWEEN 1 AND 8),
			duration INTEGER NOT NULL CHECK(duration > 0), volume INTEGER NOT NULL CHECK(volume BETWEEN 0 AND 100),
			global_cooldown INTEGER NOT NULL CHECK(global_cooldown >= 0), user_cooldown INTEGER NOT NULL CHECK(user_cooldown >= 0),
			fade INTEGER NOT NULL, repeat_gift_combo INTEGER NOT NULL, skip_on_next INTEGER NOT NULL,
			effect_settings_json TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS event_rules (
			id TEXT PRIMARY KEY, active INTEGER NOT NULL, audience TEXT NOT NULL, audience_value TEXT NOT NULL,
			trigger TEXT NOT NULL, condition_value TEXT NOT NULL, all_action_ids_json TEXT NOT NULL,
			random_action_ids_json TEXT NOT NULL, team_level INTEGER NOT NULL CHECK(team_level >= 0),
			priority INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS overlay_screens (
			id INTEGER PRIMARY KEY CHECK(id BETWEEN 1 AND 8), queue_limit INTEGER NOT NULL CHECK(queue_limit BETWEEN 0 AND 1000), updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS goal_overlays (
			metric TEXT PRIMARY KEY, label TEXT NOT NULL, unit TEXT NOT NULL, title TEXT NOT NULL,
			current_value INTEGER NOT NULL CHECK(current_value >= 0), target_value INTEGER NOT NULL CHECK(target_value > 0),
			when_reached TEXT NOT NULL, increase_by INTEGER NOT NULL CHECK(increase_by >= 0), action_id TEXT NOT NULL,
			style INTEGER NOT NULL CHECK(style BETWEEN 1 AND 7), appearance_json TEXT NOT NULL,
			hidden INTEGER NOT NULL, updated_at TEXT NOT NULL
		)`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("sqlite migration: %w", err)
		}
	}
	now := stamp(time.Now())
	for id := 1; id <= 8; id++ {
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO overlay_screens(id, queue_limit, updated_at) VALUES(?, 5, ?)`, id, now); err != nil {
			return err
		}
	}
	for _, goal := range domain.DefaultGoalOverlays() {
		appearanceJSON, err := marshal(goal.Appearance)
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO goal_overlays(metric,label,unit,title,current_value,target_value,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			goal.Metric, goal.Label, goal.Unit, goal.Title, goal.Current, goal.Target, goal.WhenReached, goal.IncreaseBy, goal.ActionID, goal.Style, appearanceJSON, boolInt(goal.Hidden), now); err != nil {
			return err
		}
	}
	goalSettingsJSON, err := marshal(domain.DefaultGoalSettings())
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO settings(key,value,updated_at) VALUES('goal_settings', ?, ?)`, goalSettingsJSON, now); err != nil {
		return err
	}
	if _, err = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO settings(key, value, updated_at) VALUES('actions_enabled', 'true', ?)`, now); err != nil {
		return err
	}
	if err := s.migrateAccountScopedTables(ctx); err != nil {
		return err
	}
	if err := s.migrateActionPresetTables(ctx); err != nil {
		return err
	}
	if err := s.migratePresetScopedGoals(ctx); err != nil {
		return err
	}
	if err := s.migrateEventListBoxSettings(ctx); err != nil {
		return err
	}
	if err := s.migrateRemovedPointsSystem(ctx); err != nil {
		return err
	}
	if err := s.migrateDisabledActionEffects(ctx); err != nil {
		return err
	}
	if err := s.migrateRepeatGiftComboDelaySeconds(ctx); err != nil {
		return err
	}
	return s.migrateRetiredTimers(ctx)
}

func (s *Store) migrateRepeatGiftComboDelaySeconds(ctx context.Context) error {
	hasActionColumn, err := s.tableHasColumn(ctx, "actions", "repeat_gift_combo_delay")
	if err != nil {
		return err
	}
	hasPresetColumn, err := s.tableHasColumn(ctx, "action_presets", "repeat_gift_combo_delay")
	if err != nil {
		return err
	}
	hasSecondsColumn, err := s.tableHasColumn(ctx, "action_presets", "repeat_gift_combo_delay_seconds")
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if !hasActionColumn {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE actions ADD COLUMN repeat_gift_combo_delay INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	if !hasPresetColumn {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE action_presets ADD COLUMN repeat_gift_combo_delay INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE action_presets SET repeat_gift_combo_delay=CASE WHEN EXISTS(SELECT 1 FROM actions WHERE actions.preset_id=action_presets.id AND actions.repeat_gift_combo_delay=1) THEN 1 ELSE 0 END`); err != nil {
			return err
		}
	}
	if !hasSecondsColumn {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE action_presets ADD COLUMN repeat_gift_combo_delay_seconds REAL NOT NULL DEFAULT 0.125`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE action_presets SET repeat_gift_combo_delay_seconds=CASE WHEN repeat_gift_combo_delay=1 THEN 0.5 ELSE 0.125 END`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) migrateDisabledActionEffects(ctx context.Context) error {
	hasColumn, err := s.tableHasColumn(ctx, "actions", "disabled_effects_json")
	if err != nil {
		return err
	}
	if hasColumn {
		return nil
	}
	_, err = s.db.ExecContext(ctx, `ALTER TABLE actions ADD COLUMN disabled_effects_json TEXT NOT NULL DEFAULT '[]'`)
	return err
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func parseStamp(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, value)
	return parsed
}
func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
func marshal(value interface{}) (string, error) { b, err := json.Marshal(value); return string(b), err }

func (s *Store) ActionsEnabled(ctx context.Context) (bool, error) {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return false, err
	}
	var enabled int
	if err := s.db.QueryRowContext(ctx, `SELECT actions_enabled FROM action_presets WHERE id=?`, presetID).Scan(&enabled); err != nil {
		return false, err
	}
	return enabled != 0, nil
}

func (s *Store) SetActionsEnabled(ctx context.Context, enabled bool) error {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE action_presets SET actions_enabled=?,updated_at=? WHERE id=?`, boolInt(enabled), stamp(time.Now()), presetID)
	return err
}

func (s *Store) RepeatGiftComboDelaySeconds(ctx context.Context) (float64, error) {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return 0, err
	}
	var seconds float64
	if err := s.db.QueryRowContext(ctx, `SELECT repeat_gift_combo_delay_seconds FROM action_presets WHERE id=?`, presetID).Scan(&seconds); err != nil {
		return 0, err
	}
	if err := domain.ValidateRepeatGiftComboDelaySeconds(seconds); err != nil {
		return 0, err
	}
	return seconds, nil
}

func (s *Store) SetRepeatGiftComboDelaySeconds(ctx context.Context, presetID string, seconds float64) error {
	if err := domain.ValidateRepeatGiftComboDelaySeconds(seconds); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE action_presets SET repeat_gift_combo_delay_seconds=?,updated_at=? WHERE id=? AND owner_id=? AND active=1`, seconds, stamp(time.Now()), presetID, s.presetOwnerID())
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return errors.New("active Action preset changed; reload and try again")
	}
	return nil
}

func (s *Store) OverlayToken(ctx context.Context) (string, error) {
	var token string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='overlay_token'`).Scan(&token)
	if err == nil && strings.TrimSpace(token) != "" {
		return token, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	buffer := make([]byte, 24)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate overlay token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(buffer)
	_, err = s.db.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES('overlay_token',?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, token, stamp(time.Now()))
	return token, err
}

func (s *Store) SetupSettings(ctx context.Context) (domain.SetupSettings, error) {
	settings := domain.DefaultSetupSettings()
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM account_settings WHERE owner_id=? AND key='setup_settings'`, s.presetOwnerID()).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return settings, fmt.Errorf("decode setup settings: %w", err)
	}
	return settings, nil
}

func (s *Store) SaveSetupSettings(ctx context.Context, settings domain.SetupSettings) (domain.SetupSettings, error) {
	if err := settings.Validate(); err != nil {
		return settings, err
	}
	value, err := marshal(settings)
	if err != nil {
		return settings, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO account_settings(owner_id,key,value,updated_at) VALUES(?,'setup_settings',?,?) ON CONFLICT(owner_id,key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, s.presetOwnerID(), value, stamp(time.Now()))
	return settings, err
}

func (s *Store) LiveSessionID(ctx context.Context) (string, error) {
	var sessionID string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM account_settings WHERE owner_id=? AND key='live_session_id'`, s.presetOwnerID()).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return strings.TrimSpace(sessionID), err
}

func (s *Store) SaveLiveSessionID(ctx context.Context, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM account_settings WHERE owner_id=? AND key='live_session_id'`, s.presetOwnerID())
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO account_settings(owner_id,key,value,updated_at) VALUES(?,'live_session_id',?,?) ON CONFLICT(owner_id,key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, s.presetOwnerID(), sessionID, stamp(time.Now()))
	return err
}

func (s *Store) ListActions(ctx context.Context) ([]domain.Action, error) {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,description,enabled,effects_json,disabled_effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,repeat_gift_combo_delay,skip_on_next,effect_settings_json,created_at,updated_at FROM actions WHERE preset_id=? ORDER BY created_at`, presetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Action, 0)
	for rows.Next() {
		action, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, action)
	}
	return result, rows.Err()
}

type scanner interface{ Scan(...interface{}) error }

func scanAction(row scanner) (domain.Action, error) {
	var action domain.Action
	var enabled, fade, repeat, repeatDelay, skip int
	var effectsJSON, disabledEffectsJSON, settingsJSON, created, updated string
	err := row.Scan(&action.ID, &action.Name, &action.Description, &enabled, &effectsJSON, &disabledEffectsJSON, &action.Screen, &action.Duration, &action.Volume, &action.GlobalCooldown, &action.UserCooldown, &fade, &repeat, &repeatDelay, &skip, &settingsJSON, &created, &updated)
	if err != nil {
		return action, err
	}
	action.Enabled, action.Fade, action.RepeatGiftCombo, action.LegacyRepeatGiftComboDelay, action.SkipOnNext = enabled != 0, fade != 0, repeat != 0, repeatDelay != 0, skip != 0
	if err := json.Unmarshal([]byte(effectsJSON), &action.Effects); err != nil {
		return action, err
	}
	if err := json.Unmarshal([]byte(disabledEffectsJSON), &action.DisabledEffects); err != nil {
		return action, err
	}
	if err := json.Unmarshal([]byte(settingsJSON), &action.EffectSettings); err != nil {
		return action, err
	}
	action.CreatedAt, action.UpdatedAt = parseStamp(created), parseStamp(updated)
	return action, nil
}

func (s *Store) GetAction(ctx context.Context, id string) (domain.Action, error) {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return domain.Action{}, err
	}
	row := s.db.QueryRowContext(ctx, `SELECT id,name,description,enabled,effects_json,disabled_effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,repeat_gift_combo_delay,skip_on_next,effect_settings_json,created_at,updated_at FROM actions WHERE id=? AND preset_id=?`, id, presetID)
	return scanAction(row)
}

func (s *Store) SaveAction(ctx context.Context, action domain.Action) (domain.Action, error) {
	if err := action.Validate(); err != nil {
		return action, err
	}
	now := time.Now().UTC()
	if action.CreatedAt.IsZero() {
		action.CreatedAt = now
	}
	action.UpdatedAt = now
	effectsJSON, err := marshal(action.Effects)
	if err != nil {
		return action, err
	}
	disabledEffectsJSON, err := marshal(action.DisabledEffects)
	if err != nil {
		return action, err
	}
	settings := action.EffectSettings
	if settings == nil {
		settings = map[string]interface{}{}
	}
	settingsJSON, err := marshal(settings)
	if err != nil {
		return action, err
	}
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return action, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO actions(id,preset_id,name,description,enabled,effects_json,disabled_effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,repeat_gift_combo_delay,skip_on_next,effect_settings_json,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,description=excluded.description,enabled=excluded.enabled,effects_json=excluded.effects_json,disabled_effects_json=excluded.disabled_effects_json,screen=excluded.screen,duration=excluded.duration,volume=excluded.volume,global_cooldown=excluded.global_cooldown,user_cooldown=excluded.user_cooldown,fade=excluded.fade,repeat_gift_combo=excluded.repeat_gift_combo,repeat_gift_combo_delay=excluded.repeat_gift_combo_delay,skip_on_next=excluded.skip_on_next,effect_settings_json=excluded.effect_settings_json,updated_at=excluded.updated_at WHERE actions.preset_id=excluded.preset_id`,
		action.ID, presetID, action.Name, action.Description, boolInt(action.Enabled), effectsJSON, disabledEffectsJSON, action.Screen, action.Duration, action.Volume, action.GlobalCooldown, action.UserCooldown, boolInt(action.Fade), boolInt(action.RepeatGiftCombo), boolInt(action.LegacyRepeatGiftComboDelay), boolInt(action.SkipOnNext), settingsJSON, stamp(action.CreatedAt), stamp(action.UpdatedAt))
	if err == nil {
		if count, _ := result.RowsAffected(); count == 0 {
			err = errors.New("action belongs to another preset")
		}
	}
	return action, err
}

func (s *Store) DeleteAction(ctx context.Context, id string) error {
	rules, err := s.ListEventRules(ctx)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		for _, actionID := range append(append([]string{}, rule.AllActionIDs...), rule.RandomActionIDs...) {
			if actionID == id {
				return errors.New("action is referenced by an event rule")
			}
		}
	}
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return err
	}
	var goalRefs int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_goal_overlays WHERE owner_id=? AND preset_id=? AND action_id=?`, s.presetOwnerID(), presetID, id).Scan(&goalRefs); err != nil {
		return err
	}
	if goalRefs > 0 {
		return errors.New("action is referenced by a Goal Overlay")
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM actions WHERE id=? AND preset_id=?`, id, presetID)
	if err != nil {
		return err
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) ListEventRules(ctx context.Context) ([]domain.EventRule, error) {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,active,audience,audience_value,trigger,condition_value,all_action_ids_json,random_action_ids_json,team_level,priority,created_at,updated_at FROM event_rules WHERE preset_id=? ORDER BY priority,created_at`, presetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.EventRule, 0)
	for rows.Next() {
		var rule domain.EventRule
		var active int
		var allJSON, randomJSON, created, updated string
		if err := rows.Scan(&rule.ID, &active, &rule.Audience, &rule.AudienceValue, &rule.Trigger, &rule.Condition, &allJSON, &randomJSON, &rule.TeamLevel, &rule.Priority, &created, &updated); err != nil {
			return nil, err
		}
		rule.Active = active != 0
		rule.CreatedAt, rule.UpdatedAt = parseStamp(created), parseStamp(updated)
		if err := json.Unmarshal([]byte(allJSON), &rule.AllActionIDs); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(randomJSON), &rule.RandomActionIDs); err != nil {
			return nil, err
		}
		result = append(result, rule)
	}
	return result, rows.Err()
}

func (s *Store) SaveEventRule(ctx context.Context, rule domain.EventRule, capabilities domain.CapabilitySet) (domain.EventRule, error) {
	if err := rule.Validate(capabilities); err != nil {
		return rule, err
	}
	now := time.Now().UTC()
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = now
	}
	rule.UpdatedAt = now
	allJSON, err := marshal(rule.AllActionIDs)
	if err != nil {
		return rule, err
	}
	randomJSON, err := marshal(rule.RandomActionIDs)
	if err != nil {
		return rule, err
	}
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return rule, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO event_rules(id,preset_id,active,audience,audience_value,trigger,condition_value,all_action_ids_json,random_action_ids_json,team_level,priority,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET active=excluded.active,audience=excluded.audience,audience_value=excluded.audience_value,trigger=excluded.trigger,condition_value=excluded.condition_value,all_action_ids_json=excluded.all_action_ids_json,random_action_ids_json=excluded.random_action_ids_json,team_level=excluded.team_level,priority=excluded.priority,updated_at=excluded.updated_at WHERE event_rules.preset_id=excluded.preset_id`, rule.ID, presetID, boolInt(rule.Active), rule.Audience, rule.AudienceValue, rule.Trigger, rule.Condition, allJSON, randomJSON, rule.TeamLevel, rule.Priority, stamp(rule.CreatedAt), stamp(rule.UpdatedAt))
	if err == nil {
		if count, _ := result.RowsAffected(); count == 0 {
			err = errors.New("event rule belongs to another preset")
		}
	}
	return rule, err
}

func (s *Store) DeleteEventRule(ctx context.Context, id string) error {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM event_rules WHERE id=? AND preset_id=?`, id, presetID)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) ListOverlayScreens(ctx context.Context) ([]domain.OverlayScreen, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,queue_limit FROM account_overlay_screens WHERE owner_id=? ORDER BY id`, s.presetOwnerID())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.OverlayScreen, 0, 8)
	for rows.Next() {
		var screen domain.OverlayScreen
		if err := rows.Scan(&screen.ID, &screen.QueueLimit); err != nil {
			return nil, err
		}
		screen.Status = "offline"
		result = append(result, screen)
	}
	return result, rows.Err()
}
func (s *Store) SetOverlayQueueLimit(ctx context.Context, id, limit int) error {
	if id < 1 || id > 8 {
		return errors.New("screen id must be between 1 and 8")
	}
	if limit < 0 || limit > 1000 {
		return errors.New("queue limit must be between 0 and 1000")
	}
	_, err := s.db.ExecContext(ctx, `UPDATE account_overlay_screens SET queue_limit=?,updated_at=? WHERE owner_id=? AND id=?`, limit, stamp(time.Now()), s.presetOwnerID(), id)
	return err
}

func scanGoal(row scanner) (domain.GoalOverlay, error) {
	var goal domain.GoalOverlay
	var appearanceJSON, updated string
	var active, hidden int
	err := row.Scan(&goal.PresetID, &goal.Metric, &goal.Label, &goal.Unit, &goal.Title, &goal.Current, &goal.Target, &goal.InitialTarget, &active, &goal.WhenReached, &goal.IncreaseBy, &goal.ActionID, &goal.Style, &appearanceJSON, &hidden, &updated)
	if err != nil {
		return goal, err
	}
	if err := json.Unmarshal([]byte(appearanceJSON), &goal.Appearance); err != nil {
		return goal, err
	}
	goal.Hidden = hidden != 0
	goal.Active = active != 0
	goal.UpdatedAt = parseStamp(updated)
	return goal, nil
}

const selectGoalSQL = `SELECT preset_id,metric,label,unit,title,current_value,target_value,initial_target,active,when_reached,increase_by,action_id,style,appearance_json,hidden,updated_at FROM account_goal_overlays`

func (s *Store) activeGoalScope(ctx context.Context) (string, string, error) {
	ownerID := s.presetOwnerID()
	presetID, err := s.activePresetID(ctx)
	return ownerID, presetID, err
}

func (s *Store) ListGoals(ctx context.Context) ([]domain.GoalOverlay, error) {
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, selectGoalSQL+` WHERE owner_id=? AND preset_id=? ORDER BY CASE metric WHEN 'likes' THEN 1 WHEN 'shares' THEN 2 WHEN 'follows' THEN 3 WHEN 'viewers' THEN 4 WHEN 'coins' THEN 5 WHEN 'subscribers' THEN 6 WHEN 'custom1' THEN 7 WHEN 'custom2' THEN 8 WHEN 'custom3' THEN 9 ELSE 99 END`, ownerID, presetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	goals := make([]domain.GoalOverlay, 0, 10)
	for rows.Next() {
		goal, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		goals = append(goals, goal)
	}
	return goals, rows.Err()
}

func (s *Store) Goal(ctx context.Context, metric domain.GoalMetric) (domain.GoalOverlay, error) {
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return domain.GoalOverlay{}, err
	}
	return scanGoal(s.db.QueryRowContext(ctx, selectGoalSQL+` WHERE owner_id=? AND preset_id=? AND metric=?`, ownerID, presetID, metric))
}

func (s *Store) SaveGoal(ctx context.Context, goal domain.GoalOverlay) (domain.GoalOverlay, error) {
	if err := goal.Validate(); err != nil {
		return goal, err
	}
	goal.UpdatedAt = time.Now().UTC()
	appearanceJSON, err := marshal(goal.Appearance)
	if err != nil {
		return goal, err
	}
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return goal, err
	}
	if goal.PresetID == "" || goal.PresetID != presetID {
		return goal, errors.New("Goal belongs to a different active preset; reload Goal Overlays")
	}
	if goal.ActionID != "" {
		var exists int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM actions WHERE id=? AND preset_id=?`, goal.ActionID, presetID).Scan(&exists); err != nil {
			return goal, err
		}
		if exists == 0 {
			return goal, errors.New("goal action must belong to the active preset")
		}
	}
	result, err := s.db.ExecContext(ctx, `UPDATE account_goal_overlays SET label=?,unit=?,title=?,current_value=?,target_value=?,initial_target=?,active=?,when_reached=?,increase_by=?,action_id=?,style=?,appearance_json=?,hidden=?,updated_at=? WHERE owner_id=? AND preset_id=? AND metric=?`,
		goal.Label, goal.Unit, goal.Title, goal.Current, goal.Target, goal.InitialTarget, boolInt(goal.Active), goal.WhenReached, goal.IncreaseBy, goal.ActionID, goal.Style, appearanceJSON, boolInt(goal.Hidden), stamp(goal.UpdatedAt), ownerID, presetID, goal.Metric)
	if err != nil {
		return goal, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return goal, sql.ErrNoRows
	}
	return goal, nil
}

func (s *Store) GoalSettings(ctx context.Context) (domain.GoalSettings, error) {
	settings := domain.DefaultGoalSettings()
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return settings, err
	}
	settings.PresetID = presetID
	var value string
	err = s.db.QueryRowContext(ctx, `SELECT value FROM preset_goal_settings WHERE owner_id=? AND preset_id=?`, ownerID, presetID).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return settings, fmt.Errorf("decode goal settings: %w", err)
	}
	settings.PresetID = presetID
	return settings, nil
}

func (s *Store) SaveGoalSettings(ctx context.Context, settings domain.GoalSettings) (domain.GoalSettings, error) {
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return settings, err
	}
	if settings.PresetID == "" || settings.PresetID != presetID {
		return settings, errors.New("Goal settings belong to a different active preset; reload Goal Overlays")
	}
	storedSettings := settings
	storedSettings.PresetID = ""
	value, err := marshal(storedSettings)
	if err != nil {
		return settings, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO preset_goal_settings(owner_id,preset_id,value,updated_at) VALUES(?,?,?,?) ON CONFLICT(owner_id,preset_id) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, ownerID, presetID, value, stamp(time.Now()))
	return settings, err
}

func (s *Store) AdjustGoal(ctx context.Context, adjustment domain.GoalAdjustment) (domain.GoalOverlay, bool, error) {
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return domain.GoalOverlay{}, false, err
	}
	if adjustment.PresetID != "" && adjustment.PresetID != presetID {
		return domain.GoalOverlay{}, false, errors.New("Goal belongs to a different active preset; reload Goal Overlays")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.GoalOverlay{}, false, err
	}
	defer tx.Rollback()
	goal, err := scanGoal(tx.QueryRowContext(ctx, selectGoalSQL+` WHERE owner_id=? AND preset_id=? AND metric=?`, ownerID, presetID, adjustment.Metric))
	if err != nil {
		return goal, false, err
	}
	previous := goal.Current
	syncing := adjustment.Operation == "sync"
	switch adjustment.Operation {
	case "add":
		if adjustment.Value < 0 {
			return goal, false, errors.New("goal increment cannot be negative")
		}
		goal.Current += adjustment.Value
	case "subtract":
		if adjustment.Value < 0 {
			return goal, false, errors.New("goal decrement cannot be negative")
		}
		goal.Current -= adjustment.Value
		if goal.Current < 0 {
			goal.Current = 0
		}
	case "set", "sync":
		if adjustment.Value < 0 {
			return goal, false, errors.New("goal value cannot be negative")
		}
		goal.Current = adjustment.Value
	case "reset":
		goal.Current = 0
		goal.Target = goal.InitialTarget
		goal.Hidden = false
	default:
		return goal, false, fmt.Errorf("unsupported goal operation %q", adjustment.Operation)
	}
	reached := !syncing && previous < goal.Target && goal.Current >= goal.Target
	if goal.Current >= goal.Target {
		switch goal.WhenReached {
		case domain.GoalIncrease:
			increase := goal.IncreaseBy
			if increase <= 0 {
				increase = goal.Target
			}
			if increase <= 0 {
				return goal, false, errors.New("goal increase must be positive")
			}
			steps := (goal.Current-goal.Target)/increase + 1
			if steps > (math.MaxInt64-goal.Target)/increase {
				return goal, false, errors.New("goal target overflow")
			}
			goal.Target += steps * increase
		case domain.GoalDouble:
			if goal.Target <= 0 {
				return goal, false, errors.New("goal target must be positive")
			}
			for goal.Target <= goal.Current {
				if goal.Target > math.MaxInt64/2 {
					return goal, false, errors.New("goal target overflow")
				}
				goal.Target *= 2
			}
		case domain.GoalHide:
			goal.Hidden = true
		}
	}
	goal.UpdatedAt = time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE account_goal_overlays SET current_value=?,target_value=?,hidden=?,updated_at=? WHERE owner_id=? AND preset_id=? AND metric=?`, goal.Current, goal.Target, boolInt(goal.Hidden), stamp(goal.UpdatedAt), ownerID, presetID, goal.Metric); err != nil {
		return goal, false, err
	}
	if err := tx.Commit(); err != nil {
		return goal, false, err
	}
	return goal, reached, nil
}

func (s *Store) ResetSessionGoals(ctx context.Context, resetCustom bool) error {
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return err
	}
	metrics := []domain.GoalMetric{domain.GoalLikes, domain.GoalShares, domain.GoalFollows, domain.GoalViewers, domain.GoalCoins, domain.GoalSubscribers}
	if resetCustom {
		metrics = append(metrics, domain.GoalCustom1, domain.GoalCustom2, domain.GoalCustom3)
	}
	for _, metric := range metrics {
		if _, err := s.db.ExecContext(ctx, `UPDATE account_goal_overlays SET current_value=0,target_value=initial_target,hidden=0,updated_at=? WHERE owner_id=? AND preset_id=? AND metric=?`, stamp(time.Now()), ownerID, presetID, metric); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ResetAllGoals(ctx context.Context) error {
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE account_goal_overlays SET current_value=0,target_value=initial_target,hidden=0,updated_at=? WHERE owner_id=? AND preset_id=?`, stamp(time.Now()), ownerID, presetID)
	return err
}

func (s *Store) ResetCustomGoals(ctx context.Context) error {
	ownerID, presetID, err := s.activeGoalScope(ctx)
	if err != nil {
		return err
	}
	for _, metric := range []domain.GoalMetric{domain.GoalCustom1, domain.GoalCustom2, domain.GoalCustom3} {
		if _, err := s.db.ExecContext(ctx, `UPDATE account_goal_overlays SET current_value=0,target_value=initial_target,hidden=0,updated_at=? WHERE owner_id=? AND preset_id=? AND metric=?`, stamp(time.Now()), ownerID, presetID, metric); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ExportConfig(ctx context.Context) (domain.ConfigArchive, error) {
	archive := domain.ConfigArchive{FormatVersion: domain.CurrentConfigArchiveFormatVersion, ExportedAt: time.Now().UTC()}
	var err error
	if archive.ActionsEnabled, err = s.ActionsEnabled(ctx); err != nil {
		return archive, err
	}
	if archive.RepeatGiftComboDelaySeconds, err = s.RepeatGiftComboDelaySeconds(ctx); err != nil {
		return archive, err
	}
	if archive.Setup, err = s.SetupSettings(ctx); err != nil {
		return archive, err
	}
	archive.Setup.TikTokUsername = ""
	archive.Setup.PublicOverlayURL = ""
	archive.Setup.OBSPassword = ""
	archive.Setup.StreamerbotPassword = ""
	archive.Setup.MinecraftKey = ""
	archive.Setup.SaweriaStreamKey = ""
	if archive.Actions, err = s.ListActions(ctx); err != nil {
		return archive, err
	}
	for index := range archive.Actions {
		archive.Actions[index].LegacyRepeatGiftComboDelay = false
	}
	if archive.EventRules, err = s.ListEventRules(ctx); err != nil {
		return archive, err
	}
	if archive.Screens, err = s.ListOverlayScreens(ctx); err != nil {
		return archive, err
	}
	if archive.Goals, err = s.ListGoals(ctx); err != nil {
		return archive, err
	}
	for index := range archive.Goals {
		archive.Goals[index].PresetID = ""
		archive.Goals[index].Current = 0
		archive.Goals[index].Target = archive.Goals[index].InitialTarget
		archive.Goals[index].Hidden = false
		archive.Goals[index].URL = ""
		archive.Goals[index].UpdatedAt = time.Time{}
	}
	if archive.GoalSettings, err = s.GoalSettings(ctx); err != nil {
		return archive, err
	}
	archive.GoalSettings.PresetID = ""
	if archive.OverlayWidgets, err = s.ListOverlayWidgets(ctx); err != nil {
		return archive, err
	}
	for index := range archive.OverlayWidgets {
		archive.OverlayWidgets[index].URL = ""
		archive.OverlayWidgets[index].UpdatedAt = time.Time{}
	}
	if archive.EventListBox, err = s.EventListBoxSettings(ctx); err != nil {
		return archive, err
	}
	archive.EventListBox.PresetID = ""
	archive.EventListBox.UpdatedAt = time.Time{}
	return archive, nil
}

func (s *Store) ImportConfig(ctx context.Context, archive domain.ConfigArchive, capabilities domain.CapabilitySet) error {
	return s.importConfig(ctx, archive, capabilities, false)
}

func (s *Store) ValidateImportConfig(ctx context.Context, archive domain.ConfigArchive, capabilities domain.CapabilitySet) error {
	return s.importConfig(ctx, archive, capabilities, true)
}

func (s *Store) importConfig(ctx context.Context, archive domain.ConfigArchive, capabilities domain.CapabilitySet, validateOnly bool) error {
	if archive.FormatVersion < domain.LegacyConfigArchiveFormatVersion || archive.FormatVersion > domain.CurrentConfigArchiveFormatVersion {
		return fmt.Errorf("unsupported configuration format version %d", archive.FormatVersion)
	}
	if archive.FormatVersion >= domain.PresetScopedConfigArchiveFormatVersion {
		archive.AppVersion = strings.TrimSpace(archive.AppVersion)
		if archive.AppVersion == "" || len(archive.AppVersion) > 64 {
			return errors.New("configuration app version is required")
		}
	}
	if err := archive.Setup.Validate(); err != nil {
		return fmt.Errorf("setup settings: %w", err)
	}
	repeatGiftComboDelaySeconds := archive.RepeatGiftComboDelaySeconds
	if archive.FormatVersion < domain.VariableComboDelayConfigArchiveFormatVersion {
		legacyDelayEnabled := archive.LegacyRepeatGiftComboDelay
		for _, action := range archive.Actions {
			if action.LegacyRepeatGiftComboDelay {
				legacyDelayEnabled = true
				break
			}
		}
		repeatGiftComboDelaySeconds = domain.DefaultRepeatGiftComboDelaySeconds
		if legacyDelayEnabled {
			repeatGiftComboDelaySeconds = 0.5
		}
	}
	if err := domain.ValidateRepeatGiftComboDelaySeconds(repeatGiftComboDelaySeconds); err != nil {
		return err
	}
	actionIDs := make(map[string]struct{}, len(archive.Actions))
	actionNames := make(map[string]struct{}, len(archive.Actions))
	for index := range archive.Actions {
		action := &archive.Actions[index]
		if err := action.Validate(); err != nil {
			return fmt.Errorf("action %d: %w", index+1, err)
		}
		for _, effect := range action.Effects {
			if !domain.IsProductionEffect(effect) {
				return fmt.Errorf("action %q uses effect %q which is not available in this release", action.Name, effect)
			}
		}
		nameKey := strings.ToLower(action.Name)
		if _, exists := actionIDs[action.ID]; exists {
			return fmt.Errorf("duplicate action id %q", action.ID)
		}
		if _, exists := actionNames[nameKey]; exists {
			return fmt.Errorf("duplicate action name %q", action.Name)
		}
		actionIDs[action.ID], actionNames[nameKey] = struct{}{}, struct{}{}
	}
	for index := range archive.EventRules {
		rule := &archive.EventRules[index]
		if err := rule.Validate(capabilities); err != nil {
			return fmt.Errorf("event rule %d: %w", index+1, err)
		}
		for _, actionID := range append(append([]string{}, rule.AllActionIDs...), rule.RandomActionIDs...) {
			if _, exists := actionIDs[actionID]; !exists {
				return fmt.Errorf("event rule %q references missing action %q", rule.ID, actionID)
			}
		}
	}
	screenIDs := map[int]struct{}{}
	for _, screen := range archive.Screens {
		if screen.ID < 1 || screen.ID > 8 || screen.QueueLimit < 0 || screen.QueueLimit > 1000 {
			return fmt.Errorf("invalid overlay screen %d", screen.ID)
		}
		if _, exists := screenIDs[screen.ID]; exists {
			return fmt.Errorf("duplicate overlay screen %d", screen.ID)
		}
		screenIDs[screen.ID] = struct{}{}
	}
	if archive.FormatVersion >= domain.PresetScopedConfigArchiveFormatVersion {
		goalMetrics := make(map[domain.GoalMetric]struct{}, len(archive.Goals))
		for index := range archive.Goals {
			goal := &archive.Goals[index]
			goal.PresetID = ""
			goal.Current = 0
			goal.Target = goal.InitialTarget
			goal.Hidden = false
			goal.URL = ""
			goal.UpdatedAt = time.Time{}
			if err := goal.Validate(); err != nil {
				return fmt.Errorf("goal %d: %w", index+1, err)
			}
			if _, exists := goalMetrics[goal.Metric]; exists {
				return fmt.Errorf("duplicate goal metric %q", goal.Metric)
			}
			if goal.ActionID != "" {
				if _, exists := actionIDs[goal.ActionID]; !exists {
					return fmt.Errorf("goal %q references missing action %q", goal.Metric, goal.ActionID)
				}
			}
			goalMetrics[goal.Metric] = struct{}{}
		}
		if len(goalMetrics) != len(domain.DefaultGoalOverlays()) {
			return fmt.Errorf("configuration must contain %d goal settings", len(domain.DefaultGoalOverlays()))
		}

		widgetKinds := make(map[domain.OverlayWidgetKind]struct{}, len(archive.OverlayWidgets))
		for index := range archive.OverlayWidgets {
			widget := &archive.OverlayWidgets[index]
			widget.URL = ""
			widget.UpdatedAt = time.Time{}
			if err := widget.Validate(); err != nil {
				return fmt.Errorf("overlay widget %d: %w", index+1, err)
			}
			if _, exists := widgetKinds[widget.Kind]; exists {
				return fmt.Errorf("duplicate overlay widget %q", widget.Kind)
			}
			widgetKinds[widget.Kind] = struct{}{}
		}
		if len(widgetKinds) != len(domain.DefaultOverlayWidgetSettings()) {
			return fmt.Errorf("configuration must contain %d overlay widget settings", len(domain.DefaultOverlayWidgetSettings()))
		}
		if err := archive.EventListBox.Validate(); err != nil {
			return fmt.Errorf("Event List Box settings: %w", err)
		}
		eventIDs := make(map[string]struct{}, len(archive.EventRules))
		for _, rule := range archive.EventRules {
			eventIDs[rule.ID] = struct{}{}
		}
		hiddenEventIDs := make(map[string]struct{}, len(archive.EventListBox.HiddenEventIDs))
		for _, eventID := range archive.EventListBox.HiddenEventIDs {
			if _, exists := eventIDs[eventID]; !exists {
				return fmt.Errorf("Event List Box references missing event rule %q", eventID)
			}
			if _, duplicate := hiddenEventIDs[eventID]; duplicate {
				return fmt.Errorf("Event List Box contains duplicate event rule %q", eventID)
			}
			hiddenEventIDs[eventID] = struct{}{}
		}
	}
	if validateOnly {
		return nil
	}
	setupJSON, err := marshal(archive.Setup)
	if err != nil {
		return err
	}
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return err
	}
	ownerID := s.presetOwnerID()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, statement := range []string{`DELETE FROM event_rules WHERE preset_id=?`, `DELETE FROM actions WHERE preset_id=?`} {
		if _, err := tx.ExecContext(ctx, statement, presetID); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	for _, action := range archive.Actions {
		if action.CreatedAt.IsZero() {
			action.CreatedAt = now
		}
		action.UpdatedAt = now
		effectsJSON, _ := marshal(action.Effects)
		disabledEffectsJSON, _ := marshal(action.DisabledEffects)
		settingsJSON, _ := marshal(action.EffectSettings)
		if _, err := tx.ExecContext(ctx, `INSERT INTO actions(id,preset_id,name,description,enabled,effects_json,disabled_effects_json,screen,duration,volume,global_cooldown,user_cooldown,fade,repeat_gift_combo,repeat_gift_combo_delay,skip_on_next,effect_settings_json,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, action.ID, presetID, action.Name, action.Description, boolInt(action.Enabled), effectsJSON, disabledEffectsJSON, action.Screen, action.Duration, action.Volume, action.GlobalCooldown, action.UserCooldown, boolInt(action.Fade), boolInt(action.RepeatGiftCombo), boolInt(action.LegacyRepeatGiftComboDelay), boolInt(action.SkipOnNext), settingsJSON, stamp(action.CreatedAt), stamp(action.UpdatedAt)); err != nil {
			return err
		}
	}
	for _, rule := range archive.EventRules {
		if rule.CreatedAt.IsZero() {
			rule.CreatedAt = now
		}
		rule.UpdatedAt = now
		allJSON, _ := marshal(rule.AllActionIDs)
		randomJSON, _ := marshal(rule.RandomActionIDs)
		if _, err := tx.ExecContext(ctx, `INSERT INTO event_rules(id,preset_id,active,audience,audience_value,trigger,condition_value,all_action_ids_json,random_action_ids_json,team_level,priority,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, rule.ID, presetID, boolInt(rule.Active), rule.Audience, rule.AudienceValue, rule.Trigger, rule.Condition, allJSON, randomJSON, rule.TeamLevel, rule.Priority, stamp(rule.CreatedAt), stamp(rule.UpdatedAt)); err != nil {
			return err
		}
	}
	for _, screen := range archive.Screens {
		if _, err := tx.ExecContext(ctx, `UPDATE account_overlay_screens SET queue_limit=?,updated_at=? WHERE owner_id=? AND id=?`, screen.QueueLimit, stamp(now), ownerID, screen.ID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO account_settings(owner_id,key,value,updated_at) VALUES(?,'setup_settings',?,?) ON CONFLICT(owner_id,key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, ownerID, setupJSON, stamp(now)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE action_presets SET actions_enabled=?,repeat_gift_combo_delay_seconds=?,updated_at=? WHERE id=?`, boolInt(archive.ActionsEnabled), repeatGiftComboDelaySeconds, stamp(now), presetID); err != nil {
		return err
	}
	if archive.FormatVersion >= domain.PresetScopedConfigArchiveFormatVersion {
		for _, goal := range archive.Goals {
			appearanceJSON, err := marshal(goal.Appearance)
			if err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, `UPDATE account_goal_overlays SET label=?,unit=?,title=?,current_value=0,target_value=?,initial_target=?,active=?,when_reached=?,increase_by=?,action_id=?,style=?,appearance_json=?,hidden=0,updated_at=? WHERE owner_id=? AND preset_id=? AND metric=?`,
				goal.Label, goal.Unit, goal.Title, goal.InitialTarget, goal.InitialTarget, boolInt(goal.Active), goal.WhenReached, goal.IncreaseBy, goal.ActionID, goal.Style, appearanceJSON, stamp(now), ownerID, presetID, goal.Metric)
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				return fmt.Errorf("goal %q is not available for this account", goal.Metric)
			}
		}
		goalSettingsJSON, err := marshal(archive.GoalSettings)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO preset_goal_settings(owner_id,preset_id,value,updated_at) VALUES(?,?,?,?) ON CONFLICT(owner_id,preset_id) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, ownerID, presetID, goalSettingsJSON, stamp(now)); err != nil {
			return err
		}
		for _, widget := range archive.OverlayWidgets {
			result, err := tx.ExecContext(ctx, `UPDATE account_widget_overlays SET active=?,text_color=?,background_color=?,accent_color=?,max_items=?,updated_at=? WHERE owner_id=? AND kind=?`,
				boolInt(widget.Active), widget.TextColor, widget.BackgroundColor, widget.AccentColor, widget.MaxItems, stamp(now), ownerID, widget.Kind)
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				return fmt.Errorf("overlay widget %q is not available for this account", widget.Kind)
			}
		}
		hiddenEventIDsJSON, err := marshal(archive.EventListBox.HiddenEventIDs)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO event_list_box_settings(preset_id,hidden_event_ids_json,items_per_row,dark_background,hide_boxes,hide_text,updated_at)
			VALUES(?,?,?,?,?,?,?) ON CONFLICT(preset_id) DO UPDATE SET hidden_event_ids_json=excluded.hidden_event_ids_json,items_per_row=excluded.items_per_row,dark_background=excluded.dark_background,hide_boxes=excluded.hide_boxes,hide_text=excluded.hide_text,updated_at=excluded.updated_at`,
			presetID, hiddenEventIDsJSON, archive.EventListBox.ItemsPerRow, boolInt(archive.EventListBox.DarkBackground), boolInt(archive.EventListBox.HideBoxes), boolInt(archive.EventListBox.HideText), stamp(now)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
