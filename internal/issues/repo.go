package issues

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go-bug-tracker/internal/ids"
)

// ErrIssueNotFound is returned when no issue matches the lookup.
var ErrIssueNotFound = errors.New("issue not found")

// Repository reads issues and applies state transitions. Event-driven writes
// (counts, first-seen) happen in the digest stage.
type Repository interface {
	List(ctx context.Context, projectID string, f ListFilter) ([]Issue, string, error)
	Get(ctx context.Context, id string) (*Issue, error)
	UpdateState(ctx context.Context, id, status, substatus string, isMuted bool, muteUntilMS *int64) error
	Archive(ctx context.Context, id, substatus string, untilMS, untilCount, threshold *int64) error
	SetSubstatus(ctx context.Context, id, substatus string) error
	PeakHourly(ctx context.Context, issueID string, sinceMS int64) (int64, error)
	AddTurningPoint(ctx context.Context, issueID, kind, userID string, atMS int64) error
	Activity(ctx context.Context, issueID string) ([]TurningPoint, error)
	Stats(ctx context.Context, issueID string, sinceMS int64) ([]Bucket, error)
	BatchStats(ctx context.Context, issueIDs []string, sinceMS int64) (map[string][]Bucket, error)
	Assign(ctx context.Context, id, assigneeID string) error
	SetPriority(ctx context.Context, id, priority string) error
	EnvironmentsFor(ctx context.Context, projectID string) ([]string, error)
	TagDistribution(ctx context.Context, issueID string, top int) ([]TagKey, error)
	Series(ctx context.Context, issueID string, sinceMS, untilMS, stepMS int64) ([]SeriesPoint, error)
}

type repo struct{ db *sql.DB }

// NewRepository returns a SQLite-backed issues repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

const issueColumns = `id, project_id, short_id, calculated_type, calculated_value, culprit, level,
	priority, COALESCE(platform, ''), status, COALESCE(substatus, ''), COALESCE(archive_until_count, 0),
	is_muted, COALESCE(assignee_id, ''), times_seen, users_seen,
	stored_event_count, first_seen, last_seen, COALESCE(first_release, ''), COALESCE(last_release, '')`

// orderBy maps a sort key to its ORDER BY expression. The "trend" sort orders by
// the event count within the trend window (a `?` placeholder filled by the caller).
func orderBy(sort string) string {
	switch sort {
	case SortFirstSeen:
		return "first_seen DESC, id DESC"
	case SortEvents:
		return "times_seen DESC, id DESC"
	case SortUsers:
		return "users_seen DESC, id DESC"
	case SortTrend:
		return "(SELECT COALESCE(SUM(eb.count),0) FROM event_buckets eb WHERE eb.scope = 'issue' AND eb.scope_id = issues.id AND eb.bucket_ts >= ?) DESC, id DESC"
	case SortPriority:
		return "CASE priority WHEN 'high' THEN 3 WHEN 'medium' THEN 2 WHEN 'low' THEN 1 ELSE 0 END DESC, last_seen DESC, id DESC"
	default:
		return "last_seen DESC, id DESC"
	}
}

