package comments

import (
	"context"
	"errors"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

// ErrEmptyBody is returned when a comment has no text.
var ErrEmptyBody = errors.New("comment body must not be empty")

// MaxBodyLen caps a single comment's length.
const MaxBodyLen = 10_000

// Service is the comments application service.
type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }

// Add posts a comment authored by userID on an issue.
func (s *Service) Add(ctx context.Context, issueID, userID, body string) (*Comment, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, ErrEmptyBody
	}
	if len(body) > MaxBodyLen {
		body = body[:MaxBodyLen]
	}
	c := Comment{
		ID:        ids.New(),
		IssueID:   issueID,
		UserID:    userID,
		Body:      body,
		CreatedAt: s.now(),
	}
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	// Re-read so AuthorName is populated for the response.
	list, err := s.repo.ListByIssue(ctx, issueID)
	if err != nil {
		return &c, nil
	}
	for i := range list {
		if list[i].ID == c.ID {
			return &list[i], nil
		}
	}
	return &c, nil
}

// List returns an issue's comments, oldest first.
func (s *Service) List(ctx context.Context, issueID string) ([]Comment, error) {
	return s.repo.ListByIssue(ctx, issueID)
}
