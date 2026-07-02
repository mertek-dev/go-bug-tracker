-- Tracks the last period a scheduled report was generated for, so a restart or a
-- more-frequent scheduler tick never sends the same weekly report twice. One row
-- per report kind (e.g. "weekly").
CREATE TABLE report_runs (
    kind       TEXT PRIMARY KEY,
    period_key TEXT NOT NULL,
    run_at     INTEGER NOT NULL
);
