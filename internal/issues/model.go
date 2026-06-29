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

// SeriesPoint is one time bucket of the per-issue events + distinct-users chart.
type SeriesPoint struct {
	StartMS int64
	Events  int64
	Users   int64
}

// TagKey is the value distribution of one tag key across an issue's events.
type TagKey struct {
	Key    string     // e.g. "browser"
	Total  int64      // sum of times_seen across this key's values
	Unique int        // distinct values seen
	Values []TagValue // top values, highest count first
}

// TagValue is one value of a tag key with its share of the issue's events.
type TagValue struct {
	Value string
	Count int64
	Pct   float64 // count / key total * 100
}

// Sort options for the issue list.
const (
	SortLastSeen  = "last_seen"
	SortFirstSeen = "first_seen" // "Age"
	SortEvents    = "events"     // total times_seen
	SortUsers     = "users"      // distinct users_seen
	SortTrend     = "trend"      // events within the window
	SortPriority  = "priority"   // high → medium → low, then recency
)

// ListFilter narrows + paginates an issue list.
type ListFilter struct {
	Status             string // optional: unresolved | resolved | ignored
	Query              string // optional: free-text + key:value tag tokens (e.g. "undefined browser:chrome")
	Environment        string // optional: filter by the environment tag
	Priority           string // optional: high | medium | low
	MinUsers           int64  // optional: only issues affecting >= this many distinct users
	RegressedInRelease string // optional: only issues that regressed in this release version
	SinceMS            int64  // optional date range: only issues with last_seen >= this (0 = all time)
	UntilMS            int64  // optional date range: only issues with last_seen <= this (0 = now/open-ended)
	TrendWindowMS      int64  // window start for the "trend" sort's event count (set by the service)
	Sort               string // last_seen | first_seen | events | users | trend (default last_seen)
	Limit              int    // capped server-side
	Cursor             string // opaque offset cursor; empty for the first page
}
