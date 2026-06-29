package issues

import (
	"context"
	"errors"
	"time"
)

// ErrInvalidPriority is returned when SetPriority gets an unrecognized value.
var ErrInvalidPriority = errors.New("invalid priority")

// Service is the issues application service: reads + state transitions.
type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }

// List returns a page of issues + the next cursor. The trend-sort window
// defaults to the date filter, or the last 14 days when no date filter is set.
func (s *Service) List(ctx context.Context, projectID string, f ListFilter) ([]Issue, string, error) {
	if f.Sort == SortTrend {
		f.TrendWindowMS = f.SinceMS
		if f.TrendWindowMS == 0 {
			f.TrendWindowMS = s.now().Add(-14 * 24 * time.Hour).UnixMilli()
		}
	}
	return s.repo.List(ctx, projectID, f)
}

// Environments lists the distinct environments seen for a project.
func (s *Service) Environments(ctx context.Context, projectID string) ([]string, error) {
	return s.repo.EnvironmentsFor(ctx, projectID)
}

// Get returns one issue, or ErrIssueNotFound.
func (s *Service) Get(ctx context.Context, id string) (*Issue, error) {
	return s.repo.Get(ctx, id)
}

// Activity returns the issue's lifecycle milestones, newest first.
func (s *Service) Activity(ctx context.Context, id string) ([]TurningPoint, error) {
	return s.repo.Activity(ctx, id)
}

// TagDistribution returns each tag key's value breakdown for an issue (top
// values per key with their percentage share).
func (s *Service) TagDistribution(ctx context.Context, id string, top int) ([]TagKey, error) {
	return s.repo.TagDistribution(ctx, id, top)
}

// Series returns the per-issue events + distinct-users time series for a window.
func (s *Service) Series(ctx context.Context, id string, sinceMS, untilMS, stepMS int64) ([]SeriesPoint, error) {
	return s.repo.Series(ctx, id, sinceMS, untilMS, stepMS)
}

// Stats returns hourly event-count buckets for the last `hours` hours,
// oldest first. Hours is clamped to a sane window.
func (s *Service) Stats(ctx context.Context, id string, hours int) ([]Bucket, error) {
	if hours <= 0 || hours > 24*30 {
		hours = 24
	}
	since := s.now().Add(-time.Duration(hours) * time.Hour)
	sinceMS := (since.UnixMilli() / 3_600_000) * 3_600_000
	return s.repo.Stats(ctx, id, sinceMS)
}

// BatchStats returns hourly buckets for several issues at once (list-view
// sparklines), keyed by issue id.
func (s *Service) BatchStats(ctx context.Context, ids []string, hours int) (map[string][]Bucket, error) {
	if hours <= 0 || hours > 24*30 {
		hours = 24
	}
	since := s.now().Add(-time.Duration(hours) * time.Hour)
	sinceMS := (since.UnixMilli() / 3_600_000) * 3_600_000
	return s.repo.BatchStats(ctx, ids, sinceMS)
}

// SetPriority changes an issue's priority (high|medium|low).
func (s *Service) SetPriority(ctx context.Context, id, priority string) (*Issue, error) {
	if !ValidPriority(priority) {
		return nil, ErrInvalidPriority
	}
	if err := s.repo.SetPriority(ctx, id, priority); err != nil {
		return nil, err
	}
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

// Assign sets an issue's assignee (assigneeID "" clears it).
func (s *Service) Assign(ctx context.Context, id, assigneeID string) (*Issue, error) {
	if err := s.repo.Assign(ctx, id, assigneeID); err != nil {
		return nil, err
	}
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
