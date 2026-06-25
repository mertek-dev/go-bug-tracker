// Package releases reads the release registry populated by the digest stage.
// A release groups events/issues by the SDK-supplied release string; health
// (crash-free, adoption) is layered on from session aggregates (Phase 6).
package releases

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go-bug-tracker/internal/ids"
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

	// Crash-free users (from session_users; only single "session" items carry a did).
	TotalUsers     int64
	CrashedUsers   int64
	CrashFreeUsers *float64 // percent, 0..100; nil when TotalUsers == 0
}

// Deploy records a release going out to an environment.
type Deploy struct {
	ID           string
	ProjectID    string
	Release      string
	Environment  string
	Name         string
	URL          string
	DateStarted  *time.Time
	DateFinished *time.Time
	CreatedAt    time.Time
}

// DeployInput is the payload to record a deploy.
type DeployInput struct {
	Environment  string
	Name         string
	URL          string
	DateStarted  *time.Time
	DateFinished *time.Time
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
	(SELECT COALESCE(SUM(sa.sessions_abnormal),0) FROM session_aggregates sa WHERE sa.project_id = r.project_id AND sa.release = r.version),
	(SELECT COUNT(*) FROM session_users su WHERE su.project_id = r.project_id AND su.release = r.version),
	(SELECT COUNT(*) FROM session_users su WHERE su.project_id = r.project_id AND su.release = r.version AND su.crashed = 1)`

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
	if r.TotalUsers > 0 {
		v := (1 - float64(r.CrashedUsers)/float64(r.TotalUsers)) * 100
		r.CrashFreeUsers = &v
	}
}

// CreateDeploy records a deploy of a release to an environment.
func (s *Service) CreateDeploy(ctx context.Context, projectID, version string, in DeployInput) (*Deploy, error) {
	d := Deploy{
		ID: ids.New(), ProjectID: projectID, Release: version,
		Environment: in.Environment, Name: in.Name, URL: in.URL,
		DateStarted: in.DateStarted, DateFinished: in.DateFinished,
		CreatedAt: time.Now(),
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO deploys (id, project_id, release, environment, name, url, date_started, date_finished, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.ProjectID, d.Release, d.Environment, d.Name, d.URL,
		msPtr(d.DateStarted), msPtr(d.DateFinished), d.CreatedAt.UnixMilli())
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// ListDeploys returns a release's deploys, newest first.
func (s *Service) ListDeploys(ctx context.Context, projectID, version string) ([]Deploy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, release, environment, name, url, date_started, date_finished, created_at
		 FROM deploys WHERE project_id = ? AND release = ? ORDER BY created_at DESC`,
		projectID, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Deploy
	for rows.Next() {
		var d Deploy
		var started, finished sql.NullInt64
		var createdMS int64
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Release, &d.Environment, &d.Name, &d.URL,
			&started, &finished, &createdMS); err != nil {
			return nil, err
		}
		if started.Valid {
			t := time.UnixMilli(started.Int64)
			d.DateStarted = &t
		}
		if finished.Valid {
			t := time.UnixMilli(finished.Int64)
			d.DateFinished = &t
		}
		d.CreatedAt = time.UnixMilli(createdMS)
		out = append(out, d)
	}
	return out, rows.Err()
}

func msPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

type scanner interface{ Scan(dest ...any) error }

func scan(s scanner) (*Release, error) {
	var r Release
	var first, last sql.NullInt64
	var createdMS int64
	if err := s.Scan(&r.ID, &r.ProjectID, &r.Version, &first, &last,
		&r.EventCount, &createdMS, &r.NewIssueCount,
		&r.TotalSessions, &r.CrashedSessions, &r.ErroredSessions, &r.AbnormalSessions,
		&r.TotalUsers, &r.CrashedUsers); err != nil {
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
