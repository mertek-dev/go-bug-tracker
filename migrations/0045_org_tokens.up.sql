-- Organization auth tokens: org-scoped bearer tokens NOT tied to a user, for
-- CI/automation (create releases, associate commits, upload source maps). Like
-- api_tokens, only the SHA-256 hash is stored; the raw value is shown once.
-- created_by is informational (which admin minted it) and survives that user's
-- deletion. Single-org app, so no org_id column.
CREATE TABLE org_tokens (
    id           TEXT NOT NULL PRIMARY KEY,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    created_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER
);
