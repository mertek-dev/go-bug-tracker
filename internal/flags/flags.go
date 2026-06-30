// Package flags derives feature-flag change history from per-event flag
// evaluations (Sentry's contexts.flags.values). Each event observation updates
// the latest-known value per (project, flag); a transition records a flag_change,
// which the issue detail surfaces as a suspect signal ("a flag flipped just
// before this issue first appeared").
package flags

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"go-bug-tracker/internal/ids"
)

// suspectWindowMS is how far before an issue's first_seen a flag change is
// considered a suspect (24h), plus a small grace after (1h) for near-simultaneity.
const (
	suspectWindowMS = 24 * 60 * 60 * 1000
	suspectGraceMS  = 60 * 60 * 1000
)

// Change is an observed flag transition.
type Change struct {
	Flag      string
	OldResult string
	NewResult string
	ChangedAt time.Time
}

// Store records flag observations and reads change history.
type Store struct{ db *sql.DB }

// NewStore builds a flag store.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// ObserveEvent records the flag evaluations on a raw event at eventMS, recording
// a change whenever a newer observation flips a flag's value. Satisfies the
// digest's FlagRecorder seam. Best-effort + idempotent-ish (older events ignored).
func (s *Store) ObserveEvent(ctx context.Context, projectID string, eventMS int64, raw []byte) error {
	for _, e := range parseEvals(raw) {
		if err := s.observe(ctx, projectID, eventMS, e.flag, e.result); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) observe(ctx context.Context, projectID string, eventMS int64, flag, newResult string) error {
	var curResult string
	var updatedMS int64
	err := s.db.QueryRowContext(ctx,
		`SELECT result, updated_at FROM flag_state WHERE project_id = ? AND flag = ?`,
		projectID, flag).Scan(&curResult, &updatedMS)
	if err == sql.ErrNoRows {
		// First time we see this flag — establish a baseline, not a change.
		_, err = s.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO flag_state (project_id, flag, result, updated_at) VALUES (?, ?, ?, ?)`,
			projectID, flag, newResult, eventMS)
		return err
	}
	if err != nil {
		return err
	}
	if eventMS < updatedMS {
		return nil // out-of-order older event — the latest observation already wins
	}
	if newResult == curResult {
		_, err = s.db.ExecContext(ctx,
			`UPDATE flag_state SET updated_at = ? WHERE project_id = ? AND flag = ?`,
			eventMS, projectID, flag)
		return err
	}
	// A real transition: record it + advance the state.
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO flag_changes (id, project_id, flag, old_result, new_result, changed_at) VALUES (?, ?, ?, ?, ?, ?)`,
		ids.New(), projectID, flag, curResult, newResult, eventMS); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE flag_state SET result = ?, updated_at = ? WHERE project_id = ? AND flag = ?`,
		newResult, eventMS, projectID, flag)
	return err
}

// SuspectChanges returns the project's flag changes around an issue's first_seen
// (within the suspect window before, plus a small grace after), newest first —
// candidate causes for the issue.
func (s *Store) SuspectChanges(ctx context.Context, projectID string, firstSeenMS int64) ([]Change, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT flag, old_result, new_result, changed_at FROM flag_changes
		 WHERE project_id = ? AND changed_at >= ? AND changed_at <= ?
		 ORDER BY changed_at DESC LIMIT 20`,
		projectID, firstSeenMS-suspectWindowMS, firstSeenMS+suspectGraceMS)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Change
	for rows.Next() {
		var c Change
		var ms int64
		if err := rows.Scan(&c.Flag, &c.OldResult, &c.NewResult, &ms); err != nil {
			return nil, err
		}
		c.ChangedAt = time.UnixMilli(ms)
		out = append(out, c)
	}
	return out, rows.Err()
}

type eval struct {
	flag   string
	result string // compact JSON of the value ("true" / "42" / "\"x\"")
}

// parseEvals extracts contexts.flags.values from a raw event payload.
func parseEvals(raw []byte) []eval {
	var v struct {
		Contexts struct {
			Flags struct {
				Values []struct {
					Flag   string          `json:"flag"`
					Result json.RawMessage `json:"result"`
				} `json:"values"`
			} `json:"flags"`
		} `json:"contexts"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	out := make([]eval, 0, len(v.Contexts.Flags.Values))
	for _, e := range v.Contexts.Flags.Values {
		if e.Flag == "" {
			continue
		}
		out = append(out, eval{flag: e.Flag, result: string(e.Result)})
	}
	return out
}
