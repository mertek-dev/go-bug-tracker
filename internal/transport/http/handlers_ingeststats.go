package http

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/quota"
)

type quotaUsageView struct {
	Usage    quota.Usage `json:"usage"`
	Limits   quota.Usage `json:"limits"`
	Exceeded bool        `json:"is_quota_exceeded"`
}

// handleIngestStats returns a project's ingest outcome totals over a window plus
// current quota usage / limits / exceeded flag.
func (s *Server) handleIngestStats(c *fiber.Ctx) error {
	projectID := c.Params("id")
	if _, err := s.projects.Get(c.UserContext(), projectID); err != nil {
		return mapProjectError(err)
	}

	hours, _ := strconv.Atoi(c.Query("hours"))
	totals, err := s.stats.Summary(c.UserContext(), projectID, hours)
	if err != nil {
		return err
	}

	usage, err := s.quota.ProjectUsage(c.UserContext(), projectID)
	if err != nil {
		return err
	}
	lim := s.quota.ProjectLimits()
	limits := quota.Usage{
		Per5Min:  int64(lim.Per5Min),
		PerHour:  int64(lim.PerHour),
		PerMonth: int64(lim.PerMonth),
	}
	exceeded := overLimit(usage.Per5Min, lim.Per5Min) ||
		overLimit(usage.PerHour, lim.PerHour) ||
		overLimit(usage.PerMonth, lim.PerMonth)

	return ok(c, fiber.Map{
		"outcomes": totals,
		"quota":    quotaUsageView{Usage: usage, Limits: limits, Exceeded: exceeded},
	})
}

func overLimit(count int64, limit int) bool {
	return limit > 0 && count > int64(limit)
}
