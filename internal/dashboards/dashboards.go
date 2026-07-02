// Package dashboards computes at-a-glance project (and cross-project) health
// over a selectable time window. It is a pure read layer over the existing
// rollups — event_buckets (volume), session_aggregates/session_users
// (crash-free), transactions (latency/throughput), issues (counts), and
// uptime_results (uptime) — so it owns no tables of its own and never writes.
//
// Unit note: bucket_ts is epoch **milliseconds** in event_buckets, but epoch
// **seconds** in session_aggregates; transactions.start_ms and
// uptime_results.checked_at are epoch ms. The queries convert accordingly.
package dashboards

import (
	"context"
	"database/sql"
	"math"
	"sort"
)

// Store reads aggregated metrics. A projectID of "" means "all projects"
// (the global view).
type Store struct{ db *sql.DB }

// NewStore builds a dashboards reader.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Summary is the headline KPI row for a window. Float metrics use -1 to mean
// "no data" (vs. a real 0%).
type Summary struct {
	Events            int64   `json:"events"`
	NewIssues         int64   `json:"new_issues"`
	UnresolvedIssues  int64   `json:"unresolved_issues"`
	CrashFreeSessions float64 `json:"crash_free_sessions"` // -1 = no session data
	Sessions          int64   `json:"sessions"`
	P95Ms             float64 `json:"p95_ms"`
	Tpm               float64 `json:"tpm"`
	Transactions      int64   `json:"transactions"`
	UptimePct         float64 `json:"uptime_pct"` // -1 = no uptime checks
}

// Slot is one time bucket of the event-volume series.
type Slot struct {
	StartMS int64 `json:"start_ms"`
	Count   int64 `json:"count"`
}

// CrashPoint is one time bucket of the crash-free-sessions series.
type CrashPoint struct {
	StartMS  int64   `json:"start_ms"`
	Sessions int64   `json:"sessions"`
	Crashed  int64   `json:"crashed"`
	Pct      float64 `json:"pct"` // -1 = no sessions in the bucket
}

// TopIssue is one of the highest-volume issues in the window.
type TopIssue struct {
	ID        string `json:"id"`
	ShortID   int64  `json:"short_id"`
	ProjectID string `json:"project_id"`
	Type      string `json:"type"`
	Value     string `json:"value"`
	Level     string `json:"level"`
	Status    string `json:"status"`
	Count     int64  `json:"count"`
}

// TopTxn is one of the slowest transactions (by p95) in the window.
type TopTxn struct {
	ProjectID   string  `json:"project_id"`
	Transaction string  `json:"transaction"`
	Op          string  `json:"op"`
	Count       int64   `json:"count"`
	P95         float64 `json:"p95"`
	Tpm         float64 `json:"tpm"`
}

// ProjectSummary is a per-project row in the global view's breakdown.
type ProjectSummary struct {
	ProjectID         string  `json:"project_id"`
	Name              string  `json:"name"`
	Slug              string  `json:"slug"`
	Events            int64   `json:"events"`
	UnresolvedIssues  int64   `json:"unresolved_issues"`
	CrashFreeSessions float64 `json:"crash_free_sessions"`
}

// Overview is everything a dashboard widget grid needs for one window.
type Overview struct {
	Summary   Summary          `json:"summary"`
	Volume    []Slot           `json:"volume"`
	CrashFree []CrashPoint     `json:"crash_free"`
	TopIssues []TopIssue       `json:"top_issues"`
	TopTxns   []TopTxn         `json:"top_txns"`
	Projects  []ProjectSummary `json:"projects,omitempty"` // global view only
}

const (
	hourMS = int64(3_600_000)
	dayMS  = int64(86_400_000)
)

