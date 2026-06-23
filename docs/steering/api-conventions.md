# API conventions (internal REST API)

Two distinct API surfaces:
1. **Ingest API** — Sentry-compatible, under `/api/{project_id}/…` (see `ingestion-protocol.md`).
   Its shapes are dictated by Sentry SDKs; conventions below do NOT apply to it.
2. **App API** — our own REST API under `/api/_/…`, consumed by the SPA and by API tokens. This
   document governs the App API. `docs/openapi.yaml` is its contract.

> The `/_/` prefix namespaces our API away from the Sentry `/{project_id}/` ingest routes so a
> project can never have an id that collides with an app route.

## Base & versioning

- Base path: `/api/_/`. Breaking changes introduce `/api/_/v2/` rather than mutating v1.
- JSON only. `Content-Type: application/json`. UTF-8.

## Success envelope

```json
{ "data": <payload>, "meta": { ... optional ... } }
```
Lists return `data: [...]` plus a `meta.page` cursor block.

## Error envelope

```json
{ "error": { "code": "issue_not_found", "message": "Issue not found", "details": { } } }
```
- `code` is a stable machine string (snake_case); `message` is human-readable (server English; the
  SPA localizes by `code` where it matters).
- HTTP status mirrors the class: `400` validation, `401` unauthenticated, `403` forbidden,
  `404` not found, `409` conflict, `422` semantic validation, `429` rate limited, `500` internal.
- Validation errors put per-field info in `details.fields: { field: code }`.

## Pagination

- **Cursor-based** (stable under inserts; events stream constantly):
  `GET /api/_/projects/{id}/issues?cursor=<opaque>&limit=50`.
- Response `meta.page = { next: "<cursor>|null", prev: "<cursor>|null" }`.
- `limit` capped server-side (default 50, max 100).

## Filtering & sorting

- Issue list filters via querystring: `status`, `level`, `environment`, `release`, `query`
  (free-text + `key:value` tag syntax, e.g. `is:unresolved browser:chrome`), `sort`
  (`last_seen|first_seen|events|users`), `stats_period` (`24h|14d|…`).
- The SPA mirrors these into the URL via `nuqs` so views are shareable.

## Auth

- **Session cookie** (SPA): `HttpOnly`, `Secure` (prod), `SameSite=Lax`. CSRF token required on
  unsafe methods (double-submit / header token).
- **API token** (programmatic): `Authorization: Bearer <token>`; scoped (see `domain-model.md`).
- Unauthenticated app endpoints: only `POST /api/_/auth/login`, setup, password-reset.

## Resource conventions

- Plural nouns: `/projects`, `/projects/{id}/issues`, `/issues/{id}/events`, `/releases`, `/monitors`.
- State changes are explicit sub-actions, not PATCH soup:
  `POST /issues/{id}/resolve`, `/issues/{id}/mute`, `/issues/{id}/assign`.
- Timestamps are ISO-8601 strings in responses (epoch-millis internally).

## Conventions for handlers

- Validate at the edge (transport), delegate to a domain service, map domain errors to the envelope
  in `internal/transport/http/error.go`. Handlers never touch SQL directly.
- Every new/changed endpoint updates `docs/openapi.yaml` in the same change and passes
  `bunx @redocly/cli lint docs/openapi.yaml`.
