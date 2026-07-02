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
	ScrubDefaults      bool     // apply built-in data scrubbers before storage
	ScrubFields        []string // extra sensitive field-name substrings
	ScrubRegexes       []string // extra value regexes to redact
	InboundFilters     string   // inbound-filter config as raw JSON ("{}" when unset)
	GroupingConfig     string   // server-side grouping config as raw JSON ("{}" when unset)
	CodeMapping        string   // code-mapping config as raw JSON ("{}" when unset)
	Highlights         string   // highlight field paths as raw JSON ("{}" when unset)
	CreatedAt          time.Time
	// PendingDeleteAt is when the project was scheduled for deletion (nil =
	// active). While set, the project is hidden and rejects ingest, pending a
	// background purge after the grace period.
	PendingDeleteAt *time.Time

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