// Overview computes the dashboard for a window [sinceMS, untilMS). projectID ""
// aggregates across every project. stepMS is the time-series bucket size
// (hourly or daily) the caller chose for the window.
func (s *Store) Overview(ctx context.Context, projectID string, sinceMS, untilMS, stepMS int64) (*Overview, error) {
	if stepMS <= 0 {
		stepMS = hourMS
	}
	o := &Overview{}
	var err error
	if o.Summary, err = s.summary(ctx, projectID, sinceMS, untilMS); err != nil {
		return nil, err
	}
	if o.Volume, err = s.volume(ctx, projectID, sinceMS, untilMS, stepMS); err != nil {
		return nil, err
	}
	if o.CrashFree, err = s.crashFree(ctx, projectID, sinceMS, untilMS, stepMS); err != nil {
		return nil, err
	}
	if o.TopIssues, err = s.topIssues(ctx, projectID, sinceMS, untilMS, 5); err != nil {
		return nil, err
	}
	if o.TopTxns, err = s.topTxns(ctx, projectID, sinceMS, 5); err != nil {
		return nil, err
	}
	if projectID == "" {
		if o.Projects, err = s.perProject(ctx, sinceMS, untilMS); err != nil {
			return nil, err
		}
	}
	return o, nil
}

// projClause returns "AND <col> = ?" + the arg when scoped to one project, or
// ("", nil) for the global view.
// Breakdown is the coarse issue-status split for a window (issues seen in it).
type Breakdown struct {
	New      int64 `json:"new"`
	Ongoing  int64 `json:"ongoing"`
	Resolved int64 `json:"resolved"`
	Ignored  int64 `json:"ignored"`
	Total    int64 `json:"total"`
}

// IssueBreakdown counts issues last seen in [sinceMS, untilMS) by coarse status
// bucket (new / ongoing = other unresolved / resolved / ignored). projectID ""
// aggregates across every project. Used for the weekly report's stacked bar.
func (s *Store) IssueBreakdown(ctx context.Context, projectID string, sinceMS, untilMS int64) (Breakdown, error) {
	clause, cargs := projClause("project_id", projectID)
	q := `SELECT
	    COALESCE(SUM(CASE WHEN status = 'unresolved' AND substatus = 'new' THEN 1 ELSE 0 END), 0),
	    COALESCE(SUM(CASE WHEN status = 'unresolved' AND substatus <> 'new' THEN 1 ELSE 0 END), 0),
	    COALESCE(SUM(CASE WHEN status = 'resolved' THEN 1 ELSE 0 END), 0),
	    COALESCE(SUM(CASE WHEN status = 'ignored'  THEN 1 ELSE 0 END), 0)
	  FROM issues WHERE last_seen >= ? AND last_seen < ?` + clause
	args := append([]any{sinceMS, untilMS}, cargs...)
	var b Breakdown
	if err := s.db.QueryRowContext(ctx, q, args...).Scan(&b.New, &b.Ongoing, &b.Resolved, &b.Ignored); err != nil {
		return Breakdown{}, err
	}
	b.Total = b.New + b.Ongoing + b.Resolved + b.Ignored
	return b, nil
}

func projClause(col, projectID string) (string, []any) {
	if projectID == "" {
		return "", nil
	}
	return " AND " + col + " = ?", []any{projectID}
}