// List returns a page of issues for a project plus the cursor for the next page
// ("" when exhausted). Paginated by offset so any sort order works.
func (r *repo) List(ctx context.Context, projectID string, f ListFilter) ([]Issue, string, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := 0
	if f.Cursor != "" {
		o, ok := decodeOffset(f.Cursor)
		if !ok {
			return nil, "", fmt.Errorf("invalid cursor")
		}
		offset = o
	}

	where := []string{"project_id = ?"}
	args := []any{projectID}
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.Substatus != "" {
		where = append(where, "substatus = ?")
		args = append(args, f.Substatus)
	}
	if f.SinceMS > 0 {
		where = append(where, "last_seen >= ?")
		args = append(args, f.SinceMS)
	}
	if f.UntilMS > 0 {
		where = append(where, "last_seen <= ?")
		args = append(args, f.UntilMS)
	}
	if f.Environment != "" {
		where = append(where, "EXISTS (SELECT 1 FROM issue_tags it WHERE it.issue_id = issues.id AND it.key = 'environment' AND it.value = ?)")
		args = append(args, f.Environment)
	}
	if f.Priority != "" {
		where = append(where, "priority = ?")
		args = append(args, f.Priority)
	}
	if f.MinUsers > 0 {
		where = append(where, "users_seen >= ?")
		args = append(args, f.MinUsers)
	}
	if f.RegressedInRelease != "" {
		where = append(where, "EXISTS (SELECT 1 FROM turning_points tp WHERE tp.issue_id = issues.id AND tp.kind = 'regressed' AND tp.release = ?)")
		args = append(args, f.RegressedInRelease)
	}
	if f.AssignedTo != "" {
		where = append(where, "assignee_id = ?")
		args = append(args, f.AssignedTo)
	}
	if f.AssignedNot != "" {
		where = append(where, "(assignee_id IS NULL OR assignee_id <> ?)")
		args = append(args, f.AssignedNot)
	}
	if f.Unassigned {
		where = append(where, "assignee_id IS NULL")
	}
	if f.AssignedAny {
		where = append(where, "assignee_id IS NOT NULL")
	}
	if f.Query != "" {
		p := parseQuery(f.Query)
		if p.fts != "" {
			where = append(where, "issues.id IN (SELECT issue_id FROM issues_fts WHERE issues_fts MATCH ?)")
			args = append(args, p.fts)
		}
		for _, tp := range p.includeTags {
			where = append(where, "EXISTS (SELECT 1 FROM issue_tags it WHERE it.issue_id = issues.id AND it.key = ? AND it.value = ?)")
			args = append(args, tp[0], tp[1])
		}
		for _, tp := range p.excludeTags {
			where = append(where, "NOT EXISTS (SELECT 1 FROM issue_tags it WHERE it.issue_id = issues.id AND it.key = ? AND it.value = ?)")
			args = append(args, tp[0], tp[1])
		}
		if len(p.statuses) > 0 {
			where = append(where, "status IN ("+placeholders(len(p.statuses))+")")
			for _, s := range p.statuses {
				args = append(args, s)
			}
		}
		if len(p.substatuses) > 0 {
			where = append(where, "substatus IN ("+placeholders(len(p.substatuses))+")")
			for _, s := range p.substatuses {
				args = append(args, s)
			}
		}
		if p.unassigned {
			where = append(where, "assignee_id IS NULL")
		}
		if p.assignedAny {
			where = append(where, "assignee_id IS NOT NULL")
		}
	}

	order := orderBy(f.Sort)
	query := `SELECT ` + issueColumns + ` FROM issues WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	if f.Sort == SortTrend {
		args = append(args, f.TrendWindowMS) // fills the `?` inside the ORDER BY subquery
	}
	args = append(args, limit+1, offset) // one extra row detects a next page

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var out []Issue
	for rows.Next() {
		i, err := scanIssue(rows)
		if err != nil {
			return nil, "", err
		}
		out = append(out, *i)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	next := ""
	if len(out) > limit {
		next = encodeOffset(offset + limit)
		out = out[:limit]
	}
	return out, next, nil
}

// EnvironmentsFor returns the distinct environment tag values seen for a project.
func (r *repo) EnvironmentsFor(ctx context.Context, projectID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT DISTINCT it.value FROM issue_tags it
		 JOIN issues i ON i.id = it.issue_id
		 WHERE i.project_id = ? AND it.key = 'environment' AND it.value != ''
		 ORDER BY it.value`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// TagDistribution returns each tag key's value distribution for an issue,
// computed from the durable issue_tags rollup (survives event eviction). Values
// are sorted by count desc and truncated to `top` per key; Pct is each value's
// share of that key's total.
func (r *repo) TagDistribution(ctx context.Context, issueID string, top int) ([]TagKey, error) {
	if top <= 0 {
		top = 10
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT key, value, times_seen FROM issue_tags WHERE issue_id = ?
		 ORDER BY key ASC, times_seen DESC, value ASC`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TagKey{}
	idx := map[string]int{} // key → position in out
	for rows.Next() {
		var key, value string
		var seen int64
		if err := rows.Scan(&key, &value, &seen); err != nil {
			return nil, err
		}
		i, ok := idx[key]
		if !ok {
			idx[key] = len(out)
			i = len(out)
			out = append(out, TagKey{Key: key})
		}
		out[i].Total += seen
		out[i].Unique++
		if len(out[i].Values) < top {
			out[i].Values = append(out[i].Values, TagValue{Value: value, Count: seen})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Fill percentages now that each key's total is known; order keys by volume.
	for i := range out {
		for j := range out[i].Values {
			if out[i].Total > 0 {
				out[i].Values[j].Pct = float64(out[i].Values[j].Count) / float64(out[i].Total) * 100
			}
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Total != out[b].Total {
			return out[a].Total > out[b].Total
		}
		return out[a].Key < out[b].Key
	})
	return out, nil
}

// Series returns the per-issue events + distinct-users time series over
// [sinceMS, untilMS), bucketed at stepMS resolution (dense; empty buckets = 0).
// Events come from event_buckets (durable); distinct users from
// issue_user_buckets (COUNT(DISTINCT user_key) per step).
func (r *repo) Series(ctx context.Context, issueID string, sinceMS, untilMS, stepMS int64) ([]SeriesPoint, error) {
	if stepMS <= 0 {
		stepMS = 3_600_000
	}
	events := map[int64]int64{}
	erows, err := r.db.QueryContext(ctx,
		`SELECT (bucket_ts - bucket_ts % ?) AS step, COALESCE(SUM(count),0)
		 FROM event_buckets WHERE scope = 'issue' AND scope_id = ? AND bucket_ts >= ? AND bucket_ts < ?
		 GROUP BY step`, stepMS, issueID, sinceMS, untilMS)
	if err != nil {
		return nil, err
	}
	for erows.Next() {
		var step, n int64
		if err := erows.Scan(&step, &n); err != nil {
			_ = erows.Close()
			return nil, err
		}
		events[step] = n
	}
	_ = erows.Close()
	if err := erows.Err(); err != nil {
		return nil, err
	}

	users := map[int64]int64{}
	urows, err := r.db.QueryContext(ctx,
		`SELECT (bucket_ts - bucket_ts % ?) AS step, COUNT(DISTINCT user_key)
		 FROM issue_user_buckets WHERE issue_id = ? AND bucket_ts >= ? AND bucket_ts < ?
		 GROUP BY step`, stepMS, issueID, sinceMS, untilMS)
	if err != nil {
		return nil, err
	}
	for urows.Next() {
		var step, n int64
		if err := urows.Scan(&step, &n); err != nil {
			_ = urows.Close()
			return nil, err
		}
		users[step] = n
	}
	_ = urows.Close()
	if err := urows.Err(); err != nil {
		return nil, err
	}

	out := []SeriesPoint{}
	for start := sinceMS - sinceMS%stepMS; start < untilMS; start += stepMS {
		out = append(out, SeriesPoint{StartMS: start, Events: events[start], Users: users[start]})
	}
	return out, nil
}

func (r *repo) Get(ctx context.Context, id string) (*Issue, error) {
	i, err := scanIssue(r.db.QueryRowContext(ctx, `SELECT `+issueColumns+` FROM issues WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIssueNotFound
	}
	return i, err
}

// UpdateState transitions an issue to status/substatus, clearing the archive
// reopen conditions (count/threshold). Used by resolve, unarchive and reopen.
func (r *repo) UpdateState(ctx context.Context, id, status, substatus string, isMuted bool, muteUntilMS *int64) error {
	muted := 0
	if isMuted {
		muted = 1
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE issues SET status = ?, substatus = ?, is_muted = ?, mute_until = ?,
			archive_until_count = NULL, escalation_threshold = NULL WHERE id = ?`,
		status, nullStr(substatus), muted, muteUntilMS, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIssueNotFound
	}
	return nil
}

// Archive ignores an issue under a reopen condition. substatus is one of the
// archived_* values; untilMS (time), untilCount (times_seen target) and
// threshold (escalation hourly count) are stored when non-nil for the digest /
// sweeper to act on.
func (r *repo) Archive(ctx context.Context, id, substatus string, untilMS, untilCount, threshold *int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE issues SET status = 'ignored', substatus = ?, is_muted = 1,
			mute_until = ?, archive_until_count = ?, escalation_threshold = ? WHERE id = ?`,
		substatus, untilMS, untilCount, threshold, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIssueNotFound
	}
	return nil
}

// SetSubstatus changes only the substatus (e.g. new → ongoing on review/aging).
func (r *repo) SetSubstatus(ctx context.Context, id, substatus string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE issues SET substatus = ? WHERE id = ?`, nullStr(substatus), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIssueNotFound
	}
	return nil
}

// PeakHourly returns the issue's highest single-hour event count since sinceMS
// (0 when no events), used to forecast an escalation threshold at archive time.
func (r *repo) PeakHourly(ctx context.Context, issueID string, sinceMS int64) (int64, error) {
	var peak sql.NullInt64
	err := r.db.QueryRowContext(ctx,
		`SELECT MAX(count) FROM event_buckets
		 WHERE scope = 'issue' AND scope_id = ? AND bucket_ts >= ?`, issueID, sinceMS).Scan(&peak)
	if err != nil {
		return 0, err
	}
	return peak.Int64, nil
}

// Assign sets (or clears, when assigneeID is "") an issue's assignee.
func (r *repo) Assign(ctx context.Context, id, assigneeID string) error {
	var aid any
	if assigneeID != "" {
		aid = assigneeID
	}
	res, err := r.db.ExecContext(ctx, `UPDATE issues SET assignee_id = ? WHERE id = ?`, aid, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIssueNotFound
	}
	return nil
}

// SetPriority changes an issue's priority and locks it against auto-derivation
// (a manual choice wins). Callers validate the value.
func (r *repo) SetPriority(ctx context.Context, id, priority string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE issues SET priority = ?, priority_locked = 1 WHERE id = ?`, priority, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIssueNotFound
	}
	return nil
}

