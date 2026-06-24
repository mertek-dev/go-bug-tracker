-- Teams: an organizational grouping for projects. Membership/RBAC is deferred —
-- for now every authenticated user can see all teams and projects.

CREATE TABLE teams (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    slug       TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL
);

ALTER TABLE projects ADD COLUMN team_id TEXT REFERENCES teams(id);
CREATE INDEX idx_projects_team ON projects(team_id);
