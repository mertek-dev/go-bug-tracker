DROP INDEX IF EXISTS idx_events_trace;
ALTER TABLE events DROP COLUMN trace_id;
DROP TABLE IF EXISTS spans;
DROP TABLE IF EXISTS transactions;
