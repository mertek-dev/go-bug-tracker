package digest

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/issues"
	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/sentry"
)

// Store performs the atomic per-project digest commit: group → find/create issue
// → insert event → bump counters, all in one transaction. SQLite serializes
// writes, so per-project work is effectively serialized (no read-modify-write
// races on short_id/counters). See docs/steering/architecture.md.
// FrameResolver rewrites minified JS frames in a raw event to original source
// (satisfied by sourcemaps.Service). Optional.
type FrameResolver interface {
	ResolveEventJSON(ctx context.Context, projectID string, raw []byte) ([]byte, bool, error)
}

// Scrubber redacts sensitive data from a raw event before grouping/storage
// (satisfied by scrub.Service). Optional.
type Scrubber interface {
	ScrubEventJSON(ctx context.Context, projectID string, raw []byte) ([]byte, error)
}

// EventFilter decides whether a parsed event is known noise that should be
// dropped before grouping/storage (satisfied by inboundfilter.Service). Optional.
type EventFilter interface {
	ShouldDrop(ctx context.Context, projectID string, e *sentry.Event) (bool, string, error)
}

// FlagRecorder derives feature-flag change history from an event's flag
// evaluations (satisfied by flags.Store). Optional.
type FlagRecorder interface {
	ObserveEvent(ctx context.Context, projectID string, eventMS int64, raw []byte) error
}

// GeoEnricher stamps an event's user context with a geo location resolved from
// its IP (satisfied by geoip.Enricher). Optional.
type GeoEnricher interface {
	EnrichEventJSON(raw []byte) ([]byte, bool, error)
}

