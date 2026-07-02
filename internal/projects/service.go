package projects

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

var (
	// ErrInvalidName is returned when a project name is empty.
	ErrInvalidName = errors.New("project name must not be empty")
	// ErrInvalidSlug is returned when a slug is empty after normalization.
	ErrInvalidSlug = errors.New("slug must contain a letter or number")
	// ErrSlugTaken is returned when a requested slug is already in use.
	ErrSlugTaken = errors.New("slug already in use")
)

// CreateInput holds the fields accepted when creating a project.
type CreateInput struct {
	Name     string
	Platform string
	Slug     string // optional; derived from Name when empty
	TeamID   string // optional owning team
}

// DefaultPurgeGraceDays is how long a soft-deleted project is retained before
// the background purge hard-deletes it.
const DefaultPurgeGraceDays = 30

// Service is the projects application service.
type Service struct {
	repo               Repository
	baseURL            string
	retentionMaxEvents int
	perfRetentionDays  int
	purgeGraceDays     int
	now                func() time.Time
}

// Config carries defaults applied to new projects.
type Config struct {
	BaseURL            string
	RetentionMaxEvents int
	PerfRetentionDays  int
	PurgeGraceDays     int // grace before a soft-deleted project is purged (0 → default)
}

func NewService(repo Repository, cfg Config) *Service {
	grace := cfg.PurgeGraceDays
	if grace <= 0 {
		grace = DefaultPurgeGraceDays
	}
	return &Service{
		repo:               repo,
		baseURL:            strings.TrimRight(cfg.BaseURL, "/"),
		retentionMaxEvents: cfg.RetentionMaxEvents,
		perfRetentionDays:  cfg.PerfRetentionDays,
		purgeGraceDays:     grace,
		now:                time.Now,
	}
}

// PurgeGraceDays is the retention window for soft-deleted projects.
func (s *Service) PurgeGraceDays() int { return s.purgeGraceDays }

// AccessState reports whether a project exists and whether it is pending delete,
// for the transport access guard. Kept separate from Get so internal callers
// (e.g. resolving a name for an in-flight alert) still see pending projects.
func (s *Service) AccessState(ctx context.Context, id string) (found, pending bool, err error) {
	return s.repo.AccessState(ctx, id)
}

// Create makes a new project with one default DSN key. Slug is derived from the
// name unless one is supplied; a supplied slug must be unique (ErrSlugTaken).
func (s *Service) Create(ctx context.Context, in CreateInput) (*Project, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrInvalidName
	}
	slug, err := s.resolveSlug(ctx, name, in.Slug)
	if err != nil {
		return nil, err
	}
	now := s.now()
	p := &Project{
		ID:                 ids.New(),
		TeamID:             strings.TrimSpace(in.TeamID),
		Slug:               slug,
		Name:               name,
		Platform:           strings.TrimSpace(in.Platform),
		RetentionMaxEvents: s.retentionMaxEvents,
		PerfRetentionDays:  s.perfRetentionDays,
		AlertOnNewIssue:    true,
		AlertOnRegression:  true,
		CreatedAt:          now,
	}
	key := &ProjectKey{
		ID:        ids.New(),
		ProjectID: p.ID,
		SentryKey: newSentryKey(),
		Label:     "default",
		IsActive:  true,
		CreatedAt: now,
	}
	if err := s.repo.Create(ctx, p, key); err != nil {
		return nil, err
	}
	p.Keys = []ProjectKey{*key}
	return p, nil
}

// List returns all active projects (without keys). Pending-delete projects are
// excluded.
func (s *Service) List(ctx context.Context) ([]Project, error) { return s.repo.List(ctx) }

// ListPendingDelete returns projects scheduled for deletion (the trash view).
func (s *Service) ListPendingDelete(ctx context.Context) ([]Project, error) {
	return s.repo.ListPendingDelete(ctx)
}

// Delete schedules a project for deletion: it is hidden and stops accepting
// events immediately, and is hard-deleted after the grace period unless
// restored. Idempotent — re-deleting a pending project leaves its original
// schedule intact so restore/purge timing doesn't reset.
func (s *Service) Delete(ctx context.Context, id string) (*Project, error) {
	p, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.PendingDeleteAt == nil {
		at := s.now().UnixMilli()
		if err := s.repo.SetPendingDelete(ctx, id, &at); err != nil {
			return nil, err
		}
	}
	return s.Get(ctx, id)
}

