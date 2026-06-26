package http

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/monitors"
)

type monitorView struct {
	ID              string            `json:"id"`
	Slug            string            `json:"slug"`
	Name            string            `json:"name"`
	Type            string            `json:"type"`
	Status          string            `json:"status"`
	Enabled         bool              `json:"enabled"`
	ScheduleType    string            `json:"schedule_type,omitempty"`
	Schedule        string            `json:"schedule,omitempty"`
	ScheduleUnit    string            `json:"schedule_unit,omitempty"`
	CheckinMargin   int               `json:"checkin_margin"`
	MaxRuntime      int               `json:"max_runtime"`
	Timezone        string            `json:"timezone,omitempty"`
	URL             string            `json:"url,omitempty"`
	Method          string            `json:"method,omitempty"`
	IntervalSeconds int               `json:"interval_seconds"`
	TimeoutMS       int               `json:"timeout_ms"`
	ExpectedStatus  int               `json:"expected_status"`
	Headers         map[string]string `json:"headers,omitempty"`
	AuthType        string            `json:"auth_type,omitempty"`
	AuthUsername    string            `json:"auth_username,omitempty"`
	HasAuthSecret   bool              `json:"has_auth_secret"`
	LastCheckAt     string            `json:"last_check_at,omitempty"`
	NextExpectedAt  string            `json:"next_expected_at,omitempty"`
	LastDurationMS  int64             `json:"last_duration_ms"`
	CreatedAt       string            `json:"created_at"`
}

func ms(v int64) string {
	if v <= 0 {
		return ""
	}
	return time.UnixMilli(v).UTC().Format(time.RFC3339)
}

func toMonitorView(m monitors.Monitor) monitorView {
	var headers map[string]string
	if m.Headers != "" {
		_ = json.Unmarshal([]byte(m.Headers), &headers)
	}
	return monitorView{
		ID: m.ID, Slug: m.Slug, Name: m.Name, Type: m.Type, Status: m.Status, Enabled: m.Enabled,
		ScheduleType: m.ScheduleType, Schedule: m.Schedule, ScheduleUnit: m.ScheduleUnit,
		CheckinMargin: m.CheckinMargin, MaxRuntime: m.MaxRuntime, Timezone: m.Timezone,
		URL: m.URL, Method: m.Method, IntervalSeconds: m.IntervalSeconds, TimeoutMS: m.TimeoutMS,
		ExpectedStatus: m.ExpectedStatus, Headers: headers,
		AuthType: m.AuthType, AuthUsername: m.AuthUsername, HasAuthSecret: m.AuthSecret != "",
		LastCheckAt: ms(m.LastCheckAt), NextExpectedAt: ms(m.NextExpectedAt),
		LastDurationMS: int64(m.LastDurationMS), CreatedAt: ms(m.CreatedAt),
	}
}

func (s *Server) handleListMonitors(c *fiber.Ctx) error {
	list, err := s.monitors.ListMonitors(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	out := make([]monitorView, 0, len(list))
	for _, m := range list {
		out = append(out, toMonitorView(m))
	}
	return ok(c, out)
}

type dayStatusView struct {
	Date      string  `json:"date"`
	Status    string  `json:"status"`
	UptimePct float64 `json:"uptime_pct"`
	Total     int     `json:"total"`
}

type uptimeDailyView struct {
	UptimePct float64         `json:"uptime_pct"`
	Buckets   []dayStatusView `json:"buckets"`
}

// handleMonitorsUptime returns per-day status buckets (status-page bars) for
// every monitor in the project, keyed by monitor id.
func (s *Server) handleMonitorsUptime(c *fiber.Ctx) error {
	days, _ := strconv.Atoi(c.Query("days"))
	list, err := s.monitors.ListMonitors(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	now := time.Now()
	out := make(map[string]uptimeDailyView, len(list))
	for _, m := range list {
		buckets, pct, err := s.monitors.UptimeDaily(c.UserContext(), m, days, now)
		if err != nil {
			return err
		}
		bs := make([]dayStatusView, 0, len(buckets))
		for _, b := range buckets {
			bs = append(bs, dayStatusView{Date: b.Date, Status: b.Status, UptimePct: b.UptimePct, Total: b.Total})
		}
		out[m.ID] = uptimeDailyView{UptimePct: pct, Buckets: bs}
	}
	return ok(c, out)
}

// handleMonitorEvents streams monitor status changes for a project over SSE.
func (s *Server) handleMonitorEvents(c *fiber.Ctx) error {
	if s.monitorHub == nil {
		return apiErr(fiber.StatusServiceUnavailable, "unavailable", "events not configured")
	}
	ch, cancel := s.monitorHub.Subscribe(c.Params("id"))
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer cancel()
		if _, err := w.WriteString(": connected\n\n"); err != nil {
			return
		}
		if err := w.Flush(); err != nil {
			return
		}
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case msg, ok := <-ch:
				if !ok {
					return
				}
				if _, err := fmt.Fprintf(w, "data: %s\n\n", msg); err != nil {
					return
				}
				if err := w.Flush(); err != nil {
					return
				}
			case <-ticker.C:
				if _, err := w.WriteString(": ping\n\n"); err != nil {
					return
				}
				if err := w.Flush(); err != nil {
					return
				}
			}
		}
	})
	return nil
}

