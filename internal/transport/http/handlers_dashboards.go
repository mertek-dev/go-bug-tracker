package http

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/dashboards"
)

type dashboardView struct {
	Since       int64                       `json:"since"`
	Until       int64                       `json:"until"`
	Granularity string                      `json:"granularity"` // "hour" | "day"
	Summary     dashboards.Summary          `json:"summary"`
	Volume      []dashboards.Slot           `json:"volume"`
	CrashFree   []dashboards.CrashPoint     `json:"crash_free"`
	TopIssues   []dashboards.TopIssue       `json:"top_issues"`
	TopTxns     []dashboards.TopTxn         `json:"top_txns"`
	Projects    []dashboards.ProjectSummary `json:"projects,omitempty"`
}

// resolveWindow reads since/until (epoch ms) from the query, defaulting to the
// last 14 days, and picks an hourly bucket for short windows / daily for long
// ones (so a 90-day chart never returns thousands of points).
func resolveWindow(c *fiber.Ctx) (sinceMS, untilMS, stepMS int64, granularity string) {
	now := time.Now().UnixMilli()
	untilMS, _ = strconv.ParseInt(c.Query("until"), 10, 64)
	if untilMS <= 0 || untilMS > now {
		untilMS = now
	}
	sinceMS, _ = strconv.ParseInt(c.Query("since"), 10, 64)
	if sinceMS <= 0 || sinceMS >= untilMS {
		sinceMS = untilMS - 14*86_400_000 // default: 14 days
	}
	if untilMS-sinceMS <= 2*86_400_000 {
		return sinceMS, untilMS, 3_600_000, "hour"
	}
	return sinceMS, untilMS, 86_400_000, "day"
}

func dashboardResponse(c *fiber.Ctx, since, until, step int64, gran string, o *dashboards.Overview) error {
	v := dashboardView{
		Since: since, Until: until, Granularity: gran,
		Summary:   o.Summary,
		Volume:    o.Volume,
		CrashFree: o.CrashFree,
		TopIssues: o.TopIssues,
		TopTxns:   o.TopTxns,
		Projects:  o.Projects,
	}
	return ok(c, v)
}

// handleProjectDashboard summarizes one project's health over the window.
func (s *Server) handleProjectDashboard(c *fiber.Ctx) error {
	since, until, step, gran := resolveWindow(c)
	o, err := s.dashboards.Overview(c.UserContext(), c.Params("id"), since, until, step)
	if err != nil {
		return err
	}
	return dashboardResponse(c, since, until, step, gran, o)
}

// handleGlobalDashboard summarizes every project's health over the window.
func (s *Server) handleGlobalDashboard(c *fiber.Ctx) error {
	since, until, step, gran := resolveWindow(c)
	o, err := s.dashboards.Overview(c.UserContext(), "", since, until, step)
	if err != nil {
		return err
	}
	return dashboardResponse(c, since, until, step, gran, o)
}

// --- Saved (custom) dashboards: layout/config CRUD --------------------------

type widgetView struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Title    string          `json:"title"`
	Width    string          `json:"width"`
	Config   json.RawMessage `json:"config"`
	Position int             `json:"position"`
}

type dashboardConfigView struct {
	ID        string       `json:"id"`
	ProjectID string       `json:"project_id,omitempty"`
	Name      string       `json:"name"`
	Position  int          `json:"position"`
	CreatedAt string       `json:"created_at"`
	UpdatedAt string       `json:"updated_at"`
	Widgets   []widgetView `json:"widgets"`
}

func toDashboardConfigView(d dashboards.Dashboard) dashboardConfigView {
	v := dashboardConfigView{
		ID: d.ID, ProjectID: d.ProjectID, Name: d.Name, Position: d.Position,
		CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: d.UpdatedAt.UTC().Format(time.RFC3339),
		Widgets:   make([]widgetView, 0, len(d.Widgets)),
	}
	for _, w := range d.Widgets {
		cfg := w.Config
		if len(cfg) == 0 {
			cfg = json.RawMessage("{}")
		}
		v.Widgets = append(v.Widgets, widgetView{
			ID: w.ID, Type: w.Type, Title: w.Title, Width: w.Width,
			Config: cfg, Position: w.Position,
		})
	}
	return v
}

func mapDashboardError(err error) error {
	switch {
	case errors.Is(err, dashboards.ErrNotFound):
		return apiErr(fiber.StatusNotFound, "dashboard_not_found", "dashboard not found")
	case errors.Is(err, dashboards.ErrInvalid):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_dashboard", "invalid dashboard or widget")
	default:
		return err
	}
}

func (s *Server) listDashboards(c *fiber.Ctx, projectID string) error {
	ds, err := s.dashboards.ListDashboards(c.UserContext(), projectID)
	if err != nil {
		return err
	}
	out := make([]dashboardConfigView, 0, len(ds))
	for _, d := range ds {
		out = append(out, toDashboardConfigView(d))
	}
	return ok(c, out)
}

func (s *Server) createDashboard(c *fiber.Ctx, projectID string) error {
	var body struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	var createdBy string
	if u := currentUser(c); u != nil {
		createdBy = u.ID
	}
	d, err := s.dashboards.CreateDashboard(c.UserContext(), projectID, body.Name, createdBy)
	if err != nil {
		return mapDashboardError(err)
	}
	return created(c, toDashboardConfigView(*d))
}

// handleListProjectDashboards / handleCreateProjectDashboard manage a project's
// custom dashboards; the global variants manage cross-project ones.
func (s *Server) handleListProjectDashboards(c *fiber.Ctx) error {
	return s.listDashboards(c, c.Params("id"))
}

func (s *Server) handleCreateProjectDashboard(c *fiber.Ctx) error {
	return s.createDashboard(c, c.Params("id"))
}

func (s *Server) handleListGlobalDashboards(c *fiber.Ctx) error {
	return s.listDashboards(c, "")
}

func (s *Server) handleCreateGlobalDashboard(c *fiber.Ctx) error {
	return s.createDashboard(c, "")
}

func (s *Server) handleGetDashboard(c *fiber.Ctx) error {
	d, err := s.dashboards.GetDashboard(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapDashboardError(err)
	}
	return ok(c, toDashboardConfigView(*d))
}

func (s *Server) handleUpdateDashboard(c *fiber.Ctx) error {
	var body struct {
		Name    string `json:"name"`
		Widgets []struct {
			Type   string          `json:"type"`
			Title  string          `json:"title"`
			Width  string          `json:"width"`
			Config json.RawMessage `json:"config"`
		} `json:"widgets"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	widgets := make([]dashboards.Widget, 0, len(body.Widgets))
	for _, w := range body.Widgets {
		widgets = append(widgets, dashboards.Widget{
			Type: w.Type, Title: w.Title, Width: w.Width, Config: w.Config,
		})
	}
	d, err := s.dashboards.UpdateDashboard(c.UserContext(), c.Params("id"), body.Name, widgets)
	if err != nil {
		return mapDashboardError(err)
	}
	return ok(c, toDashboardConfigView(*d))
}

func (s *Server) handleDeleteDashboard(c *fiber.Ctx) error {
	if err := s.dashboards.DeleteDashboard(c.UserContext(), c.Params("id")); err != nil {
		return mapDashboardError(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
