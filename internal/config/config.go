package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config is the validated runtime configuration. Domain packages receive the
// values they need rather than reading the environment directly.
type Config struct {
	Env           string // dev | production
	Port          string
	BaseURL       string // public URL; DSNs are built from this
	DataDir       string
	DatabaseURL   string
	SessionSecret string
	LogLevel      string
	DistDir       string // built SPA directory served in production (empty/missing in dev)

	// Reverse-proxy client-IP resolution. When TrustProxyHeaders is set, c.IP()
	// (used for geo-IP, audit/login IP, affected-user IP) reads ProxyHeader
	// instead of the socket peer. TrustedProxies (CIDRs/IPs) restricts which
	// upstream peers are trusted to set it; empty ⇒ trust unconditionally.
	TrustProxyHeaders bool
	ProxyHeader       string
	TrustedProxies    []string

	// Ingestion limits (decompression-bomb guard enforces both envelope caps).
	MaxEnvelopeCompressedBytes int64
	MaxEnvelopeBytes           int64
	MaxEventBytes              int64
	MaxProfileBytes            int64 // per-item cap for profile envelope items (larger than events)
	MaxAttachmentBytes         int64

	// Quota / rate limiting (per-project).
	MaxEventsPer5Min  int
	MaxEventsPerHour  int
	MaxEventsPerMonth int

	// Quota / rate limiting (install-wide).
	MaxEventsGlobalPer5Min  int
	MaxEventsGlobalPerHour  int
	MaxEventsGlobalPerMonth int

	// Retention.
	RetentionMaxEvents        int
	MaxEventAgeDays           int // delete error events older than N days (0 = disabled)
	RetentionSweepInterval    time.Duration
	PerfRetentionDays         int
	ProfileRetentionDays      int
	HousekeepingRetentionDays int           // age cap for buckets/flag_changes/alert_deliveries/check_ins
	BlobGCInterval            time.Duration // orphaned-blob reclamation cadence

	// Monitors (crons + uptime).
	MonitorEvalInterval        time.Duration
	MonitorAllowPrivateTargets bool

	// Alerting engine — how often volume_spike rules are evaluated, and whether
	// the webhook sender may POST to private/loopback targets (SSRF guard).
	AlertEvalInterval               time.Duration
	AlertWebhookAllowPrivateTargets bool

	// Workers.
	DigestWorkers int

	// Source maps.
	SourcemapsEnabled bool
	MaxSourcemapBytes int64

	// Geo-IP enrichment: optional path to an IPv4-range CSV (start,end,country_code
	// [,country_name[,region[,city]]]). Empty disables public-IP geo (private IPs
	// are still labeled).
	GeoIPCSV string
	// Optional Atlas sidecar (github.com/alisinabh/atlas) base URL, e.g.
	// http://atlas:8080. When set, it's consulted first for public IPs (IPv4 +
	// IPv6), falling back to the CSV.
	AtlasURL string

	// Email (SMTP) for alerts.
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPUseSSL   bool // implicit TLS (SMTPS, e.g. port 465); else opportunistic STARTTLS

	// Slack alerting integration (OAuth app). Empty client id disables it.
	SlackClientID      string
	SlackClientSecret  string
	SlackSigningSecret string

	// Optional first-admin bootstrap (otherwise the web setup wizard is used).
	BootstrapAdminEmail    string
	BootstrapAdminPassword string

	// Weekly report email — an org-wide digest of the past week, sent to all
	// active members at the start of each week (skipped when there were no events).
	WeeklyReportEnabled bool
	WeeklyReportHour    int          // hour-of-day (server local, 0–23) to send on the week-start day
	ReportWeekStart     time.Weekday // first day of the week (REPORT_WEEK_START)
}