// Restore cancels a pending deletion, making the project active again.
func (s *Service) Restore(ctx context.Context, id string) (*Project, error) {
	if err := s.repo.SetPendingDelete(ctx, id, nil); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// PurgeExpired hard-deletes every project whose grace period has elapsed. Meant
// to run on the retention clock. Returns the number of projects purged.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	cutoff := s.now().Add(-time.Duration(s.purgeGraceDays) * 24 * time.Hour).UnixMilli()
	ids, err := s.repo.ListExpired(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	purged := 0
	for _, id := range ids {
		if err := s.repo.Purge(ctx, id); err != nil {
			return purged, err
		}
		purged++
	}
	return purged, nil
}

// ResolveForIngest authenticates an inbound event: it returns the project id for
// a (project_number, sentry_key) pair, or ErrProjectNotFound.
func (s *Service) ResolveForIngest(ctx context.Context, projectNumber int64, sentryKey string) (string, error) {
	p, _, err := s.repo.ResolveForIngest(ctx, projectNumber, sentryKey)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}

// Get returns a project with its keys populated.
func (s *Service) Get(ctx context.Context, id string) (*Project, error) {
	p, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	keys, err := s.repo.ListKeys(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	p.Keys = keys
	return p, nil
}

// Update changes a project's display name and/or slug. A nil field is left
// unchanged. A supplied slug is normalized (slugify) and must be unique among
// other projects (ErrSlugTaken); an empty result is rejected (ErrInvalidSlug).
func (s *Service) Update(ctx context.Context, id string, name, slug *string) (*Project, error) {
	cur, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	newName := cur.Name
	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" {
			return nil, ErrInvalidName
		}
		newName = n
	}
	newSlug := cur.Slug
	if slug != nil {
		sl := slugify(*slug)
		if sl == "" {
			return nil, ErrInvalidSlug
		}
		if sl != cur.Slug {
			taken, err := s.repo.SlugExistsExcept(ctx, sl, id)
			if err != nil {
				return nil, err
			}
			if taken {
				return nil, ErrSlugTaken
			}
		}
		newSlug = sl
	}
	if err := s.repo.UpdateNameSlug(ctx, id, newName, newSlug); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// SetTeam reassigns a project to a team and returns the updated project.
func (s *Service) SetTeam(ctx context.Context, id, teamID string) (*Project, error) {
	if err := s.repo.SetTeam(ctx, id, teamID); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// SetPlatform changes a project's platform and returns the updated project.
func (s *Service) SetPlatform(ctx context.Context, id, platform string) (*Project, error) {
	if err := s.repo.SetPlatform(ctx, id, strings.TrimSpace(platform)); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// SetScrubConfig updates a project's data-scrubbing configuration.
func (s *Service) SetScrubConfig(ctx context.Context, id string, defaults bool, fields, regexes []string) (*Project, error) {
	if err := s.repo.SetScrubConfig(ctx, id, defaults, fields, regexes); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// SetInboundFilters updates a project's inbound-filter config (raw JSON).
func (s *Service) SetInboundFilters(ctx context.Context, id, configJSON string) (*Project, error) {
	if err := s.repo.SetInboundFilters(ctx, id, configJSON); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// SetGroupingConfig updates a project's server-side grouping config (raw JSON).
func (s *Service) SetGroupingConfig(ctx context.Context, id, configJSON string) (*Project, error) {
	if err := s.repo.SetGroupingConfig(ctx, id, configJSON); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// SetCodeMapping updates a project's code-mapping config (raw JSON).
func (s *Service) SetCodeMapping(ctx context.Context, id, configJSON string) (*Project, error) {
	if err := s.repo.SetCodeMapping(ctx, id, configJSON); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// SetHighlights updates a project's highlight field paths (raw JSON).
func (s *Service) SetHighlights(ctx context.Context, id, configJSON string) (*Project, error) {
	if err := s.repo.SetHighlights(ctx, id, configJSON); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// DSN renders the Sentry DSN for a project key:
// {scheme}://{sentry_key}@{host}/{project_number}
func (s *Service) DSN(p Project, key ProjectKey) string {
	scheme, host := "http://", s.baseURL
	if i := strings.Index(s.baseURL, "://"); i >= 0 {
		scheme = s.baseURL[:i+3]
		host = s.baseURL[i+3:]
	}
	return fmt.Sprintf("%s%s@%s/%d", scheme, key.SentryKey, host, p.ProjectNumber)
}

// resolveSlug uses a caller-supplied slug (validated unique) or derives one.
func (s *Service) resolveSlug(ctx context.Context, name, requested string) (string, error) {
	if strings.TrimSpace(requested) != "" {
		slug := slugify(requested)
		taken, err := s.repo.SlugExists(ctx, slug)
		if err != nil {
			return "", err
		}
		if taken {
			return "", ErrSlugTaken
		}
		return slug, nil
	}
	return s.uniqueSlug(ctx, name)
}

func (s *Service) uniqueSlug(ctx context.Context, name string) (string, error) {
	base := slugify(name)
	if base == "" {
		base = "project"
	}
	candidate := base
	for i := 0; i < 5; i++ {
		exists, err := s.repo.SlugExists(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
		candidate = base + "-" + randSuffix(4)
	}
	return base + "-" + randSuffix(8), nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonSlug.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// newSentryKey returns a 32-char hex public key (16 random bytes).
func newSentryKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randSuffix(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}
