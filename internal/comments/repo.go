package comments

import (
	"context"
	"database/sql"
	"time"
)

// Repository persists issue comments.
type Repository interface {
	Create(ctx context.Context, c Comment) error
	ListByIssue(ctx context.Context, issueID string) ([]Comment, error)
}

type repo struct{ db *sql.DB }

// NewRepository returns a SQLite-backed comments repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

func (r *repo) Create(ctx context.Context, c Comment) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO comments (id, issue_id, user_id, body, created_at) VALUES (?, ?, ?, ?, ?)`,
		c.ID, c.IssueID, c.UserID, c.Body, c.CreatedAt.UnixMilli())
	return err
}

// ListByIssue returns an issue's comments oldest-first, joining the author's
// display name for rendering.
func (r *repo) ListByIssue(ctx context.Context, issueID string) ([]Comment, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT c.id, c.issue_id, c.user_id, COALESCE(u.display_name, u.email, ''), c.body, c.created_at
		 FROM comments c LEFT JOIN users u ON u.id = c.user_id
		 WHERE c.issue_id = ? ORDER BY c.created_at ASC, c.id ASC`,
		issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Comment
	for rows.Next() {
		var c Comment
		var createdMS int64
		if err := rows.Scan(&c.ID, &c.IssueID, &c.UserID, &c.AuthorName, &c.Body, &createdMS); err != nil {
			return nil, err
		}
		c.CreatedAt = time.UnixMilli(createdMS)
		out = append(out, c)
	}
	return out, rows.Err()
}
