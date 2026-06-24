DROP INDEX IF EXISTS idx_projects_team;
ALTER TABLE projects DROP COLUMN team_id;
DROP TABLE IF EXISTS teams;
