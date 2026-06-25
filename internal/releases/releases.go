// Package releases reads the release registry populated by the digest stage.
// A release groups events/issues by the SDK-supplied release string; health
// (crash-free, adoption) is layered on from session aggregates (Phase 6).
package releases

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrNotFound is returned when no release matches a lookup.
var ErrNotFound = errors.New("release not found")

// Release is a registered release with denormalized event stats plus on-read
// health metrics. NewIssueCount is the number of issues first seen in this
// release. CrashFreeSessions / Adoption are nil when there are no sessions.
type Release struct {
	ID            string
	ProjectID     string
	Version       string
	FirstEventAt  *time.Time
	LastEventAt   *time.Time
	EventCount    int64
	NewIssueCount int64
	CreatedAt     time.Time

	// Release health (from session_aggregates).
	TotalSessions     int64
	CrashedSessions   int64
	ErroredSessions   int64
	AbnormalSessions  int64
	CrashFreeSessions *float64 // percent, 0..100; nil when TotalSessions == 0
	Adoption          *float64 // percent of the project's sessions; nil when project has none
}

// Service reads releases.
type Service struct{ db *sql.DB }

// NewService builds the releases service.
func NewService(db *sql.DB) *Service { return &Service{db: db} }

const selectCols = `r.id, r.project_id, r.version, r.first_event_at, r.last_event_at,
	r.event_count, r.created_at,
	(SELECT COUNT(*) FROM issues i WHERE i.project_id = r.project_id AND i.first_release = r.version),
	(SELECT COALESCE(SUM(sa.sessions),0)          FROM session_aggregates sa WHERE sa.project_id = r.project_id AND sa.release = r.version),
	(SELECT COALESCE(SUM(sa.sessions_crashed),0)  FROM session_aggregates sa WHERE sa.project_id = r.project_id AND sa.release = r.version),
	(SELECT COALESCE(SUM(sa.sessions_errored),0)  FROM session_aggregates sa WHERE sa.project_id = r.project_id AND sa.release = r.version),
	(SELECT COALESCE(SUM(sa.sessions_abnormal),0) FROM session_aggregates sa WHERE sa.project_id = r.project_id AND sa.release = r.version)`

// List returns a project's releases, most recently active first.
func (s *Service) List(ctx context.Context, projectID string) ([]Release, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+selectCols+` FROM releases r WHERE r.project_id = ?
		 ORDER BY r.last_event_at DESC, r.created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Release
	for rows.Next() {
		rel, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rel)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	total, err := s.projectSessions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].computeHealth(total)
	}
	return out, nil
}

// Get returns one release by id, with health metrics resolved.
func (s *Service) Get(ctx context.Context, id string) (*Release, error) {
	rel, err := scan(s.db.QueryRowContext(ctx,
		`SELECT `+selectCols+` FROM releases r WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	total, err := s.projectSessions(ctx, rel.ProjectID)
	if err != nil {
		return nil, err
	}
	rel.computeHealth(total)
	return rel, nil
}

// projectSessions is the project's total session count across all releases,
// the denominator for adoption.
func (s *Service) projectSessions(ctx context.Context, projectID string) (int64, error) {
	var total int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(sessions),0) FROM session_aggregates WHERE project_id = ?`,
		projectID).Scan(&total)
	return total, err
}

// computeHealth derives crash-free % and adoption % from raw session counts.
func (r *Release) computeHealth(projectTotal int64) {
	if r.TotalSessions > 0 {
		v := (1 - float64(r.CrashedSessions)/float64(r.TotalSessions)) * 100
		r.CrashFreeSessions = &v
	}
	if projectTotal > 0 {
		v := float64(r.TotalSessions) / float64(projectTotal) * 100
		r.Adoption = &v
	}
}

type scanner interface{ Scan(dest ...any) error }

func scan(s scanner) (*Release, error) {
	var r Release
	var first, last sql.NullInt64
	var createdMS int64
	if err := s.Scan(&r.ID, &r.ProjectID, &r.Version, &first, &last,
		&r.EventCount, &createdMS, &r.NewIssueCount,
		&r.TotalSessions, &r.CrashedSessions, &r.ErroredSessions, &r.AbnormalSessions); err != nil {
		return nil, err
	}
	if first.Valid {
		t := time.UnixMilli(first.Int64)
		r.FirstEventAt = &t
	}
	if last.Valid {
		t := time.UnixMilli(last.Int64)
		r.LastEventAt = &t
	}
	r.CreatedAt = time.UnixMilli(createdMS)
	return &r, nil
}
