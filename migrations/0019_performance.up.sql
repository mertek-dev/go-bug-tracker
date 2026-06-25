-- Phase 7: performance & tracing. Transactions (sampled by the SDK, stored in
-- full) and their spans, evicted on the perf clock (perf_retention_days),
-- separate from error retention. Errors link to traces via events.trace_id.
CREATE TABLE transactions (
    id             TEXT    NOT NULL PRIMARY KEY,
    event_id       TEXT    NOT NULL,
    project_id     TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    trace_id       TEXT    NOT NULL,
    span_id        TEXT    NOT NULL,
    parent_span_id TEXT,
    txn            TEXT    NOT NULL,            -- transaction name (e.g. "GET /users/:id")
    op             TEXT,                         -- contexts.trace.op
    status         TEXT,
    environment    TEXT,
    release        TEXT,
    platform       TEXT,
    start_ms       REAL    NOT NULL,             -- epoch ms (sub-ms precision)
    end_ms         REAL    NOT NULL,
    duration_ms    REAL    NOT NULL,
    received_at    INTEGER NOT NULL              -- epoch ms; perf eviction clock
);
CREATE INDEX idx_transactions_name ON transactions(project_id, txn, start_ms DESC);
CREATE INDEX idx_transactions_trace ON transactions(trace_id);
CREATE INDEX idx_transactions_evict ON transactions(project_id, received_at);

CREATE TABLE spans (
    id             TEXT    NOT NULL PRIMARY KEY,
    transaction_id TEXT    NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    project_id     TEXT    NOT NULL,
    trace_id       TEXT    NOT NULL,
    span_id        TEXT    NOT NULL,
    parent_span_id TEXT,
    op             TEXT,
    description    TEXT,
    status         TEXT,
    start_ms       REAL    NOT NULL,
    end_ms         REAL    NOT NULL,
    duration_ms    REAL    NOT NULL
);
CREATE INDEX idx_spans_transaction ON spans(transaction_id);
CREATE INDEX idx_spans_trace ON spans(project_id, trace_id);

-- Link error events to their distributed trace (contexts.trace.trace_id).
ALTER TABLE events ADD COLUMN trace_id TEXT;
CREATE INDEX idx_events_trace ON events(project_id, trace_id);
