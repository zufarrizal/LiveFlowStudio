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

const (
	retiredTimersMarker = "removed_timer_rules_v1"
	retiredTimerEffect  = domain.EffectType("timer-control")
)

type retiredTimerAction struct {
	id              string
	enabled         bool
	effects         []domain.EffectType
	disabledEffects []domain.EffectType
	settings        map[string]interface{}
}

// migrateRetiredTimers removes the disconnected repeating scheduler and its
// never-implemented Action effect. Actions that still have another usable
// effect are preserved; Timer-only Actions and their references are removed.
func (s *Store) migrateRetiredTimers(ctx context.Context) error {
	var marker string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, retiredTimersMarker).Scan(&marker)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, statement := range []string{
		`DROP TABLE IF EXISTS account_timers`,
		`DROP TABLE IF EXISTS timers`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("remove retired Timer storage: %w", err)
		}
	}

	actions, err := loadRetiredTimerActions(ctx, tx)
	if err != nil {
		return err
	}
	removedIDs := make(map[string]struct{})
	for _, action := range actions {
		filtered := withoutEffect(action.effects, retiredTimerEffect)
		if len(filtered) == len(action.effects) {
			continue
		}
		if len(filtered) == 0 {
			removedIDs[action.id] = struct{}{}
			continue
		}

		disabled := withoutEffect(action.disabledEffects, retiredTimerEffect)
		enabled := action.enabled
		if len(disabled) == len(filtered) {
			enabled = false
			disabled = disabled[1:]
		}
		delete(action.settings, string(retiredTimerEffect))
		effectsJSON, err := marshal(filtered)
		if err != nil {
			return err
		}
		disabledJSON, err := marshal(disabled)
		if err != nil {
			return err
		}
		settingsJSON, err := marshal(action.settings)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE actions SET enabled=?,effects_json=?,disabled_effects_json=?,effect_settings_json=?,updated_at=? WHERE id=?`, boolInt(enabled), effectsJSON, disabledJSON, settingsJSON, stamp(time.Now()), action.id); err != nil {
			return fmt.Errorf("remove Timer effect from action %q: %w", action.id, err)
		}
	}

	if err := removeRetiredTimerActionReferences(ctx, tx, removedIDs); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES(?,?,?)`, retiredTimersMarker, "complete", stamp(time.Now())); err != nil {
		return err
	}
	return tx.Commit()
}

func loadRetiredTimerActions(ctx context.Context, tx *sql.Tx) ([]retiredTimerAction, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,enabled,effects_json,disabled_effects_json,effect_settings_json FROM actions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actions := make([]retiredTimerAction, 0)
	for rows.Next() {
		var action retiredTimerAction
		var enabled int
		var effectsJSON, disabledJSON, settingsJSON string
		if err := rows.Scan(&action.id, &enabled, &effectsJSON, &disabledJSON, &settingsJSON); err != nil {
			return nil, err
		}
		action.enabled = enabled != 0
		if err := json.Unmarshal([]byte(effectsJSON), &action.effects); err != nil {
			return nil, fmt.Errorf("decode effects for action %q: %w", action.id, err)
		}
		if err := json.Unmarshal([]byte(disabledJSON), &action.disabledEffects); err != nil {
			return nil, fmt.Errorf("decode disabled effects for action %q: %w", action.id, err)
		}
		if err := json.Unmarshal([]byte(settingsJSON), &action.settings); err != nil {
			return nil, fmt.Errorf("decode effect settings for action %q: %w", action.id, err)
		}
		if action.settings == nil {
			action.settings = map[string]interface{}{}
		}
		actions = append(actions, action)
	}
	return actions, rows.Err()
}

func removeRetiredTimerActionReferences(ctx context.Context, tx *sql.Tx, removedIDs map[string]struct{}) error {
	if len(removedIDs) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,active,all_action_ids_json,random_action_ids_json FROM event_rules`)
	if err != nil {
		return err
	}
	type eventReferences struct {
		id         string
		active     int
		all        []string
		random     []string
		allJSON    string
		randomJSON string
	}
	events := make([]eventReferences, 0)
	for rows.Next() {
		var event eventReferences
		if err := rows.Scan(&event.id, &event.active, &event.allJSON, &event.randomJSON); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal([]byte(event.allJSON), &event.all); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal([]byte(event.randomJSON), &event.random); err != nil {
			rows.Close()
			return err
		}
		events = append(events, event)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, event := range events {
		all := withoutIDs(event.all, removedIDs)
		random := withoutIDs(event.random, removedIDs)
		if len(all) == len(event.all) && len(random) == len(event.random) {
			continue
		}
		allJSON, err := marshal(all)
		if err != nil {
			return err
		}
		randomJSON, err := marshal(random)
		if err != nil {
			return err
		}
		active := event.active
		if len(all) == 0 && len(random) == 0 {
			active = 0
		}
		if _, err := tx.ExecContext(ctx, `UPDATE event_rules SET active=?,all_action_ids_json=?,random_action_ids_json=?,updated_at=? WHERE id=?`, active, allJSON, randomJSON, stamp(time.Now()), event.id); err != nil {
			return err
		}
	}
	for id := range removedIDs {
		for _, statement := range []string{
			`UPDATE goal_overlays SET action_id='' WHERE action_id=?`,
			`UPDATE account_goal_overlays SET action_id='' WHERE action_id=?`,
			`DELETE FROM actions WHERE id=?`,
		} {
			if _, err := tx.ExecContext(ctx, statement, id); err != nil {
				return fmt.Errorf("remove Timer-only action %q: %w", id, err)
			}
		}
	}
	return nil
}

func withoutEffect(values []domain.EffectType, unwanted domain.EffectType) []domain.EffectType {
	filtered := make([]domain.EffectType, 0, len(values))
	for _, value := range values {
		if value != unwanted {
			filtered = append(filtered, value)
		}
	}
	return filtered
}

func withoutIDs(values []string, removed map[string]struct{}) []string {
	filtered := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := removed[value]; !exists {
			filtered = append(filtered, value)
		}
	}
	return filtered
}
