DROP INDEX IF EXISTS idx_projects_pending_delete;
ALTER TABLE projects DROP COLUMN pending_delete_at;
