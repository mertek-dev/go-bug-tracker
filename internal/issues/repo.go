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
	ResolveInRelease(ctx context.Context, id, release string) error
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
	LatestRelease(ctx context.Context, projectID string) (string, error)
	TagValues(ctx context.Context, projectID, key, prefix string, limit int) ([]string, error)
	TagKeys(ctx context.Context, projectID, prefix string, limit int) ([]string, error)
	TagDistribution(ctx context.Context, issueID string, top int) ([]TagKey, error)
	Series(ctx context.Context, issueID string, sinceMS, untilMS, stepMS int64) ([]SeriesPoint, error)
	Similar(ctx context.Context, issueID string, limit int) ([]Issue, error)
	Merge(ctx context.Context, targetID string, sourceIDs []string) error
}

type repo struct{ db *sql.DB }

// NewRepository returns a SQLite-backed issues repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

const issueColumns = `id, project_id, short_id, calculated_type, calculated_value, culprit, level,
	priority, COALESCE(platform, ''), status, COALESCE(substatus, ''), COALESCE(archive_until_count, 0),
	is_muted, COALESCE(assignee_id, ''), times_seen, users_seen,
	stored_event_count, first_seen, last_seen, COALESCE(first_release, ''), COALESCE(last_release, ''),
	COALESCE(resolved_in_release, '')`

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
	// Stored-column sorts paginate by keyset (seek) so deep pages stay O(log n)
	// instead of O(offset); the computed sorts (priority, trend) keep offset.
	col := keysetCol(f.Sort)
	useKeyset := col != ""
	offset := 0
	var seekVal int64
	var seekID string
	haveSeek := false
	if f.Cursor != "" {
		isKeyset, kv, kid, off, ok := decodeCursor(f.Cursor)
		if !ok {
			return nil, "", fmt.Errorf("invalid cursor")
		}
		// Honor the cursor only when it matches the sort's pagination mode; a
		// mismatch (sort changed mid-paging) safely restarts from the first page.
		switch {
		case useKeyset && isKeyset:
			seekVal, seekID, haveSeek = kv, kid, true
		case !useKeyset && !isKeyset:
			offset = off
		}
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
		// Boolean expression over tag / is: / free-text predicates (AND/OR/NOT,
		// parentheses). assigned: is resolved by the transport layer above.
		if frag, fargs := parseSearchSQL(f.Query, f.NowMS); frag != "" {
			where = append(where, frag)
			args = append(args, fargs...)
		}
	}

	// Keyset seek: rows strictly "after" the cursor row under `<col> DESC, id DESC`.
	if haveSeek {
		where = append(where, "("+col+" < ? OR ("+col+" = ? AND id < ?))")
		args = append(args, seekVal, seekVal, seekID)
	}

	order := orderBy(f.Sort)
	query := `SELECT ` + issueColumns + ` FROM issues WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY ` + order + ` LIMIT ?`
	if f.Sort == SortTrend {
		args = append(args, f.TrendWindowMS) // fills the `?` inside the ORDER BY subquery
	}
	args = append(args, limit+1) // one extra row detects a next page
	if !useKeyset {
		query += ` OFFSET ?`
		args = append(args, offset)
	}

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
		out = out[:limit]
		if useKeyset {
			last := out[limit-1]
			next = encodeKeyset(keyOf(last, col), last.ID)
		} else {
			next = encodeOffset(offset + limit)
		}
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

