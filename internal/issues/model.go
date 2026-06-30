package issues

import "time"

// Issue states.
const (
	StatusUnresolved = "unresolved"
	StatusResolved   = "resolved"
	StatusIgnored    = "ignored" // "archived" in the UI
)

// Substatus refines a status (Sentry triage model). Unresolved issues are
// new → ongoing, or regressed/escalating when reactivated. Archived (ignored)
// issues carry the condition under which they auto-reopen.
const (
	SubstatusNew        = "new"        // brand-new, not yet triaged or aged out
	SubstatusOngoing    = "ongoing"    // triaged / matured / manually reviewed
	SubstatusRegressed  = "regressed"  // a resolved issue reopened by a fresh event
	SubstatusEscalating = "escalating" // an archived issue reactivated by its reopen condition

	SubstatusArchivedUntilEscalating   = "archived_until_escalating"    // reopen when volume escalates
	SubstatusArchivedUntilConditionMet = "archived_until_condition_met" // reopen after N events or a time
	SubstatusArchivedForever           = "archived_forever"             // never auto-reopen
)

// EscalationFloor is the minimum hourly event count that counts as escalation,
// used when an archived-until-escalating issue has no forecast threshold.
const EscalationFloor = 10

// IsArchiveSubstatus reports whether s is one of the archived (ignored) substatuses.
func IsArchiveSubstatus(s string) bool {
	return s == SubstatusArchivedUntilEscalating ||
		s == SubstatusArchivedUntilConditionMet ||
		s == SubstatusArchivedForever
}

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

// Auto-derive thresholds (events over the trailing window / distinct users).
// Tuned for a self-hosted tracker; deliberately conservative so a busy issue
// rises to high and a quiet one settles to low.
const (
	priorityHighEvents   = 500
	priorityHighUsers    = 50
	priorityMediumEvents = 50
	priorityMediumUsers  = 5
)

// DerivePriority computes an issue's priority from its recent volume, distinct
// affected users, log level and substatus. Escalating/regressed issues are
// always high; otherwise volume/users drive the tier, floored by level (fatal
// never below high, error never below medium). Pure + deterministic for tests.
func DerivePriority(level string, events, users int64, substatus string) string {
	if substatus == SubstatusEscalating || substatus == SubstatusRegressed {
		return PriorityHigh
	}
	p := PriorityLow
	switch {
	case events >= priorityHighEvents || users >= priorityHighUsers:
		p = PriorityHigh
	case events >= priorityMediumEvents || users >= priorityMediumUsers:
		p = PriorityMedium
	}
	// Level floor: fatal is at least high, error at least medium.
	switch level {
	case "fatal":
		p = PriorityHigh
	case "error":
		if p == PriorityLow {
			p = PriorityMedium
		}
	}
	return p
}

// Issue is a group of similar events.
type Issue struct {
	ID                string
	ProjectID         string
	ShortID           int64
	Type              string // calculated_type
	Value             string // calculated_value
	Culprit           string
	Level             string
	Priority          string
	Platform          string
	Status            string
	Substatus         string // new|ongoing|regressed|escalating | archived_until_* | "" (resolved)
	ArchiveUntilCount int64  // archived_until_condition_met: times_seen target (0 = none)
	IsMuted           bool
	AssigneeID        string // "" when unassigned
	TimesSeen         int64
	UsersSeen         int64 // distinct affected users
	StoredEventCount  int64
	FirstSeen         time.Time
	LastSeen          time.Time
	FirstRelease      string
	LastRelease       string
	ResolvedInRelease string // resolve-in-next-release: the release resolved as-of ("" otherwise)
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
	Substatus          string // optional: new | ongoing | regressed | escalating | archived_*
	Query              string // optional: free-text + key:value tag tokens (e.g. "undefined browser:chrome")
	AssignedTo         string // optional: only issues assigned to this user id (from assigned:<user>)
	AssignedNot        string // optional: exclude issues assigned to this user id (from !assigned:<user>)
	Unassigned         bool   // optional: only unassigned issues (from assigned:none / is:unassigned)
	AssignedAny        bool   // optional: only assigned issues (from is:assigned)
	Environment        string // optional: filter by the environment tag
	Priority           string // optional: high | medium | low
	MinUsers           int64  // optional: only issues affecting >= this many distinct users
	RegressedInRelease string // optional: only issues that regressed in this release version
	SinceMS            int64  // optional date range: only issues with last_seen >= this (0 = all time)
	UntilMS            int64  // optional date range: only issues with last_seen <= this (0 = now/open-ended)
	TrendWindowMS      int64  // window start for the "trend" sort's event count (set by the service)
	NowMS              int64  // "now" anchor for relative date predicates (set by the service)
	Sort               string // last_seen | first_seen | events | users | trend (default last_seen)
	Limit              int    // capped server-side
	Cursor             string // opaque offset cursor; empty for the first page
}
