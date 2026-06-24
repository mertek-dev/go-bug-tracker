package issues

import (
	"context"
	"time"
)

// Service is the issues application service: reads + state transitions.
type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }

// List returns a page of issues + the next cursor.
func (s *Service) List(ctx context.Context, projectID string, f ListFilter) ([]Issue, string, error) {
	return s.repo.List(ctx, projectID, f)
}

// Get returns one issue, or ErrIssueNotFound.
func (s *Service) Get(ctx context.Context, id string) (*Issue, error) {
	return s.repo.Get(ctx, id)
}

// Resolve marks an issue resolved.
func (s *Service) Resolve(ctx context.Context, id, userID string) (*Issue, error) {
	if err := s.repo.UpdateState(ctx, id, StatusResolved, false, nil); err != nil {
		return nil, err
	}
	_ = s.repo.AddTurningPoint(ctx, id, "resolved", userID, s.now().UnixMilli())
	return s.repo.Get(ctx, id)
}

// Mute ignores an issue, optionally until a time.
func (s *Service) Mute(ctx context.Context, id, userID string, until *time.Time) (*Issue, error) {
	var ms *int64
	if until != nil {
		v := until.UnixMilli()
		ms = &v
	}
	if err := s.repo.UpdateState(ctx, id, StatusIgnored, true, ms); err != nil {
		return nil, err
	}
	_ = s.repo.AddTurningPoint(ctx, id, "muted", userID, s.now().UnixMilli())
	return s.repo.Get(ctx, id)
}

// Unmute returns an ignored issue to unresolved.
func (s *Service) Unmute(ctx context.Context, id, userID string) (*Issue, error) {
	if err := s.repo.UpdateState(ctx, id, StatusUnresolved, false, nil); err != nil {
		return nil, err
	}
	_ = s.repo.AddTurningPoint(ctx, id, "unmuted", userID, s.now().UnixMilli())
	return s.repo.Get(ctx, id)
}
