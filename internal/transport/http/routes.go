package http

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/csrf"

	"go-bug-tracker/internal/auth"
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
		// Bearer-token clients (personal + org tokens) aren't cookie-based, so
		// they're not exposed to CSRF — skip the double-submit check for them so
		// automation can POST/PATCH/DELETE (create releases, upload artifacts…).
		Next: func(c *fiber.Ctx) bool {
			return strings.HasPrefix(c.Get("Authorization"), "Bearer ")
		},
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

	api.Get("/users", s.requireAuth, s.scope(auth.ScopeOrgRead), s.handleListUsers)
	api.Get("/dashboard", s.requireAuth, s.scope(auth.ScopeProjectRead), s.handleGlobalDashboard)
	api.Get("/audit-log", s.requireAuth, s.requireAdmin, s.scope(auth.ScopeOrgRead), s.handleListAuditLog)

	dash := api.Group("/dashboards", s.requireAuth, s.scopeMethod(auth.ScopeProjectRead, auth.ScopeProjectWrite))
	dash.Get("/", s.handleListGlobalDashboards)
	dash.Post("/", s.handleCreateGlobalDashboard)
	dash.Get("/:id", s.handleGetDashboard)
	dash.Patch("/:id", s.handleUpdateDashboard)
	dash.Delete("/:id", s.handleDeleteDashboard)

	// Account self-management is interactive-only: an API token must not be able
	// to change the owner's credentials/2FA or mint further tokens (escalation).
	acct := api.Group("/account", s.requireAuth, s.denyBearer)
	acct.Patch("/profile", s.handleUpdateProfile)
	acct.Post("/locale", s.handleSetLocale)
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
	mem := api.Group("/members", s.requireAuth, s.requireAdmin, s.scopeMethod(auth.ScopeOrgRead, auth.ScopeOrgAdmin))
	mem.Get("/", s.handleListMembers)
	mem.Post("/invite", s.handleInviteMember)
	mem.Get("/invites", s.handleListInvitations)
	mem.Delete("/invites/:id", s.handleRevokeInvitation)
	mem.Patch("/:id", s.handleUpdateMember)
	mem.Delete("/:id", s.handleRemoveMember)

	// Public invite acceptance (no session yet).
	api.Get("/invites/:token", s.handleGetInvite)
	api.Post("/invites/:token/accept", s.handleAcceptInvite)

	// Organization auth tokens (admin-only) — org-scoped bearer tokens for
	// automation. Token administration is interactive-only (see denyBearer): a
	// token cannot mint or revoke tokens.
	orgtok := api.Group("/org-tokens", s.requireAuth, s.requireAdmin, s.denyBearer)
	orgtok.Get("/", s.handleListOrgTokens)
	orgtok.Post("/", s.handleCreateOrgToken)
	orgtok.Delete("/:id", s.handleRevokeOrgToken)

	team := api.Group("/teams", s.requireAuth, s.scopeMethod(auth.ScopeOrgRead, auth.ScopeOrgWrite))
	team.Get("/", s.handleListTeams)
	team.Post("/", s.requireAdmin, s.handleCreateTeam)
	team.Patch("/:id", s.requireAdmin, s.handleUpdateTeam)
	team.Delete("/:id", s.requireAdmin, s.handleDeleteTeam)
	team.Get("/:id/members", s.handleListTeamMembers)
	team.Put("/:id/members", s.requireAdmin, s.handleSetTeamMembers)

	org := api.Group("/org", s.requireAuth, s.scopeMethod(auth.ScopeOrgRead, auth.ScopeOrgWrite))
	org.Get("/", s.handleGetOrg)
	org.Put("/", s.requireAdmin, s.handleUpdateOrg)

	// Reads are gated at the group level (project:read); writes carry their own
	// per-route scope (project:write, or project:releases for artifact upload).
	proj := api.Group("/projects", s.requireAuth, s.scopeMethod(auth.ScopeProjectRead, ""), s.requireProjectActive)
	projW := s.scope(auth.ScopeProjectWrite)
	proj.Get("/", s.handleListProjects)
	proj.Post("/", projW, s.handleCreateProject)
	// Static segment before "/:id" so it isn't captured as an id.
	proj.Get("/pending-delete", s.requireAdmin, s.handleListPendingDeleteProjects)
	proj.Get("/:id", s.handleGetProject)
	proj.Patch("/:id", s.requireAdmin, projW, s.handleUpdateProject)
	proj.Delete("/:id", s.requireAdmin, projW, s.handleDeleteProject)
	proj.Post("/:id/restore", s.requireAdmin, projW, s.handleRestoreProject)
	proj.Get("/:id/dashboard", s.handleProjectDashboard)
	proj.Get("/:id/dashboards", s.handleListProjectDashboards)
	proj.Post("/:id/dashboards", projW, s.handleCreateProjectDashboard)
	proj.Get("/:id/issues", s.handleListIssues)
	proj.Get("/:id/issue-stats", s.handleBatchIssueStats)
	proj.Get("/:id/environments", s.handleListEnvironments)
	proj.Get("/:id/tags", s.handleListTagKeys)
	proj.Get("/:id/tags/:key/values", s.handleListTagValues)
	proj.Get("/:id/saved-searches", s.handleListSavedSearches)
	proj.Post("/:id/saved-searches", projW, s.handleCreateSavedSearch)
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
	proj.Post("/:id/monitors/test", s.requireAdmin, projW, s.handleTestMonitor)
	proj.Post("/:id/monitors", s.requireAdmin, projW, s.handleCreateMonitor)
	proj.Get("/:id/monitors/:monitorId", s.handleGetMonitor)
	proj.Patch("/:id/monitors/:monitorId", s.requireAdmin, projW, s.handleUpdateMonitor)
	proj.Delete("/:id/monitors/:monitorId", s.requireAdmin, projW, s.handleDeleteMonitor)
	proj.Get("/:id/monitors/:monitorId/check-ins", s.handleListCheckIns)
	proj.Get("/:id/monitors/:monitorId/uptime-results", s.handleListUptimeResults)
	proj.Get("/:id/alert-channels", s.handleListAlertChannels)
	proj.Post("/:id/alert-channels", s.requireAdmin, projW, s.handleCreateAlertChannel)
	proj.Patch("/:id/alert-channels/:channelId", s.requireAdmin, projW, s.handleUpdateAlertChannel)
	proj.Delete("/:id/alert-channels/:channelId", s.requireAdmin, projW, s.handleDeleteAlertChannel)
	proj.Post("/:id/alert-channels/:channelId/test", s.requireAdmin, projW, s.handleTestAlertChannel)
	proj.Get("/:id/alert-rules", s.handleListAlertRules)
	proj.Post("/:id/alert-rules", s.requireAdmin, projW, s.handleCreateAlertRule)
	proj.Patch("/:id/alert-rules/:ruleId", s.requireAdmin, projW, s.handleUpdateAlertRule)
	proj.Delete("/:id/alert-rules/:ruleId", s.requireAdmin, projW, s.handleDeleteAlertRule)
	proj.Get("/:id/alert-deliveries", s.handleListAlertDeliveries)
	proj.Post("/:id/slack/connect", s.requireAdmin, projW, s.handleSlackConnect)
	proj.Get("/:id/releases", s.handleListReleases)
	proj.Get("/:id/ingest-stats", s.handleIngestStats)
	proj.Get("/:id/feedback", s.handleProjectFeedback)
	proj.Get("/:id/events/:eventId/attachments", s.handleEventAttachments)
	proj.Get("/:id/attachments/:attId", s.handleDownloadAttachment)
	proj.Get("/:id/artifact-releases", s.handleListArtifactReleases)
	proj.Get("/:id/artifact-bundle", s.handleDownloadArtifactBundle)
	proj.Post("/:id/artifact-bundle", s.scope(auth.ScopeProjectReleases), s.handleUploadArtifactBundle)
	proj.Get("/:id/artifacts", s.handleListArtifacts)
	proj.Post("/:id/artifacts", s.scope(auth.ScopeProjectReleases), s.handleUploadArtifact)
	proj.Get("/:id/artifacts/:artifactId/download", s.handleDownloadArtifact)
	proj.Delete("/:id/artifacts/:artifactId", s.scope(auth.ScopeProjectReleases), s.handleDeleteArtifact)

	ss := api.Group("/saved-searches", s.requireAuth)
	ss.Delete("/:id", s.scope(auth.ScopeProjectWrite), s.handleDeleteSavedSearch)

	// Releases: reads project:read, writes (deploys/commits) project:releases —
	// the canonical CI/automation surface.
	rel := api.Group("/releases", s.requireAuth, s.scopeMethod(auth.ScopeProjectRead, auth.ScopeProjectReleases))
	rel.Get("/:id", s.handleGetRelease)
	rel.Get("/:id/deploys", s.handleListDeploys)
	rel.Post("/:id/deploys", s.handleCreateDeploy)
	rel.Post("/:id/commits", s.handleSetReleaseCommits)

	// Issues: reads event:read, mutations event:write (merge additionally event:admin).
	iss := api.Group("/issues", s.requireAuth, s.scopeMethod(auth.ScopeEventRead, auth.ScopeEventWrite))
	iss.Get("/:id", s.handleGetIssue)
	iss.Get("/:id/events/latest", s.handleLatestEvent)
	iss.Get("/:id/events/:eventId", s.handleIssueEvent)
	iss.Get("/:id/activity", s.handleIssueActivity)
	iss.Get("/:id/similar", s.handleSimilarIssues)
	iss.Get("/:id/suspect-commits", s.handleSuspectCommits)
	iss.Get("/:id/suspect-flags", s.handleSuspectFlags)
	iss.Get("/:id/feedback", s.handleIssueFeedback)
	iss.Post("/:id/merge", s.requireAdmin, s.scope(auth.ScopeEventAdmin), s.handleMergeIssues)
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
