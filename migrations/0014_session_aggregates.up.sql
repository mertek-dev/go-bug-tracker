-- Phase 6: session health rollups. Per (project, release, environment, hour),
-- terminal session counts feed crash-free rate + adoption. Distinct-user
-- (crash-free users) is intentionally not tracked — sessions only, for simplicity.
CREATE TABLE session_aggregates (
    project_id        TEXT    NOT NULL,
    release           TEXT    NOT NULL,
    environment       TEXT    NOT NULL DEFAULT '',
    bucket_ts         INTEGER NOT NULL,
    sessions          INTEGER NOT NULL DEFAULT 0,
    sessions_crashed  INTEGER NOT NULL DEFAULT 0,
    sessions_errored  INTEGER NOT NULL DEFAULT 0,
    sessions_abnormal INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (project_id, release, environment, bucket_ts)
);
CREATE INDEX idx_session_aggregates_release ON session_aggregates(project_id, release);
