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
	if f.NowMS == 0 {
		f.NowMS = s.now().UnixMilli() // anchor for relative date predicates (age:-24h)
	}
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

// TagValues lists a project's distinct values for a tag key (search-box value
// completion), most-frequent first, optionally prefix-filtered.
func (s *Service) TagValues(ctx context.Context, projectID, key, prefix string, limit int) ([]string, error) {
	return s.repo.TagValues(ctx, projectID, key, prefix, limit)
}

// TagKeys lists the distinct tag keys present for a project (search-box key
// completion), most-frequent first, optionally prefix-filtered.
func (s *Service) TagKeys(ctx context.Context, projectID, prefix string, limit int) ([]string, error) {
	return s.repo.TagKeys(ctx, projectID, prefix, limit)
}

// Get returns one issue, or ErrIssueNotFound.
func (s *Service) Get(ctx context.Context, id string) (*Issue, error) {
	return s.repo.Get(ctx, id)
}

// Similar returns up to limit issues that look related to the given one.
func (s *Service) Similar(ctx context.Context, id string, limit int) ([]Issue, error) {
	if limit <= 0 || limit > 25 {
		limit = 5
	}
	return s.repo.Similar(ctx, id, limit)
}

// Merge folds source issues into the target. It validates that every issue
// exists, shares the target's project, and that the target is not also a source.
func (s *Service) Merge(ctx context.Context, targetID string, sourceIDs []string) (*Issue, error) {
	target, err := s.repo.Get(ctx, targetID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{targetID: true}
	clean := make([]string, 0, len(sourceIDs))
	for _, id := range sourceIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		src, err := s.repo.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if src.ProjectID != target.ProjectID {
			return nil, ErrMergeInvalid
		}
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return nil, ErrMergeInvalid
	}
	if err := s.repo.Merge(ctx, targetID, clean); err != nil {
		return nil, err
	}
	return s.repo.Get(ctx, targetID)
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

// Resolve marks an issue resolved (clearing any substatus).
func (s *Service) Resolve(ctx context.Context, id, userID string) (*Issue, error) {
	if err := s.repo.UpdateState(ctx, id, StatusResolved, "", false, nil); err != nil {
		return nil, err
	}
	_ = s.repo.AddTurningPoint(ctx, id, "resolved", userID, s.now().UnixMilli())
	return s.repo.Get(ctx, id)
}

// ResolveInNextRelease marks an issue resolved as-of the issue's current release
// (its last-seen release, or the project's latest release when the issue carries
// none). The issue stays resolved until an event arrives in a strictly newer
// release; recurrences in the same/older release are suppressed by the digest.
// When no release is known it degrades to a plain resolve (any event regresses).
func (s *Service) ResolveInNextRelease(ctx context.Context, id, userID string) (*Issue, error) {
	cur, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	anchor := cur.LastRelease
	if anchor == "" {
		anchor, _ = s.repo.LatestRelease(ctx, cur.ProjectID)
	}
	if err := s.repo.ResolveInRelease(ctx, id, anchor); err != nil {
		return nil, err
	}
	_ = s.repo.AddTurningPoint(ctx, id, "resolved", userID, s.now().UnixMilli())
	return s.repo.Get(ctx, id)
}

// ArchiveOpts configures how an archived issue auto-reopens. The zero value =
// archive until the issue escalates (Sentry's default archive behaviour).
type ArchiveOpts struct {
	Until      *time.Time // reopen at this time
	UntilCount *int64     // reopen once the issue sees this many more events
	Forever    bool       // never auto-reopen
}

// Archive ignores an issue under a reopen condition. Until / UntilCount set a
// condition-met archive; Forever never reopens; the default forecasts an
// escalation threshold from the issue's recent peak hourly rate.
func (s *Service) Archive(ctx context.Context, id, userID string, opts ArchiveOpts) (*Issue, error) {
	var substatus string
	var untilMS, untilCount, threshold *int64
	switch {
	case opts.Forever:
		substatus = SubstatusArchivedForever
	case opts.Until != nil:
		substatus = SubstatusArchivedUntilConditionMet
		v := opts.Until.UnixMilli()
		untilMS = &v
	case opts.UntilCount != nil && *opts.UntilCount > 0:
		substatus = SubstatusArchivedUntilConditionMet
		cur, err := s.repo.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		target := cur.TimesSeen + *opts.UntilCount
		untilCount = &target
	default:
		substatus = SubstatusArchivedUntilEscalating
		since := s.now().Add(-7 * 24 * time.Hour).UnixMilli()
		peak, err := s.repo.PeakHourly(ctx, id, since)
		if err != nil {
			return nil, err
		}
		t := peak * 2
		if t < EscalationFloor {
			t = EscalationFloor
		}
		threshold = &t
	}
	if err := s.repo.Archive(ctx, id, substatus, untilMS, untilCount, threshold); err != nil {
		return nil, err
	}
	_ = s.repo.AddTurningPoint(ctx, id, "archived", userID, s.now().UnixMilli())
	return s.repo.Get(ctx, id)
}

// Mute ignores an issue, optionally until a time. Back-compat wrapper over
// Archive (nil until = archive forever).
func (s *Service) Mute(ctx context.Context, id, userID string, until *time.Time) (*Issue, error) {
	if until != nil {
		return s.Archive(ctx, id, userID, ArchiveOpts{Until: until})
	}
	return s.Archive(ctx, id, userID, ArchiveOpts{Forever: true})
}

// MarkReviewed matures a new issue to ongoing (manual triage).
func (s *Service) MarkReviewed(ctx context.Context, id string) (*Issue, error) {
	if err := s.repo.SetSubstatus(ctx, id, SubstatusOngoing); err != nil {
		return nil, err
	}
	return s.repo.Get(ctx, id)
}

// Assign sets an issue's assignee (assigneeID "" clears it).
func (s *Service) Assign(ctx context.Context, id, assigneeID string) (*Issue, error) {
	if err := s.repo.Assign(ctx, id, assigneeID); err != nil {
		return nil, err
	}
	return s.repo.Get(ctx, id)
}

// Unmute (unarchive) returns an archived issue to unresolved/ongoing.
func (s *Service) Unmute(ctx context.Context, id, userID string) (*Issue, error) {
	if err := s.repo.UpdateState(ctx, id, StatusUnresolved, SubstatusOngoing, false, nil); err != nil {
		return nil, err
	}
	_ = s.repo.AddTurningPoint(ctx, id, "unmuted", userID, s.now().UnixMilli())
	return s.repo.Get(ctx, id)
}
