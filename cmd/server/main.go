// Command server is the go-bug-tracker entrypoint.
//
// It loads config, opens SQLite and applies migrations, starts the background
// worker pool and the HTTP server, and shuts down gracefully on SIGINT/SIGTERM.
// The `migrate` subcommand applies migrations and exits.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go-bug-tracker/internal/alerts"
	"go-bug-tracker/internal/attachments"
	"go-bug-tracker/internal/audit"
	"go-bug-tracker/internal/auth"
	"go-bug-tracker/internal/comments"
	"go-bug-tracker/internal/config"
	"go-bug-tracker/internal/dashboards"
	"go-bug-tracker/internal/digest"
	"go-bug-tracker/internal/events"
	"go-bug-tracker/internal/feedback"
	"go-bug-tracker/internal/flags"
	"go-bug-tracker/internal/geoip"
	"go-bug-tracker/internal/inboundfilter"
	"go-bug-tracker/internal/ingest"
	"go-bug-tracker/internal/ingeststats"
	"go-bug-tracker/internal/issues"
	"go-bug-tracker/internal/jobs"
	applog "go-bug-tracker/internal/log"
	"go-bug-tracker/internal/monitors"
	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/notify/email"
	"go-bug-tracker/internal/org"
	"go-bug-tracker/internal/participants"
	"go-bug-tracker/internal/perf"
	"go-bug-tracker/internal/profiles"
	"go-bug-tracker/internal/projects"
	"go-bug-tracker/internal/quota"
	"go-bug-tracker/internal/releases"
	"go-bug-tracker/internal/report"
	"go-bug-tracker/internal/retention"
	"go-bug-tracker/internal/savedsearch"
	"go-bug-tracker/internal/scrub"
	"go-bug-tracker/internal/sessions"
	"go-bug-tracker/internal/sourcemaps"
	"go-bug-tracker/internal/storage/blob"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/internal/teams"
	httptransport "go-bug-tracker/internal/transport/http"
	"go-bug-tracker/migrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := applog.New(cfg.LogLevel, cfg.Env)
	slog.SetDefault(logger)

	// Point transactional emails at the hosted mascot (served from the SPA's
	// static assets); email clients strip data: URIs so the logo must be hosted.
	email.SetLogoURL(cfg.BaseURL + "/favicon-192.png")

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return err
	}

	db, err := sqlite.Open(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	// `server migrate` → apply migrations and exit.
	if len(args) > 0 && args[0] == "migrate" {
		if err := sqlite.Migrate(db, migrations.FS); err != nil {
			return err
		}
		logger.Info("migrations applied")
		return nil
	}

	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		return err
	}

	// Application services.
	authSvc := auth.NewService(auth.NewRepository(db))
	teamsSvc := teams.NewService(teams.NewRepository(db))
	projectsSvc := projects.NewService(projects.NewRepository(db), projects.Config{
		BaseURL:            cfg.BaseURL,
		RetentionMaxEvents: cfg.RetentionMaxEvents,
		PerfRetentionDays:  cfg.PerfRetentionDays,
	})
	issuesSvc := issues.NewService(issues.NewRepository(db))
	eventsSvc := events.NewService(events.NewRepository(db))
	commentsSvc := comments.NewService(comments.NewRepository(db))
	participantsSvc := participants.NewService(db)
	orgSvc := org.NewService(db)
	releasesSvc := releases.NewService(db)
	savedSearchSvc := savedsearch.NewService(db)
	dashboardsStore := dashboards.NewStore(db)
	auditRec := audit.NewRecorder(db, logger)

	// Optionally create the first admin from env (otherwise the web setup wizard handles it),
	// and make sure there is always a team to assign projects to.
	if err := authSvc.Bootstrap(context.Background(), cfg.BootstrapAdminEmail, cfg.BootstrapAdminPassword); err != nil {
		return err
	}
	if err := teamsSvc.EnsureDefault(context.Background()); err != nil {
		return err
	}

	// Phase 11 alerting engine inputs: the SMTP sender (email channel) and the
	// member-email + project-name resolvers. The Service itself is built once the
	// jobs queue exists (it enqueues deliveries).
	alertSender := notify.NewSender(notify.SMTPConfig{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
		UseSSL:   cfg.SMTPUseSSL,
	}, logger)
	alertMembers := func(ctx context.Context) ([]string, error) {
		users, err := authSvc.ListUsers(ctx)
		if err != nil {
			return nil, err
		}
		emails := make([]string, 0, len(users))
		for _, u := range users {
			emails = append(emails, u.Email)
		}
		return emails, nil
	}
	// emailsForUserIDs maps a set of user ids to their emails (member-targeted
	// email channels).
	emailsForUserIDs := func(ctx context.Context, ids []string) ([]string, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		users, err := authSvc.ListUsers(ctx)
		if err != nil {
			return nil, err
		}
		byID := make(map[string]string, len(users))
		for _, u := range users {
			byID[u.ID] = u.Email
		}
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			if e, ok := byID[id]; ok {
				out = append(out, e)
			}
		}
		return out, nil
	}
	// emailsForTeamIDs resolves the emails of the members of the given teams.
	emailsForTeamIDs := func(ctx context.Context, teamIDs []string) ([]string, error) {
		ids, err := teamsSvc.MemberIDsForTeams(ctx, teamIDs)
		if err != nil {
			return nil, err
		}
		return emailsForUserIDs(ctx, ids)
	}
	// localesForEmails maps recipient emails to their preferred email language so
	// alerts/reports/reset emails render per-recipient. Missing addresses (e.g. a
	// channel targeting a non-member) are omitted → the default locale is used.
	localesForEmails := func(ctx context.Context, emails []string) (map[string]string, error) {
		users, err := authSvc.ListUsers(ctx)
		if err != nil {
			return nil, err
		}
		byEmail := make(map[string]string, len(users))
		for _, u := range users {
			byEmail[strings.ToLower(u.Email)] = u.Locale
		}
		out := make(map[string]string, len(emails))
		for _, e := range emails {
			key := strings.ToLower(e)
			if l, ok := byEmail[key]; ok {
				out[key] = l
			}
		}
		return out, nil
	}
	alertProjectName := func(ctx context.Context, projectID string) (string, error) {
		p, err := projectsSvc.Get(ctx, projectID)
		if err != nil {
			return "", err
		}
		return p.Name, nil
	}
	// Direct notifier for @mention emails (targets specific recipients, not all
	// project members like the alert pipeline).
	notifySvc := notify.NewService(notify.Config{
		Sender:      alertSender,
		BaseURL:     cfg.BaseURL,
		ProjectName: alertProjectName,
		Locales:     localesForEmails,
		Logger:      logger,
	})

	// Quota enforcement + ingest outcome accounting.
	quotaSvc := quota.NewService(db,
		quota.Limits{Per5Min: cfg.MaxEventsPer5Min, PerHour: cfg.MaxEventsPerHour, PerMonth: cfg.MaxEventsPerMonth},
		quota.Limits{Per5Min: cfg.MaxEventsGlobalPer5Min, PerHour: cfg.MaxEventsGlobalPerHour, PerMonth: cfg.MaxEventsGlobalPerMonth},
	)
	statsRec := ingeststats.NewRecorder(db)
	sessionRec := sessions.NewRecorder(db)
	perfStore := perf.NewStore(db)

	// Ingest → queue → digest pipeline.
	queue := jobs.NewQueue(db)
	alertsSvc := alerts.NewService(alerts.Config{
		DB:                  db,
		Queue:               queue,
		Sender:              alertSender,
		BaseURL:             cfg.BaseURL,
		Members:             alertMembers,
		UserEmails:          emailsForUserIDs,
		TeamEmails:          emailsForTeamIDs,
		ProjectName:         alertProjectName,
		Locales:             localesForEmails,
		SlackClientID:       cfg.SlackClientID,
		SlackClientSecret:   cfg.SlackClientSecret,
		SlackSigningSecret:  cfg.SlackSigningSecret,
		WebhookAllowPrivate: cfg.AlertWebhookAllowPrivateTargets,
		Logger:              logger,
	})
	if err := alertsSvc.EnsureAllDefaults(context.Background()); err != nil {
		return err
	}
	digestStore := digest.NewStore(db)
	digestStore.SetNotifier(alertsSvc)

	// Source-map artifacts, profiles, and event attachments share the
	// content-addressed blob store.
	blobStore, err := blob.NewStore(filepath.Join(cfg.DataDir, "blobs"))
	if err != nil {
		return err
	}
	attachmentStore := attachments.NewStore(db, blobStore)
	feedbackStore := feedback.NewStore(db)
	ingestSvc := ingest.NewService(ingest.Config{
		Projects:         projectsSvc,
		Queue:            queue,
		Quota:            quotaSvc,
		Stats:            statsRec,
		Sessions:         sessionRec,
		Attachments:      attachmentStore,
		Feedback:         feedbackStore,
		MaxEventBytes:    cfg.MaxEventBytes,
		MaxProfileBytes:  cfg.MaxProfileBytes,
		MaxEnvelopeBytes: cfg.MaxEnvelopeBytes,
	})

	sourcemapsSvc := sourcemaps.NewService(sourcemaps.NewRepository(db), blobStore, cfg.MaxSourcemapBytes)
	if cfg.SourcemapsEnabled {
		digestStore.SetResolver(sourcemapsSvc)
	}
	// Data scrubbing: redact secrets/PII before grouping + storage.
	digestStore.SetScrubber(scrub.NewService(db))
	digestStore.SetFilter(inboundfilter.NewService(db))
	digestStore.SetFlagRecorder(flags.NewStore(db))
	// Geo-IP enrichment: resolve the user's IP to a country before storage. Works
	// with no data file (private IPs still labeled); GEOIP_CSV adds public ranges.
	geoResolver, gerr := geoip.NewResolver(cfg.GeoIPCSV)
	if gerr != nil {
		logger.Warn("geoip csv load failed; public-IP geo disabled", "path", cfg.GeoIPCSV, "err", gerr)
	}
	// With an Atlas sidecar configured, prefer it (public IPv4+IPv6 via MaxMind)
	// and fall back to the CSV (which also labels private/local IPs).
	if cfg.AtlasURL != "" {
		logger.Info("geoip: using Atlas sidecar with CSV fallback", "atlas_url", cfg.AtlasURL)
		geoResolver = geoip.Chain(geoip.NewAtlasResolver(cfg.AtlasURL), geoResolver)
	}
	digestStore.SetGeoEnricher(geoip.NewEnricher(geoResolver))
	profileStore := profiles.NewStore(db, blobStore)
	monitorStore := monitors.NewStore(db)

	// Monitor scheduler (background): cron missed/timeout eval + SSRF-guarded uptime polling.
	monitorPoller := monitors.NewPoller(db, monitors.NewSSRFGuard(cfg.MonitorAllowPrivateTargets))
	monitorHub := monitors.NewHub()
	monitorStore.SetHub(monitorHub)
	monitorScheduler := monitors.NewScheduler(db, alertsSvc, cfg.MonitorEvalInterval, logger)
	monitorScheduler.SetPoller(monitorPoller)
	monitorScheduler.SetHub(monitorHub)

	// Retention eviction sweeper (background): errors by cap + perf/profiles by age.
	sweeper := retention.NewSweeper(db, cfg.RetentionMaxEvents, cfg.RetentionSweepInterval, logger)
	sweeper.SetMaxEventAge(cfg.MaxEventAgeDays)
	sweeper.SetPerf(perfStore, cfg.PerfRetentionDays)
	sweeper.SetProfiles(profileStore, cfg.ProfileRetentionDays)
	sweeper.SetHousekeeping(cfg.HousekeepingRetentionDays)
	sweeper.SetBlobGC(blobStore, cfg.BlobGCInterval)
	sweeper.SetProjectPurger(projectsSvc)

	// Triage sweeper (background): time-based unarchive + new→ongoing aging.
	triageSweeper := issues.NewSweeper(db, time.Minute, logger)
	triageSweeper.SetNotifier(alertsSvc)

	// Background worker pool. Register handlers before Run.
	pool := jobs.NewPool(queue, cfg.DigestWorkers, logger)
	pool.Register(digest.JobKind, func(ctx context.Context, job jobs.Job) error {
		return digestStore.HandleJob(ctx, job.Payload)
	})
	pool.Register(perf.JobKind, func(ctx context.Context, job jobs.Job) error {
		return perfStore.HandleJob(ctx, job.Payload)
	})
	pool.Register(profiles.JobKind, func(ctx context.Context, job jobs.Job) error {
		return profileStore.HandleJob(ctx, job.Payload)
	})
	pool.Register(monitors.JobKind, func(ctx context.Context, job jobs.Job) error {
		return monitorStore.HandleJob(ctx, job.Payload)
	})
	pool.Register(alerts.JobKind, func(ctx context.Context, job jobs.Job) error {
		return alertsSvc.HandleDelivery(ctx, job.Payload, job.Attempts, job.MaxAttempts)
	})

	// Volume-spike rule evaluator (background, one goroutine like the sweeper).
	alertScheduler := alerts.NewScheduler(alertsSvc, cfg.AlertEvalInterval, logger)

	// Weekly report emailer (background): an org-wide digest of the past week,
	// sent to all members at the start of each week (configurable first day).
	reportSvc := report.NewService(report.Config{
		DB:         db,
		Dashboards: dashboardsStore,
		Sender:     alertSender,
		Recipients: report.RecipientFunc(alertMembers),
		Locales:    localesForEmails,
		BaseURL:    cfg.BaseURL,
		WeekStart:  cfg.ReportWeekStart,
		Hour:       cfg.WeeklyReportHour,
		Enabled:    cfg.WeeklyReportEnabled,
		Logger:     logger,
	})

	srv := httptransport.New(httptransport.Params{
		Config:        cfg,
		DB:            db,
		Logger:        logger,
		Auth:          authSvc,
		Teams:         teamsSvc,
		Projects:      projectsSvc,
		Issues:        issuesSvc,
		Events:        eventsSvc,
		Comments:      commentsSvc,
		Participants:  participantsSvc,
		Notify:        notifySvc,
		Ingest:        ingestSvc,
		Quota:         quotaSvc,
		Stats:         statsRec,
		Sourcemaps:    sourcemapsSvc,
		Org:           orgSvc,
		Releases:      releasesSvc,
		Perf:          perfStore,
		Profiles:      profileStore,
		Monitors:      monitorStore,
		MonitorPoller: monitorPoller,
		MonitorHub:    monitorHub,
		Saved:         savedSearchSvc,
		Dashboards:    dashboardsStore,
		Alerts:        alertsSvc,
		Audit:         auditRec,
		Attachments:   attachmentStore,
		Feedback:      feedbackStore,
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go pool.Run(ctx)
	go sweeper.Run(ctx)
	go sweeper.RunBlobGC(ctx)
	go triageSweeper.Run(ctx)
	go monitorScheduler.Run(ctx)
	go alertScheduler.Run(ctx)
	go reportSvc.Run(ctx)

	listenErr := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "addr", ":"+cfg.Port, "base_url", cfg.BaseURL)
		listenErr <- srv.Listen(":" + cfg.Port)
	}()

	select {
	case err := <-listenErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
