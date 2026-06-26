// Package audit records security/admin-relevant actions to a durable log. The
// Recorder is best-effort: a write failure is never propagated to the caller
// (an audit hiccup must not fail the underlying request), but reads power an
// admin-only viewer.
package audit

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"go-bug-tracker/internal/ids"
)

// Entry is one audit record.
type Entry struct {
	ID         string    `json:"id"`
	ActorID    string    `json:"actor_id"`
	ActorEmail string    `json:"actor_email"`
	Action     string    `json:"action"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	Detail     string    `json:"detail"`
	IP         string    `json:"ip"`
	RequestID  string    `json:"request_id"`
	CreatedAt  time.Time `json:"created_at"`
}

// Recorder writes + reads audit entries.
type Recorder struct {
	db  *sql.DB
	log *slog.Logger
}

// NewRecorder builds an audit recorder.
func NewRecorder(db *sql.DB, log *slog.Logger) *Recorder {
	if log == nil {
		log = slog.Default()
	}
	return &Recorder{db: db, log: log}
}

// Record persists an entry. Best-effort: errors are logged, not returned.
func (r *Recorder) Record(ctx context.Context, e Entry) {
	if r == nil || r.db == nil {
		return
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO audit_log (id, actor_id, actor_email, action, target_type, target_id, detail, ip, request_id, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), nullStr(e.ActorID), e.ActorEmail, e.Action, e.TargetType, e.TargetID,
		e.Detail, e.IP, e.RequestID, time.Now().UnixMilli())
	if err != nil {
		r.log.Warn("audit: record failed", "err", err, "action", e.Action)
	}
}

// List returns the most recent entries (newest first), optionally filtered by
// action prefix. limit is capped server-side.
func (r *Recorder) List(ctx context.Context, action string, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var rows *sql.Rows
	var err error
	if action != "" {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, COALESCE(actor_id,''), actor_email, action, target_type, target_id, detail, ip, request_id, created_at
			 FROM audit_log WHERE action LIKE ? ORDER BY created_at DESC, id DESC LIMIT ?`, action+"%", limit)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, COALESCE(actor_id,''), actor_email, action, target_type, target_id, detail, ip, request_id, created_at
			 FROM audit_log ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var created int64
		if err := rows.Scan(&e.ID, &e.ActorID, &e.ActorEmail, &e.Action, &e.TargetType,
			&e.TargetID, &e.Detail, &e.IP, &e.RequestID, &created); err != nil {
			return nil, err
		}
		e.CreatedAt = time.UnixMilli(created)
		out = append(out, e)
	}
	return out, rows.Err()
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
