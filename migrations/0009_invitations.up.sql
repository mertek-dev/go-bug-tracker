-- Phase 5: user invitations. An admin invites by email + role; the invitee opens
-- the signed link, sets a password, and becomes an active user. Single org, so no
-- team scoping here.
CREATE TABLE invitations (
    id          TEXT    NOT NULL PRIMARY KEY,
    email       TEXT    NOT NULL,
    role        TEXT    NOT NULL DEFAULT 'member',
    token       TEXT    NOT NULL UNIQUE,
    invited_by  TEXT    REFERENCES users(id) ON DELETE SET NULL,
    created_at  INTEGER NOT NULL,
    expires_at  INTEGER NOT NULL,
    accepted_at INTEGER
);
CREATE INDEX idx_invitations_email ON invitations(email) WHERE accepted_at IS NULL;
