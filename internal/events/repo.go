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