func (s *Store) summary(ctx context.Context, projectID string, sinceMS, untilMS int64) (Summary, error) {
	var sum Summary

	// Events (durable rollup, survives eviction).
	{
		c, a := projClause("scope_id", projectID)
		args := append([]any{}, a...)
		args = append(args, sinceMS, untilMS)
		row := s.db.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(count),0) FROM event_buckets
			 WHERE scope='project'`+c+` AND bucket_ts >= ? AND bucket_ts < ?`, args...)
		if err := row.Scan(&sum.Events); err != nil {
			return sum, err
		}
	}

	// New + unresolved issues active in the window.
	{
		c, a := projClause("project_id", projectID)
		newArgs := append([]any{}, a...)
		newArgs = append(newArgs, sinceMS, untilMS)
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM issues WHERE 1=1`+c+` AND first_seen >= ? AND first_seen < ?`,
			newArgs...).Scan(&sum.NewIssues); err != nil {
			return sum, err
		}
		openArgs := append([]any{}, a...)
		openArgs = append(openArgs, sinceMS)
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM issues WHERE status='unresolved'`+c+` AND last_seen >= ?`,
			openArgs...).Scan(&sum.UnresolvedIssues); err != nil {
			return sum, err
		}
	}

	// Crash-free sessions over the window (session_aggregates is in seconds).
	{
		c, a := projClause("project_id", projectID)
		args := append([]any{}, a...)
		args = append(args, sinceMS/1000, untilMS/1000)
		var crashed int64
		if err := s.db.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(sessions),0), COALESCE(SUM(sessions_crashed),0)
			 FROM session_aggregates WHERE 1=1`+c+` AND bucket_ts >= ? AND bucket_ts < ?`,
			args...).Scan(&sum.Sessions, &crashed); err != nil {
			return sum, err
		}
		sum.CrashFreeSessions = crashFreePct(sum.Sessions, crashed)
	}

	// Latency p95 + throughput over the window (durations pulled + sorted in Go,
	// matching internal/perf's percentile method).
	{
		c, a := projClause("project_id", projectID)
		args := append([]any{}, a...)
		args = append(args, float64(sinceMS))
		rows, err := s.db.QueryContext(ctx,
			`SELECT duration_ms FROM transactions WHERE 1=1`+c+` AND start_ms >= ?`, args...)
		if err != nil {
			return sum, err
		}
		var durs []float64
		for rows.Next() {
			var d float64
			if err := rows.Scan(&d); err != nil {
				_ = rows.Close()
				return sum, err
			}
			durs = append(durs, d)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return sum, err
		}
		_ = rows.Close()
		sort.Float64s(durs)
		sum.Transactions = int64(len(durs))
		sum.P95Ms = percentile(durs, 95)
		if mins := float64(untilMS-sinceMS) / 60_000; mins > 0 {
			sum.Tpm = float64(len(durs)) / mins
		}
	}

	// Uptime over the window across all monitors (ignore in-flight checks).
	{
		c, a := projClause("project_id", projectID)
		args := append([]any{}, a...)
		args = append(args, sinceMS, untilMS)
		var total, up int64
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*), COALESCE(SUM(CASE WHEN status IN ('up','ok') THEN 1 ELSE 0 END),0)
			 FROM uptime_results WHERE status <> 'in_progress'`+c+` AND checked_at >= ? AND checked_at < ?`,
			args...).Scan(&total, &up); err != nil {
			return sum, err
		}
		if total == 0 {
			sum.UptimePct = -1
		} else {
			sum.UptimePct = float64(up) / float64(total) * 100
		}
	}

	return sum, nil
}

func (s *Store) volume(ctx context.Context, projectID string, sinceMS, untilMS, stepMS int64) ([]Slot, error) {
	c, a := projClause("scope_id", projectID)
	args := append([]any{}, a...)
	args = append(args, sinceMS, untilMS)
	rows, err := s.db.QueryContext(ctx,
		`SELECT bucket_ts, count FROM event_buckets
		 WHERE scope='project'`+c+` AND bucket_ts >= ? AND bucket_ts < ?
		 ORDER BY bucket_ts ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tally := map[int64]int64{}
	for rows.Next() {
		var ts, count int64
		if err := rows.Scan(&ts, &count); err != nil {
			return nil, err
		}
		tally[floorTo(ts, stepMS)] += count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return fillSlots(tally, sinceMS, untilMS, stepMS), nil
}

