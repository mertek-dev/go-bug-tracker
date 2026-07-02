-- Per-day uptime rollup. The status page renders up to 90 daily buckets per
-- monitor; computing them by scanning every raw uptime_results row is costly for
-- high-frequency monitors (e.g. a 30s interval = ~2.9k rows/day). The poller
-- instead maintains this rollup incrementally (one row per monitor per day), so
-- the read path aggregates a handful of rows. `day` is the epoch-day
-- (checked_at_ms / 86_400_000); `down` counts non-"up" terminal results.
CREATE TABLE uptime_daily (
    monitor_id TEXT    NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    day        INTEGER NOT NULL,
    total      INTEGER NOT NULL DEFAULT 0,
    down       INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (monitor_id, day)
);

-- Backfill from existing raw results (uptime results are terminal up|down).
INSERT INTO uptime_daily (monitor_id, day, total, down)
SELECT monitor_id,
       checked_at / 86400000 AS day,
       COUNT(*),
       SUM(CASE WHEN status <> 'up' THEN 1 ELSE 0 END)
FROM uptime_results
GROUP BY monitor_id, checked_at / 86400000;
