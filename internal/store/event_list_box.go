package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"LiveFlowStudio/internal/domain"
)

func (s *Store) migrateEventListBoxSettings(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS event_list_box_settings (
		preset_id TEXT PRIMARY KEY,
		hidden_event_ids_json TEXT NOT NULL,
		items_per_row INTEGER NOT NULL CHECK(items_per_row BETWEEN 4 AND 8),
		dark_background INTEGER NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY(preset_id) REFERENCES action_presets(id) ON DELETE CASCADE
	)`)
	if err != nil {
		return fmt.Errorf("create Event List Box settings: %w", err)
	}
	return nil
}

func (s *Store) EventListBoxSettings(ctx context.Context) (domain.EventListBoxSettings, error) {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return domain.EventListBoxSettings{}, err
	}
	settings := domain.DefaultEventListBoxSettings()
	settings.PresetID = presetID
	var hiddenJSON, updated string
	var dark int
	err = s.db.QueryRowContext(ctx, `SELECT hidden_event_ids_json,items_per_row,dark_background,updated_at FROM event_list_box_settings WHERE preset_id=?`, presetID).
		Scan(&hiddenJSON, &settings.ItemsPerRow, &dark, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return domain.EventListBoxSettings{}, err
	}
	if err := json.Unmarshal([]byte(hiddenJSON), &settings.HiddenEventIDs); err != nil {
		return domain.EventListBoxSettings{}, fmt.Errorf("decode Event List Box settings: %w", err)
	}
	settings.DarkBackground = dark != 0
	settings.UpdatedAt = parseStamp(updated)
	return settings, nil
}

func (s *Store) SaveEventListBoxSettings(ctx context.Context, settings domain.EventListBoxSettings) (domain.EventListBoxSettings, error) {
	presetID, err := s.activePresetID(ctx)
	if err != nil {
		return settings, err
	}
	settings.PresetID = presetID
	if err := settings.Validate(); err != nil {
		return settings, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM event_rules WHERE preset_id=?`, presetID)
	if err != nil {
		return settings, err
	}
	valid := make(map[string]struct{})
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return settings, err
		}
		valid[id] = struct{}{}
	}
	if err := rows.Close(); err != nil {
		return settings, err
	}
	seen := make(map[string]struct{})
	hidden := make([]string, 0, len(settings.HiddenEventIDs))
	for _, id := range settings.HiddenEventIDs {
		id = strings.TrimSpace(id)
		if _, ok := valid[id]; !ok {
			continue
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		hidden = append(hidden, id)
	}
	sort.Strings(hidden)
	settings.HiddenEventIDs = hidden
	hiddenJSON, err := marshal(hidden)
	if err != nil {
		return settings, err
	}
	settings.UpdatedAt = time.Now().UTC()
	_, err = s.db.ExecContext(ctx, `INSERT INTO event_list_box_settings(preset_id,hidden_event_ids_json,items_per_row,dark_background,updated_at)
		VALUES(?,?,?,?,?) ON CONFLICT(preset_id) DO UPDATE SET hidden_event_ids_json=excluded.hidden_event_ids_json,items_per_row=excluded.items_per_row,dark_background=excluded.dark_background,updated_at=excluded.updated_at`,
		presetID, hiddenJSON, settings.ItemsPerRow, boolInt(settings.DarkBackground), stamp(settings.UpdatedAt))
	if err != nil {
		return settings, fmt.Errorf("save Event List Box settings: %w", err)
	}
	return settings, nil
}
