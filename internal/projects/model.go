package projects

import "time"

// Project is a destination for events from one application/service.
type Project struct {
	ID                 string
	ProjectNumber      int64  // numeric id used in the DSN path
	TeamID             string // owning team (empty if unassigned)
	Slug               string
	Name               string
	Platform           string
	RetentionMaxEvents int
	PerfRetentionDays  int
	IssueCount         int64
	StoredEventCount   int64
	DigestedEventCount int64
	AlertOnNewIssue    bool
	AlertOnRegression  bool
	CreatedAt          time.Time

	Keys []ProjectKey // populated on detail reads
}

// ProjectKey is a public DSN key (Sentry "sentry_key") for a project. A project
// may have several for rotation.
type ProjectKey struct {
	ID        string
	ProjectID string
	SentryKey string
	Label     string
	IsActive  bool
	CreatedAt time.Time
}
