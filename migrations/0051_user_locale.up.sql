-- Per-user preferred language for server-rendered emails (alerts, weekly report,
-- password reset). Mirrors the frontend locales (en, vi); falls back to 'en'.
ALTER TABLE users ADD COLUMN locale TEXT NOT NULL DEFAULT 'en';
