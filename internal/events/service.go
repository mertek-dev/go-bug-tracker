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

// GetForIssue returns one event by internal id, scoped to an issue.
func (s *Service) GetForIssue(ctx context.Context, issueID, eventID string) (*Event, error) {
	return s.repo.GetForIssue(ctx, issueID, eventID)
}

// Neighbors returns an event's older/newer/oldest/latest siblings + position.
func (s *Service) Neighbors(ctx context.Context, issueID string, e *Event) (Neighbors, error) {
	return s.repo.Neighbors(ctx, issueID, e.ReceivedAt.UnixMilli(), e.ID)
}
