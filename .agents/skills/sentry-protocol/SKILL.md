---
name: sentry-protocol
description: Sentry SDK ingest protocol cheat-sheet (DSN, auth, envelope, rate limits)
---

# Sentry ingest protocol — quick reference

Authoritative detail lives in `docs/steering/ingestion-protocol.md`. This is the cheat-sheet.

## DSN
`{PROTOCOL}://{PUBLIC_KEY}@{HOST}/{PROJECT_ID}` — secret key is deprecated/optional; parser MUST NOT
require it. `PUBLIC_KEY` is our project's `sentry_key`. Build DSNs from `BASE_URL` + project.

## Endpoints (mounted under `/api/{project_id}/`)
- `POST /api/{project_id}/envelope/` — modern, primary.
- `POST /api/{project_id}/store/` — legacy single-event (bare event JSON, gzip/deflate).
- `POST /api/{project_id}/security/` — CSP/security reports (auth via `?sentry_key=`).

## Auth (resolve `sentry_key`, then verify against project)
1. `X-Sentry-Auth: Sentry sentry_version=7, sentry_key=<pub>, sentry_client=<name>/<ver>, ...`
2. else querystring `?sentry_key=<pub>&sentry_version=7&...`
3. else envelope header `dsn`.
Look up project by `(project_id, sentry_key)`; 401/403 if mismatch.

## Envelope grammar
```
Envelope = Headers "\n" { Item }
Item     = ItemHeaders "\n" Payload "\n"?
```
All headers are single-line UTF-8 JSON. Item header `length` (bytes) is optional; if absent the
payload runs to the next `\n`. Item `type` ∈ {event, transaction, attachment, session, sessions,
client_report, check_in, profile, ...}. Skip unknown item types gracefully.

## Content-encoding
Support `gzip`, `deflate`, `br`. Enforce BOTH a compressed-size cap and a decompressed-size cap
(decompression-bomb guard).

## Rate limiting
On quota exceed return `429` with `X-Sentry-Rate-Limits: retry_after:categories:scope:reason:...`
(or `Retry-After`). SDKs back off per category.

## Response
`200 {"id":"<event_id>"}` on accept. Never block on grouping — enqueue to digest.
