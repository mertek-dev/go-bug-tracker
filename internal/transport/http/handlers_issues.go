package http

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/events"
	"go-bug-tracker/internal/issues"
)

type issueView struct {
	ID           string `json:"id"`
	ShortID      int64  `json:"short_id"`
	Title        string `json:"title"`
	Type         string `json:"type"`
	Value        string `json:"value"`
	Culprit      string `json:"culprit"`
	Level        string `json:"level"`
	Status       string `json:"status"`
	IsMuted      bool   `json:"is_muted"`
	AssigneeID   string `json:"assignee_id,omitempty"`
	TimesSeen    int64  `json:"times_seen"`
	FirstSeen    string `json:"first_seen"`
	LastSeen     string `json:"last_seen"`
	FirstRelease string `json:"first_release,omitempty"`
	LastRelease  string `json:"last_release,omitempty"`
}

func toIssueView(i issues.Issue) issueView {
	return issueView{
		ID: i.ID, ShortID: i.ShortID, Title: i.Title(), Type: i.Type, Value: i.Value,
		Culprit: i.Culprit, Level: i.Level, Status: i.Status, IsMuted: i.IsMuted,
		AssigneeID: i.AssigneeID, TimesSeen: i.TimesSeen,
		FirstSeen: i.FirstSeen.UTC().Format(time.RFC3339), LastSeen: i.LastSeen.UTC().Format(time.RFC3339),
		FirstRelease: i.FirstRelease, LastRelease: i.LastRelease,
	}
}

func (s *Server) handleListIssues(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit"))
	list, next, err := s.issues.List(c.UserContext(), c.Params("id"), issues.ListFilter{
		Status: c.Query("status"),
		Query:  c.Query("query"),
		Limit:  limit,
		Cursor: c.Query("cursor"),
	})
	if err != nil {
		return err
	}
	views := make([]issueView, 0, len(list))
	for _, i := range list {
		views = append(views, toIssueView(i))
	}
	var nextCursor any
	if next != "" {
		nextCursor = next
	}
	return c.JSON(fiber.Map{
		"data": views,
		"meta": fiber.Map{"page": fiber.Map{"next": nextCursor}},
	})
}

func (s *Server) handleGetIssue(c *fiber.Ctx) error {
	i, err := s.issues.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, issues.ErrIssueNotFound) {
			return apiErr(fiber.StatusNotFound, "issue_not_found", "issue not found")
		}
		return err
	}
	return ok(c, toIssueView(*i))
}

type eventView struct {
	ID          string          `json:"id"`
	EventID     string          `json:"event_id"`
	IssueID     string          `json:"issue_id"`
	Timestamp   string          `json:"timestamp"`
	Level       string          `json:"level"`
	Platform    string          `json:"platform"`
	Environment string          `json:"environment,omitempty"`
	Release     string          `json:"release,omitempty"`
	Data        json.RawMessage `json:"data"`
}

func toEventView(e *events.Event) eventView {
	data := json.RawMessage(e.Data)
	if len(data) == 0 {
		data = json.RawMessage("null")
	}
	return eventView{
		ID: e.ID, EventID: e.EventID, IssueID: e.IssueID,
		Timestamp: e.Timestamp.UTC().Format(time.RFC3339), Level: e.Level, Platform: e.Platform,
		Environment: e.Environment, Release: e.Release, Data: data,
	}
}

func issueUserID(c *fiber.Ctx) string {
	if u := currentUser(c); u != nil {
		return u.ID
	}
	return ""
}

func (s *Server) handleResolveIssue(c *fiber.Ctx) error {
	i, err := s.issues.Resolve(c.UserContext(), c.Params("id"), issueUserID(c))
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

func (s *Server) handleMuteIssue(c *fiber.Ctx) error {
	var body struct {
		Until *string `json:"until"`
	}
	_ = c.BodyParser(&body)
	var until *time.Time
	if body.Until != nil && *body.Until != "" {
		if t, err := time.Parse(time.RFC3339, *body.Until); err == nil {
			until = &t
		}
	}
	i, err := s.issues.Mute(c.UserContext(), c.Params("id"), issueUserID(c), until)
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

func (s *Server) handleUnmuteIssue(c *fiber.Ctx) error {
	i, err := s.issues.Unmute(c.UserContext(), c.Params("id"), issueUserID(c))
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

func (s *Server) handleAssignIssue(c *fiber.Ctx) error {
	var body struct {
		UserID *string `json:"user_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	assignee := ""
	if body.UserID != nil {
		assignee = *body.UserID
	}
	if assignee != "" {
		if _, err := s.auth.GetUser(c.UserContext(), assignee); err != nil {
			return apiErr(fiber.StatusUnprocessableEntity, "invalid_assignee", "user not found")
		}
	}
	i, err := s.issues.Assign(c.UserContext(), c.Params("id"), assignee)
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

type turningPointView struct {
	Kind    string `json:"kind"`
	Release string `json:"release,omitempty"`
	At      string `json:"at"`
}

func (s *Server) handleIssueActivity(c *fiber.Ctx) error {
	tps, err := s.issues.Activity(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	views := make([]turningPointView, 0, len(tps))
	for _, tp := range tps {
		views = append(views, turningPointView{
			Kind: tp.Kind, Release: tp.Release, At: tp.At.UTC().Format(time.RFC3339),
		})
	}
	return ok(c, views)
}

type bucketView struct {
	TS    string `json:"ts"`
	Count int64  `json:"count"`
}

func (s *Server) handleIssueStats(c *fiber.Ctx) error {
	hours, _ := strconv.Atoi(c.Query("hours"))
	buckets, err := s.issues.Stats(c.UserContext(), c.Params("id"), hours)
	if err != nil {
		return err
	}
	views := make([]bucketView, 0, len(buckets))
	for _, b := range buckets {
		views = append(views, bucketView{TS: b.TS.UTC().Format(time.RFC3339), Count: b.Count})
	}
	return ok(c, views)
}

func mapIssueError(err error) error {
	if errors.Is(err, issues.ErrIssueNotFound) {
		return apiErr(fiber.StatusNotFound, "issue_not_found", "issue not found")
	}
	return err
}

func (s *Server) handleLatestEvent(c *fiber.Ctx) error {
	e, err := s.events.LatestForIssue(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, events.ErrEventNotFound) {
			return apiErr(fiber.StatusNotFound, "event_not_found", "no events for this issue")
		}
		return err
	}
	return ok(c, toEventView(e))
}
