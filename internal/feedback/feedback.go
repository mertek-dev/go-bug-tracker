// Package feedback stores user feedback (crash-report / widget submissions) tied
// to an event, and reads it back for the per-project inbox and the issue detail.
// Submitted through the DSN-authenticated user-feedback ingest endpoint.
package feedback

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

// Feedback is one stored user-feedback submission. IssueID/IssueTitle are filled
// on reads by joining the event (empty when the event isn't stored/grouped yet).
type Feedback struct {
	ID         string
	ProjectID  string
	EventID    string
	Name       string
	Email      string
	Comments   string
	IssueID    string
	IssueTitle string
	CreatedAt  time.Time
}

// Store persists + reads user feedback.
type Store struct{ db *sql.DB }

// NewStore builds a feedback store.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Save records a feedback submission. Satisfies ingest.FeedbackSaver. Blank
// submissions (no comments + no name) are skipped.
func (s *Store) Save(ctx context.Context, projectID, eventID, name, email, comments string) error {
	if strings.TrimSpace(comments) == "" && strings.TrimSpace(name) == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_feedback (id, project_id, event_id, name, email, comments, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), projectID, eventID, name, email, comments, time.Now().UnixMilli())
	return err
}

// ListForProject returns a project's feedback (newest first) with the linked
// issue id/title resolved via the event.
func (s *Store) ListForProject(ctx context.Context, projectID string, limit int) ([]Feedback, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id, f.project_id, f.event_id, f.name, f.email, f.comments, f.created_at,
		        COALESCE(e.issue_id, ''), COALESCE(i.calculated_type, '')
		 FROM user_feedback f
		 LEFT JOIN events e ON e.project_id = f.project_id AND e.event_id = f.event_id
		 LEFT JOIN issues i ON i.id = e.issue_id
		 WHERE f.project_id = ?
		 ORDER BY f.created_at DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	return scanRows(rows)
}

// ListForIssue returns feedback whose event belongs to the given issue.
func (s *Store) ListForIssue(ctx context.Context, issueID string, limit int) ([]Feedback, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id, f.project_id, f.event_id, f.name, f.email, f.comments, f.created_at,
		        e.issue_id, COALESCE(i.calculated_type, '')
		 FROM user_feedback f
		 JOIN events e ON e.project_id = f.project_id AND e.event_id = f.event_id
		 LEFT JOIN issues i ON i.id = e.issue_id
		 WHERE e.issue_id = ?
		 ORDER BY f.created_at DESC LIMIT ?`, issueID, limit)
	if err != nil {
		return nil, err
	}
	return scanRows(rows)
}

func scanRows(rows *sql.Rows) ([]Feedback, error) {
	defer rows.Close()
	var out []Feedback
	for rows.Next() {
		var f Feedback
		var createdMS int64
		if err := rows.Scan(&f.ID, &f.ProjectID, &f.EventID, &f.Name, &f.Email,
			&f.Comments, &createdMS, &f.IssueID, &f.IssueTitle); err != nil {
			return nil, err
		}
		f.CreatedAt = time.UnixMilli(createdMS)
		out = append(out, f)
	}
	return out, rows.Err()
}
