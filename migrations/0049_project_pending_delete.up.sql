-- Soft-delete for projects: a project is scheduled for deletion by stamping
-- pending_delete_at (epoch ms). While set, the project is hidden from normal
-- lists and rejects ingest, but its data is retained so it can be restored. A
-- background purge hard-deletes everything once the grace period elapses.
-- NULL = active (the normal state).
ALTER TABLE projects ADD COLUMN pending_delete_at INTEGER;
CREATE INDEX IF NOT EXISTS idx_projects_pending_delete ON projects(pending_delete_at);
