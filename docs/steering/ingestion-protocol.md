# Ingestion protocol (Sentry compatibility contract)

This is the authoritative spec for our Sentry-SDK-compatible intake. Sources: Sentry's developer
docs (develop.sentry.dev) and the bugsink reference implementation. Our compatibility tests in
`internal/ingest/testdata/` pin this behavior.

## 1. DSN

```
{PROTOCOL}://{PUBLIC_KEY}@{HOST}/{PROJECT_NUMBER}
e.g.  https://a1b2c3d4e5f6@bugs.example.com/42
```

- `PUBLIC_KEY` is the project's `sentry_key`. The secret-key segment
  (`{PUBLIC_KEY}:{SECRET_KEY}@`) is **deprecated**; the parser MUST NOT require it.
- `PROJECT_NUMBER` is the project's **numeric** id (the `projects.project_number` sequence). It is
  numeric — not the internal ULID — for maximum SDK compatibility (some SDKs validate that the DSN
  project id is an integer). All routes below use `{project_id}` to mean this number.
- We **generate** DSNs for each project from `BASE_URL` + `project_number` + `sentry_key`, shown in
  project settings with copy-paste SDK init snippets.

## 2. Endpoints (mounted under `/api/{project_id}/`)

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/api/{project_id}/envelope/` | **Modern, primary.** Newline-delimited envelope. |
| POST | `/api/{project_id}/store/`    | **Legacy.** A single bare event JSON body. |
| POST | `/api/{project_id}/security/` | CSP / security reports (browser-posted; auth via querystring). |

`OPTIONS` on these must return permissive CORS for browser SDKs
(`Access-Control-Allow-Origin: *`, allow `content-type`, `x-sentry-auth`, etc.).

## 3. Authentication — resolve `sentry_key`, then verify

Resolution order:
1. **Header** `X-Sentry-Auth`:
   `Sentry sentry_version=7, sentry_key=<public>, sentry_client=<name>/<ver>[, sentry_secret=…]`
2. **Querystring** (when the header can't be set, e.g. browsers/CSP):
   `?sentry_key=<public>&sentry_version=7&sentry_client=…`
3. **Envelope header** `dsn` (takes precedence if present and valid).

Parse the header by stripping the `Sentry ` prefix and splitting comma-separated `k=v` pairs. Then
resolve the project by the path `project_number` and verify the resolved `sentry_key` matches an
active `project_keys` row. On mismatch/not-found → `403` (body includes the expected DSN to aid
debugging, mirroring bugsink). `sentry_secret`/`sentry_timestamp` are ignored.

## 4. Envelope format

```
Envelope     = EnvelopeHeaders "\n" { Item }
Item         = ItemHeaders "\n" Payload "\n"?
```

- Every header line is a **single-line UTF-8 JSON object** terminated by `\n` (UNIX newline).
- The envelope header may be empty (`{}`). Recommended keys: `event_id`, `dsn`, `sdk`, `sent_at`.
- Item header **required** key: `type`. Optional: `length` (payload bytes), `content_type`,
  `filename`, `attachment_type`.
- If `length` is present, read exactly that many bytes; otherwise the payload runs to the next `\n`
  (or EOF). Declared `length` enables faster parsing — honor it.
- **Parsing is streaming**: never load the whole body into memory. Read header line → read payload
  by length-or-newline → dispatch → repeat.

### Item types

Handle: `event` (error), `transaction`, `attachment`, `session`, `sessions` (aggregates),
`client_report`, `check_in` (cron), `profile`. **Unknown types are skipped gracefully** (consume
their bytes, do not error). Per-type size caps apply (`MAX_EVENT_BYTES`, `MAX_ATTACHMENT_BYTES`).

### Example envelope

```
{"event_id":"9ec79c33ec9942ab8353589fcb2e04dc","dsn":"https://key@host/42","sent_at":"2026-06-23T10:00:00Z"}
{"type":"event","length":41,"content_type":"application/json"}
{"message":"hello world","level":"error"}
```

## 5. Content-encoding & size limits

- Support `Content-Encoding: gzip`, `deflate`, `br` (brotli). Decode as a **stream**.
- Enforce **two** caps to prevent decompression bombs:
  - `MAX_ENVELOPE_COMPRESSED_BYTES` on the raw (on-the-wire) stream.
  - `MAX_ENVELOPE_BYTES` on the decoded stream.
- Exceeding either → `413 Payload Too Large` (do not buffer the whole body to discover this; trip
  the cap mid-stream).

## 6. Event payload (Sentry v7) — fields we consume

Top level: `event_id`, `timestamp`, `platform`, `level` (`fatal|error|warning|info|debug`),
`logger`, `transaction`, `server_name`, `release`, `dist`, `environment`, `tags` (map),
`extra` (map), `fingerprint` (array, may contain `{{ default }}`), `sdk` ({name,version}),
`request`, `user`, `contexts` (device/os/browser/runtime/app/trace), `breadcrumbs.values[]`.

Error data: `exception.values[]` — each `{ type, value, mechanism.synthetic, module,
stacktrace.frames[] }`. Frame: `filename, abs_path, module, function, lineno, colno,
in_app, context_line, pre_context[], post_context[]`. Fallback to `logentry.message` /
top-level `message` when there is no exception.

We **store the raw JSON** and **derive** denormalized columns (calculated type/value, last in-app
frame file/module/function) for fast issue lists. See `docs/steering/domain-model.md`.

## 7. Transactions / sessions / check-ins (pillar items)

- `transaction` items carry `spans[]`, `contexts.trace` (`trace_id`, `span_id`, `parent_span_id`),
  `start_timestamp`, `timestamp`. Assembled into traces in `internal/performance`.
- `session`/`sessions` items feed release health in `internal/releases`.
- `check_in` items (cron) feed `internal/monitors`.
- `profile` items feed profiling/flamegraphs.

## 8. Rate limiting

When a project or the install is over quota, respond `429 Too Many Requests` with:
```
X-Sentry-Rate-Limits: <retry_after>:<categories>:<scope>:<reason_code>
e.g.  60:error;transaction:project:quota_exceeded
```
Fall back to `Retry-After: <seconds>` when categories don't apply. SDKs honor these and back off.

## 9. Responses

- Accepted: `200 {"id": "<event_id>"}` (envelope returns the event id; `store` returns the id too).
- Auth failure: `403`. Oversized: `413`. Quota: `429`. Malformed envelope: `400`.
- **Never** block the response on grouping/storage — those happen in digest after `200`.

## 10. Client reports

`client_report` items report SDK-side dropped events (`discarded_events[]`). Record counts for
observability; they do not create issues.