// LatestRelease returns the project's most recently first-seen release version
// ("" when the project has none). Used as the anchor for resolve-in-next-release.
func (r *repo) LatestRelease(ctx context.Context, projectID string) (string, error) {
	var v string
	err := r.db.QueryRowContext(ctx,
		`SELECT version FROM releases WHERE project_id = ?
		 ORDER BY first_event_at DESC, created_at DESC LIMIT 1`, projectID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// TagValues returns a project's distinct values for one tag key, most-frequent
// first, optionally filtered by a value prefix — the data-backed completions for
// the search box (e.g. environment:, release:, browser:). Capped at limit.
func (r *repo) TagValues(ctx context.Context, projectID, key, prefix string, limit int) ([]string, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT it.value, SUM(it.times_seen) AS n FROM issue_tags it
		 JOIN issues i ON i.id = it.issue_id
		 WHERE i.project_id = ? AND it.key = ? AND it.value != ''
		   AND (? = '' OR it.value LIKE ? ESCAPE '\')
		 GROUP BY it.value ORDER BY n DESC, it.value ASC LIMIT ?`,
		projectID, key, prefix, likePrefix(prefix), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		var n int64
		if err := rows.Scan(&v, &n); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// TagKeys returns the distinct tag keys actually present for a project, most-
// frequent first, optionally filtered by a key prefix — the data-backed key
// completions for the search box (so custom tags like `region:` autosuggest
// alongside the static catalog). Capped at limit.
func (r *repo) TagKeys(ctx context.Context, projectID, prefix string, limit int) ([]string, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT it.key, SUM(it.times_seen) AS n FROM issue_tags it
		 JOIN issues i ON i.id = it.issue_id
		 WHERE i.project_id = ? AND it.value != ''
		   AND (? = '' OR it.key LIKE ? ESCAPE '\')
		 GROUP BY it.key ORDER BY n DESC, it.key ASC LIMIT ?`,
		projectID, prefix, likePrefix(prefix), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		var n int64
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// likePrefix builds a LIKE pattern matching values starting with prefix, with
// LIKE wildcards in the prefix escaped.
func likePrefix(prefix string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(prefix) + "%"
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
			archive_until_count = NULL, escalation_threshold = NULL, resolved_in_release = NULL WHERE id = ?`,
		status, nullStr(substatus), muted, muteUntilMS, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrIssueNotFound
	}
	return nil
}

// ResolveInRelease marks an issue resolved as-of a specific release version. The
// issue stays resolved until an event arrives in a strictly newer release (the
// digest's regression check honors resolved_in_release).
func (r *repo) ResolveInRelease(ctx context.Context, id, release string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE issues SET status = 'resolved', substatus = NULL, is_muted = 0, mute_until = NULL,
			archive_until_count = NULL, escalation_threshold = NULL, resolved_in_release = ? WHERE id = ?`,
		nullStr(release), id)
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
		&i.StoredEventCount, &firstMS, &lastMS, &i.FirstRelease, &i.LastRelease, &i.ResolvedInRelease); err != nil {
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
// the remaining query (for the boolean search parser) and the parsed tokens. The
// transport layer resolves the tokens to user ids (it owns the user lookup) and
// sets the ListFilter assignee fields.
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

// keysetCol returns the stored int64 column a sort orders by (with `id` as the
// unique tiebreaker), enabling keyset pagination. It returns "" for sorts whose
// key isn't a plain stored column (priority's CASE rank, trend's subquery),
// which fall back to offset pagination.
func keysetCol(sort string) string {
	switch sort {
	case SortFirstSeen:
		return "first_seen"
	case SortEvents:
		return "times_seen"
	case SortUsers:
		return "users_seen"
	case SortTrend, SortPriority:
		return ""
	default:
		return "last_seen"
	}
}

// keyOf returns an issue's value for a keyset column (millis for time columns).
func keyOf(i Issue, col string) int64 {
	switch col {
	case "first_seen":
		return i.FirstSeen.UnixMilli()
	case "times_seen":
		return i.TimesSeen
	case "users_seen":
		return i.UsersSeen
	default:
		return i.LastSeen.UnixMilli()
	}
}

func encodeOffset(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

// encodeKeyset encodes a keyset cursor: the last row's sort-column value + id.
func encodeKeyset(val int64, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte("k|" + strconv.FormatInt(val, 10) + "|" + id))
}

// decodeCursor decodes either cursor form. Returns (isKeyset, keyVal, keyID,
// offset, ok). Keyset cursors are "k|<val>|<id>"; offset cursors are a number.
func decodeCursor(c string) (bool, int64, string, int, bool) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return false, 0, "", 0, false
	}
	s := string(b)
	if rest, ok := strings.CutPrefix(s, "k|"); ok {
		val, id, found := strings.Cut(rest, "|")
		if !found {
			return false, 0, "", 0, false
		}
		v, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return false, 0, "", 0, false
		}
		return true, v, id, 0, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return false, 0, "", 0, false
	}
	return false, 0, "", n, true
}
