package monitors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

// encodeHeaders serializes a header map to a compact JSON object, dropping
// blank keys. Returns "" when empty.
func encodeHeaders(h map[string]string) string {
	clean := map[string]string{}
	for k, v := range h {
		if k = strings.TrimSpace(k); k != "" {
			clean[k] = v
		}
	}
	if len(clean) == 0 {
		return ""
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return ""
	}
	return string(b)
}

// ErrInvalid signals a bad monitor definition (caller maps to 422).
var ErrInvalid = errors.New("invalid monitor")

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// CreateInput defines a new monitor (primarily uptime; cron monitors are usually
// auto-created by check-ins).
type CreateInput struct {
	Type            string
	Name            string
	Slug            string
	Enabled         *bool
	URL             string
	Method          string
	IntervalSeconds int
	TimeoutMS       int
	ExpectedStatus  int
	Headers         map[string]string
	AuthType        string // '' | basic | bearer
	AuthUsername    string
	AuthSecret      string
	// cron (when creating a cron monitor manually)
	ScheduleType  string
	Schedule      string
	ScheduleUnit  string
	CheckinMargin int
	MaxRuntime    int
	Timezone      string
}

// CreateMonitor inserts a new monitor.
func (s *Store) CreateMonitor(ctx context.Context, projectID string, in CreateInput) (*Monitor, error) {
	now := time.Now().UnixMilli()
	m := Monitor{
		ID: ids.New(), ProjectID: projectID, Name: strings.TrimSpace(in.Name), Type: in.Type,
		Status: StatusUnknown, Enabled: in.Enabled == nil || *in.Enabled,
		Method: strings.ToUpper(in.Method), IntervalSeconds: in.IntervalSeconds,
		TimeoutMS: in.TimeoutMS, ExpectedStatus: in.ExpectedStatus,
		ScheduleType: in.ScheduleType, Schedule: in.Schedule, ScheduleUnit: in.ScheduleUnit,
		CheckinMargin: in.CheckinMargin, MaxRuntime: in.MaxRuntime, Timezone: in.Timezone,
		CreatedAt: now, UpdatedAt: now,
	}
	if m.Type != TypeUptime && m.Type != TypeCron {
		return nil, fmt.Errorf("%w: type must be cron or uptime", ErrInvalid)
	}
	if m.Timezone == "" {
		m.Timezone = "UTC"
	}
	if m.Type == TypeUptime {
		if err := validateUptimeURL(in.URL); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		m.URL = in.URL
		if m.Method == "" {
			m.Method = "GET"
		}
		if m.IntervalSeconds <= 0 {
			m.IntervalSeconds = 60
		}
		if m.IntervalSeconds < 30 {
			m.IntervalSeconds = 30 // floor to avoid hammering
		}
		if m.TimeoutMS <= 0 {
			m.TimeoutMS = 10000
		}
		m.Headers = encodeHeaders(in.Headers)
		if in.AuthType == "basic" || in.AuthType == "bearer" {
			m.AuthType = in.AuthType
			m.AuthUsername = in.AuthUsername
			m.AuthSecret = in.AuthSecret
		}
	} else {
		if _, err := ParseSchedule(m.ScheduleType, m.Schedule, m.ScheduleUnit, m.Timezone); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	if m.Name == "" {
		m.Name = m.URL
	}
	slug, err := s.uniqueSlug(ctx, projectID, in.Slug, m.Name)
	if err != nil {
		return nil, err
	}
	m.Slug = slug

	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO monitors (id, project_id, slug, name, type, status, enabled,
			schedule_type, schedule, schedule_unit, checkin_margin, max_runtime, timezone,
			url, method, interval_seconds, timeout_ms, expected_status, headers, auth_type, auth_username, auth_secret,
			created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ProjectID, m.Slug, m.Name, m.Type, m.Status, m.Enabled,
		m.ScheduleType, m.Schedule, m.ScheduleUnit, m.CheckinMargin, m.MaxRuntime, m.Timezone,
		m.URL, m.Method, m.IntervalSeconds, m.TimeoutMS, m.ExpectedStatus,
		m.Headers, m.AuthType, m.AuthUsername, m.AuthSecret, m.CreatedAt, m.UpdatedAt); err != nil {
		return nil, err
	}
	return &m, nil
}

// Patch holds optional monitor edits; nil fields are left unchanged.
type Patch struct {
	Name            *string
	Enabled         *bool
	URL             *string
	Method          *string
	IntervalSeconds *int
	TimeoutMS       *int
	ExpectedStatus  *int
	Headers         *map[string]string
	AuthType        *string
	AuthUsername    *string
	AuthSecret      *string // omit (nil) to keep the stored secret unchanged
	ScheduleType    *string
	Schedule        *string
	ScheduleUnit    *string
	CheckinMargin   *int
	MaxRuntime      *int
	Timezone        *string
}

// UpdateMonitor applies a partial edit and returns the updated monitor.
func (s *Store) UpdateMonitor(ctx context.Context, projectID, monitorID string, p Patch) (*Monitor, error) {
	m, err := s.GetMonitor(ctx, projectID, monitorID)
	if err != nil {
		return nil, err
	}
	if p.Name != nil {
		m.Name = strings.TrimSpace(*p.Name)
	}
	if p.Enabled != nil {
		m.Enabled = *p.Enabled
	}
	if p.URL != nil {
		if err := validateUptimeURL(*p.URL); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		m.URL = *p.URL
	}
	if p.Method != nil {
		m.Method = strings.ToUpper(*p.Method)
	}
	if p.IntervalSeconds != nil && *p.IntervalSeconds >= 30 {
		m.IntervalSeconds = *p.IntervalSeconds
	}
	if p.TimeoutMS != nil && *p.TimeoutMS > 0 {
		m.TimeoutMS = *p.TimeoutMS
	}
	if p.ExpectedStatus != nil {
		m.ExpectedStatus = *p.ExpectedStatus
	}
	if p.Headers != nil {
		m.Headers = encodeHeaders(*p.Headers)
	}
	if p.AuthType != nil {
		m.AuthType = *p.AuthType
		if m.AuthType == "" {
			m.AuthUsername = ""
			m.AuthSecret = ""
		}
	}
	if p.AuthUsername != nil {
		m.AuthUsername = *p.AuthUsername
	}
	if p.AuthSecret != nil {
		m.AuthSecret = *p.AuthSecret
	}
	if p.ScheduleType != nil {
		m.ScheduleType = *p.ScheduleType
	}
	if p.Schedule != nil {
		m.Schedule = *p.Schedule
	}
	if p.ScheduleUnit != nil {
		m.ScheduleUnit = *p.ScheduleUnit
	}
	if p.CheckinMargin != nil {
		m.CheckinMargin = *p.CheckinMargin
	}
	if p.MaxRuntime != nil {
		m.MaxRuntime = *p.MaxRuntime
	}
	if p.Timezone != nil && *p.Timezone != "" {
		m.Timezone = *p.Timezone
	}
	if m.Type == TypeCron && m.ScheduleType != "" {
		if _, err := ParseSchedule(m.ScheduleType, m.Schedule, m.ScheduleUnit, m.Timezone); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	m.UpdatedAt = time.Now().UnixMilli()
	if _, err := s.db.ExecContext(ctx,
		`UPDATE monitors SET name = ?, enabled = ?, url = ?, method = ?, interval_seconds = ?,
			timeout_ms = ?, expected_status = ?, headers = ?, auth_type = ?, auth_username = ?, auth_secret = ?,
			schedule_type = ?, schedule = ?, schedule_unit = ?,
			checkin_margin = ?, max_runtime = ?, timezone = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
		m.Name, m.Enabled, m.URL, m.Method, m.IntervalSeconds, m.TimeoutMS, m.ExpectedStatus,
		m.Headers, m.AuthType, m.AuthUsername, m.AuthSecret,
		m.ScheduleType, m.Schedule, m.ScheduleUnit, m.CheckinMargin, m.MaxRuntime, m.Timezone,
		m.UpdatedAt, m.ID, projectID); err != nil {
		return nil, err
	}
	return m, nil
}

// DeleteMonitor removes a monitor (and its history, via FK cascade).
func (s *Store) DeleteMonitor(ctx context.Context, projectID, monitorID string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM monitors WHERE id = ? AND project_id = ?`, monitorID, projectID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) uniqueSlug(ctx context.Context, projectID, want, name string) (string, error) {
	base := slugify(want)
	if base == "" {
		base = slugify(name)
	}
	if base == "" {
		base = "monitor"
	}
	slug := base
	for i := 0; i < 6; i++ {
		var exists int
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM monitors WHERE project_id = ? AND slug = ?`, projectID, slug).Scan(&exists); err != nil {
			return "", err
		}
		if exists == 0 {
			return slug, nil
		}
		slug = base + "-" + strings.ToLower(ids.New()[:4])
	}
	return "", fmt.Errorf("could not allocate a unique slug")
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}

func validateUptimeURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("url is required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("url must be http or https")
	}
	if u.Hostname() == "" {
		return errors.New("url must have a host")
	}
	return nil
}
