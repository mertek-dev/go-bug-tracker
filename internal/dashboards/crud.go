package dashboards

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

// ErrNotFound is returned when a dashboard id doesn't exist.
var ErrNotFound = errors.New("dashboard not found")

// ErrInvalid is returned for a malformed dashboard/widget (bad name, type, width).
var ErrInvalid = errors.New("invalid dashboard")

const maxNameLen = 80

// validWidgetTypes are the widget kinds the UI knows how to render from an
// Overview payload.
var validWidgetTypes = map[string]bool{
	"kpi":          true,
	"event_volume": true,
	"crash_free":   true,
	"top_issues":   true,
	"top_txns":     true,
	"projects":     true,
}

// Dashboard is a saved, user-configurable widget layout. ProjectID "" is the
// global (cross-project) scope.
type Dashboard struct {
	ID        string
	ProjectID string
	Name      string
	Position  int
	CreatedAt time.Time
	UpdatedAt time.Time
	Widgets   []Widget
}

// Widget is one tile in a dashboard. Config is opaque widget-specific JSON
// (e.g. {"metric":"events"} for kpi, {"limit":5} for top lists).
type Widget struct {
	ID       string
	Type     string
	Title    string
	Width    string // half | full
	Config   json.RawMessage
	Position int
}

// ListDashboards returns the saved dashboards for a scope (projectID "" =
// global), ordered by position. Widgets are not loaded (list view is light).
func (s *Store) ListDashboards(ctx context.Context, projectID string) ([]Dashboard, error) {
	var rows *sql.Rows
	var err error
	if projectID == "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, COALESCE(project_id,''), name, position, created_at, updated_at
			 FROM dashboards WHERE project_id IS NULL ORDER BY position ASC, created_at ASC`)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, COALESCE(project_id,''), name, position, created_at, updated_at
			 FROM dashboards WHERE project_id = ? ORDER BY position ASC, created_at ASC`, projectID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Dashboard{}
	for rows.Next() {
		d, err := scanDashboard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDashboard returns one dashboard with its widgets.
func (s *Store) GetDashboard(ctx context.Context, id string) (*Dashboard, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, COALESCE(project_id,''), name, position, created_at, updated_at
		 FROM dashboards WHERE id = ?`, id)
	d, err := scanDashboard(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	wrows, err := s.db.QueryContext(ctx,
		`SELECT id, type, title, width, config, position FROM dashboard_widgets
		 WHERE dashboard_id = ? ORDER BY position ASC`, id)
	if err != nil {
		return nil, err
	}
	defer wrows.Close()
	for wrows.Next() {
		var w Widget
		var cfg string
		if err := wrows.Scan(&w.ID, &w.Type, &w.Title, &w.Width, &cfg, &w.Position); err != nil {
			return nil, err
		}
		w.Config = json.RawMessage(cfg)
		d.Widgets = append(d.Widgets, w)
	}
	if err := wrows.Err(); err != nil {
		return nil, err
	}
	return &d, nil
}

// CreateDashboard creates a dashboard seeded with a useful default widget set,
// appended after any existing dashboards in the scope.
func (s *Store) CreateDashboard(ctx context.Context, projectID, name, createdBy string) (*Dashboard, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalid
	}
	if len(name) > maxNameLen {
		name = name[:maxNameLen]
	}
	now := time.Now()
	id := ids.New()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var pos int
	scope := scopeArg(projectID)
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position)+1,0) FROM dashboards WHERE project_id IS ?`, scope).Scan(&pos); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO dashboards (id, project_id, name, position, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, scope, name, pos, nullStr(createdBy), now.UnixMilli(), now.UnixMilli()); err != nil {
		return nil, err
	}
	for i, w := range defaultWidgets(projectID) {
		if err := insertWidget(ctx, tx, id, i, w); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetDashboard(ctx, id)
}

// UpdateDashboard renames a dashboard and replaces its full widget set (the UI
// saves the whole layout at once). Widgets are validated then reinserted in
// order within a transaction.
func (s *Store) UpdateDashboard(ctx context.Context, id, name string, widgets []Widget) (*Dashboard, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalid
	}
	if len(name) > maxNameLen {
		name = name[:maxNameLen]
	}
	for i := range widgets {
		if err := normalizeWidget(&widgets[i]); err != nil {
			return nil, err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE dashboards SET name = ?, updated_at = ? WHERE id = ?`,
		name, time.Now().UnixMilli(), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dashboard_widgets WHERE dashboard_id = ?`, id); err != nil {
		return nil, err
	}
	for i, w := range widgets {
		if err := insertWidget(ctx, tx, id, i, w); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetDashboard(ctx, id)
}

// DeleteDashboard removes a dashboard and its widgets (FK cascade).
func (s *Store) DeleteDashboard(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM dashboards WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func insertWidget(ctx context.Context, tx *sql.Tx, dashID string, pos int, w Widget) error {
	cfg := string(w.Config)
	if cfg == "" {
		cfg = "{}"
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO dashboard_widgets (id, dashboard_id, type, title, width, config, position)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), dashID, w.Type, strings.TrimSpace(w.Title), w.Width, cfg, pos)
	return err
}

// normalizeWidget validates + defaults a widget's type/width/config.
func normalizeWidget(w *Widget) error {
	w.Type = strings.TrimSpace(w.Type)
	if !validWidgetTypes[w.Type] {
		return ErrInvalid
	}
	if w.Width != "full" {
		w.Width = "half"
	}
	if len(w.Config) == 0 || !json.Valid(w.Config) {
		w.Config = json.RawMessage("{}")
	}
	if len(w.Title) > maxNameLen {
		w.Title = w.Title[:maxNameLen]
	}
	return nil
}

// defaultWidgets is the starter layout for a freshly created dashboard.
func defaultWidgets(projectID string) []Widget {
	w := []Widget{
		{Type: "kpi", Width: "half", Config: json.RawMessage(`{"metric":"events"}`)},
		{Type: "kpi", Width: "half", Config: json.RawMessage(`{"metric":"crash_free_sessions"}`)},
		{Type: "event_volume", Width: "full", Config: json.RawMessage(`{}`)},
		{Type: "crash_free", Width: "full", Config: json.RawMessage(`{}`)},
		{Type: "top_issues", Width: "half", Config: json.RawMessage(`{"limit":5}`)},
		{Type: "top_txns", Width: "half", Config: json.RawMessage(`{"limit":5}`)},
	}
	if projectID == "" {
		w = append(w, Widget{Type: "projects", Width: "full", Config: json.RawMessage(`{}`)})
	}
	return w
}

// scopeArg maps "" to a NULL project_id and a real id to itself. Using
// `project_id IS ?` lets one query match both NULL and a value.
func scopeArg(projectID string) any {
	if projectID == "" {
		return nil
	}
	return projectID
}

type scannable interface {
	Scan(dest ...any) error
}

func scanDashboard(row scannable) (Dashboard, error) {
	var d Dashboard
	var created, updated int64
	if err := row.Scan(&d.ID, &d.ProjectID, &d.Name, &d.Position, &created, &updated); err != nil {
		return d, err
	}
	d.CreatedAt = time.UnixMilli(created)
	d.UpdatedAt = time.UnixMilli(updated)
	return d, nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
