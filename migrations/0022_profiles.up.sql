-- Phase 8: profiling. One row per captured profile (Sentry sample format v1).
-- The raw profile JSON (frames/stacks/samples) is stored in the content-addressed
-- blob store; this row keeps the metadata + linkage to a transaction/trace and
-- the blob key. Profiles are sampled by the SDK and evicted on the perf-style
-- profile clock (profile_retention_days), independent of error retention.
CREATE TABLE profiles (
    id             TEXT    NOT NULL PRIMARY KEY,
    event_id       TEXT    NOT NULL,             -- profile event_id (idempotency)
    project_id     TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    trace_id       TEXT,                          -- transaction.trace_id (trace linkage)
    transaction_id TEXT,                          -- transaction.id (the tx event_id)
    txn            TEXT,                          -- transaction name (e.g. "GET /users/:id")
    blob_key       TEXT    NOT NULL,             -- sha256 key into the blob store
    duration_ms    REAL    NOT NULL,             -- profile wall-clock duration
    sample_count   INTEGER NOT NULL,
    thread_count   INTEGER NOT NULL,
    environment    TEXT,
    release        TEXT,
    platform       TEXT,
    received_at    INTEGER NOT NULL              -- epoch ms; profile eviction clock
);
CREATE INDEX idx_profiles_evict ON profiles(project_id, received_at);
CREATE INDEX idx_profiles_trace ON profiles(project_id, trace_id);
CREATE INDEX idx_profiles_txn ON profiles(project_id, txn, received_at DESC);
CREATE UNIQUE INDEX idx_profiles_dedup ON profiles(project_id, event_id);
