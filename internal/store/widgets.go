package store

import (
	"context"
	"database/sql"
	"time"

	"LiveFlowStudio/internal/domain"
)

func (s *Store) ListOverlayWidgets(ctx context.Context) ([]domain.OverlayWidgetSettings, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind,active,font,font_size,text_color,background_color,accent_color,max_items,updated_at FROM account_widget_overlays WHERE owner_id=? ORDER BY CASE kind WHEN 'gift-feed' THEN 1 WHEN 'chat' THEN 2 WHEN 'top-gifter' THEN 3 WHEN 'top-liker' THEN 4 ELSE 99 END`, s.presetOwnerID())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.OverlayWidgetSettings, 0, 4)
	for rows.Next() {
		var widget domain.OverlayWidgetSettings
		var active int
		var updated string
		if err := rows.Scan(&widget.Kind, &active, &widget.Font, &widget.FontSize, &widget.TextColor, &widget.BackgroundColor, &widget.AccentColor, &widget.MaxItems, &updated); err != nil {
			return nil, err
		}
		widget.Active = active != 0
		widget.UpdatedAt = parseStamp(updated)
		result = append(result, widget)
	}
	return result, rows.Err()
}

func (s *Store) OverlayWidget(ctx context.Context, kind domain.OverlayWidgetKind) (domain.OverlayWidgetSettings, error) {
	var widget domain.OverlayWidgetSettings
	var active int
	var updated string
	err := s.db.QueryRowContext(ctx, `SELECT kind,active,font,font_size,text_color,background_color,accent_color,max_items,updated_at FROM account_widget_overlays WHERE owner_id=? AND kind=?`, s.presetOwnerID(), kind).
		Scan(&widget.Kind, &active, &widget.Font, &widget.FontSize, &widget.TextColor, &widget.BackgroundColor, &widget.AccentColor, &widget.MaxItems, &updated)
	if err != nil {
		return widget, err
	}
	widget.Active = active != 0
	widget.UpdatedAt = parseStamp(updated)
	return widget, nil
}

func (s *Store) SaveOverlayWidget(ctx context.Context, widget domain.OverlayWidgetSettings) (domain.OverlayWidgetSettings, error) {
	if err := widget.Validate(); err != nil {
		return widget, err
	}
	widget.UpdatedAt = time.Now().UTC()
	result, err := s.db.ExecContext(ctx, `UPDATE account_widget_overlays SET active=?,font=?,font_size=?,text_color=?,background_color=?,accent_color=?,max_items=?,updated_at=? WHERE owner_id=? AND kind=?`,
		boolInt(widget.Active), widget.Font, widget.FontSize, widget.TextColor, widget.BackgroundColor, widget.AccentColor, widget.MaxItems, stamp(widget.UpdatedAt), s.presetOwnerID(), widget.Kind)
	if err != nil {
		return widget, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return widget, sql.ErrNoRows
	}
	return widget, nil
}
