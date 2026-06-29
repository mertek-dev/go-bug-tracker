-- Phase 13: per-issue distinct-users-over-time. Each row marks that a user_key
-- was seen for an issue in a given hour; COUNT(DISTINCT user_key) per time
-- bucket gives the affected-users time series (complements event_buckets, which
-- counts events). Durable like event_buckets (not evicted with events).
CREATE TABLE issue_user_buckets (
    issue_id  TEXT    NOT NULL,
    bucket_ts INTEGER NOT NULL, -- epoch ms, floored to the hour
    user_key  TEXT    NOT NULL,
    PRIMARY KEY (issue_id, bucket_ts, user_key)
);
CREATE INDEX idx_issue_user_buckets ON issue_user_buckets(issue_id, bucket_ts);
