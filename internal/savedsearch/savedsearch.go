// Package savedsearch stores named, reusable issue-toolbar queries (query +
// filters + sort) per project.
package savedsearch

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go-bug-tracker/internal/ids"
)

// ErrNotFound is returned when a saved search id doesn't exist.
var ErrNotFound = errors.New("saved search not found")

// SavedSearch is a named bundle of the issue toolbar's state.
type SavedSearch struct {
	ID            string
	ProjectID     string
	Name          string
	Query         string
	Status        string
	Environment   string
	PeriodDays    int
	PeriodMinutes int
	Sort          string
	CreatedAt     time.Time
}

// Input is the payload to create a saved search.
type Input struct {
	Name          string
	Query         string
	Status        string
	Environment   string
	PeriodDays    int
	PeriodMinutes int
	Sort          string
}

type Service struct{ db *sql.DB }

func NewService(db *sql.DB) *Service { return &Service{db: db} }

// Create saves a new search for a project.
func (s *Service) Create(ctx context.Context, projectID string, in Input) (*SavedSearch, error) {
	ss := SavedSearch{
		ID: ids.New(), ProjectID: projectID, Name: in.Name, Query: in.Query,
		Status: in.Status, Environment: in.Environment, PeriodDays: in.PeriodDays,
		PeriodMinutes: in.PeriodMinutes, Sort: in.Sort, CreatedAt: time.Now(),
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO saved_searches (id, project_id, name, query, status, environment, period_days, period_minutes, sort, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ss.ID, ss.ProjectID, ss.Name, ss.Query, ss.Status, ss.Environment, ss.PeriodDays,
		ss.PeriodMinutes, ss.Sort, ss.CreatedAt.UnixMilli())
	if err != nil {
		return nil, err
	}
	return &ss, nil
}

// List returns a project's saved searches, newest first.
func (s *Service) List(ctx context.Context, projectID string) ([]SavedSearch, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, name, query, status, environment, period_days, period_minutes, sort, created_at
		 FROM saved_searches WHERE project_id = ? ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedSearch
	for rows.Next() {
		var ss SavedSearch
		var createdMS int64
		if err := rows.Scan(&ss.ID, &ss.ProjectID, &ss.Name, &ss.Query, &ss.Status,
			&ss.Environment, &ss.PeriodDays, &ss.PeriodMinutes, &ss.Sort, &createdMS); err != nil {
			return nil, err
		}
		ss.CreatedAt = time.UnixMilli(createdMS)
		out = append(out, ss)
	}
	return out, rows.Err()
}

// Delete removes a saved search by id.
func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM saved_searches WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
