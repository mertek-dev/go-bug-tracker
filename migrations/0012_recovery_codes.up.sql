-- Phase 5: one-time 2FA recovery (backup) codes. Only unused codes are stored
-- (hashed); consuming a code deletes its row.
CREATE TABLE recovery_codes (
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash  TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, code_hash)
);
