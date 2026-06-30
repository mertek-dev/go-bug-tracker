-- Team membership: which users belong to which team. Used to resolve alert
-- recipients when an email channel targets a team. This is NOT access control —
-- every authenticated user can still see all teams/projects (membership/RBAC
-- remains deferred); it only drives notification routing.
CREATE TABLE team_members (
    team_id    TEXT NOT NULL REFERENCES teams(id),
    user_id    TEXT NOT NULL REFERENCES users(id),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (team_id, user_id)
);
CREATE INDEX idx_team_members_user ON team_members(user_id);
