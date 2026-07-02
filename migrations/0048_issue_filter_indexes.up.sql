-- Backs the issue-list "regressed in release" filter, which correlates
-- turning_points by (issue_id, kind, release); the existing index was
-- (issue_id) alone, forcing a per-issue scan of that issue's turning points.
CREATE INDEX IF NOT EXISTS idx_turning_points_issue_kind_release
    ON turning_points(issue_id, kind, release);

-- Note: no priority/substatus/assignee indexes are added here on purpose. The
-- dominant issue-list query filters by status and sorts by last_seen, already
-- covered by idx_issues_project_status(project_id, status, last_seen); those
-- extra filters are residual predicates on that range. `issues` is updated on
-- every event (last_seen), so adding more secondary indexes to it amplifies
-- writes on the hottest table for marginal read benefit. Revisit only if a
-- specific filtered view is measured to be slow.
--
-- The environment/tag filter (issue_tags EXISTS by issue_id+key+value) is
-- already covered by that table's PRIMARY KEY (issue_id, key, value).
