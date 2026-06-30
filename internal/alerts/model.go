package alerts

import (
	"encoding/json"
	"time"
)

// Triggers — the alertable event types a rule can match.
const (
	TriggerNewIssue    = "new_issue"
	TriggerRegression  = "regression"
	TriggerUnmute      = "unmute"
	TriggerVolumeSpike = "volume_spike"
	TriggerMonitorFail = "monitor_fail"
)

// Channel types.
const (
	ChannelEmail   = "email"
	ChannelWebhook = "webhook"
	ChannelSlack   = "slack"
)

// Delivery statuses.
const (
	StatusPending = "pending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
)

func validTrigger(t string) bool {
	switch t {
	case TriggerNewIssue, TriggerRegression, TriggerUnmute, TriggerVolumeSpike, TriggerMonitorFail:
		return true
	}
	return false
}

func validChannelType(t string) bool {
	return t == ChannelEmail || t == ChannelWebhook || t == ChannelSlack
}

// Channel is a reusable delivery target.
type Channel struct {
	ID        string
	ProjectID string
	Type      string
	Name      string
	Config    json.RawMessage
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Rule matches events and fans out to channels.
type Rule struct {
	ID               string
	ProjectID        string
	Name             string
	Trigger          string
	Enabled          bool
	Environment      string // "" = any
	MinLevel         string // "" = any
	ThresholdCount   int    // volume_spike
	ThresholdWindow  int    // volume_spike, minutes
	RateLimitMinutes int
	ChannelIDs       []string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Delivery is one row of the delivery log.
type Delivery struct {
	ID          string
	ProjectID   string
	RuleID      string
	ChannelID   string
	ChannelType string
	Trigger     string
	DedupKey    string
	Target      string
	Subject     string
	Status      string
	Attempts    int
	Error       string
	CreatedAt   time.Time
	DeliveredAt *time.Time
}

// Config payloads (stored as the channel's JSON config).

// EmailConfig targets email notifications. The final recipient set is the union
// of: explicit Recipients, all members when Members is set, the members named in
// UserIDs, and the members of the teams in TeamIDs. When nothing is configured it
// falls back to all members (preserves the default "Members (email)" channel).
type EmailConfig struct {
	Recipients []string `json:"recipients,omitempty"`
	Members    bool     `json:"members,omitempty"`
	UserIDs    []string `json:"user_ids,omitempty"`
	TeamIDs    []string `json:"team_ids,omitempty"`
}

// WebhookConfig: POST to URL. Format "sentry" emits a Sentry-compatible payload;
// anything else emits the generic payload. Secret signs the body (HMAC-SHA256).
type WebhookConfig struct {
	URL    string `json:"url"`
	Format string `json:"format,omitempty"` // generic | sentry
	Secret string `json:"secret,omitempty"`
}

// SlackConfig: an OAuth-installed workspace + target channel (Phase 11 Stage 2).
type SlackConfig struct {
	AccessToken string `json:"access_token,omitempty"`
	TeamID      string `json:"team_id,omitempty"`
	TeamName    string `json:"team_name,omitempty"`
	ChannelID   string `json:"channel_id,omitempty"`
	ChannelName string `json:"channel_name,omitempty"`
}

func unmarshalConfig(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}

// severityRank orders levels so min_level can mean "this severity or higher".
func severityRank(level string) int {
	switch level {
	case "debug":
		return 0
	case "info":
		return 1
	case "warning":
		return 2
	case "error":
		return 3
	case "fatal":
		return 4
	default:
		return 3 // unknown ≈ error
	}
}
