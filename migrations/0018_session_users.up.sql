-- Phase 6: crash-free *users*. A dedup set of the distinct users (session `did`)
-- seen per release, with a flag marking any user who ever had a crashed session.
-- crash-free users % = 1 - (distinct crashed users / distinct users). Only single
-- `session` items carry a `did`; pre-aggregated `sessions` items don't, so they
-- don't contribute user counts (matching Sentry).
CREATE TABLE session_users (
    project_id TEXT    NOT NULL,
    release    TEXT    NOT NULL,
    did        TEXT    NOT NULL,
    crashed    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (project_id, release, did)
);
