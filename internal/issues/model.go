package issues

import "time"

// Issue states.
const (
	StatusUnresolved = "unresolved"
	StatusResolved   = "resolved"
	StatusIgnored    = "ignored"
)

// Issue is a group of similar events.
type Issue struct {
	ID               string
	ProjectID        string
	ShortID          int64
	Type             string // calculated_type
	Value            string // calculated_value
	Culprit          string
	Level            string
	Status           string
	IsMuted          bool
	TimesSeen        int64
	StoredEventCount int64
	FirstSeen        time.Time
	LastSeen         time.Time
	FirstRelease     string
	LastRelease      string
}

// Title is the human-readable issue title ("Type: value").
func (i Issue) Title() string { return title(i.Type, i.Value) }

// ListFilter narrows + paginates an issue list.
type ListFilter struct {
	Status string // optional: unresolved | resolved | ignored
	Query  string // optional: free-text + key:value tag tokens (e.g. "undefined browser:chrome")
	Limit  int    // capped server-side
	Cursor string // opaque; empty for the first page
}
