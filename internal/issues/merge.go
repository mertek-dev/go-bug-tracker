package issues

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrMergeInvalid is returned when a merge request is malformed (no sources,
// target among sources, or a cross-project mix).
var ErrMergeInvalid = errors.New("invalid merge request")

// Similar returns up to limit issues in the same project that look related to
// the given issue — same error type (preferred), or the same culprit. A simple,
// explainable heuristic; excludes the issue itself.
func (r *repo) Similar(ctx context.Context, issueID string, limit int) ([]Issue, error) {
	base, err := r.Get(ctx, issueID)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+issueColumns+` FROM issues
		 WHERE project_id = ? AND id != ?
		   AND (calculated_type = ? OR (culprit != '' AND culprit = ?))
		 ORDER BY (calculated_type = ?) DESC, last_seen DESC
		 LIMIT ?`,
		base.ProjectID, base.ID, base.Type, base.Culprit, base.Type, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Issue
	for rows.Next() {
		i, err := scanIssue(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *i)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// Merge folds the source issues into the target: their groupings, events and
// per-issue aggregates are repointed/merged onto the target, the target's
// denormalized counters are recomputed, and the now-empty source issues are
// deleted. Future events whose grouping matched a source land in the target
// (the grouping rows now point there). All in one transaction.
func (r *repo) Merge(ctx context.Context, targetID string, sourceIDs []string) error {
	if len(sourceIDs) == 0 {
		return ErrMergeInvalid
	}
	args := make([]any, len(sourceIDs))
	for i, id := range sourceIDs {
		if id == targetID {
			return ErrMergeInvalid
		}
		args[i] = id
	}
	in := "(" + placeholders(len(sourceIDs)) + ")"

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Repoint the rows that carry issue_id directly.
	for _, t := range []string{"events", "groupings", "comments", "turning_points"} {
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf("UPDATE %s SET issue_id = ? WHERE issue_id IN %s", t, in),
			append([]any{targetID}, args...)...); err != nil {
			return err
		}
	}

	// Merge the aggregate tables onto the target, then drop the source rows.
	merges := []string{
		`INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen)
		 SELECT ?, key, value, times_seen, last_seen FROM issue_tags WHERE issue_id IN ` + in + `
		 ON CONFLICT(issue_id, key, value) DO UPDATE SET
		   times_seen = times_seen + excluded.times_seen,
		   last_seen = MAX(last_seen, excluded.last_seen)`,
		`INSERT OR IGNORE INTO issue_users (issue_id, user_key)
		 SELECT ?, user_key FROM issue_users WHERE issue_id IN ` + in,
		`INSERT INTO event_buckets (scope, scope_id, bucket_ts, count)
		 SELECT 'issue', ?, bucket_ts, count FROM event_buckets WHERE scope = 'issue' AND scope_id IN ` + in + `
		 ON CONFLICT(scope, scope_id, bucket_ts) DO UPDATE SET count = count + excluded.count`,
		`INSERT OR IGNORE INTO issue_user_buckets (issue_id, bucket_ts, user_key)
		 SELECT ?, bucket_ts, user_key FROM issue_user_buckets WHERE issue_id IN ` + in,
		`INSERT OR IGNORE INTO issue_seen (issue_id, user_id, last_seen)
		 SELECT ?, user_id, last_seen FROM issue_seen WHERE issue_id IN ` + in,
		`INSERT OR IGNORE INTO issue_subscriptions (issue_id, user_id, subscribed, reason, created_at)
		 SELECT ?, user_id, subscribed, reason, created_at FROM issue_subscriptions WHERE issue_id IN ` + in,
	}
	for _, q := range merges {
		if _, err := tx.ExecContext(ctx, q, append([]any{targetID}, args...)...); err != nil {
			return err
		}
	}

	// Recompute the target's counters from the (now-merged) source counters +
	// the deduped user set. Read before deleting the sources. The statement has
	// four `IN (sources)` subqueries followed by the target id.
	counterArgs := make([]any, 0, len(args)*4+1)
	for i := 0; i < 4; i++ {
		counterArgs = append(counterArgs, args...)
	}
	counterArgs = append(counterArgs, targetID)
	if _, err := tx.ExecContext(ctx,
		`UPDATE issues SET
		   times_seen = times_seen + COALESCE((SELECT SUM(times_seen) FROM issues WHERE id IN `+in+`), 0),
		   stored_event_count = stored_event_count + COALESCE((SELECT SUM(stored_event_count) FROM issues WHERE id IN `+in+`), 0),
		   first_seen = MIN(first_seen, COALESCE((SELECT MIN(first_seen) FROM issues WHERE id IN `+in+`), first_seen)),
		   last_seen = MAX(last_seen, COALESCE((SELECT MAX(last_seen) FROM issues WHERE id IN `+in+`), last_seen))
		 WHERE id = ?`,
		counterArgs...); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE issues SET users_seen = (SELECT COUNT(*) FROM issue_users WHERE issue_id = ?) WHERE id = ?`,
		targetID, targetID); err != nil {
		return err
	}

	// Drop the source rows from aggregates not keyed for repoint + the FTS index,
	// then delete the source issues themselves.
	drops := []string{
		"DELETE FROM issue_tags WHERE issue_id IN " + in,
		"DELETE FROM issue_users WHERE issue_id IN " + in,
		"DELETE FROM event_buckets WHERE scope = 'issue' AND scope_id IN " + in,
		"DELETE FROM issue_user_buckets WHERE issue_id IN " + in,
		"DELETE FROM issue_seen WHERE issue_id IN " + in,
		"DELETE FROM issue_subscriptions WHERE issue_id IN " + in,
		"DELETE FROM issues_fts WHERE issue_id IN " + in,
		"DELETE FROM issues WHERE id IN " + in,
	}
	for _, q := range drops {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
