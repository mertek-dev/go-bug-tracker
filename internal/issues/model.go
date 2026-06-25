package issues

import "time"

// Issue states.
const (
	StatusUnresolved = "unresolved"
	StatusResolved   = "resolved"
	StatusIgnored    = "ignored"
)

// Issue priorities (settable; defaulted from log level at creation).
const (
	PriorityHigh   = "high"
	PriorityMedium = "medium"
	PriorityLow    = "low"
)

// ValidPriority reports whether p is a recognized priority.
func ValidPriority(p string) bool {
	return p == PriorityHigh || p == PriorityMedium || p == PriorityLow
}

// Issue is a group of similar events.
type Issue struct {
	ID               string
	ProjectID        string
	ShortID          int64
	Type             string // calculated_type
	Value            string // calculated_value
	Culprit          string
	Level            string
	Priority         string
	Platform         string
	Status           string
	IsMuted          bool
	AssigneeID       string // "" when unassigned
	TimesSeen        int64
	UsersSeen        int64 // distinct affected users
	StoredEventCount int64
	FirstSeen        time.Time
	LastSeen         time.Time
	FirstRelease     string
	LastRelease      string
}

// Title is the human-readable issue title ("Type: value").
func (i Issue) Title() string { return title(i.Type, i.Value) }

// TurningPoint is a milestone in an issue's lifecycle (first_seen, regressed,
// resolved, muted, unmuted) shown on the activity timeline.
type TurningPoint struct {
	Kind    string
	Release string
	At      time.Time
}

// Bucket is one hourly event-count slot, used to draw the volume sparkline.
type Bucket struct {
	TS    time.Time
	Count int64
}

// ListFilter narrows + paginates an issue list.
type ListFilter struct {
	Status             string // optional: unresolved | resolved | ignored
	Query              string // optional: free-text + key:value tag tokens (e.g. "undefined browser:chrome")
	RegressedInRelease string // optional: only issues that regressed in this release version
	Limit              int    // capped server-side
	Cursor             string // opaque; empty for the first page
}
