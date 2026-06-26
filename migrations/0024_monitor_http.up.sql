-- Uptime monitors gain custom request headers + auth (Basic/Bearer). The auth
-- secret is stored as-is (self-hosted) and never returned by the API.
ALTER TABLE monitors ADD COLUMN headers TEXT NOT NULL DEFAULT '';       -- JSON object {name: value}
ALTER TABLE monitors ADD COLUMN auth_type TEXT NOT NULL DEFAULT '';     -- '' | basic | bearer
ALTER TABLE monitors ADD COLUMN auth_username TEXT NOT NULL DEFAULT '';
ALTER TABLE monitors ADD COLUMN auth_secret TEXT NOT NULL DEFAULT '';