func (s *Store) crashFree(ctx context.Context, projectID string, sinceMS, untilMS, stepMS int64) ([]CrashPoint, error) {
	c, a := projClause("project_id", projectID)
	args := append([]any{}, a...)
	args = append(args, sinceMS/1000, untilMS/1000)
	rows, err := s.db.QueryContext(ctx,
		`SELECT bucket_ts, sessions, sessions_crashed FROM session_aggregates
		 WHERE 1=1`+c+` AND bucket_ts >= ? AND bucket_ts < ? ORDER BY bucket_ts ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type pt struct{ sessions, crashed int64 }
	tally := map[int64]*pt{}
	any := false
	for rows.Next() {
		var sec, sessions, crashed int64
		if err := rows.Scan(&sec, &sessions, &crashed); err != nil {
			return nil, err
		}
		any = true
		key := floorTo(sec*1000, stepMS)
		p := tally[key]
		if p == nil {
			p = &pt{}
			tally[key] = p
		}
		p.sessions += sessions
		p.crashed += crashed
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !any {
		return []CrashPoint{}, nil
	}
	out := []CrashPoint{}
	for start := floorTo(sinceMS, stepMS); start < untilMS; start += stepMS {
		cp := CrashPoint{StartMS: start, Pct: -1}
		if p := tally[start]; p != nil {
			cp.Sessions = p.sessions
			cp.Crashed = p.crashed
			cp.Pct = crashFreePct(p.sessions, p.crashed)
		}
		out = append(out, cp)
	}
	return out, nil
}

func (s *Store) topIssues(ctx context.Context, projectID string, sinceMS, untilMS int64, limit int) ([]TopIssue, error) {
	c, a := projClause("i.project_id", projectID)
	// window args feed the correlated event-count subquery, then last_seen.
	args := []any{sinceMS, untilMS}
	args = append(args, a...)
	args = append(args, sinceMS, limit)
	rows, err := s.db.QueryContext(ctx,
		`SELECT i.id, i.short_id, i.project_id, i.calculated_type, i.calculated_value, i.level, i.status,
			(SELECT COALESCE(SUM(eb.count),0) FROM event_buckets eb
			 WHERE eb.scope='issue' AND eb.scope_id = i.id AND eb.bucket_ts >= ? AND eb.bucket_ts < ?) AS win
		 FROM issues i WHERE 1=1`+c+` AND i.last_seen >= ?
		 ORDER BY win DESC, i.last_seen DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TopIssue{}
	for rows.Next() {
		var t TopIssue
		if err := rows.Scan(&t.ID, &t.ShortID, &t.ProjectID, &t.Type, &t.Value, &t.Level, &t.Status, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// topTxns returns the slowest transactions by p95 latency. Count and p95 are
// computed in SQL via window functions, so we never materialize every duration
// in Go memory (the previous version loaded the whole window into a map and
// sorted it per render). The transactions table is already age-bounded by perf
// retention. p95 uses the same linear interpolation as percentile(): with rank
// r = 0.95·(cnt−1) over the sorted durations, it blends the two rows bracketing
// r (rn = ⌊r⌋+1 and +2), which collapses to a single row when r is integral.
func (s *Store) topTxns(ctx context.Context, projectID string, sinceMS int64, limit int) ([]TopTxn, error) {
	c, a := projClause("project_id", projectID)
	args := append([]any{}, a...)
	args = append(args, float64(sinceMS), limit)
	rows, err := s.db.QueryContext(ctx,
		`WITH ranked AS (
			SELECT project_id, txn, COALESCE(op,'') AS op, duration_ms,
			       ROW_NUMBER() OVER (PARTITION BY txn ORDER BY duration_ms) AS rn,
			       COUNT(*)     OVER (PARTITION BY txn)                     AS cnt
			FROM transactions
			WHERE 1=1`+c+` AND start_ms >= ?
		)
		SELECT MIN(project_id) AS project_id, txn, MAX(op) AS op, cnt AS count,
		       SUM(CASE WHEN rn = CAST(0.95*(cnt-1) AS INTEGER)+1
		                THEN duration_ms * (1 - (0.95*(cnt-1) - CAST(0.95*(cnt-1) AS INTEGER))) ELSE 0 END)
		     + SUM(CASE WHEN rn = CAST(0.95*(cnt-1) AS INTEGER)+2
		                THEN duration_ms * (0.95*(cnt-1) - CAST(0.95*(cnt-1) AS INTEGER)) ELSE 0 END) AS p95
		FROM ranked
		GROUP BY txn, cnt
		ORDER BY p95 DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TopTxn, 0, limit)
	for rows.Next() {
		var t TopTxn
		if err := rows.Scan(&t.ProjectID, &t.Transaction, &t.Op, &t.Count, &t.P95); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// perProject builds the global dashboard's per-project summary with a fixed
// number of queries (one per aggregate table) rather than 3 queries per project
// — the previous loop was O(projects) round-trips and dominated the overview at
// scale. Each aggregate is grouped by project and merged into the ordered slice.
func (s *Store) perProject(ctx context.Context, sinceMS, untilMS int64) ([]ProjectSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, slug FROM projects ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectSummary
	for rows.Next() {
		var ps ProjectSummary
		if err := rows.Scan(&ps.ProjectID, &ps.Name, &ps.Slug); err != nil {
			return nil, err
		}
		// Default to the "no session data" sentinel; the sessions query below
		// overrides it for projects that have any.
		ps.CrashFreeSessions = crashFreePct(0, 0)
		out = append(out, ps)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	idx := make(map[string]*ProjectSummary, len(out))
	for i := range out {
		idx[out[i].ProjectID] = &out[i]
	}

	// Events per project.
	if err := s.groupRows(ctx,
		`SELECT scope_id, COALESCE(SUM(count),0) FROM event_buckets
		 WHERE scope='project' AND bucket_ts >= ? AND bucket_ts < ? GROUP BY scope_id`,
		[]any{sinceMS, untilMS}, func(r *sql.Rows) error {
			var id string
			var n int64
			if err := r.Scan(&id, &n); err != nil {
				return err
			}
			if p := idx[id]; p != nil {
				p.Events = n
			}
			return nil
		}); err != nil {
		return nil, err
	}

	// Unresolved issues per project.
	if err := s.groupRows(ctx,
		`SELECT project_id, COUNT(*) FROM issues
		 WHERE status='unresolved' AND last_seen >= ? GROUP BY project_id`,
		[]any{sinceMS}, func(r *sql.Rows) error {
			var id string
			var n int64
			if err := r.Scan(&id, &n); err != nil {
				return err
			}
			if p := idx[id]; p != nil {
				p.UnresolvedIssues = n
			}
			return nil
		}); err != nil {
		return nil, err
	}

	// Crash-free sessions per project (session_aggregates.bucket_ts is seconds).
	if err := s.groupRows(ctx,
		`SELECT project_id, COALESCE(SUM(sessions),0), COALESCE(SUM(sessions_crashed),0)
		 FROM session_aggregates WHERE bucket_ts >= ? AND bucket_ts < ? GROUP BY project_id`,
		[]any{sinceMS / 1000, untilMS / 1000}, func(r *sql.Rows) error {
			var id string
			var sessions, crashed int64
			if err := r.Scan(&id, &sessions, &crashed); err != nil {
				return err
			}
			if p := idx[id]; p != nil {
				p.CrashFreeSessions = crashFreePct(sessions, crashed)
			}
			return nil
		}); err != nil {
		return nil, err
	}
	return out, nil
}

// groupRows runs a query and applies fn to each row, handling iteration cleanup.
func (s *Store) groupRows(ctx context.Context, query string, args []any, fn func(*sql.Rows) error) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// fillSlots turns a sparse {bucketStart: count} tally into a dense, ordered
// series spanning [sinceMS, untilMS) at stepMS resolution (empty buckets = 0).
func fillSlots(tally map[int64]int64, sinceMS, untilMS, stepMS int64) []Slot {
	out := []Slot{}
	for start := floorTo(sinceMS, stepMS); start < untilMS; start += stepMS {
		out = append(out, Slot{StartMS: start, Count: tally[start]})
	}
	return out
}

func floorTo(ms, step int64) int64 {
	if step <= 0 {
		return ms
	}
	return ms - (ms % step)
}

func crashFreePct(sessions, crashed int64) float64 {
	if sessions <= 0 {
		return -1
	}
	return (1 - float64(crashed)/float64(sessions)) * 100
}

// percentile returns the p-th percentile (0..100) of a sorted slice with linear
// interpolation (matches internal/perf).
func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	rank := (p / 100) * float64(n-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if lo == hi {
		return sorted[lo]
	}
	frac := rank - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}
