-- Monitors: cron check-in monitoring + uptime checks. One row per monitor;
-- cron-only and uptime-only columns coexist (type discriminates). check_ins and
-- uptime_results hold the per-monitor history.
CREATE TABLE monitors (
    id           TEXT    NOT NULL PRIMARY KEY,
    project_id   TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    slug         TEXT    NOT NULL,
    name         TEXT    NOT NULL DEFAULT '',
    type         TEXT    NOT NULL,                      -- 'cron' | 'uptime'
    status       TEXT    NOT NULL DEFAULT 'unknown',    -- cron: ok|missed|timeout|error|unknown ; uptime: up|down|unknown
    enabled      INTEGER NOT NULL DEFAULT 1,

    -- cron schedule
    schedule_type  TEXT    NOT NULL DEFAULT '',          -- 'crontab' | 'interval'
    schedule       TEXT    NOT NULL DEFAULT '',          -- crontab string OR interval count
    schedule_unit  TEXT    NOT NULL DEFAULT '',          -- interval unit: minute|hour|day|week
    checkin_margin INTEGER NOT NULL DEFAULT 0,           -- minutes of grace before "missed"
    max_runtime    INTEGER NOT NULL DEFAULT 0,           -- minutes; in_progress beyond this → "timeout"
    timezone       TEXT    NOT NULL DEFAULT 'UTC',

    -- uptime config
    url              TEXT    NOT NULL DEFAULT '',
    method           TEXT    NOT NULL DEFAULT 'GET',
    interval_seconds INTEGER NOT NULL DEFAULT 60,
    timeout_ms       INTEGER NOT NULL DEFAULT 10000,
    expected_status  INTEGER NOT NULL DEFAULT 0,         -- 0 = any 2xx

    -- bookkeeping
    last_check_at    INTEGER,                            -- ms: last check-in (cron) or poll (uptime)
    last_duration_ms REAL,                               -- last check-in duration (cron) or latency (uptime)
    next_expected_at INTEGER,                            -- cron: when the next check-in is due
    last_poll_at     INTEGER,                            -- uptime: last poll time (schedules the next)
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL,
    UNIQUE(project_id, slug)
);
CREATE INDEX idx_monitors_project ON monitors(project_id, type);
CREATE INDEX idx_monitors_due ON monitors(enabled, type, next_expected_at);

CREATE TABLE check_ins (
    id           TEXT    NOT NULL PRIMARY KEY,
    monitor_id   TEXT    NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    project_id   TEXT    NOT NULL,
    check_in_id  TEXT    NOT NULL DEFAULT '',            -- SDK correlation id (in_progress → ok/error reuse it)
    status       TEXT    NOT NULL,                        -- in_progress|ok|error|missed|timeout
    duration_ms  REAL,
    environment  TEXT    NOT NULL DEFAULT '',
    expected_at  INTEGER,                                 -- set on synthetic "missed" check-ins
    created_at   INTEGER NOT NULL
);
CREATE INDEX idx_check_ins_monitor ON check_ins(monitor_id, created_at DESC);

CREATE TABLE uptime_results (
    id           TEXT    NOT NULL PRIMARY KEY,
    monitor_id   TEXT    NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    project_id   TEXT    NOT NULL,
    status       TEXT    NOT NULL,                        -- up|down
    status_code  INTEGER NOT NULL DEFAULT 0,
    latency_ms   INTEGER NOT NULL DEFAULT 0,
    error        TEXT    NOT NULL DEFAULT '',
    checked_at   INTEGER NOT NULL
);
CREATE INDEX idx_uptime_results_monitor ON uptime_results(monitor_id, checked_at DESC);
