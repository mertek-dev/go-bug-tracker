-- Indexes supporting retention/housekeeping sweeps (Tier 1 stability). Each
-- backs a periodic time-based DELETE (or the per-project event count) so the
-- sweep is an index range-delete rather than a full table scan.

-- Retention sweep counts/orders a project's events by age.
CREATE INDEX IF NOT EXISTS idx_events_project_received ON events(project_id, received_at);

-- Housekeeping prunes these by their time column (across all rows).
CREATE INDEX IF NOT EXISTS idx_event_buckets_ts       ON event_buckets(bucket_ts);
CREATE INDEX IF NOT EXISTS idx_issue_user_buckets_ts  ON issue_user_buckets(bucket_ts);
CREATE INDEX IF NOT EXISTS idx_flag_changes_changed   ON flag_changes(changed_at);
CREATE INDEX IF NOT EXISTS idx_alert_deliveries_created ON alert_deliveries(created_at);
CREATE INDEX IF NOT EXISTS idx_check_ins_created      ON check_ins(created_at);

-- Pruning completed/failed jobs by age.
CREATE INDEX IF NOT EXISTS idx_jobs_status_created    ON jobs(status, created_at);
