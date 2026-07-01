-- Password reset: short-lived, single-use tokens emailed to a user who forgot
-- their password. Only the SHA-256 hash of the token is stored (the raw token
-- lives only in the emailed link), mirroring auth_sessions / recovery_codes.
CREATE TABLE password_reset_tokens (
    token_hash TEXT    NOT NULL PRIMARY KEY,
    user_id    TEXT    NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX idx_password_reset_user ON password_reset_tokens(user_id);
CREATE INDEX idx_password_reset_expires ON password_reset_tokens(expires_at);
