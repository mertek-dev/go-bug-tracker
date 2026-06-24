package events

import "time"

// Event is a single stored occurrence (read view). Data holds the raw Sentry
// event JSON so the UI can render the stacktrace, breadcrumbs, tags, contexts…
type Event struct {
	ID          string
	EventID     string
	IssueID     string
	ProjectID   string
	Timestamp   time.Time
	ReceivedAt  time.Time
	Level       string
	Platform    string
	Environment string
	Release     string
	Dist        string
	Transaction string
	ServerName  string
	Logger      string
	SDKName     string
	SDKVersion  string
	Type        string // calculated_type
	Value       string // calculated_value
	Data        string // raw event JSON
}
