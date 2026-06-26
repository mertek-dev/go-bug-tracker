package sentry

import "encoding/json"

// CheckIn is a cron monitor check-in (Sentry's `check_in` envelope item). A job
// sends `in_progress` when it starts and `ok`/`error` when it finishes (reusing
// the same CheckInID), and may carry a MonitorConfig to upsert the schedule.
type CheckIn struct {
	CheckInID     string         `json:"check_in_id"`
	MonitorSlug   string         `json:"monitor_slug"`
	Status        string         `json:"status"` // in_progress | ok | error
	Duration      *float64       `json:"duration"` // seconds, optional
	Release       string         `json:"release"`
	Environment   string         `json:"environment"`
	MonitorConfig *MonitorConfig `json:"monitor_config"`
}

// MonitorConfig is the schedule definition a check-in may carry to create/update
// its monitor.
type MonitorConfig struct {
	Schedule      ScheduleConfig `json:"schedule"`
	CheckinMargin *int           `json:"checkin_margin"` // minutes
	MaxRuntime    *int           `json:"max_runtime"`    // minutes
	Timezone      string         `json:"timezone"`
}

// ScheduleConfig is either a crontab expression or a fixed interval. For
// crontab, Value holds the expression ("0 * * * *"). For interval, Value holds
// the count (a number) and Unit the unit ("minute"|"hour"|"day"|"week").
type ScheduleConfig struct {
	Type  string  `json:"type"` // "crontab" | "interval"
	Value FlexStr `json:"value"`
	Unit  string  `json:"unit"`
}

// ParseCheckIn decodes a check-in payload.
func ParseCheckIn(raw []byte) (*CheckIn, error) {
	var c CheckIn
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	return &c, nil
}
