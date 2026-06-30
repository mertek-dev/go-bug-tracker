package teams

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

var (
	// ErrInvalidName is returned when a team name is empty.
	ErrInvalidName = errors.New("team name must not be empty")
	// ErrSlugTaken is returned when a requested slug is already in use.
	ErrSlugTaken = errors.New("slug already in use")
	// ErrLastTeam is returned when deleting would leave no teams.
	ErrLastTeam = errors.New("cannot delete the last team")
	// ErrTeamHasProjects is returned when deleting a team that still owns projects.
	ErrTeamHasProjects = errors.New("team still has projects; reassign them first")
)

// TeamWithCount is a team plus its project count, for the management UI.
type TeamWithCount struct {
	Team
	ProjectCount int
}

// Service is the teams application service.
type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// Create makes a team. If slug is empty one is derived from the name (made unique);
// if provided it must be unique (ErrSlugTaken otherwise).
func (s *Service) Create(ctx context.Context, name, slug string) (*Team, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	var finalSlug string
	if strings.TrimSpace(slug) != "" {
		finalSlug = slugify(slug)
		taken, err := s.repo.SlugExists(ctx, finalSlug)
		if err != nil {
			return nil, err
		}
		if taken {
			return nil, ErrSlugTaken
		}
	} else {
		var err error
		if finalSlug, err = s.uniqueSlug(ctx, name); err != nil {
			return nil, err
		}
	}
	t := Team{ID: ids.New(), Name: name, Slug: finalSlug, CreatedAt: s.now()}
	if err := s.repo.Create(ctx, t); err != nil {
		return nil, err
	}
	return &t, nil
}

// List returns all teams.
func (s *Service) List(ctx context.Context) ([]Team, error) { return s.repo.List(ctx) }

// ListWithCounts returns all teams with their project counts.
func (s *Service) ListWithCounts(ctx context.Context) ([]TeamWithCount, error) {
	ts, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := s.repo.ProjectCounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TeamWithCount, 0, len(ts))
	for _, t := range ts {
		out = append(out, TeamWithCount{Team: t, ProjectCount: counts[t.ID]})
	}
	return out, nil
}

// Update renames a team and optionally changes its slug (slug "" keeps the current one).
func (s *Service) Update(ctx context.Context, id, name, slug string) (*Team, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	t, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	finalSlug := t.Slug
	if sp := strings.TrimSpace(slug); sp != "" {
		finalSlug = slugify(sp)
		if finalSlug != t.Slug {
			taken, err := s.repo.SlugExists(ctx, finalSlug)
			if err != nil {
				return nil, err
			}
			if taken {
				return nil, ErrSlugTaken
			}
		}
	}
	if err := s.repo.Update(ctx, id, name, finalSlug); err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, id)
}

// Delete removes a team, refusing to delete the last team or one that still owns projects.
func (s *Service) Delete(ctx context.Context, id string) error {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return err
	}
	n, err := s.repo.Count(ctx)
	if err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastTeam
	}
	counts, err := s.repo.ProjectCounts(ctx)
	if err != nil {
		return err
	}
	if counts[id] > 0 {
		return ErrTeamHasProjects
	}
	return s.repo.Delete(ctx, id)
}

// GetByID returns one team.
func (s *Service) GetByID(ctx context.Context, id string) (*Team, error) {
	return s.repo.GetByID(ctx, id)
}

// ListMembers returns the user ids belonging to a team.
func (s *Service) ListMembers(ctx context.Context, teamID string) ([]string, error) {
	if _, err := s.repo.GetByID(ctx, teamID); err != nil {
		return nil, err
	}
	return s.repo.ListMemberIDs(ctx, teamID)
}

// SetMembers replaces a team's membership with the given user ids (deduped).
func (s *Service) SetMembers(ctx context.Context, teamID string, userIDs []string) error {
	if _, err := s.repo.GetByID(ctx, teamID); err != nil {
		return err
	}
	seen := map[string]struct{}{}
	clean := make([]string, 0, len(userIDs))
	for _, id := range userIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	return s.repo.SetMembers(ctx, teamID, clean)
}

// MemberIDsForTeams returns the distinct user ids across the given teams (used to
// resolve alert recipients when a channel targets one or more teams).
func (s *Service) MemberIDsForTeams(ctx context.Context, teamIDs []string) ([]string, error) {
	return s.repo.MemberIDsForTeams(ctx, teamIDs)
}

// DefaultID returns the id of the "default" team (or the first team), creating a
// default team if none exist. Used to assign a team when the caller omits one.
func (s *Service) DefaultID(ctx context.Context) (string, error) {
	ts, err := s.repo.List(ctx)
	if err != nil {
		return "", err
	}
	for _, t := range ts {
		if t.Slug == "default" {
			return t.ID, nil
		}
	}
	if len(ts) > 0 {
		return ts[0].ID, nil
	}
	t, err := s.Create(ctx, "Default Team", "default")
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

// EnsureDefault creates a "Default Team" when no teams exist, so projects always
// have a team to belong to.
func (s *Service) EnsureDefault(ctx context.Context) error {
	n, err := s.repo.Count(ctx)
	if err != nil || n > 0 {
		return err
	}
	_, err = s.Create(ctx, "Default Team", "default")
	return err
}

func (s *Service) uniqueSlug(ctx context.Context, name string) (string, error) {
	base := slugify(name)
	if base == "" {
		base = "team"
	}
	candidate := base
	for i := 0; i < 5; i++ {
		taken, err := s.repo.SlugExists(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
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

func randSuffix(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}
