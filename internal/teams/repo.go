package teams

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrTeamNotFound is returned when no team matches the lookup.
var ErrTeamNotFound = errors.New("team not found")

// Repository persists teams.
type Repository interface {
	Create(ctx context.Context, t Team) error
	Update(ctx context.Context, id, name, slug string) error
	Delete(ctx context.Context, id string) error
	List(ctx context.Context) ([]Team, error)
	GetByID(ctx context.Context, id string) (*Team, error)
	Count(ctx context.Context) (int, error)
	SlugExists(ctx context.Context, slug string) (bool, error)
	// ProjectCounts returns the number of projects per team id.
	ProjectCounts(ctx context.Context) (map[string]int, error)
	// ListMemberIDs returns the user ids belonging to one team.
	ListMemberIDs(ctx context.Context, teamID string) ([]string, error)
	// SetMembers replaces a team's membership with the given user ids.
	SetMembers(ctx context.Context, teamID string, userIDs []string) error
	// MemberIDsForTeams returns the distinct user ids across the given teams.
	MemberIDsForTeams(ctx context.Context, teamIDs []string) ([]string, error)
}

type repo struct{ db *sql.DB }

// NewRepository returns a SQLite-backed teams repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

func (r *repo) Create(ctx context.Context, t Team) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO teams (id, name, slug, created_at) VALUES (?, ?, ?, ?)`,
		t.ID, t.Name, t.Slug, t.CreatedAt.UnixMilli())
	return err
}

func (r *repo) Update(ctx context.Context, id, name, slug string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE teams SET name = ?, slug = ? WHERE id = ?`, name, slug, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrTeamNotFound
	}
	return nil
}

func (r *repo) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM teams WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrTeamNotFound
	}
	// Drop membership rows too (FK enforcement isn't guaranteed on).
	_, _ = r.db.ExecContext(ctx, `DELETE FROM team_members WHERE team_id = ?`, id)
	return nil
}

func (r *repo) ListMemberIDs(ctx context.Context, teamID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT user_id FROM team_members WHERE team_id = ? ORDER BY created_at`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SetMembers replaces the team's membership in a single transaction.
func (r *repo) SetMembers(ctx context.Context, teamID string, userIDs []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM team_members WHERE team_id = ?`, teamID); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for _, uid := range userIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO team_members (team_id, user_id, created_at) VALUES (?, ?, ?)`,
			teamID, uid, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *repo) MemberIDsForTeams(ctx context.Context, teamIDs []string) ([]string, error) {
	if len(teamIDs) == 0 {
		return []string{}, nil
	}
	q := `SELECT DISTINCT user_id FROM team_members WHERE team_id IN (?` +
		strings.Repeat(",?", len(teamIDs)-1) + `)`
	args := make([]any, len(teamIDs))
	for i, id := range teamIDs {
		args[i] = id
	}
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *repo) ProjectCounts(ctx context.Context) (map[string]int, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT COALESCE(team_id, ''), COUNT(*) FROM projects GROUP BY team_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func (r *repo) List(ctx context.Context) ([]Team, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, slug, created_at FROM teams ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Team
	for rows.Next() {
		t, err := scanTeam(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (r *repo) GetByID(ctx context.Context, id string) (*Team, error) {
	t, err := scanTeam(r.db.QueryRowContext(ctx, `SELECT id, name, slug, created_at FROM teams WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTeamNotFound
	}
	return t, err
}

func (r *repo) Count(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM teams`).Scan(&n)
	return n, err
}

func (r *repo) SlugExists(ctx context.Context, slug string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM teams WHERE slug = ?`, slug).Scan(&n)
	return n > 0, err
}

type scanner interface{ Scan(dest ...any) error }

func scanTeam(s scanner) (*Team, error) {
	var t Team
	var createdMS int64
	if err := s.Scan(&t.ID, &t.Name, &t.Slug, &createdMS); err != nil {
		return nil, err
	}
	t.CreatedAt = time.UnixMilli(createdMS)
	return &t, nil
}
