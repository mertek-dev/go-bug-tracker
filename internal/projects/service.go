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

// ErrInvalidName is returned when a project name is empty.
var ErrInvalidName = errors.New("project name must not be empty")

// Service is the projects application service.
type Service struct {
	repo               Repository
	baseURL            string
	retentionMaxEvents int
	perfRetentionDays  int
	now                func() time.Time
}

// Config carries defaults applied to new projects.
type Config struct {
	BaseURL            string
	RetentionMaxEvents int
	PerfRetentionDays  int
}

func NewService(repo Repository, cfg Config) *Service {
	return &Service{
		repo:               repo,
		baseURL:            strings.TrimRight(cfg.BaseURL, "/"),
		retentionMaxEvents: cfg.RetentionMaxEvents,
		perfRetentionDays:  cfg.PerfRetentionDays,
		now:                time.Now,
	}
}

// Create makes a new project with a unique slug and one default DSN key.
func (s *Service) Create(ctx context.Context, name, platform string) (*Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	slug, err := s.uniqueSlug(ctx, name)
	if err != nil {
		return nil, err
	}
	now := s.now()
	p := &Project{
		ID:                 ids.New(),
		Slug:               slug,
		Name:               name,
		Platform:           strings.TrimSpace(platform),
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

// List returns all projects (without keys).
func (s *Service) List(ctx context.Context) ([]Project, error) { return s.repo.List(ctx) }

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
