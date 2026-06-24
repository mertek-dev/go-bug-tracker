package events

import "context"

// Service is the events read application service.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// LatestForIssue returns the most recent event for an issue.
func (s *Service) LatestForIssue(ctx context.Context, issueID string) (*Event, error) {
	return s.repo.LatestForIssue(ctx, issueID)
}

// Get returns one event by internal id.
func (s *Service) Get(ctx context.Context, id string) (*Event, error) {
	return s.repo.Get(ctx, id)
}
