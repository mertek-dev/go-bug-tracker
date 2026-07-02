package http

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/csrf"
)

// registerAPIRoutes mounts the App API under /api/_ with CSRF protection.
// CSRF uses a double-submit cookie: GETs set a non-HttpOnly `csrf_` cookie that
// the SPA echoes back in the X-Csrf-Token header on unsafe requests.
func (s *Server) registerAPIRoutes(app *fiber.App) {
	api := app.Group("/api/_")
	api.Use(csrf.New(csrf.Config{
		KeyLookup:      "header:X-Csrf-Token",
		CookieName:     "csrf_",
		CookieSameSite: "Lax",
		CookieSecure:   s.secureCookies,
		CookieHTTPOnly: false,
		Expiration:     1 * time.Hour,
	}))

	api.Get("/setup/status", s.handleSetupStatus)
	api.Post("/setup", s.handleSetup)
	api.Post("/auth/login", s.handleLogin)
	api.Post("/auth/logout", s.handleLogout)
	api.Get("/auth/me", s.requireAuth, s.handleMe)
	// Public password-reset flow (no session yet).
	api.Post("/auth/forgot-password", s.handleForgotPassword)
	api.Get("/auth/reset-password/:token", s.handleValidateResetToken)
	api.Post("/auth/reset-password", s.handleResetPassword)

	api.Get("/users", s.requireAuth, s.handleListUsers)
	api.Get("/dashboard", s.requireAuth, s.handleGlobalDashboard)
	api.Get("/audit-log", s.requireAuth, s.requireAdmin, s.handleListAuditLog)

	dash := api.Group("/dashboards", s.requireAuth)
	dash.Get("/", s.handleListGlobalDashboards)
	dash.Post("/", s.handleCreateGlobalDashboard)
	dash.Get("/:id", s.handleGetDashboard)
	dash.Patch("/:id", s.handleUpdateDashboard)
	dash.Delete("/:id", s.handleDeleteDashboard)

	acct := api.Group("/account", s.requireAuth)
	acct.Patch("/profile", s.handleUpdateProfile)
	acct.Post("/password", s.handleChangePassword)
	acct.Get("/sessions", s.handleListSessions)
	acct.Delete("/sessions/:id", s.handleRevokeSession)
	acct.Post("/2fa/begin", s.handleBeginTOTP)
	acct.Post("/2fa/enable", s.handleEnableTOTP)
	acct.Post("/2fa/disable", s.handleDisableTOTP)
	acct.Get("/2fa/recovery-codes", s.handleRecoveryCodesStatus)
	acct.Post("/2fa/recovery-codes", s.handleRegenerateRecoveryCodes)
	acct.Get("/tokens", s.handleListTokens)
	acct.Post("/tokens", s.handleCreateToken)
	acct.Delete("/tokens/:id", s.handleRevokeToken)

	// Member + invite management is admin-only.
	mem := api.Group("/members", s.requireAuth, s.requireAdmin)
	mem.Get("/", s.handleListMembers)
	mem.Post("/invite", s.handleInviteMember)
	mem.Get("/invites", s.handleListInvitations)
	mem.Delete("/invites/:id", s.handleRevokeInvitation)
	mem.Patch("/:id", s.handleUpdateMember)
	mem.Delete("/:id", s.handleRemoveMember)

	// Public invite acceptance (no session yet).
	api.Get("/invites/:token", s.handleGetInvite)
	api.Post("/invites/:token/accept", s.handleAcceptInvite)

	team := api.Group("/teams", s.requireAuth)
	team.Get("/", s.handleListTeams)
	team.Post("/", s.requireAdmin, s.handleCreateTeam)
	team.Patch("/:id", s.requireAdmin, s.handleUpdateTeam)
	team.Delete("/:id", s.requireAdmin, s.handleDeleteTeam)
	team.Get("/:id/members", s.handleListTeamMembers)
	team.Put("/:id/members", s.requireAdmin, s.handleSetTeamMembers)

	org := api.Group("/org", s.requireAuth)
	org.Get("/", s.handleGetOrg)
	org.Put("/", s.requireAdmin, s.handleUpdateOrg)

	proj := api.Group("/projects", s.requireAuth)
	proj.Get("/", s.handleListProjects)
	proj.Post("/", s.handleCreateProject)
	proj.Get("/:id", s.handleGetProject)
	proj.Patch("/:id", s.requireAdmin, s.handleUpdateProject)
	proj.Get("/:id/dashboard", s.handleProjectDashboard)
	proj.Get("/:id/dashboards", s.handleListProjectDashboards)
	proj.Post("/:id/dashboards", s.handleCreateProjectDashboard)
	proj.Get("/:id/issues", s.handleListIssues)
	proj.Get("/:id/issue-stats", s.handleBatchIssueStats)
	proj.Get("/:id/environments", s.handleListEnvironments)
	proj.Get("/:id/tags/:key/values", s.handleListTagValues)
	proj.Get("/:id/saved-searches", s.handleListSavedSearches)
	proj.Post("/:id/saved-searches", s.handleCreateSavedSearch)
	proj.Get("/:id/performance", s.handleListPerformance)
	proj.Get("/:id/traces/:traceId", s.handleGetTrace)
	proj.Get("/:id/profiles", s.handleListProfiles)
	// Static segments before :profileId so they aren't captured as an id.
	proj.Get("/:id/profiles/transactions", s.handleListProfileTransactions)
	proj.Get("/:id/profiles/aggregate", s.handleAggregateProfile)
	proj.Get("/:id/profiles/:profileId", s.handleGetProfile)
	proj.Get("/:id/monitors", s.handleListMonitors)
	proj.Get("/:id/monitors/uptime", s.handleMonitorsUptime)
	proj.Get("/:id/monitors/events", s.handleMonitorEvents)
	proj.Post("/:id/monitors/test", s.requireAdmin, s.handleTestMonitor)
	proj.Post("/:id/monitors", s.requireAdmin, s.handleCreateMonitor)
	proj.Get("/:id/monitors/:monitorId", s.handleGetMonitor)
	proj.Patch("/:id/monitors/:monitorId", s.requireAdmin, s.handleUpdateMonitor)
	proj.Delete("/:id/monitors/:monitorId", s.requireAdmin, s.handleDeleteMonitor)
	proj.Get("/:id/monitors/:monitorId/check-ins", s.handleListCheckIns)
	proj.Get("/:id/monitors/:monitorId/uptime-results", s.handleListUptimeResults)
	proj.Get("/:id/alert-channels", s.handleListAlertChannels)
	proj.Post("/:id/alert-channels", s.requireAdmin, s.handleCreateAlertChannel)
	proj.Patch("/:id/alert-channels/:channelId", s.requireAdmin, s.handleUpdateAlertChannel)
	proj.Delete("/:id/alert-channels/:channelId", s.requireAdmin, s.handleDeleteAlertChannel)
	proj.Post("/:id/alert-channels/:channelId/test", s.requireAdmin, s.handleTestAlertChannel)
	proj.Get("/:id/alert-rules", s.handleListAlertRules)
	proj.Post("/:id/alert-rules", s.requireAdmin, s.handleCreateAlertRule)
	proj.Patch("/:id/alert-rules/:ruleId", s.requireAdmin, s.handleUpdateAlertRule)
	proj.Delete("/:id/alert-rules/:ruleId", s.requireAdmin, s.handleDeleteAlertRule)
	proj.Get("/:id/alert-deliveries", s.handleListAlertDeliveries)
	proj.Post("/:id/slack/connect", s.requireAdmin, s.handleSlackConnect)
	proj.Get("/:id/releases", s.handleListReleases)
	proj.Get("/:id/ingest-stats", s.handleIngestStats)
	proj.Get("/:id/feedback", s.handleProjectFeedback)
	proj.Get("/:id/events/:eventId/attachments", s.handleEventAttachments)
	proj.Get("/:id/attachments/:attId", s.handleDownloadAttachment)
	proj.Get("/:id/artifacts", s.handleListArtifacts)
	proj.Post("/:id/artifacts", s.handleUploadArtifact)

	ss := api.Group("/saved-searches", s.requireAuth)
	ss.Delete("/:id", s.handleDeleteSavedSearch)

	rel := api.Group("/releases", s.requireAuth)
	rel.Get("/:id", s.handleGetRelease)
	rel.Get("/:id/deploys", s.handleListDeploys)
	rel.Post("/:id/deploys", s.handleCreateDeploy)
	rel.Post("/:id/commits", s.handleSetReleaseCommits)

	iss := api.Group("/issues", s.requireAuth)
	iss.Get("/:id", s.handleGetIssue)
	iss.Get("/:id/events/latest", s.handleLatestEvent)
	iss.Get("/:id/events/:eventId", s.handleIssueEvent)
	iss.Get("/:id/activity", s.handleIssueActivity)
	iss.Get("/:id/similar", s.handleSimilarIssues)
	iss.Get("/:id/suspect-commits", s.handleSuspectCommits)
	iss.Get("/:id/suspect-flags", s.handleSuspectFlags)
	iss.Get("/:id/feedback", s.handleIssueFeedback)
	iss.Post("/:id/merge", s.requireAdmin, s.handleMergeIssues)
	iss.Get("/:id/tags", s.handleIssueTags)
	iss.Get("/:id/series", s.handleIssueSeries)
	iss.Get("/:id/stats", s.handleIssueStats)
	iss.Get("/:id/comments", s.handleListComments)
	iss.Post("/:id/comments", s.handleCreateComment)
	iss.Get("/:id/participants", s.handleIssuePeople)
	iss.Post("/:id/seen", s.handleMarkSeen)
	iss.Post("/:id/subscription", s.handleSetSubscription)
	iss.Post("/:id/resolve", s.handleResolveIssue)
	iss.Post("/:id/mute", s.handleMuteIssue)
	iss.Post("/:id/archive", s.handleArchiveIssue)
	iss.Post("/:id/unmute", s.handleUnmuteIssue)
	iss.Post("/:id/review", s.handleReviewIssue)
	iss.Post("/:id/assign", s.handleAssignIssue)
	iss.Post("/:id/priority", s.handleSetPriority)
}

// registerSlackRoutes mounts the public Slack endpoints (no session/CSRF): the
// OAuth install callback and the signed interactivity webhook.
func (s *Server) registerSlackRoutes(app *fiber.App) {
	g := app.Group("/api/slack")
	g.Get("/oauth/callback", s.handleSlackCallback)
	g.Post("/interactions", s.handleSlackInteractions)
}

// registerIngestRoutes mounts the Sentry-compatible intake under
// /api/{project_id}/ (project_id = the numeric project_number). No CSRF / session
// auth — events authenticate via sentry_key; CORS is open for browser SDKs.
func (s *Server) registerIngestRoutes(app *fiber.App) {
	g := app.Group("/api/:project_id", ingestCORS)
	g.Options("/envelope/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	g.Post("/envelope/", s.handleIngestEnvelope)
	g.Options("/store/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	g.Post("/store/", s.handleIngestStore)
	g.Options("/user-feedback/", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	g.Post("/user-feedback/", s.handleUserFeedback)
}