type Store struct {
	db       *sql.DB
	notifier notify.IssueNotifier
	resolver FrameResolver
	scrubber Scrubber
	filter   EventFilter
	flags    FlagRecorder
	geo      GeoEnricher
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// SetNotifier attaches a notifier invoked when an issue is created or reopened.
// Optional — when unset, the digest stage simply persists without alerting.
func (s *Store) SetNotifier(n notify.IssueNotifier) { s.notifier = n }

// SetResolver attaches a source-map resolver applied before grouping/storage.
// Optional — when unset, frames are stored as received.
func (s *Store) SetResolver(r FrameResolver) { s.resolver = r }

// SetScrubber attaches a data scrubber applied before grouping/storage.
// Optional — when unset, events are stored as received.
func (s *Store) SetScrubber(sc Scrubber) { s.scrubber = sc }

// SetFilter attaches an inbound filter; matching events are dropped before
// grouping/storage. Optional — when unset, all events are stored.
func (s *Store) SetFilter(f EventFilter) { s.filter = f }

// SetFlagRecorder attaches a feature-flag change recorder. Optional.
func (s *Store) SetFlagRecorder(f FlagRecorder) { s.flags = f }

// SetGeoEnricher attaches a geo-IP enricher applied before grouping/storage.
// Optional — when unset, events keep whatever geo they arrived with.
func (s *Store) SetGeoEnricher(g GeoEnricher) { s.geo = g }

// PersistInput carries everything needed to store one digested event.
type PersistInput struct {
	ProjectID  string
	Event      *sentry.Event
	Grouping   issues.GroupingResult
	Raw        string // raw event JSON, stored in events.data
	ReceivedAt time.Time
}

// Result reports the outcome of persisting an event.
type Result struct {
	IssueID      string
	EventID      string // internal ULID of the stored event
	ShortID      int64
	IssueCreated bool
	Regressed    bool // a resolved issue was reopened by this event
	Escalated    bool // an archived issue auto-reopened (escalation / condition met)
	Duplicate    bool // event_id already stored for this project (idempotent no-op)
}

// Persist stores one event, creating its issue/grouping on first sight.
func (s *Store) Persist(ctx context.Context, in PersistInput) (Result, error) {
	e := in.Event
	ts := e.Time()
	if ts.IsZero() {
		ts = in.ReceivedAt
	}
	tsMS := ts.UnixMilli()
	recvMS := in.ReceivedAt.UnixMilli()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// Idempotency: drop a re-sent event_id.
	var dup string
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM events WHERE project_id = ? AND event_id = ?`, in.ProjectID, e.EventID).Scan(&dup)
	if err == nil {
		if cerr := tx.Commit(); cerr != nil {
			return Result{}, cerr
		}
		return Result{Duplicate: true}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Result{}, err
	}

	// Find the grouping, or create issue + grouping.
	var issueID, groupingID string
	var shortID int64
	var existingStatus, existingSubstatus, resolvedInRelease string
	var archiveUntilCount, escalationThreshold sql.NullInt64
	issueCreated := false
	err = tx.QueryRowContext(ctx,
		`SELECT id, issue_id FROM groupings WHERE project_id = ? AND grouping_key_hash = ?`,
		in.ProjectID, in.Grouping.Hash).Scan(&groupingID, &issueID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		issueCreated = true
		// Allocate short_id atomically; bump project issue_count.
		if err := tx.QueryRowContext(ctx,
			`SELECT next_short_id FROM projects WHERE id = ?`, in.ProjectID).Scan(&shortID); err != nil {
			return Result{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE projects SET next_short_id = next_short_id + 1, issue_count = issue_count + 1 WHERE id = ?`,
			in.ProjectID); err != nil {
			return Result{}, err
		}
		issueID = ids.New()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO issues (id, project_id, short_id, calculated_type, calculated_value, culprit,
				level, priority, platform, status, substatus, times_seen, stored_event_count, first_seen, last_seen,
				first_release, last_release, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'unresolved', 'new', 0, 0, ?, ?, ?, ?, ?)`,
			issueID, in.ProjectID, shortID, in.Grouping.Type, in.Grouping.Value, in.Grouping.Transaction,
			levelOf(e), priorityForLevel(levelOf(e)), nullStr(derivePlatform(e)), tsMS, tsMS, nullStr(e.Release), nullStr(e.Release), recvMS); err != nil {
			return Result{}, err
		}
		groupingID = ids.New()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO groupings (id, project_id, issue_id, grouping_key, grouping_key_hash, created_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			groupingID, in.ProjectID, issueID, in.Grouping.Key, in.Grouping.Hash, recvMS); err != nil {
			return Result{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO issues_fts (issue_id, content) VALUES (?, ?)`,
			issueID, in.Grouping.Title()+" "+in.Grouping.Transaction); err != nil {
			return Result{}, err
		}
	case err != nil:
		return Result{}, err
	default:
		_ = tx.QueryRowContext(ctx,
			`SELECT short_id, status, COALESCE(substatus, ''), COALESCE(resolved_in_release, ''),
				archive_until_count, escalation_threshold
			 FROM issues WHERE id = ?`, issueID).
			Scan(&shortID, &existingStatus, &existingSubstatus, &resolvedInRelease, &archiveUntilCount, &escalationThreshold)
	}

	// Insert the event with denormalized columns.
	eventULID := ids.New()
	var lastFile, lastModule, lastFunc string
	if cf := e.CrashFrame(); cf != nil {
		lastFile, lastModule, lastFunc = cf.Filename, cf.Module, cf.Function
	}
	sdkName, sdkVersion := "", ""
	if e.SDK != nil {
		sdkName, sdkVersion = e.SDK.Name, e.SDK.Version
	}
	userKey := e.User.Key()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO events (id, event_id, project_id, issue_id, grouping_id, received_at, timestamp,
			level, platform, environment, release, dist, txn, server_name, logger, user_id, trace_id, sdk_name, sdk_version,
			calculated_type, calculated_value, last_frame_filename, last_frame_module, last_frame_function,
			data, irrelevance, never_evict)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		eventULID, e.EventID, in.ProjectID, issueID, groupingID, recvMS, tsMS,
		levelOf(e), e.Platform, e.Environment, e.Release, e.Dist, e.Transaction, e.ServerName, e.Logger,
		nullStr(userKey), nullStr(e.TraceID()), sdkName, sdkVersion, in.Grouping.Type, in.Grouping.Value, lastFile, lastModule, lastFunc,
		in.Raw, b2i(issueCreated)); err != nil {
		return Result{}, err
	}

	// Distinct-user rollup: bump users_seen only the first time this issue sees
	// this user_key (the dedup row survives event eviction, so the count stays
	// accurate even after old events are pruned).
	if userKey != "" {
		res, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO issue_users (issue_id, user_key) VALUES (?, ?)`, issueID, userKey)
		if err != nil {
			return Result{}, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			if _, err := tx.ExecContext(ctx,
				`UPDATE issues SET users_seen = users_seen + 1 WHERE id = ?`, issueID); err != nil {
				return Result{}, err
			}
		}
	}

	// Bump counters.
	if _, err := tx.ExecContext(ctx,
		`UPDATE issues SET times_seen = times_seen + 1, stored_event_count = stored_event_count + 1,
			last_seen = MAX(last_seen, ?), last_release = COALESCE(?, last_release) WHERE id = ?`,
		tsMS, nullStr(e.Release), issueID); err != nil {
		return Result{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE projects SET digested_event_count = digested_event_count + 1,
			stored_event_count = stored_event_count + 1 WHERE id = ?`, in.ProjectID); err != nil {
		return Result{}, err
	}

	// Register / touch the release (denormalized counts survive event eviction).
	if e.Release != "" {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO releases (id, project_id, version, first_event_at, last_event_at, event_count, created_at)
			 VALUES (?, ?, ?, ?, ?, 1, ?)
			 ON CONFLICT(project_id, version) DO UPDATE SET
				last_event_at = MAX(last_event_at, excluded.last_event_at),
				event_count = event_count + 1`,
			ids.New(), in.ProjectID, e.Release, tsMS, tsMS, recvMS); err != nil {
			return Result{}, err
		}
	}

	// Tags: per-event rows + per-issue rollup. Start from tags promoted out of the
	// event's contexts/fields (browser, os, device, transaction, url, user.*, …),
	// let explicit SDK-supplied tags win, then add synthetic environment/release/
	// level so they're filterable like any other. Powers the search autosuggest.
	tags := e.DerivedTags()
	for k, v := range e.Tags {
		if v != "" {
			tags[k] = v
		}
	}
	for _, syn := range [][2]string{{"environment", e.Environment}, {"release", e.Release}, {"level", levelOf(e)}} {
		if syn[1] != "" {
			if _, ok := tags[syn[0]]; !ok {
				tags[syn[0]] = syn[1]
			}
		}
	}
	for k, v := range tags {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO event_tags (event_id, key, value) VALUES (?, ?, ?)`, eventULID, k, v); err != nil {
			return Result{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, ?, ?, 1, ?)
			 ON CONFLICT(issue_id, key, value) DO UPDATE SET times_seen = times_seen + 1, last_seen = excluded.last_seen`,
			issueID, k, v, recvMS); err != nil {
			return Result{}, err
		}
	}

	// Hourly volume buckets for sparklines.
	bucket := tsMS - tsMS%3_600_000
	for _, b := range [][2]string{{"issue", issueID}, {"project", in.ProjectID}} {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES (?, ?, ?, 1)
			 ON CONFLICT(scope, scope_id, bucket_ts) DO UPDATE SET count = count + 1`,
			b[0], b[1], bucket); err != nil {
			return Result{}, err
		}
	}
	// Per-hour distinct-user rollup → the affected-users time series.
	if userKey != "" {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO issue_user_buckets (issue_id, bucket_ts, user_key) VALUES (?, ?, ?)`,
			issueID, bucket, userKey); err != nil {
			return Result{}, err
		}
	}

	// First-seen / regression / escalation milestones.
	regressed := false
	escalated := false
	switch {
	case issueCreated:
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO turning_points (id, issue_id, event_id, kind, release, at)
			 VALUES (?, ?, ?, 'first_seen', ?, ?)`,
			ids.New(), issueID, eventULID, nullStr(e.Release), recvMS); err != nil {
			return Result{}, err
		}
	case existingStatus == "resolved" && resolvedInRelease != "" && !releaseNewer(ctx, tx, in.ProjectID, e.Release, resolvedInRelease):
		// Resolved "in next release": this event is in the same or an older release
		// than the one the fix targets, so it is not a regression — stay resolved.
	case existingStatus == "resolved":
		// A new event on a resolved issue is a regression — reopen it.
		if _, err := tx.ExecContext(ctx,
			`UPDATE issues SET status = 'unresolved', substatus = 'regressed', resolved_in_release = NULL WHERE id = ?`, issueID); err != nil {
			return Result{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO turning_points (id, issue_id, event_id, kind, release, at)
			 VALUES (?, ?, ?, 'regressed', ?, ?)`,
			ids.New(), issueID, eventULID, nullStr(e.Release), recvMS); err != nil {
			return Result{}, err
		}
		// Preserve the regression marker event from retention eviction.
		if _, err := tx.ExecContext(ctx,
			`UPDATE events SET never_evict = 1 WHERE id = ?`, eventULID); err != nil {
			return Result{}, err
		}
		regressed = true
	case existingStatus == "ignored":
		// An archived issue auto-reopens when its reopen condition is met.
		reopenAs, tpKind := "", ""
		switch existingSubstatus {
		case issues.SubstatusArchivedUntilConditionMet:
			// times_seen was just bumped; reopen once it reaches the target.
			if archiveUntilCount.Valid && archiveUntilCount.Int64 > 0 {
				var seen int64
				_ = tx.QueryRowContext(ctx, `SELECT times_seen FROM issues WHERE id = ?`, issueID).Scan(&seen)
				if seen >= archiveUntilCount.Int64 {
					reopenAs, tpKind = issues.SubstatusOngoing, "unmuted"
				}
			}
		case issues.SubstatusArchivedUntilEscalating:
			// Honor the forecast stored at archive time; fall back to the floor
			// only when none was recorded.
			threshold := escalationThreshold.Int64
			if threshold <= 0 {
				threshold = issues.EscalationFloor
			}
			var hourCount int64
			_ = tx.QueryRowContext(ctx,
				`SELECT count FROM event_buckets WHERE scope = 'issue' AND scope_id = ? AND bucket_ts = ?`,
				issueID, bucket).Scan(&hourCount)
			if hourCount >= threshold {
				reopenAs, tpKind = issues.SubstatusEscalating, "escalating"
			}
		}
		if reopenAs != "" {
			if _, err := tx.ExecContext(ctx,
				`UPDATE issues SET status = 'unresolved', substatus = ?, is_muted = 0,
					mute_until = NULL, archive_until_count = NULL, escalation_threshold = NULL WHERE id = ?`,
				reopenAs, issueID); err != nil {
				return Result{}, err
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO turning_points (id, issue_id, event_id, kind, release, at)
				 VALUES (?, ?, ?, ?, ?, ?)`,
				ids.New(), issueID, eventULID, tpKind, nullStr(e.Release), recvMS); err != nil {
				return Result{}, err
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE events SET never_evict = 1 WHERE id = ?`, eventULID); err != nil {
				return Result{}, err
			}
			escalated = true
		}
	}

	if err := tx.Commit(); err != nil {
		return Result{}, err
	}
	return Result{IssueID: issueID, EventID: eventULID, ShortID: shortID,
		IssueCreated: issueCreated, Regressed: regressed, Escalated: escalated}, nil
}

func levelOf(e *sentry.Event) string {
	if e.Level == "" {
		return string(sentry.LevelError)
	}
	return string(e.Level)
}

// priorityForLevel is the default priority assigned to a new issue, derived
// from its log level (Sentry's rule): error/fatal -> high, warning -> medium,
// info/debug -> low. Users can change it afterward.
func priorityForLevel(level string) string {
	switch level {
	case string(sentry.LevelFatal), string(sentry.LevelError):
		return issues.PriorityHigh
	case string(sentry.LevelWarning):
		return issues.PriorityMedium
	case string(sentry.LevelInfo), string(sentry.LevelDebug):
		return issues.PriorityLow
	default:
		return issues.PriorityMedium
	}
}

// sdkFrameworkPlatform maps a Sentry SDK name to a more specific framework
// platform id (mirrors the ids in ui/src/lib/platforms.ts). Sentry's event
// `platform` field only carries the language/runtime ("javascript", "node",
// "python"), while the framework is encoded in the SDK name — so an issue from
// @sentry/nextjs would otherwise show the generic JavaScript logo. Only entries
// here override the event platform; everything else falls back to it (so the
// Node SDK, "sentry.javascript.node", correctly keeps the event's "node").
var sdkFrameworkPlatform = map[string]string{
	"sentry.javascript.nextjs":    "javascript-nextjs",
	"sentry.javascript.react":     "javascript-react",
	"sentry.javascript.vue":       "javascript-vue",
	"sentry.javascript.angular":   "javascript-angular",
	"sentry.javascript.svelte":    "javascript-svelte",
	"sentry.javascript.sveltekit": "javascript-svelte",
	"sentry.javascript.astro":     "javascript-astro",
	"sentry.python.django":        "python-django",
	"sentry.python.flask":         "python-flask",
	"sentry.python.fastapi":       "python-fastapi",
	"sentry.ruby.rails":           "ruby-rails",
	"sentry.php.laravel":          "php-laravel",
	"sentry.java.spring":          "java-spring",
}

// derivePlatform picks the most specific known platform id for an issue: the
// framework derived from the SDK name when recognized, else the event's
// `platform` field.
func derivePlatform(e *sentry.Event) string {
	if e.SDK != nil {
		if id, ok := sdkFrameworkPlatform[strings.ToLower(e.SDK.Name)]; ok {
			return id
		}
	}
	return e.Platform
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// releaseNewer reports whether release `candidate` is strictly newer than `base`
// for a project, ordered by when each release was first seen (first_event_at).
// Used by resolve-in-next-release: a recurrence only regresses the issue when it
// arrives in a release newer than the one the fix targeted. An empty candidate
// (no release on the event) or an unknown candidate release is treated as NOT
// newer (stay resolved); a missing base release is treated as oldest (any real
// release is newer).
func releaseNewer(ctx context.Context, tx *sql.Tx, projectID, candidate, base string) bool {
	if candidate == "" || candidate == base {
		return false
	}
	firstSeen := func(version string) (int64, bool) {
		var ts sql.NullInt64
		err := tx.QueryRowContext(ctx,
			`SELECT first_event_at FROM releases WHERE project_id = ? AND version = ?`,
			projectID, version).Scan(&ts)
		if err != nil {
			return 0, false
		}
		return ts.Int64, true
	}
	candTS, ok := firstSeen(candidate)
	if !ok {
		return false // unknown candidate release: don't reopen
	}
	baseTS, ok := firstSeen(base)
	if !ok {
		return true // base release unknown: treat as oldest
	}
	return candTS > baseTS
}