func (s *Server) handleGetMonitor(c *fiber.Ctx) error {
	m, err := s.monitors.GetMonitor(c.UserContext(), c.Params("id"), c.Params("monitorId"))
	if err != nil {
		return mapMonitorError(err)
	}
	return ok(c, toMonitorView(*m))
}

// handleTestMonitor performs a one-off SSRF-guarded poll of a URL (without
// creating a monitor), so the create dialog can verify an endpoint before save.
func (s *Server) handleTestMonitor(c *fiber.Ctx) error {
	var body struct {
		URL            string            `json:"url"`
		Method         string            `json:"method"`
		TimeoutMS      int               `json:"timeout_ms"`
		ExpectedStatus int               `json:"expected_status"`
		Headers        map[string]string `json:"headers"`
		AuthType       string            `json:"auth_type"`
		AuthUsername   string            `json:"auth_username"`
		AuthSecret     string            `json:"auth_secret"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	if s.monitorPoller == nil {
		return apiErr(fiber.StatusServiceUnavailable, "unavailable", "poller not configured")
	}
	headers := ""
	if len(body.Headers) > 0 {
		if b, err := json.Marshal(body.Headers); err == nil {
			headers = string(b)
		}
	}
	r := s.monitorPoller.Poll(c.UserContext(), monitors.Monitor{
		URL: body.URL, Method: body.Method, TimeoutMS: body.TimeoutMS,
		ExpectedStatus: body.ExpectedStatus, Headers: headers,
		AuthType: body.AuthType, AuthUsername: body.AuthUsername, AuthSecret: body.AuthSecret,
	})
	return ok(c, uptimeResultView{
		Status: r.Status, StatusCode: r.StatusCode, LatencyMS: r.LatencyMS, Error: r.Err,
	})
}

func (s *Server) handleCreateMonitor(c *fiber.Ctx) error {
	var body struct {
		Type            string            `json:"type"`
		Name            string            `json:"name"`
		Slug            string            `json:"slug"`
		Enabled         *bool             `json:"enabled"`
		URL             string            `json:"url"`
		Method          string            `json:"method"`
		IntervalSeconds int               `json:"interval_seconds"`
		TimeoutMS       int               `json:"timeout_ms"`
		ExpectedStatus  int               `json:"expected_status"`
		Headers         map[string]string `json:"headers"`
		AuthType        string            `json:"auth_type"`
		AuthUsername    string            `json:"auth_username"`
		AuthSecret      string            `json:"auth_secret"`
		ScheduleType    string            `json:"schedule_type"`
		Schedule        string            `json:"schedule"`
		ScheduleUnit    string            `json:"schedule_unit"`
		CheckinMargin   int               `json:"checkin_margin"`
		MaxRuntime      int               `json:"max_runtime"`
		Timezone        string            `json:"timezone"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	if body.Type == "" {
		body.Type = monitors.TypeUptime
	}
	m, err := s.monitors.CreateMonitor(c.UserContext(), c.Params("id"), monitors.CreateInput{
		Type: body.Type, Name: body.Name, Slug: body.Slug, Enabled: body.Enabled,
		URL: body.URL, Method: body.Method, IntervalSeconds: body.IntervalSeconds,
		TimeoutMS: body.TimeoutMS, ExpectedStatus: body.ExpectedStatus,
		Headers: body.Headers, AuthType: body.AuthType, AuthUsername: body.AuthUsername,
		AuthSecret:   body.AuthSecret,
		ScheduleType: body.ScheduleType, Schedule: body.Schedule, ScheduleUnit: body.ScheduleUnit,
		CheckinMargin: body.CheckinMargin, MaxRuntime: body.MaxRuntime, Timezone: body.Timezone,
	})
	if err != nil {
		return mapMonitorError(err)
	}
	s.recordAudit(c, "monitor.create", "monitor", m.ID, m.Name)
	return ok(c, toMonitorView(*m))
}

func (s *Server) handleUpdateMonitor(c *fiber.Ctx) error {
	var body struct {
		Name            *string            `json:"name"`
		Enabled         *bool              `json:"enabled"`
		URL             *string            `json:"url"`
		Method          *string            `json:"method"`
		IntervalSeconds *int               `json:"interval_seconds"`
		TimeoutMS       *int               `json:"timeout_ms"`
		ExpectedStatus  *int               `json:"expected_status"`
		Headers         *map[string]string `json:"headers"`
		AuthType        *string            `json:"auth_type"`
		AuthUsername    *string            `json:"auth_username"`
		AuthSecret      *string            `json:"auth_secret"`
		ScheduleType    *string            `json:"schedule_type"`
		Schedule        *string            `json:"schedule"`
		ScheduleUnit    *string            `json:"schedule_unit"`
		CheckinMargin   *int               `json:"checkin_margin"`
		MaxRuntime      *int               `json:"max_runtime"`
		Timezone        *string            `json:"timezone"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	m, err := s.monitors.UpdateMonitor(c.UserContext(), c.Params("id"), c.Params("monitorId"), monitors.Patch{
		Name: body.Name, Enabled: body.Enabled, URL: body.URL, Method: body.Method,
		IntervalSeconds: body.IntervalSeconds, TimeoutMS: body.TimeoutMS, ExpectedStatus: body.ExpectedStatus,
		Headers: body.Headers, AuthType: body.AuthType, AuthUsername: body.AuthUsername, AuthSecret: body.AuthSecret,
		ScheduleType: body.ScheduleType, Schedule: body.Schedule, ScheduleUnit: body.ScheduleUnit,
		CheckinMargin: body.CheckinMargin, MaxRuntime: body.MaxRuntime, Timezone: body.Timezone,
	})
	if err != nil {
		return mapMonitorError(err)
	}
	return ok(c, toMonitorView(*m))
}

func (s *Server) handleDeleteMonitor(c *fiber.Ctx) error {
	if err := s.monitors.DeleteMonitor(c.UserContext(), c.Params("id"), c.Params("monitorId")); err != nil {
		return mapMonitorError(err)
	}
	s.recordAudit(c, "monitor.delete", "monitor", c.Params("monitorId"), "")
	return c.SendStatus(fiber.StatusNoContent)
}

type checkInView struct {
	ID          string  `json:"id"`
	CheckInID   string  `json:"check_in_id,omitempty"`
	Status      string  `json:"status"`
	DurationMS  float64 `json:"duration_ms"`
	Environment string  `json:"environment,omitempty"`
	ExpectedAt  string  `json:"expected_at,omitempty"`
	CreatedAt   string  `json:"created_at"`
}

func (s *Server) handleListCheckIns(c *fiber.Ctx) error {
	if _, err := s.monitors.GetMonitor(c.UserContext(), c.Params("id"), c.Params("monitorId")); err != nil {
		return mapMonitorError(err)
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	list, err := s.monitors.ListCheckIns(c.UserContext(), c.Params("monitorId"), limit)
	if err != nil {
		return err
	}
	out := make([]checkInView, 0, len(list))
	for _, ci := range list {
		out = append(out, checkInView{
			ID: ci.ID, CheckInID: ci.CheckInID, Status: ci.Status, DurationMS: ci.DurationMS,
			Environment: ci.Environment, ExpectedAt: ms(ci.ExpectedAt), CreatedAt: ms(ci.CreatedAt),
		})
	}
	return ok(c, out)
}

type uptimeResultView struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	StatusCode int    `json:"status_code"`
	LatencyMS  int    `json:"latency_ms"`
	Error      string `json:"error,omitempty"`
	CheckedAt  string `json:"checked_at"`
}

func (s *Server) handleListUptimeResults(c *fiber.Ctx) error {
	if _, err := s.monitors.GetMonitor(c.UserContext(), c.Params("id"), c.Params("monitorId")); err != nil {
		return mapMonitorError(err)
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	list, err := s.monitors.ListUptimeResults(c.UserContext(), c.Params("monitorId"), limit)
	if err != nil {
		return err
	}
	out := make([]uptimeResultView, 0, len(list))
	for _, r := range list {
		out = append(out, uptimeResultView{
			ID: r.ID, Status: r.Status, StatusCode: r.StatusCode, LatencyMS: r.LatencyMS,
			Error: r.Error, CheckedAt: ms(r.CheckedAt),
		})
	}
	return ok(c, out)
}

func mapMonitorError(err error) error {
	switch {
	case errors.Is(err, monitors.ErrNotFound):
		return apiErr(fiber.StatusNotFound, "monitor_not_found", "monitor not found")
	case errors.Is(err, monitors.ErrInvalid):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_monitor", err.Error())
	}
	return err
}
