# Security model

## Identities & access

- **Users + Teams.** Users have a global role: `admin` (manage users, projects, settings) or
  `member` (use all projects). Projects belong to a **Team** (organizational grouping). Per-team
  membership and access isolation are deferred — any authenticated user can currently see all teams
  and projects.
- **Ingest auth** is separate from user auth: it authenticates a *project* via its `sentry_key`
  (public DSN key), never a user. A leaked DSN key allows **sending** events to that project only
  (the documented Sentry threat model); it grants no read access. Keys are rotatable per project.

## Authentication

- Passwords hashed with **argon2id** (`golang.org/x/crypto/argon2`), per-hash salt, tuned params.
- **Sessions**: opaque random id in an `HttpOnly`, `Secure` (prod), `SameSite=Lax` cookie; stored
  server-side with expiry; rotating `SESSION_SECRET` invalidates all.
- **API tokens**: random, shown once, **stored hashed**, scoped, revocable.
- **2FA (TOTP)** in a later phase; `totp_secret` column reserved. **SSO/SAML** later still.

## Authorization

- App API requires an authenticated session or a token with the required scope.
- Project-scoped reads/writes check the project exists; any authenticated member may access any
  project regardless of team (team-based access isolation is a future enhancement); admin-only for
  destructive project ops.

## Web protections

- **CSRF**: token required on unsafe App API methods (cookie auth). Bearer-token requests are exempt
  (no ambient cookie). Ingest endpoints are exempt (token-style `sentry_key` auth, CORS-open by design).
- **CORS**: ingest endpoints allow `*` (browser SDKs need this); App API is same-origin only.
- Security headers: `X-Content-Type-Options: nosniff`, `Referrer-Policy`, a CSP for the SPA,
  `X-Frame-Options: DENY`.
- Cookies `Secure` + HSTS when `ENV=production` and served over TLS (terminate TLS at a proxy).

## Input safety (ingest is hostile by default)

- Treat all event data as untrusted attacker-controlled input.
- **Decompression-bomb guard**: enforce both compressed and decompressed size caps; trip mid-stream.
- **Resource caps**: per-event, per-attachment, per-envelope byte limits; max frames/breadcrumbs
  retained; reject malformed envelopes with `400` (no partial commits).
- **Quota / rate limit**: per-project + global, returning `429` — also a DoS backstop.
- **Stored-XSS**: event fields (messages, stack frames, tags) render in the SPA — escape on render;
  the SPA treats all event content as untrusted text, never `dangerouslySetInnerHTML` on it.
- **SQL injection**: parameterized queries only; never string-build SQL with event data.
- **Path traversal**: blob keys are content hashes, never client-supplied paths; source-map artifact
  names are sanitized before any filesystem use.
- **SSRF**: uptime checks and outbound webhooks/Slack call user-supplied URLs — block private/link-
  local/loopback ranges by default, with an allowlist override; cap redirects and timeouts.

## Secrets & PII

- Secrets (`SESSION_SECRET`, SMTP creds, Slack secrets) come from env, never logged.
- **PII**: events may carry user data. SDKs scrub by default; we additionally support server-side
  **data scrubbing** rules (later phase) for sensitive keys (passwords, tokens, auth headers, CC #s)
  before storage. Document retention so operators can meet their obligations.

## Auditing & deletion

- Sensitive actions (user/role changes, project/key deletion, token creation) write an audit record.
- Project deletion removes its issues/events/blobs (cascade); event eviction is the routine path.
