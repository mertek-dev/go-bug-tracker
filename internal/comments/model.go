// Package comments implements the per-issue discussion thread.
package comments

import "time"

// Comment is one message posted on an issue. AuthorName is denormalized from
// the users table at read time for display.
type Comment struct {
	ID         string
	IssueID    string
	UserID     string
	AuthorName string
	Body       string
	CreatedAt  time.Time
}
