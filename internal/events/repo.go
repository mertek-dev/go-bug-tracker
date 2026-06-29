package events

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrEventNotFound is returned when no event matches the lookup.
var ErrEventNotFound = errors.New("event not found")

// Repository reads stored events. Writes happen in the digest stage.
type Repository interface {
	LatestForIssue(ctx context.Context, issueID string) (*Event, error)
	Get(ctx context.Context, id string) (*Event, error)
	GetForIssue(ctx context.Context, issueID, id string) (*Event, error)
	Neighbors(ctx context.Context, issueID string, recvMS int64, id string) (Neighbors, error)
}

// Neighbors locates an event's siblings within its issue, ordered oldest→newest
// by (received_at, id). Empty ids mean "no such neighbor".
type Neighbors struct {
	OlderID  string // toward older (previous)
	NewerID  string // toward newer (next)
	OldestID string
	LatestID string
	Index    int // 1-based position from oldest
	Total    int
}

type repo struct{ db *sql.DB }

// NewRepository returns a SQLite-backed events repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

const eventColumns = `id, event_id, issue_id, project_id, timestamp, received_at,
	COALESCE(level,''), COALESCE(platform,''), COALESCE(environment,''), COALESCE(release,''),
	COALESCE(dist,''), COALESCE(txn,''), COALESCE(server_name,''), COALESCE(logger,''),
	COALESCE(sdk_name,''), COALESCE(sdk_version,''), COALESCE(calculated_type,''),
	COALESCE(calculated_value,''), COALESCE(data,'')`

func (r *repo) LatestForIssue(ctx context.Context, issueID string) (*Event, error) {
	return scanEvent(r.db.QueryRowContext(ctx,
		`SELECT `+eventColumns+` FROM events WHERE issue_id = ? ORDER BY received_at DESC, id DESC LIMIT 1`,
		issueID))
}

func (r *repo) Get(ctx context.Context, id string) (*Event, error) {
	return scanEvent(r.db.QueryRowContext(ctx, `SELECT `+eventColumns+` FROM events WHERE id = ?`, id))
}

func (r *repo) GetForIssue(ctx context.Context, issueID, id string) (*Event, error) {
	return scanEvent(r.db.QueryRowContext(ctx,
		`SELECT `+eventColumns+` FROM events WHERE id = ? AND issue_id = ?`, id, issueID))
}

// Neighbors finds the previous/next/oldest/latest event ids for an issue,
// using (received_at, id) as a stable total order.
func (r *repo) Neighbors(ctx context.Context, issueID string, recvMS int64, id string) (Neighbors, error) {
	var n Neighbors
	one := func(q string, args ...any) (string, error) {
		var s string
		err := r.db.QueryRowContext(ctx, q, args...).Scan(&s)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return s, err
	}
	var err error
	if n.NewerID, err = one(
		`SELECT id FROM events WHERE issue_id = ? AND (received_at > ? OR (received_at = ? AND id > ?))
		 ORDER BY received_at ASC, id ASC LIMIT 1`, issueID, recvMS, recvMS, id); err != nil {
		return n, err
	}
	if n.OlderID, err = one(
		`SELECT id FROM events WHERE issue_id = ? AND (received_at < ? OR (received_at = ? AND id < ?))
		 ORDER BY received_at DESC, id DESC LIMIT 1`, issueID, recvMS, recvMS, id); err != nil {
		return n, err
	}
	if n.OldestID, err = one(
		`SELECT id FROM events WHERE issue_id = ? ORDER BY received_at ASC, id ASC LIMIT 1`, issueID); err != nil {
		return n, err
	}
	if n.LatestID, err = one(
		`SELECT id FROM events WHERE issue_id = ? ORDER BY received_at DESC, id DESC LIMIT 1`, issueID); err != nil {
		return n, err
	}
	if err = r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM events WHERE issue_id = ?`, issueID).Scan(&n.Total); err != nil {
		return n, err
	}
	if err = r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM events WHERE issue_id = ? AND (received_at < ? OR (received_at = ? AND id <= ?))`,
		issueID, recvMS, recvMS, id).Scan(&n.Index); err != nil {
		return n, err
	}
	return n, nil
}

func scanEvent(row *sql.Row) (*Event, error) {
	var e Event
	var tsMS, recvMS int64
	err := row.Scan(&e.ID, &e.EventID, &e.IssueID, &e.ProjectID, &tsMS, &recvMS,
		&e.Level, &e.Platform, &e.Environment, &e.Release, &e.Dist, &e.Transaction,
		&e.ServerName, &e.Logger, &e.SDKName, &e.SDKVersion, &e.Type, &e.Value, &e.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	e.Timestamp = time.UnixMilli(tsMS)
	e.ReceivedAt = time.UnixMilli(recvMS)
	return &e, nil
}
