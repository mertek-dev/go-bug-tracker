-- Phase 5: track whether a user has confirmed TOTP 2FA (totp_secret already exists).
ALTER TABLE users ADD COLUMN totp_enabled INTEGER NOT NULL DEFAULT 0;