// Load reads configuration from the environment (loading a .env file in dev if
// present) and validates it.
func Load() (*Config, error) {
	// Best-effort: a missing .env is fine (e.g. in production / containers).
	_ = godotenv.Load()

	c := &Config{
		Env:           getStr("ENV", "dev"),
		Port:          getStr("PORT", "8080"),
		DataDir:       getStr("DATA_DIR", "./data"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		LogLevel:      getStr("LOG_LEVEL", "info"),
		DistDir:       getStr("DIST_DIR", "./dist"),

		TrustProxyHeaders: getBool("TRUST_PROXY_HEADERS", false),
		ProxyHeader:       proxyHeader(getStr("PROXY_HEADER", "X-Forwarded-For")),
		TrustedProxies:    splitList(getStr("TRUSTED_PROXIES", "")),

		MaxEnvelopeCompressedBytes: getInt64("MAX_ENVELOPE_COMPRESSED_BYTES", 20<<20),
		MaxEnvelopeBytes:           getInt64("MAX_ENVELOPE_BYTES", 100<<20),
		MaxEventBytes:              getInt64("MAX_EVENT_BYTES", 1<<20),
		MaxProfileBytes:            getInt64("MAX_PROFILE_BYTES", 50<<20),
		MaxAttachmentBytes:         getInt64("MAX_ATTACHMENT_BYTES", 20<<20),

		MaxEventsPer5Min:  getInt("MAX_EVENTS_PER_PROJECT_PER_5MIN", 2000),
		MaxEventsPerHour:  getInt("MAX_EVENTS_PER_PROJECT_PER_HOUR", 20000),
		MaxEventsPerMonth: getInt("MAX_EVENTS_PER_PROJECT_PER_MONTH", 1000000),

		MaxEventsGlobalPer5Min:  getInt("MAX_EVENTS_GLOBAL_PER_5MIN", 20000),
		MaxEventsGlobalPerHour:  getInt("MAX_EVENTS_GLOBAL_PER_HOUR", 200000),
		MaxEventsGlobalPerMonth: getInt("MAX_EVENTS_GLOBAL_PER_MONTH", 10000000),

		RetentionMaxEvents:        getInt("RETENTION_MAX_EVENTS_PER_PROJECT", 10000),
		MaxEventAgeDays:           getInt("MAX_EVENT_AGE_DAYS", 0),
		RetentionSweepInterval:    time.Duration(getInt("RETENTION_SWEEP_INTERVAL_SECONDS", 600)) * time.Second,
		PerfRetentionDays:         getInt("PERF_RETENTION_DAYS", 7),
		ProfileRetentionDays:      getInt("PROFILE_RETENTION_DAYS", 7),
		HousekeepingRetentionDays: getInt("HOUSEKEEPING_RETENTION_DAYS", 90),
		BlobGCInterval:            time.Duration(getInt("BLOB_GC_INTERVAL_HOURS", 24)) * time.Hour,

		MonitorEvalInterval:             time.Duration(getInt("MONITOR_EVAL_INTERVAL_SECONDS", 30)) * time.Second,
		AlertEvalInterval:               time.Duration(getInt("ALERT_EVAL_INTERVAL_SECONDS", 60)) * time.Second,
		AlertWebhookAllowPrivateTargets: getBool("ALERT_WEBHOOK_ALLOW_PRIVATE_TARGETS", false),
		MonitorAllowPrivateTargets:      getBool("MONITOR_ALLOW_PRIVATE_TARGETS", false),

		DigestWorkers: getInt("DIGEST_WORKERS", 4),

		SourcemapsEnabled: getBool("SOURCEMAPS_ENABLED", true),
		MaxSourcemapBytes: getInt64("MAX_SOURCEMAP_BYTES", 50<<20),

		GeoIPCSV: getStr("GEOIP_CSV", ""),
		AtlasURL: strings.TrimRight(getStr("ATLAS_URL", ""), "/"),

		SMTPHost:     getStr("SMTP_HOST", ""),
		SMTPPort:     getInt("SMTP_PORT", 1025),
		SMTPUsername: getStr("SMTP_USERNAME", ""),
		SMTPPassword: getStr("SMTP_PASSWORD", ""),
		SMTPFrom:     getStr("SMTP_FROM", "alerts@bugtracker.local"),
		SMTPUseSSL:   getBool("SMTP_USE_SSL", false),

		SlackClientID:      getStr("SLACK_CLIENT_ID", ""),
		SlackClientSecret:  getStr("SLACK_CLIENT_SECRET", ""),
		SlackSigningSecret: getStr("SLACK_SIGNING_SECRET", ""),

		BootstrapAdminEmail:    getStr("BOOTSTRAP_ADMIN_EMAIL", ""),
		BootstrapAdminPassword: getStr("BOOTSTRAP_ADMIN_PASSWORD", ""),

		WeeklyReportEnabled: getBool("WEEKLY_REPORT_ENABLED", true),
		WeeklyReportHour:    getInt("WEEKLY_REPORT_HOUR", 9),
		ReportWeekStart:     parseWeekday(getStr("REPORT_WEEK_START", "monday")),
	}

	c.BaseURL = strings.TrimRight(getStr("BASE_URL", "http://localhost:"+c.Port), "/")
	// _txlock=immediate: transactions take the write lock at BEGIN, so concurrent
	// digest workers queue (up to busy_timeout) instead of read-lock-upgrade
	// deadlocking into SQLITE_BUSY. WAL keeps readers non-blocking.
	c.DatabaseURL = getStr("DATABASE_URL",
		"file:"+strings.TrimRight(c.DataDir, "/")+"/bugtracker.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")

	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) validate() error {
	if len(c.SessionSecret) < 32 {
		return fmt.Errorf("SESSION_SECRET must be at least 32 bytes (got %d)", len(c.SessionSecret))
	}
	if c.BaseURL == "" {
		return fmt.Errorf("BASE_URL must not be empty")
	}
	if c.DigestWorkers < 1 {
		return fmt.Errorf("DIGEST_WORKERS must be >= 1 (got %d)", c.DigestWorkers)
	}
	return nil
}

func getStr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getInt64(key string, def int64) int64 {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return def
}

// parseWeekday maps a day name/abbreviation (case-insensitive) or a 0–6 number
// (0=Sunday) to a time.Weekday, defaulting to Monday when unrecognized.
func parseWeekday(v string) time.Weekday {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "sunday", "sun", "0":
		return time.Sunday
	case "monday", "mon", "1":
		return time.Monday
	case "tuesday", "tue", "2":
		return time.Tuesday
	case "wednesday", "wed", "3":
		return time.Wednesday
	case "thursday", "thu", "4":
		return time.Thursday
	case "friday", "fri", "5":
		return time.Friday
	case "saturday", "sat", "6":
		return time.Saturday
	default:
		return time.Monday
	}
}

// splitList parses a comma-separated env value into trimmed, non-empty items.
func splitList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// proxyHeader normalizes the configured client-IP header to a value Fiber
// understands, accepting X-Forwarded-For or X-Real-IP (case-insensitive) and
// defaulting to X-Forwarded-For.
func proxyHeader(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "x-real-ip":
		return "X-Real-IP"
	default:
		return "X-Forwarded-For"
	}
}

func getBool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