func (r *repo) AddTurningPoint(ctx context.Context, issueID, kind, userID string, atMS int64) error {
	var uid any
	if userID != "" {
		uid = userID
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO turning_points (id, issue_id, kind, user_id, at) VALUES (?, ?, ?, ?, ?)`,
		ids.New(), issueID, kind, uid, atMS)
	return err
}

func (r *repo) Activity(ctx context.Context, issueID string) ([]TurningPoint, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT kind, COALESCE(release, ''), at FROM turning_points WHERE issue_id = ? ORDER BY at DESC, id DESC`,
		issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TurningPoint
	for rows.Next() {
		var tp TurningPoint
		var atMS int64
		if err := rows.Scan(&tp.Kind, &tp.Release, &atMS); err != nil {
			return nil, err
		}
		tp.At = time.UnixMilli(atMS)
		out = append(out, tp)
	}
	return out, rows.Err()
}

// Stats returns hourly event-count buckets for an issue since sinceMS,
// oldest first. Empty hours are omitted; the UI fills the gaps.
func (r *repo) Stats(ctx context.Context, issueID string, sinceMS int64) ([]Bucket, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT bucket_ts, count FROM event_buckets
		 WHERE scope = 'issue' AND scope_id = ? AND bucket_ts >= ?
		 ORDER BY bucket_ts ASC`,
		issueID, sinceMS)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Bucket
	for rows.Next() {
		var b Bucket
		var tsMS int64
		if err := rows.Scan(&tsMS, &b.Count); err != nil {
			return nil, err
		}
		b.TS = time.UnixMilli(tsMS)
		out = append(out, b)
	}
	return out, rows.Err()
}

// BatchStats returns hourly buckets for many issues at once (the list-view
// sparklines), keyed by issue id. Issues with no events in the window are
// absent from the map.
func (r *repo) BatchStats(ctx context.Context, issueIDs []string, sinceMS int64) (map[string][]Bucket, error) {
	out := map[string][]Bucket{}
	if len(issueIDs) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(issueIDs)), ",")
	args := make([]any, 0, len(issueIDs)+1)
	for _, id := range issueIDs {
		args = append(args, id)
	}
	args = append(args, sinceMS)
	rows, err := r.db.QueryContext(ctx,
		`SELECT scope_id, bucket_ts, count FROM event_buckets
		 WHERE scope = 'issue' AND scope_id IN (`+placeholders+`) AND bucket_ts >= ?
		 ORDER BY bucket_ts ASC`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var b Bucket
		var tsMS int64
		if err := rows.Scan(&id, &tsMS, &b.Count); err != nil {
			return nil, err
		}
		b.TS = time.UnixMilli(tsMS)
		out[id] = append(out[id], b)
	}
	return out, rows.Err()
}

// placeholders returns "?,?,…" with n slots for an IN (…) clause.
func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// nullStr maps "" to a SQL NULL so optional text columns stay NULL rather than empty.
func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type scanner interface{ Scan(dest ...any) error }

func scanIssue(s scanner) (*Issue, error) {
	var i Issue
	var muted int
	var firstMS, lastMS int64
	if err := s.Scan(&i.ID, &i.ProjectID, &i.ShortID, &i.Type, &i.Value, &i.Culprit, &i.Level,
		&i.Priority, &i.Platform, &i.Status, &i.Substatus, &i.ArchiveUntilCount, &muted, &i.AssigneeID,
		&i.TimesSeen, &i.UsersSeen,
		&i.StoredEventCount, &firstMS, &lastMS, &i.FirstRelease, &i.LastRelease); err != nil {
		return nil, err
	}
	i.IsMuted = muted != 0
	i.FirstSeen = time.UnixMilli(firstMS)
	i.LastSeen = time.UnixMilli(lastMS)
	return &i, nil
}

// AssignToken is an `assigned:` filter parsed from a query, before user
// resolution. Value is lower-cased; "me", "none"/"unassigned", or a user
// id/email/display-name.
type AssignToken struct {
	Value  string
	Negate bool
}

// SplitAssigned extracts `assigned:`/`!assigned:` tokens from a query, returning
// the remaining query (for parseQuery) and the parsed tokens. The transport
// layer resolves the tokens to user ids (it owns the user lookup) and sets the
// ListFilter assignee fields.
func SplitAssigned(q string) (rest string, toks []AssignToken) {
	var keep []string
	for _, tok := range strings.Fields(q) {
		neg := false
		raw := tok
		if strings.HasPrefix(raw, "!") || strings.HasPrefix(raw, "-") {
			neg = true
			raw = raw[1:]
		}
		if v, ok := strings.CutPrefix(raw, "assigned:"); ok && v != "" {
			toks = append(toks, AssignToken{Value: strings.ToLower(v), Negate: neg})
			continue
		}
		keep = append(keep, tok)
	}
	return strings.Join(keep, " "), toks
}

// queryParts is the structured form of a search string.
type queryParts struct {
	fts         string      // FTS5 MATCH expression (prefix-matched free words)
	includeTags [][2]string // key:value tag filters (must match)
	excludeTags [][2]string // !key:value tag filters (must not match)
	statuses    []string    // is:<status>
	substatuses []string    // is:<substatus>
	unassigned  bool        // is:unassigned
	assignedAny bool        // is:assigned
}

var isStatusValues = map[string]string{
	"unresolved": StatusUnresolved,
	"resolved":   StatusResolved,
	"ignored":    StatusIgnored,
	"archived":   StatusIgnored, // Sentry alias
	"muted":      StatusIgnored,
}

var isSubstatusValues = map[string]bool{
	SubstatusNew: true, SubstatusOngoing: true,
	SubstatusRegressed: true, SubstatusEscalating: true,
}

// parseQuery splits a search string into an FTS5 MATCH expression, key:value tag
// filters (with `!` negation), and `is:` status/substatus/assignee predicates.
// `assigned:<user>` tokens are resolved by the transport layer (they need a user
// lookup) and stripped before this sees them.
func parseQuery(q string) queryParts {
	var p queryParts
	var words []string
	for _, tok := range strings.Fields(q) {
		neg := false
		if strings.HasPrefix(tok, "!") || strings.HasPrefix(tok, "-") {
			neg = true
			tok = tok[1:]
		}
		if i := strings.Index(tok, ":"); i > 0 && i < len(tok)-1 {
			key, val := tok[:i], tok[i+1:]
			if key == "is" {
				switch {
				case val == "unassigned":
					p.unassigned = true
				case val == "assigned":
					p.assignedAny = true
				case isStatusValues[val] != "":
					p.statuses = append(p.statuses, isStatusValues[val])
				case isSubstatusValues[val]:
					p.substatuses = append(p.substatuses, val)
				}
				continue
			}
			if neg {
				p.excludeTags = append(p.excludeTags, [2]string{key, val})
			} else {
				p.includeTags = append(p.includeTags, [2]string{key, val})
			}
			continue
		}
		if w := sanitizeFTS(tok); w != "" {
			words = append(words, w+"*")
		}
	}
	p.fts = strings.Join(words, " ")
	return p
}

// sanitizeFTS keeps only alphanumerics/underscore so the term is safe inside an
// FTS5 MATCH expression.
func sanitizeFTS(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func encodeOffset(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

func decodeOffset(c string) (int, bool) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(string(b))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}
