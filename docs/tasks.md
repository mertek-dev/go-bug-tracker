# Tasks

Granular checklist tied to `docs/roadmap.md`. Mark `[x]` done, `[~]` in-progress, `[-]` dropped
(with a one-line note). Update after each finished step. Phases unlock roughly in order, but UI and
backend tasks within a phase can interleave.

## Phase 0 — Foundations
- [x] `internal/config`: typed config struct + env parsing (godotenv in dev) + validation (required `SESSION_SECRET`, `BASE_URL`)
- [x] `internal/log`: slog setup (level from env, JSON in prod, text in dev)
- [x] `internal/ids`: ULID generator + tests
- [x] `internal/storage/sqlite`: open (WAL, busy_timeout), golang-migrate runner (non-cgo `modernc`/`sqlite` driver, embedded `migrations.FS` via iofs)
- [x] `migrations/0001_init`: users, auth_sessions, api_tokens, projects (incl. `project_number` UNIQUE + `next_short_id`), project_keys
- [x] `cmd/server`: bootstrap (config→db→migrate→pool→http), graceful shutdown, `migrate` subcommand
- [x] `internal/jobs`: jobs table migration (0002), enqueue/dequeue(lease)/complete/fail, worker pool, exp backoff, tests (`-race`)
- [x] `internal/transport/http`: Fiber `Server` (only Fiber importer), middleware (request-id, logging, recover, **CSRF**, **session auth**), `/healthz` (DB ping), error envelope
- [x] frontend serving (NOT embedded): `DIST_DIR` static serving via Fiber filesystem middleware + SPA fallback; `cmd/run` entrypoint injects `env.js` (`window.__ENV__`) at boot; `.dockerignore` + 3-stage Dockerfile (`COPY --exclude=ui/`); `ui/src/env.ts` + `index.html` wiring
- [x] `internal/auth`: argon2id hash/verify, users repo, sessions, login/logout, CSRF
- [x] `internal/auth`: first-run setup (`GET /setup/status`, `POST /setup` when no users) + optional `BOOTSTRAP_ADMIN_*` env pre-seed
- [x] `internal/projects`: project + project_keys CRUD, `project_number` allocation, DSN rendering (BASE_URL + project_number + key)
- [x] `internal/transport/http`: App API routes (setup, auth login/logout/me, project list/create/get) — verified live end-to-end
- [x] UI: wire paraglide-js (vite plugin, project.inlang, `messages/{en,vi}.json`, generated `src/translate` gitignored, biome-ignored)
- [x] UI: app shell/layout, **setup wizard**, login page, project list + create, project detail (DSN + SDK snippet); dark-first tokens, cva primitives, Zustand auth store, CSRF-aware API client
- [x] `docs/openapi.yaml`: setup + auth + projects paths
- [x] gates green; README dev instructions verified (`make dev` boots air + Vite; `/api` proxied to :8080)

## Enhancements (beyond the original Phase 0 plan)
- [x] Teams: `teams` table (migration 0003) + `projects.team_id`; list/create endpoints; default team seeded at startup; project create accepts `team_id` + custom `slug`
- [x] Enhanced project-create flow (UI): dedicated `/projects/new` page; tabbed platform grid (Popular/Frontend/Backend/Mobile/All) + search, framework logos via `@icons-pack/react-simple-icons`; required-`*` name; auto-derived editable slug; team `<select>` + inline "New team"; alert section mirrors Sentry's **"Set your alert frequency"** (radio: high-priority / threshold `N occurrences|users per interval` / create-later) + a Notify-via row (Email/Slack/Discord) — all **non-persisting placeholders** (wired up in Phase 10). Default `ui/public/env.js` stub added so `/env.js` never 404s. Brand-colored platform logos (dark-brand ones rendered light for the dark theme). Fixed-height app shell (sidebar bounded to viewport, main scrolls) so tall pages don't stretch the sidebar. Headless-verified.

## Phase 1 — Error ingestion core
- [x] `internal/ingest`: parse `X-Sentry-Auth` / querystring / envelope `dsn` → resolve sentry_key
- [x] project lookup `(project_number, sentry_key)`; 403 on mismatch
- [x] content-encoding decoders (gzip/deflate/br) + decompressed cap (`LimitReader`) → 413; compressed cap via Fiber `BodyLimit`
- [x] streaming envelope parser (header line + length-or-newline payloads); non-`event` items ignored
- [x] enqueue digest job per event; `200 {"id":…}` (raw event inline in the job for now; blob store deferred)
- [x] legacy `/store/` handler (bare event JSON)
- [x] CORS/OPTIONS for browser SDKs
- [x] `internal/digest`: job consumer (`HandleJob`) wired to the worker pool
- [x] grouping: algorithm (`internal/sentry` types + `internal/issues/grouping.go`) + DB find/create Grouping+Issue (`internal/digest`)
- [x] `migrations/0004`: issues, groupings, events, turning_points
- [x] atomic per-project digest commit: allocate `short_id` + counters via `SET x=x+?` (tested under `-race`)
- [x] persist Event (inline) + denormalized columns + counts + first/last seen + first_seen turning point
- [x] idempotency on `(project_id, event_id)`
- [ ] fixtures: capture **real-SDK** envelopes (python/go/js/node) → `internal/ingest/testdata/` (compat hardening; currently representative hand-built fixtures)
- [x] tests: parser (incl. oversized), auth/DSN, grouping table (9), digest store (`-race`), end-to-end pipeline; **live-verified** (HTTP envelope → 200 → grouped issue; bad key → 403)

## Phase 2 — Issue experience
- [x] issue list API: `GET /projects/:id/issues` — status filter + keyset cursor pagination + sort by last_seen (live-verified); level/env/release filters ship via the `key:value` / `is:` search grammar (`parseSearchSQL`) + the toolbar environment dropdown
- [x] issue detail API: `GET /issues/:id` + `GET /issues/:id/events/latest` (raw event `data`) + `GET /issues/:id/activity` + `GET /issues/:id/stats?hours=N` (hourly volume buckets); specific event/neighbors pending
- [x] state actions API: `POST /issues/:id/{resolve,mute,unmute,assign}` (+ turning points); `GET /users` for the assignee picker. **resolve-in-next-release done** (`resolve {in_next_release:true}` → `resolved_in_release`; digest suppresses same/older-release recurrences, regresses on a strictly newer release ranked by `releases.first_event_at`; migration 0041; tested + headless-verified)
- [x] regression detection in digest (event on a resolved issue → reopen + `regressed` turning point; tested `-race`)
- [x] comments API: `GET/POST /issues/:id/comments` (`internal/comments`: trim/empty-guard/length-cap, author-name join); tested — live-verified
- [x] basic email-on-new-issue / regression hook (`internal/notify`: SMTP or log-only sender, best-effort from the digest worker; fires on create + regression); tested (`-race`) + **live-verified** (logged email on a new issue)
- [x] `event_tags` + per-issue `issue_tags` rollup (digest writes; env/release/level added as synthetic tags); `event_buckets` hourly volume rollup; **FTS5** `issues_fts` for free-text — tested (`-race`)
- [x] `query=` parser: free-text → FTS5 MATCH (prefix), `key:value` → `issue_tags` EXISTS — tested + live (`undefined`, `browser:chrome`)
- [x] UI: issue list — status tabs, **search box** (debounced, free-text + `key:value`), severity dots, event counts, relative time, empty/loading, "load more". **Per-issue sparkline now done** (Trend column, see Phase 13 redesign). nuqs URL-sync still pending.
- [x] UI: per-issue **volume sparkline** (`Sparkline` gap-fills sparse hourly buckets into a 24-bar chart) in the detail stats card — live-verified (24 bars rendered)
- [x] UI: **assignee** picker (header `<select>` over `/users`, persists via `/assign`) + **comments** thread (`IssueComments`: list + add form) — live-verified
- [x] UI: issue detail — stacktrace (in-app vs system + highlighted context line), tags, **breadcrumbs**, **context cards**, **request/user panels**, **activity timeline**, stats, Resolve/Ignore; project page restructured (issues primary, settings sub-page). Event-to-event nav pending.
- [x] issue activity API (`GET /issues/:id/activity` over turning_points) + UI timeline — live-verified
- [x] UI: state controls — resolve/ignore + activity timeline + assignment + comments (all done + live-verified)
- [x] basic email-on-new-issue / regression hook — done (see `internal/notify` above)
- [x] tests + i18n + contract: issues repo/assign tests, comments tests, notify tests (`-race`), digest regression+notify test, e2e read; UI live-verified headless; i18n keys (en+vi); OpenAPI updated for assign/unmute/activity/stats/comments/users + Comment/TurningPoint/Bucket schemas (redocly: valid)

## Phase 3 — Quota, rate limiting & retention
- [x] quota counters (`internal/quota`: per-project + global; fixed 5min/hour/month windows; UPSERT `count = count + n`) + `is_quota_exceeded` (surfaced in ingest-stats) — **live-verified**
- [x] ingest returns 429 + `X-Sentry-Rate-Limits: <retry>:error:<scope>:quota_exceeded` + `Retry-After` (written directly so headers survive) — **live-verified** (200,200,429)
- [x] retention eviction (`internal/retention`: evict oldest+most-irrelevant non-protected down to cap, preserve `never_evict` first-seen/regression markers, repair denormalized counters) + background ticker sweeper (`RETENTION_SWEEP_INTERVAL_SECONDS`) — **live-verified** (6→3, first-seen kept)
- [x] client_report accounting (`discarded_events[].quantity` summed) + ingest stats endpoint (`GET /projects/:id/ingest-stats`: outcomes + quota usage/limits/exceeded) — **live-verified**
- [x] tests (`-race`): quota math (windows/rollover/global/batch/usage), ingest 429 + client_report integration, ingeststats record/summary, retention eviction (keeps cap, preserves markers, repairs counters, sweep-all); OpenAPI ingest-stats + IngestStats schema (redocly valid)

## Phase 4 — JS source maps
- [x] content-addressed blob store (`internal/storage/blob`: sha256 key, sharded, idempotent atomic write) under `DATA_DIR/blobs`
- [x] artifact upload API (per release): `POST/GET /projects/:id/artifacts` (`internal/sourcemaps` + migration 0008 `sourcemap_artifacts`, UPSERT by (project,release,name); JSON+base64 body) — **live-verified**
- [x] source-map resolver (Base64-VLQ v3 mappings) in digest: minified frame → original file/line/col/function + source context (`pre/post_context`); applied before grouping + storage so issues group on resolved frames — **live-verified** (`app.min.js:1:11` → `src/checkout.ts:6 in total`)
- [x] grouping uses resolved frames (resolver runs before `ComputeGrouping`); UI indicator — `source-mapped` badge + per-frame dot + original source context in `Stacktrace` — **headless-verified**
- [x] tests (`-race`): VLQ round-trip, sourcemap parse/resolve-by-column/context-window, blob put/get/idempotent, service upload+resolve end-to-end (fixture), digest resolver-wiring (grouping + storage use resolved JSON); OpenAPI artifacts paths + Artifact schema (redocly valid)

## Phase 5 — Settings & account management ☑
Scope (locked): single org · global roles (admin/member) · no per-team isolation.
- [x] `/settings` shell + sub-nav (Profile · Security · Members · Teams · Organization); admin-only tabs (Members/Teams/Org) gated client + server — **headless-verified**
- [x] Profile: update display_name/email/password (`PATCH /account/profile`, `POST /account/password`) — **live-verified**
- [x] Security: active **sessions** list + revoke; **2FA (TOTP)** stdlib enroll/enable/disable (QR via `skip2/go-qrcode`) + login enforcement (`totp_required`/`invalid_totp`); **API tokens** create/list/revoke (sha256-hashed, shown once) + **Bearer auth** in `requireAuth` — all **live + headless-verified**
- [x] Members: **invite** (signed link, migration 0009 `invitations`) + accept (`/accept-invite` → creates user + signs in) + list + role (admin/member) + deactivate/remove; last-admin + self guards — **live-verified** (invite→accept→login, 403 for members, 409 last-admin)
- [x] Teams: create/rename/delete (guards: last-team, has-projects) + project counts + assign projects (team selector on project settings, `PATCH /projects/:id`) — **live + headless-verified**
- [x] Organization: single-org settings (`org_settings` migration 0010, `GET/PUT /org`, name + default retention) — **headless-verified**
- [x] enforce global role server-side: `requireAdmin` on `/members`, `/teams` (mutations), `/org` (PUT), `/projects/:id` (PATCH) — **live-verified** (member → 403)
- [x] tests (`-race`): UpdateProfile, ChangePassword, sessions; Invite/Accept (replace-pending, expired, single-use), last-admin/self guards, RemoveMember; teams Update/Delete-guards/ListWithCounts; org get-default/update; OpenAPI account+members+invites+teams+org+project-patch paths + Member/Invitation/Session/OrgSettings schemas (redocly valid)
- [x] i18n: en+vi keys for all shipped settings UI (profile/security/members/teams/organization + accept page + login 2FA)
- [x] tests (`-race`): TOTP RFC vector + skew, 2FA enroll/enable/login-enforce/disable, API token create/auth/revoke + bearer; OpenAPI account 2fa/tokens paths + APIToken schema + login totp_code (redocly valid)
- [x] 2FA **recovery codes** (migration 0012): 10 one-time codes issued on enable (shown once), accepted in the login 2FA field (single-use), regenerate + remaining-count, cleared on disable — tested (`-race`) + **E2E headless-verified** (enable → codes shown → logged in with a recovery code); OpenAPI updated (redocly valid)

## Phase 6 — Releases & health ☑
- [x] release registry (migration 0013 `releases`): digest auto-registers/touches a release per event with a `release` (denormalized `event_count` survives eviction); `internal/releases` List/Get with computed `new_issue_count` (issues first seen in the release) — **live-verified**
- [x] release API + UI: `GET /projects/:id/releases`, `GET /releases/:id`; Releases list page + detail (stats + issues filtered by the synthetic `release:` tag) + nav link — **headless-verified**
- [x] **concurrency fix**: `_txlock=immediate` in the default DSN — concurrent digest workers were read-lock-upgrade deadlocking into `SQLITE_BUSY` under event bursts (worsened by the release write); now writers queue via busy_timeout. Verified: burst of 10 → 0 lock errors, all persisted.
- [x] session ingestion: `session` + `sessions` envelope items → `internal/sessions` Recorder → hourly `session_aggregates` (migration 0014). Runs inline (light UPSERT, like quota/stats); bypasses the event quota; best-effort (never fails the envelope). Single sessions count once on init + a terminal bad-status; aggregated items add pre-classified counts. A release seen only via sessions is auto-registered in the registry. **live-verified** end-to-end.
- [x] crash-free + adoption: computed on read in `internal/releases` (crash-free = 1 − crashed/total; adoption = release sessions / project sessions); surfaced on the Release API (`crash_free_sessions`, `adoption`, `total_sessions`, `crashed_sessions`)
- [x] release health UI: crash-free column on the releases list (green ≥99 / amber ≥95 / red), health card on detail (crash-free %, adoption, sessions, crashed) + empty state when no session data — **build-verified**
- [x] tests (`-race`): releases List/Get + new-issue-count + health math, digest release-upsert, session rollups (lifecycle counts, errored-on-clean-exit, heartbeat dedup, aggregated item, nil-recorder), envelope→recorder→DB routing; OpenAPI Release health fields (redocly valid)
- [x] deploys API/UI: `deploys` table (0017); `CreateDeploy`/`ListDeploys`; `GET`/`POST /releases/:id/deploys`; deploys list + record form on release detail — **live-verified**
- [x] per-release regression signal: `issues.ListFilter.RegressedInRelease` → `?regressed_in=` (EXISTS a `regressed` turning_point with that release); "Regressions in this release" section on release detail — **live-verified** (resolve → re-fire → shows up)
- [x] crash-free *users*: `session_users` dedup (0018) keyed by (project, release, did) with a sticky crash flag (single `session` items only; aggregated items carry no did); computed on read in `internal/releases`; shown in the health card — **live-verified** (10 users / 1 crashed → 90%)
- [x] tests (`-race`): crash-free-users recorder (distinct dids, sticky crash), releases crash-free-users math + deploys CRUD, issues regressed_in filter; OpenAPI Deploy schema + deploy endpoints + regressed_in param (redocly valid)

## Phase 7 — Performance & tracing ☑
- [x] transaction/span ingestion (item type=`transaction`): `transactions` + `spans` tables (migration 0019); `sentry.Event` extended with Type/StartTimestamp/Spans/Contexts.Trace; ingest routes transaction items → `perf` job (separate category, no event-quota); `perf.Store.HandleJob` persists tx+spans (idempotent; no-trace dropped) — **live-verified**
- [x] trace assembly (`trace_id`/`parent_span_id`): `GET /projects/:id/traces/:traceId` returns transaction roots + spans + **errors on the same trace** (errors link via the new `events.trace_id`, set in digest) — **live-verified** (resolve→trace shows the error)
- [x] performance list: `GET /projects/:id/performance` → per-transaction p50/75/95/99 (linear-interpolated percentiles) + throughput (tpm), slowest-p95 first; **Performance** page (table) + **trace waterfall** UI (op-colored bars positioned by timing) — **headless-verified**
- [x] **inline trace** on the event detail: the span waterfall renders directly below the Context section (self-fetching `TraceWaterfall` reusing the shared `SpanWaterfall`), with a "View full trace →" link to the dedicated trace page (which keeps the errors-on-trace list). No navigation needed to see the trace. — **headless-verified**
- [x] separate perf retention: sweeper `SetPerf` + `SweepPerfAll` evicts transactions/spans older than `perf_retention_days` on the same clock; honors SDK sampling (stored in full, no server resampling)
- [x] tests (`-race`): percentile calc (p50/75/95/99 + avg + tpm), trace assembly, perf eviction (incl. span cascade), idempotency/no-trace-dropped, ingest→perf routing end-to-end; OpenAPI TxStat/Trace schemas + 2 endpoints (redocly valid)

## Phase 8 — Profiling ☑
- [x] profile ingestion (item type `profile`, Sentry sample format v1): `internal/sentry/profile.go` parser (FlexStr/FlexUint for string-or-number thread ids / ns), ingest routes `profile` items → `digest_profile` job (bypasses event quota, like transactions); per-item cap raised to `MAX_PROFILE_BYTES` (50MB) while events keep the tight `MAX_EVENT_BYTES` guard — **live-verified**
- [x] blob storage + metadata: raw profile JSON stored in the content-addressed blob store (shared with sourcemaps); `profiles` table (migration 0022) keeps metadata + trace/transaction linkage + blob key; idempotent on `(project_id, event_id)` (pre-check + `INSERT OR IGNORE`) — **live-verified**
- [x] aggregation (server-side, frontend never aggregates): `internal/profiles` flamegraph builder folds samples→stacks→frames into a per-thread icicle tree (stacks reversed leaf→root→root→leaf; weights = sample count; self = leaf samples; children sorted heaviest-first), thread picker defaults to the transaction's active thread else busiest
- [x] read API: `GET /projects/:id/profiles` (newest-first, `?trace=` filter for the trace→profile link, `?limit=`) + `GET /projects/:id/profiles/:profileId` (`?thread=`) returning metadata + flamegraph — **live-verified** (envelope → `digest_profile` → list + correct tree)
- [x] separate profile retention: sweeper `SetProfiles` + `SweepProfilesAll` evicts `profiles` older than `PROFILE_RETENTION_DAYS` (default 7) on the same clock (blobs not GC'd — content-addressed/shared, matches sourcemaps)
- [x] flamegraph UI tied to transactions: Profiling list page + detail with a self-contained icicle `Flamegraph` component (no new dep — click-to-zoom + ancestor chain + hover tooltip with total/self %, in-app vivid vs system dimmed, hashed per-frame color), sidebar `Profiling` sub-nav (Flame icon), thread picker, "View profile →" link on the trace page, i18n en+vi — **headless-verified** (list + rendered flamegraph)
- [x] tests (`-race`): sentry profile parse (FlexStr/FlexUint, Txn precedence); flamegraph aggregation (leaf→root reversal, weights, self, thread selection, heaviest-first sort); profiles store (persist+blob round-trip, idempotency, list+trace filter, get flamegraph, evict, not-found, no-event-id drop); ingest profile-routing end-to-end; UI flamegraph layout/zoom/color unit tests; OpenAPI profiles paths + ProfileSummary/Flamegraph/FlameNode/ProfileDetail schemas (redocly valid)
- [x] cross-transaction **aggregate** flamegraph (Sentry's "aggregate" view): `BuildAggregateFlamegraph`
  merges many profiles' representative-thread samples into one icicle tree, keyed by frame **identity**
  (function+file+line) so the same function collapses across profiles despite differing frame indices.
  `Store.AggregateFlamegraph(project, txn, limit)` loads up to 100 recent profile blobs (reports
  `truncated`); `Store.Transactions` powers the picker. Public routes `GET /profiles/transactions` +
  `GET /profiles/aggregate?transaction=`. New `/profiling/aggregate` route reuses the `Flamegraph`
  component; entry links from the profiling list (per-row) + each profile detail. Go tests
  (cross-index merge + store round-trip) + OpenAPI + i18n (en/vi). — **end-to-end + headless-verified**
  (3 profiles → merged `all→main→handle_checkout→{calc_tax,db_query,serialize}`, 17 samples).

## Phase 9 — Monitors
- [x] **cron check-in ingestion**: `check_in` envelope item (`internal/sentry/checkin.go`) routed to a `digest_check_in` job (bypasses event quota, like transactions/profiles); `internal/monitors` Store persists check-ins, **auto-creates the monitor** from inline `monitor_config`, and is idempotent `in_progress→ok/error` by `check_in_id` (updates in place). — **live-verified**
- [x] **schedule eval** (`schedule.go` — dependency-free 5-field crontab w/ lists/ranges/steps + Vixie dom/dow OR rule, and interval; `Next()`): a background `Scheduler` (mirrors `retention.Sweeper`, one goroutine) marks **missed** (past due + `checkin_margin`, advancing `next_expected` so each slot alerts once) and **timeout** (`in_progress` beyond `max_runtime`). — **live-verified** (forced-overdue → missed + alert)
- [x] **uptime checks + SSRF-guarded poller** (`ssrf.go` blocks private/loopback/link-local by default; `MONITOR_ALLOW_PRIVATE_TARGETS` opt-in; dial-time `Control` defends against DNS-rebind/redirects; `poller.go` HTTP client, redirect cap, body cap) polled on the scheduler tick by `interval_seconds`; `uptime_results` history (capped 500/monitor); **up↔down transition** alerts (pure `uptimeTransition`, unit-tested — no spam). — **live-verified** (up + down + down-alert)
- [x] **alert integration**: `notify.MonitorAlert` + `MonitorNotifier` seam (missed/timeout/uptime down/recovered) routed through the existing email sender. — **live-verified** (logged alerts)
- [x] **API**: `GET/POST /projects/:id/monitors` (create=admin), `GET/PATCH/DELETE …/:monitorId`, `…/check-ins`, `…/uptime-results`; migration 0023 (`monitors`/`check_ins`/`uptime_results`); config `MONITOR_EVAL_INTERVAL_SECONDS` (30) + `MONITOR_ALLOW_PRIVATE_TARGETS` (false). OpenAPI updated + redocly-valid.
- [x] tests (`-race`): crontab/interval `Next` + parse errors; SSRF (blockedIP, ValidateURL scheme/private, dial control); check-in persist (auto-create, in_progress→ok idempotency, next-expected), missed + timeout eval, uptime transition, uptime CRUD + validation; ingest `check_in` routing end-to-end.
- [x] **monitors UI**: Monitors list (status badges, cron schedule / uptime URL, last check); detail page (config card + cron check-in / uptime poll history, uptime %, enable/disable, delete); sidebar `Monitors` sub-nav (Activity icon); shared `MonitorStatusBadge` + `monitorStatus` helpers; i18n en+vi. — **headless-verified**
- [x] **new-uptime-check dialog** (shadcn Dialog `components/ui/dialog`, not an inline form): name · URL · method (GET/HEAD/POST/PUT/PATCH/DELETE/OPTIONS) · interval · timeout · expected-status · **custom headers** (add/remove rows) · **auth** (none/basic/bearer) · **Test endpoint** button that polls live (`POST /monitors/test`, SSRF-guarded) and shows the result inline. Headers + auth are stored (migration 0023 columns `headers`/`auth_type`/`auth_username`/`auth_secret`; secret never echoed back — `has_auth_secret`) and applied by the poller (unit-tested). — **headless-verified**
- [x] **project settings — change platform**: a `PlatformSelect` (brand icon + name dropdown over `PLATFORMS`) in the General section; `PATCH /projects/:id` gained `platform` (`projects.SetPlatform`). Settings form controls aligned to a consistent `max-w-md` (name/slug/platform/DSN/team). — **headless-verified**
- [x] **edit a monitor**: `PATCH` + `UpdateMonitor` extended to headers/auth; reusable `MonitorDialog` (create + edit) with an Edit button on the detail page. Auth secret is never echoed (`has_auth_secret`) and only overwritten when re-entered. — **headless-verified**
- [x] **status-page monitors view**: list redesigned as status cards (name · Operational/Down · 90-day uptime bar chart · "90 days ago … % uptime … Today"); `GET /monitors/uptime` daily aggregation (`UptimeDaily`, up/degraded/down/nodata). Fixed uptime_results pruning to age-based (95d) so the 90-day window stays intact. — **headless-verified**
- [x] **realtime via SSE**: `GET /monitors/events` (text/event-stream) backed by an in-process `Hub`; the scheduler publishes status changes (poll/missed/timeout) and the store publishes on every persisted check-in (so cron streams too); list page + detail page subscribe via `EventSource` and debounce-refetch. — **verified** (stream pushes `{type:monitor,id,status}`)
- [x] **monitor detail = per-check status bar**: the "recent checks" list is now a `CheckBars` strip (1 bar = 1 check, colored by status, hover shows time + code·latency / duration), SSE-streamed. Optimized for large history: fetch capped (150) + render capped (150) + debounced refetch — a monitor with thousands of results renders 150 bars, no lag. — **headless-verified** (2160 results in DB → 150 bars)
- [x] **uptime headers + auth**: custom request headers + Basic/Bearer auth on uptime checks (migration 0024 cols; applied by the poller, unit-tested; secret stored, never returned). — **verified**
- [x] **per-day uptime rollup table** (migration 0044 `uptime_daily(monitor_id, day, total, down)`): the
  poller upserts the day's bucket in the same tx as each raw `uptime_results` insert (so the rollup
  never drifts), and `UptimeDaily` reads the pre-aggregated buckets instead of scanning every raw row
  — O(days) not O(polls), so a 30s-interval monitor no longer scans ~260k rows per status-page load.
  Backfilled from existing raw results on migrate; rollup pruned past the 95-day window alongside raw.
  Cron check-ins still use the (cheap) direct scan. API response unchanged. Go tests (rollup parity +
  rollup-only read) + `-race`.
- [x] design spec: `docs/ui-style-spec.md` "Forms: dialog vs. dedicated page" — dialog for small forms, page for large; never inline a form above a list.

## Phase 10 — Dashboards
- [x] **time-series aggregation** (`internal/dashboards`, pure read over event_buckets /
  session_aggregates / transactions / issues / uptime_results): windowed KPI summary (events,
  new + unresolved issues, crash-free sessions, p95, throughput, uptime — float metrics use −1
  for "no data"), event-volume + crash-free-sessions series (hourly buckets ≤2d, daily beyond,
  dense-filled), top issues (by window volume) + slowest transactions (by p95). `Overview(ctx,
  projectID|"", since, until, step)`; the "" projectID is the cross-project global view with a
  per-project breakdown. — **verified**
- [x] **dashboard API**: `GET /projects/:id/dashboard?since=&until=` + global `GET /dashboard`
  (since/until epoch-ms, default last 14d; response carries the chosen `granularity`). OpenAPI
  Dashboard schema + both endpoints (redocly valid).
- [x] **dashboard UI (Stage 1)**: project **Overview** (`/projects/:id/dashboard`) + global
  **Dashboard** (`/dashboard`) routes sharing `components/dashboard/DashboardView` (KPI cards ·
  event-volume + crash-free charts reusing the hoverable `Bars`/a `CrashFreeBars` strip · top-issues
  + slowest-transactions lists · per-project breakdown table · `DateRangeMenu` period selector);
  sidebar gains a global **Dashboard** link + a per-project **Overview** sub-link; i18n en+vi. —
  **headless-verified** (project + global).
- [x] **configurable custom dashboards (Stage 2)**: `dashboards` + `dashboard_widgets` (migration
  0025); widgets render from the same windowed Overview payload (layout/config only, no per-widget
  queries). `internal/dashboards` CRUD (`CreateDashboard` seeds a default widget set; `UpdateDashboard`
  replaces the whole set with type/width/config validation + position reassignment; ErrNotFound/
  ErrInvalid). API: `GET/POST /projects/:id/dashboards`, `GET/POST /dashboards` (global),
  `GET/PATCH/DELETE /dashboards/:id`. UI: a `DashboardArea` switcher (built-in Overview + custom
  dashboards + "New dashboard") + a `CustomDashboard` editor (rename · add via menu · remove ·
  drag-reorder · half/full width · per-KPI metric select) sharing a `WidgetBody` renderer with the
  Overview; saves the layout in one PATCH. OpenAPI SavedDashboard schema + endpoints (redocly valid).
  — **headless-verified** (create → 6 default widgets → add/remove → save → persists across reload).
- [x] tests (`-race`): aggregation (windowing + boundary exclusion, crash-free math, top-list
  ordering, no-data sentinels, global cross-project aggregation + per-project breakdown) + CRUD
  (default-widget seeding + scope, widget validation/normalization on update, delete + not-found).

## Phase 11 — Alerting engine
- [x] **rule engine** (`internal/alerts`, migration 0026 `alert_channels`/`alert_rules`/
  `alert_rule_targets`/`alert_deliveries` + `projects.alerts_seeded`): `Dispatch(Event)` matches
  enabled rules by trigger (new_issue/regression/unmute/volume_spike/monitor_fail) + environment +
  min-level, rate-limits per (rule, channel, dedup) to avoid storms, and writes a pending Delivery
  per fan-out. Implements `notify.IssueNotifier`+`MonitorNotifier` so digest + monitors dispatch in
  unchanged (injected in main.go in place of notify.Service). `volume_spike` evaluated by a
  background `alerts.Scheduler` over `event_buckets` (`ALERT_EVAL_INTERVAL_SECONDS`). Defaults
  seeded once per project (Members email channel + new_issue/regression rules from legacy alert_on_*
  flags) via `EnsureDefaults`/`EnsureAllDefaults` (boot backfill + on project create).
- [x] **channels**: Email (reuses `notify.Sender`), Webhook (generic + Sentry-compatible payload,
  optional HMAC `X-Alert-Signature`). Slack channel type exists but delivery is stubbed (Stage 2).
- [x] **delivery via jobs** (retry/backoff): `alert_delivery` job → `HandleDelivery` renders +
  sends per channel, marks the Delivery sent/failed (failed only once jobs retries exhaust), reuses
  the queue's exp-backoff. Delivery-log read + rule/channel CRUD + **test-channel** endpoints;
  webhook secret redacted on read (`has_secret`) + preserved on blank update.
- [x] tests (`-race`): rule matching (env/min-level), rate-limit suppression, email delivery,
  signed webhook (generic + sentry formats), retry-then-fail on the final attempt, default seeding
  (idempotent + honors flags), CRUD validation. OpenAPI alert paths + schemas (redocly valid).
  **Live-verified**: ingest → new issue → email + signed webhook delivered + logged `sent`.
- [x] **Slack (Stage 2)**: full OAuth app — `GET /projects/:id/slack/connect` (admin) returns the
  authorize URL with a signed state; public `…/api/slack/oauth/callback` exchanges the code
  (oauth.v2.access), stores the workspace token as a slack channel; `sendSlack` posts a Block Kit
  message via chat.postMessage with **Resolve / Ignore / View** buttons; public signed webhook
  `POST /api/slack/interactions` verifies `X-Slack-Signature` (v0 scheme, stale-ts guard) against
  `SLACK_SIGNING_SECRET`, performs the issue action (resolve / mute), and updates the message via
  response_url. Config: `SLACK_CLIENT_ID`/`SLACK_CLIENT_SECRET`/`SLACK_SIGNING_SECRET`. Unit tests:
  signature verify (valid/bad/stale), state sign+verify (tamper), authorize URL, Block Kit shape.
  **Live-verified** (without a real workspace): connect URL; forged-but-correctly-signed resolve →
  401 on bad sig, 200 + issue resolved + response_url message on good sig. (OAuth token exchange +
  chat.postMessage need a registered Slack app + public URL.)
- [x] **UI (Stage 3)**: project **Alerts** route (`/projects/:id/alerts`, sidebar Bell) — rules +
  channels lists with enable dots, `RuleDialog` (trigger + env/min-level/threshold/rate-limit +
  channel multi-select) + `ChannelDialog` (email members/recipients, webhook url/format/secret with
  redaction + preserve-on-blank), per-channel **Test**, delivery log, **Connect Slack** button (+
  `?slack_connected/slack_error` callback handling); admin-gated mutations; i18n en+vi. —
  **headless-verified**.
- [x] **member/team alert targeting** (scope expansion — adds team membership, previously deferred):
  migration 0033 `team_members`; `teams` repo/service gain `ListMembers`/`SetMembers`/
  `MemberIDsForTeams` + `GET`/`PUT /teams/:id/members` (admin) endpoints. `EmailConfig` extended with
  `user_ids`/`team_ids`; `sendEmail` resolves the deduped union of explicit recipients ∪ all-members ∪
  named members ∪ team members (falls back to all when nothing targeted) via injected
  `UserEmails`/`TeamEmails` resolvers. Frontend: team-roster editor on the Teams settings page +
  member/team multi-select in `ChannelDialog`. Tests: teams membership repo/service, email recipient
  resolution union/dedup. OpenAPI + i18n (en/vi). — **headless-verified**.
- [x] **alerts page**: removed the "Recent deliveries" log section; **Enabled** moved to a `Switch`
  toggle at the top of the rule/channel dialogs (new `ui/switch` Radix primitive).
- [ ] batching/digest beyond per-key rate-limiting (later refinement).

## Phase 12 — Hardening & operability
- [x] **data scrubbing** (server-side, before storage): `internal/scrub` redacts values by sensitive
  key substring (password/token/authorization/cookie/credit_card/credential/… ) + credit-card value
  regex + per-project custom fields/regexes → `[Filtered]`; sensitive-key subtrees fully redacted,
  shape preserved. Runs in the digest before grouping+storage via a `Scrubber` seam (mirrors the
  source-map resolver). Per-project config (migration 0027 `scrub_defaults`/`scrub_fields`/
  `scrub_regexes`, defaults on) on the Project model + `SetScrubConfig`; editable in project settings
  (Data scrubbing section, admin). Tests (defaults, subtree, custom field+regex, no-op, arrays,
  invalid JSON). **Live-verified**: secret-laden event → stored data redacted, no plaintext in blob.
- [x] **security headers/CSP**: `securityHeaders` middleware sets a SPA-compatible CSP (self +
  unsafe-inline for the Vite preamble + Google-font hosts), X-Frame-Options DENY, X-Content-Type-
  Options nosniff, Referrer-Policy, Permissions-Policy on every response. **Verified**: headers
  present on SPA + API; SPA loads with 0 CSP console violations.
- [x] **audit log + UI**: `internal/audit` Recorder (best-effort, never fails the request) →
  `audit_log` table (migration 0028). Instrumented seam `s.recordAudit(c, action, targetType,
  targetID, detail)` (actor + IP + request-id from the Fiber ctx) on the security/admin mutations:
  auth.login, member.invite/update/remove, team.create/delete, project.create, org.update,
  token.create/revoke, twofa.enable/disable, alert_rule.create/delete, alert_channel.create/delete,
  monitor.create/delete. Admin-only `GET /audit-log?action=&limit=` + an **Audit log** tab in
  /settings. Tests (record/list, prefix filter, nil-safe). OpenAPI AuditEntry + path (redocly valid).
  i18n en+vi. — **live-verified** (login/project/team/invite all logged with actor + detail; page renders).
- [x] **SSRF guard for the alert webhook sender**: extracted the monitors SSRF guard into a shared
  `internal/netguard` (ValidateURL + dial-time Control + blocked-range check); monitors aliases it.
  The webhook sender validates the URL + dials through the guard, blocking private/loopback targets
  unless `ALERT_WEBHOOK_ALLOW_PRIVATE_TARGETS=true`. Tests moved to `netguard`.
- [x] **backup/restore docs**: `docs/operations/backup-restore.md` (online `.backup`/`VACUUM INTO`
  of the WAL DB + rsync of content-addressed `blobs/`, restore steps, consistency/WAL notes).
- [x] **index/N+1 pass**: reviewed — indexes cover all hot read paths; the only per-row loops
  (dashboards per-project, alerts rule-targets) are batched or bounded by project count.
- [ ] optional: Postgres adapter behind repository interface (deferred — large repository abstraction).
- [ ] security-review skill pass.

## Phase 13 — Issue triage & workflow depth (Sentry gap)
- [x] issue `priority` (high/medium/low): settable field, level-derived default at creation (error/fatal→high, warning→medium, info/debug→low), per-issue dropdown + bulk-set in the list, `POST /issues/:id/priority`; **priority sort** (`sort=priority`, high→medium→low then recency) + **priority filter** (`priority=` param + toolbar "Any priority" menu). — **live-verified** (sort order + filter). **Auto-derive done**: `issues.DerivePriority(level, events7d, users, substatus)` — escalating/regressed→high, else volume/users tiers (≥500 ev or ≥50 users→high; ≥50 ev or ≥5 users→medium) floored by level (fatal≥high, error≥medium); the triage `Sweeper` recomputes it each tick for every unresolved, **unlocked** issue. A manual `POST /issues/:id/priority` sets `priority_locked=1` (migration 0031) so the deriver never overrides a hand-picked priority. Tests (derive table + sweeper derive + lock-respected, `-race`).
- [x] substatus `new|ongoing|escalating|regressed`; generalize mute → **archive** with archive-until
  (escalating / N events / time); escalation detection. **Done**: migration 0030 adds
  `substatus` + `archive_until_count` + `escalation_threshold`. Digest sets `new` on creation,
  `regressed` on a resolved reopen, and auto-reopens archived issues — `archived_until_condition_met`
  reopens (→ongoing) once `times_seen` hits the target; `archived_until_escalating` reopens
  (→escalating) once the hourly bucket crosses the forecast (`max(2×recent-peak-hourly, floor 10)`,
  computed at archive time); `archived_forever` never reopens. A triage `Sweeper` (background
  goroutine, like retention) does the time half: unarchive once `mute_until` passes (fires a
  `TriggerUnmute` alert via the new `notify.KindUnmute`) and matures `new`→`ongoing` after 7 days.
  Service `Archive(ArchiveOpts)` / `MarkReviewed`; `POST /issues/:id/archive` (`until`/`until_count`/
  `forever`; empty body = until-escalating) + `/review`; `substatus` list filter + `Issue.substatus`/
  `archive_until_count` in the API. UI: `SubstatusBadge` (New/Regressed/Escalating/archive-condition)
  on the detail header, an **Archive ▾** menu (until escalating / until 10 events / 7 days / forever),
  **Mark reviewed** for new issues, **Unarchive**. Tests (digest condition/escalating/forever +
  regressed/new substatus; service forecast/until-count/forever/review; sweeper unarchive+aging, all
  `-race`). OpenAPI + i18n en+vi. — **live-verified** (6/6 archive→reopen flows via the real API;
  detail screenshot). _Deferred: substatus chip in the list table; per-env escalation._
- [x] per-issue **user impact**: event user identity captured (`user` → `events.user_id`, key precedence id>email>username>ip), distinct count via `issue_users` dedup + denormalized `users_seen` (survives eviction), Users column in the list; **sort by users** (`sort=users`) + **filter by min affected users** (`min_users=` param, repo `users_seen >= ?`, unit-tested). — **verified** (UI min-users control deferred as niche; API + sort shipped).
- [x] **Sentry-style issue list redesign**: columnar table (Issue · Last Seen · Age · Trend · Events · Users · Priority · Assignee) with centered columns + header separators, platform monogram badge, `SLUG-shortid` label, per-issue sparkline Trend with 24h/14d toggle + New/Ongoing, icon-only priority control, inline assignee picker, compact/short-age formatters, batch sparkline endpoint (`GET /projects/:id/issue-stats`). — **headless-verified**
- [x] **hoverable trend tooltips**: shared `Bars` component (per-bucket hover → localized time + event count, hovered bar highlighted) used by both the list Trend column and the issue-detail volume sparkline. — **headless-verified**
- [x] migration **0016** (`issues.platform`, `events.user_id`): split out of 0015 because 0015 had already shipped to dev DBs before those columns were added — keeps fresh + already-migrated DBs converging.
- [x] **event-to-event navigation** on detail (oldest/older/newer/latest): events repo `Neighbors`
  (older/newer/oldest/latest ids + 1-based index/total over `(received_at, id)`) + `GetForIssue`
  (issue-scoped fetch); `GET /issues/:id/events/:eventId` + `latest` now carry a `neighbors` block;
  issue-detail nav bar (‹‹ ‹ "Event N of M" › ››) fetches the chosen event. Tests (neighbors incl.
  same-ms tie-break, cross-issue scoping). OpenAPI + i18n en+vi. — **live-verified** (API + UI paging
  3→2→1 with ends disabled). _Sentry's "recommended" event heuristic deferred._
- [x] **tag value distribution** (percent breakdown per tag): `GET /issues/:id/tags` →
  `issues.TagDistribution` over the durable `issue_tags` rollup (per-key total + unique count + top
  values by `times_seen` with each value's % share; one query grouped in Go; survives event
  eviction). Issue-detail **Tags** panel replaced the per-event chips with `TagDistribution` cards
  (per key: value label · proportional bar · %), `+N more` when truncated. Test (totals, pct math,
  top-truncation, cross-issue scoping). OpenAPI + i18n en+vi. — **live-verified** (browser 60/20/20,
  env 100%). _Deferred: the All/Custom/Application/Client/Other category tabs + a separate Tags page._
- [x] per-issue events+users **time-series chart** w/ date-range: new durable `issue_user_buckets`
  hourly distinct-user rollup (migration 0029, written in the digest alongside event_buckets);
  `issues.Series(since,until,step)` returns dense events (from event_buckets) + COUNT(DISTINCT
  user_key)/bucket; `GET /issues/:id/series` (hourly ≤2d, daily beyond). Issue-detail
  `IssueSeriesChart`: dual Events/Users bar rows (shared `Bars`, new `countLabel` prop so the Users
  row hover reads "N users") + a 24h/7d/14d/30d period toggle. Test (per-bucket events + distinct
  users, daily collapse, cross-issue scoping). i18n en+vi. — **live-verified** (10 events/5 days →
  daily series, 10 distinct users). _Deferred: per-issue environment filter (needs env-dimensioned
  buckets)._
- [x] **Sentry-style issues toolbar** — project selector (w/ platform brand icon), environment filter (`GET /projects/:id/environments`), **date-range filter** (relative presets incl. *Last hour* + absolute custom-range calendar w/ start/end time → `since`/`until` epoch-ms), token-chip query builder w/ autosuggest, **sort** (Last Seen / Age / Trends / Events / Users; offset pagination + windowed-trend sort in the repo), and **Save as**. Only the project switcher carries a button icon. — **headless-verified**
- [x] **date-range filter (absolute + sub-day)**: `since`/`until` epoch-ms params on `GET /issues` (`ListFilter.UntilMS`); dependency-free two-month range calendar (`ui/.../calendar-range.tsx`) + relative presets in `lib/timerange.ts`; saved searches persist the window in minutes (`period_minutes`, migration 0021). — **headless-verified**
- [x] **search autosuggest**: focusing the query input suggests filter keys (Sentry's catalog minus AI/Seer keys, `lib/searchKeys.ts`, grouped + value completions); `key:` → value suggestions; keyboard (↑/↓/Enter/Tab/Esc) + mouse. — **headless-verified**. _Core complete; two niche items below remain deferred (date-key grammar, caret-aware)._
  - [x] **dynamic value completion from real data**: `GET /projects/:id/tags/:key/values` (`issues.TagValues` over the durable `issue_tags` rollup, most-frequent first, prefix-filtered, LIKE-wildcards escaped, project-scoped). `QueryInput` debounce-fetches real values for any data-backed `key:` (`isDataKey` excludes structural/numeric keys), merged with static enums + deduped. So `environment:`/`release:`/`browser:`/custom-tags all complete from real data. Repo test (frequency order, prefix, wildcard-escape) + OpenAPI. — **live-verified** (browser dropdown showed `environment:production/staging/development`).
  - [x] **promoted (derived) tags at ingest**: `sentry.Event.DerivedTags()` synthesizes Sentry-style tags from the event's structured fields/contexts — `transaction`, `url`, `http.method`, `server_name`, `sdk.name/version`, `browser(.name)`, `os(.name)`, `runtime(.name)`, `device(.family/brand/arch)`, `user.id/email/username` — parsed via new `Contexts.Browser/OS/Runtime/Device` (+ `VersionContext.Label`). The digest indexes them into `issue_tags` with precedence **explicit SDK tag > derived > synthetic env/release/level**, so the well-known catalog keys resolve to real values going forward. Tests: `TestDerivedTags`/`TestDerivedTagsEmpty`/`TestVersionContextLabel` (sentry), `TestDerivedTagsIndexed` (digest, incl. explicit-wins). — **live-verified** (crafted envelope → `browser.name`, `os.name`, `device.family`, `url`, `user.email`, … all indexed).
  - [x] **key completion from real project tags**: `GET /projects/:id/tags` (`issues.TagKeys` over `issue_tags`, most-frequent first, prefix-filtered, project-scoped) + `api.tagKeys`. `QueryInput` merges a project's actual tag keys — including custom ones absent from the static catalog (`region`, `scenario`, `payment_provider`, …) — into the key dropdown under a new **Tags** group, and shows a "no values yet" hint when a selected key has no completions so it never looks broken. Repo test (`TestTagKeys`: frequency/prefix/empty-value-excluded) + OpenAPI + i18n en+vi (`search_group_tag`, `search_no_values`). — **headless-verified** (`pay` → `payment_provider` under Tags → `payment_provider:stripe`).
  - [x] **grouped section headers** in the key dropdown (group label header rows, group-ordered) + **`has:`** suggests filter keys as its value.
  - [x] **contextual key suggestions** (keys already used as a chip are dropped — a second `is:`/`level:` would just AND to nothing) + the value-commit keeps the dropdown open so the next key is suggested. — **live-verified**
  - [x] **free-text/message hinting**: a leading `Search for "<text>"` row commits the typed words as a free-text search. — **live-verified**
  - [x] **edit an existing chip**: clicking a chip pulls its `key:value` back into the input (chip removed) for editing. — **live-verified**
  - [x] **date / numeric key filtering + value hints**: the boolean parser now resolves `age`/`firstSeen`/`lastSeen`/`timestamp` (relative `-24h`/`+7d` + operators `>`/`<`/`>=`/`<=`, anchored at a `nowMS` the service injects) and `timesSeen`/`userCount` (numeric comparisons, bare → `>=`); the autosuggest offers `-24h`/`>7d`/`>100`-style templates for those keys. Tests (`TestDateAndNumberPredicates` exact SQL/args + `TestDateNumberList` over seeded data). — **live-verified**.
  - [x] per-key **descriptions** in the dropdown for the non-obvious keys (`is`/`has`/`assigned`/`age`/`firstSeen`/`lastSeen`/`timesSeen`/`userCount`/`transaction`/`environment`/`release`/`level`), i18n en+vi. _(Trivial keys self-describe by name + group header.)_
  - [x] **caret-aware + negation-aware suggestion**: completions are computed for the token under the caret (bounded by spaces/parens), so a mid-expression term in a boolean query completes correctly; a leading `!`/`-` is stripped for matching and re-applied on accept (`!browser:` suggests values → `!browser:chrome`).
- [x] **saved searches / custom views**: `saved_searches` table (0020 + 0021 `period_minutes`) + `internal/savedsearch` CRUD (`GET`/`POST /projects/:id/saved-searches`, `DELETE /saved-searches/:id`); Save-as popover stores query+status+environment+period+sort and re-applies on click.
- [x] sort by last_seen / first_seen(age) / events / users / trend(windowed); date-range + environment filters on the issue list.
- [x] **advanced search grammar**: `is:<status>` + free-text + `key:value` tag tokens as chips +
  autosuggest done. **Now also**: `is:` covers substatus (`new`/`ongoing`/`escalating`/`regressed`)
  + `archived`/`muted` aliases + `assigned`/`unassigned`; **`!key:value` / `-key:value` tag
  exclusion** (`NOT EXISTS`); **`assigned:<me|none|user>`** resolved in the transport layer
  (`issues.SplitAssigned` strips the token, the handler matches `me`→current user and a bare value
  against users by id/email/display-name → `assignee_id` filter, `none`→unassigned) + `!assigned:`.
  Repo parses to a structured `queryParts`; `ListFilter` gains `AssignedTo`/`AssignedNot`/
  `Unassigned`/`AssignedAny`. Autosuggest `is:`/`assigned:` value lists updated. Tests (SplitAssigned
  table + repo grammar matrix: is:status/substatus, +/- tags, assigned variants). OpenAPI query-param
  doc. **Boolean `OR` / `AND` / parentheses now done**: a recursive-descent parser (`internal/issues/
  search.go`, OR looser than implicit AND, `(...)` grouping, `!`/`-` negation, quoted values) compiles
  the query to a nested SQL `WHERE` fragment over tag/`is:`/free-text predicates — e.g.
  `(browser:chrome OR browser:firefox) is:unresolved`. Replaced the old flat parser. Tests (parser
  structure + precedence/parens/negation + a List integration matrix). `assigned:` stays
  transport-resolved as an outer AND (not supported inside OR/parens — rare). — **live-verified**.
  _Pending: negation-aware autosuggest; richer in-input boolean UI (typed `OR`/parens already work)._
- [x] **read/unread indicator**: client-side seen-tracking (localStorage, keyed on `last_seen`); unread dot in the select column; small per-level bar in front of the description line (red=error/fatal, orange=warning, none for info/debug — `levelBarColor`). — **headless-verified**
- [x] **app navigation**: per-project sub-nav in the sidebar (Issues / Performance / Releases / Settings under the active project, replacing the in-page header buttons; cached `useProject`); **breadcrumb trail that doubles as the page `<h1>`** (`components/Breadcrumbs` — last crumb is the current page; no separate title heading); **per-page document titles** as `"<page> — <project> — Go Bug Tracker"` (`useDocumentTitle` + `PageHeader`); tightened page padding to `p-3`. The sidebar remembers the
**last-visited project** (`lib/lastProject.ts`, localStorage `{id,name}`) and renders its sub-nav
on non-project routes (`/settings`, `/dashboard`) too, so it no longer collapses when you navigate
away from a project. — **headless-verified**
- [x] **event-to-event navigation** on detail (oldest/older/newer/latest): events repo `Neighbors`
  (older/newer/oldest/latest ids + 1-based index/total over `(received_at, id)`) + `GetForIssue`
  (issue-scoped fetch); `GET /issues/:id/events/:eventId` + `latest` now carry a `neighbors` block;
  issue-detail nav bar (‹‹ ‹ "Event N of M" › ››) fetches the chosen event. Tests (neighbors incl.
  same-ms tie-break, cross-issue scoping). OpenAPI + i18n en+vi. — **live-verified** (API + UI paging
  3→2→1 with ends disabled). _Sentry's "recommended" event heuristic deferred._
- [x] **tag value distribution** (percent breakdown per tag): `GET /issues/:id/tags` →
  `issues.TagDistribution` over the durable `issue_tags` rollup (per-key total + unique count + top
  values by `times_seen` with each value's % share; one query grouped in Go; survives event
  eviction). Issue-detail **Tags** panel replaced the per-event chips with `TagDistribution` cards
  (per key: value label · proportional bar · %), `+N more` when truncated. Test (totals, pct math,
  top-truncation, cross-issue scoping). OpenAPI + i18n en+vi. — **live-verified** (browser 60/20/20,
  env 100%). _Deferred: the All/Custom/Application/Client/Other category tabs + a separate Tags page._
- [x] per-issue events+users **time-series chart** w/ date-range: new durable `issue_user_buckets`
  hourly distinct-user rollup (migration 0029, written in the digest alongside event_buckets);
  `issues.Series(since,until,step)` returns dense events (from event_buckets) + COUNT(DISTINCT
  user_key)/bucket; `GET /issues/:id/series` (hourly ≤2d, daily beyond). Issue-detail
  `IssueSeriesChart`: dual Events/Users bar rows (shared `Bars`, new `countLabel` prop so the Users
  row hover reads "N users") + a 24h/7d/14d/30d period toggle. Test (per-bucket events + distinct
  users, daily collapse, cross-issue scoping). i18n en+vi. — **live-verified** (10 events/5 days →
  daily series, 10 distinct users). _Deferred: per-issue environment filter (needs env-dimensioned
  buckets)._
- [x] **seen-by / participants / subscriptions** + `@mention` in comments. New `participants`
  package (migration 0032: `issue_seen` + `issue_subscriptions`): **seen-by** (`Seen`/`Viewers`,
  marked on issue open, most-recent-first avatars); **subscriptions/participants** (`Subscribe` with
  reason `assigned|commented|mentioned|manual` — first reason wins, explicit unsubscribe survives
  implicit reasons; `SetSubscribed`/`Subscribed`/`Participants`). Auto-subscribe on comment +
  assign; **`@mention`** (`ParseMentions` + handler resolves a handle/email/display-name against
  users → subscribes them `mentioned` + emails them via new `notify.MentionAlert`, which targets
  the named recipients not all project members). Endpoints: `GET /issues/:id/participants`
  (viewers+participants+my-subscription), `POST /:id/seen`, `POST /:id/subscription`. UI:
  `IssuePeople` (participants + seen-by avatar stacks + Subscribe/Subscribed bell toggle on the
  detail header), comment box `@`-autocomplete (caret-aware user picker, ↑/↓/Enter/Tab/Esc) +
  mention highlighting (`lib/mentions`). Tests (participants service: seen dedup/order, reason
  precedence, manual (un)subscribe; `ParseMentions` table; `mentions` vitest). OpenAPI + i18n en+vi.
  — **live-verified** (seen-by, @bob→participant `mentioned`, subscribe toggle, mention render +
  screenshot).
- [x] tests + i18n + OpenAPI — shipped per-feature throughout Phase 13 (Go + vitest tests, `docs/openapi.yaml` updates, and en+vi i18n accompany every item above).

## Phase 14 — Grouping intelligence & noise control (Sentry gap)
- [x] **grouping-info UI** ("why grouped"): `issues.DescribeGrouping` returns method (default /
  custom_fingerprint / synthetic) + the key components + custom fingerprint + hash (ComputeGrouping
  now delegates to it). Surfaced as a `grouping` field on the event view (recomputed from the stored
  payload) and a **Grouping** panel on the issue detail. Go tests + OpenAPI + i18n. — **headless-verified**.
- [x] **merge** issues + **similar issues** surfacing (heuristic): **merge** + **similar** done; **unmerge** deferred (follow-up, see end of item);
  **unmerge** deferred. `issues.Merge` (transactional) repoints groupings + events onto the target,
  merges the denormalized aggregates (issue_tags sum, issue_users/issue_user_buckets dedup-union,
  event_buckets sum, comments/turning_points/seen/subscriptions moved, FTS source rows dropped),
  recomputes the target's counters (times_seen/stored/first/last + users_seen), and deletes the source
  issues — so future events whose grouping matched a source land in the target. Bulk **Merge** action in
  the issue list (admin, ≥2 selected → fold into the first). `issues.Similar` (same type/culprit heuristic)
  → `GET /issues/:id/similar` + a **Similar issues** panel on the detail. Go tests (merge integration:
  counters/dedup/tag-merge/repoint; similar) + OpenAPI + i18n. — **end-to-end + headless-verified** (4→1
  via the UI; similar panel). _Unmerge needs per-grouping aggregate recomputation — follow-up._
- [x] **custom fingerprint rules** (server-side) + **message parameterization**: `issues.GroupingConfig`
  (fingerprint rules `matcher{type,value,transaction glob} → fingerprint`, first-match wins over the SDK
  fingerprint; + a parameterize-message toggle that normalizes ids/uuids/ips/numbers so variants group
  together and the issue title shows the parameterized form). Applied via a config-aware `issues.Grouper`
  (loads `projects.grouping_config`, migration 0035) used by the digest **and** the grouping panel (so
  "why grouped" stays accurate; new method `fingerprint_rule`). Project GET/PATCH + a **Grouping** settings
  section (parameterize toggle + rules editor). Go tests (rules/parameterize/glob) + OpenAPI + i18n.
  — **end-to-end + headless-verified** (rule merged 2 error types; "User 1/2 not found" → "User {int} not found").
  In-app frame selection deferred.
- [x] **inbound filters** (drop crawlers / legacy browsers / localhost / denylisted message|release before
  storage): new `internal/inboundfilter` (pure `Match` + per-project `Service`) wired as a digest seam
  (`Store.SetFilter`) that drops before grouping/storage; migration 0034 `projects.inbound_filters` JSON;
  added `sentry.Request` (URL + tolerant headers) for UA/URL checks; project settings get/PATCH +
  **Inbound filters** settings section (3 toggles + release/message denylists). Go tests + OpenAPI + i18n.
  — **end-to-end + headless-verified** (crawler/localhost/denylisted dropped, real error kept).
- [x] tests + i18n + OpenAPI — shipped per-feature above (grouping-info, fingerprint rules, inbound filters, merge).

## Phase 15 — Source context & integrations (Sentry gap)
- [x] **code mapping**: per-project config (migration 0036 `projects.code_mapping` JSON — provider
  github/gitlab + repo URL + branch + path-prefix strip) via project GET/PATCH + a **Code mapping**
  settings section; `lib/codemap.repoFrameUrl` builds the blob URL and the `Stacktrace` renders an
  **"open in repo"** link per frame. vitest (6 cases) + OpenAPI (CodeMapping schema) + i18n. — **headless-verified**
- [x] **suspect commits**: commits pushed to a release (migration 0038 `release_commits` w/ changed
  files as JSON) via `POST /releases/:id/commits`; `GET /issues/:id/suspect-commits` blames the issue's
  first-release commits whose files match its in-app stack frames (basename match across path prefixes,
  ranked by match count). UI: **Suspect commits** panel on the issue detail. Go tests (set/list/replace +
  suspect ranking) + OpenAPI + i18n. — **end-to-end + headless-verified** (commit touching handler.go
  blamed; unrelated commit excluded).
- [x] **stack-frame local variables** (`vars`) rendering — collapsible "Local variables (N)" panel per
  frame in the `Stacktrace` (values rendered as text/compact-JSON); passed through from the raw event
  payload (`SentryFrame.vars`). i18n. — **headless-verified**
- [x] **event attachments & screenshots**: `attachment` envelope items stored in the content-addressed
  blob store + per-event metadata (migration 0037 `event_attachments`, new `internal/attachments` +
  `ingest.AttachmentSaver` seam — saved best-effort at ingest, keyed by the envelope event_id). Endpoints:
  `GET /projects/:id/events/:eventId/attachments` (list) + `GET /projects/:id/attachments/:attId`
  (download — images inline w/ `nosniff`, else attachment disposition). UI: **Attachments** section on the
  issue detail (screenshots inline, others as download links). Go round-trip test + OpenAPI + i18n.
  — **end-to-end + headless-verified** (envelope w/ PNG → inline `<img>` loaded).
- [ ] **external issue trackers** (GitHub/Jira/Linear create+link) — ⚠️ reverses a product-vision non-goal; confirm scope first
- [ ] tests + i18n + OpenAPI

## Phase 16 — User feedback & feature flags (Sentry gap)
- [x] **user feedback**: DSN-authenticated `POST /api/{project}/user-feedback/` (new `internal/feedback`
  + `ingest.FeedbackSaver` seam, migration 0039 `user_feedback`). Read endpoints `GET /projects/:id/feedback`
  (inbox, LEFT JOIN events→issues for linkage) + `GET /issues/:id/feedback`. UI: a **User Feedback**
  project route + sidebar nav entry, and a feedback panel on the issue detail. Go test (save/list/issue
  linkage/skip-blank) + OpenAPI + i18n. — **end-to-end + headless-verified** (feedback → inbox linked to issue).
- [x] **feature flags** evaluations in event context: a **Feature flags** panel on the issue detail
  rendering `contexts.flags.values` ([{flag, result}]; boolean → on/off badges, else value), excluded
  from the generic context grid. Frontend-only (passed through the raw event). i18n. — **headless-verified**.
- [x] flag-change **suspect signal**: feature-flag changes are **derived from the event stream** — the
  digest records a `flag_change` (migration 0040 `flag_state`/`flag_changes`, new `internal/flags` +
  digest `FlagRecorder` seam) whenever a newer event flips a flag's observed value (out-of-order older
  events ignored). `GET /issues/:id/suspect-flags` surfaces changes in the 24h before an issue's
  first_seen; a **Suspect flags** panel on the issue detail shows `flag old→new · when`. Go tests +
  OpenAPI + i18n. — **end-to-end + headless-verified** (baseline→flip blamed for the issue that followed).
- [x] tests + i18n + OpenAPI — shipped per-feature above.

## UI foundation & design polish (cross-cutting)
- [x] **shadcn/ui foundation**: `components.json` + CLI workflow; canonical new-york Button re-themed onto the app's `@theme` tokens; Radix-based `tooltip`/`checkbox`/`radio-group`/`textarea`/`progress` primitives; raw `<button>/<input>/<select>/<textarea>` and plain `title=` tooltips swept to primitives; `cursor-pointer` on interactables. Steering note in `.cursor/rules/frontend-ui.mdc` to prefer `bunx --bun shadcn@latest add …`.
- [x] **charts on Recharts** (`ui/chart.tsx` wrapper): `Bars` (list trend + detail volume/series, hover tooltip, empty-state baseline + optional labeled axes), crash-free/uptime/check strips. "Events & affected users" → 2-col bordered cards w/ axes.
- [x] **issue-detail header redesign** (Sentry-style): big type + severity-bar message + `status · culprit · #id` meta line; Events(total)/Users headline stats; action bar unified to **2 button variants** (`default` Resolve + `secondary` Archive/Mark-reviewed/Subscribe) with inline Priority + Assignee controls; **Subscribe** moved next to Archive as an icon-only bell toggle. — **headless-verified**
- [x] **issue-detail right sidebar** (Sentry-style 2-col): Details (first/last seen + release + 24h sparkline), Comments, Activity feed, People moved out of the main column into a **full-height, sticky, bordered** right sidebar (left divider + internal scroll), **collapsible** via a round handle straddling the left border (reopen handle pinned to the right edge when collapsed; state persisted); action bar bounded top+bottom by rules. Neutral `secondary` buttons re-themed to a **white** background (border + elevated hover) instead of gray (state persisted in localStorage; main reflows to full width when hidden); `IssuePeople` made presentational (fetch + subscription state lifted to the route). — **headless-verified**

## Phase 2 follow-ups (issue-experience polish, Sentry gap) ☑
- [x] **Highlights** panel (curated, editable key fields) — `Highlights.tsx` resolves dotted event paths atop the detail; per-project `highlights` config (migration 0042, PATCH `{highlights:{paths}}`) editable in Settings; built-in defaults when unset — headless-verified
- [x] **Culture / SDK / session / Trace-details** context cards — `contextformat.orderContextEntries` ranks high-signal contexts first (Trace details → Session → runtime/browser/os…), friendlier titles + duration formatting (session `2m 5s`); SDK card already present — headless-verified + unit-tested
- [x] **geo/IP enrichment** of the user context — `internal/geoip` (dependency-free, cgo-free): private-IP classification built in + optional IPv4-range CSV (`GEOIP_CSV`); digest `GeoEnricher` seam stamps `user.geo` before scrubbing (honors SDK/relay geo); UI shows geo in the user panel + a default highlight — tested + headless-verified (81.2.69.142 → GB)
- [x] richer **breadcrumb rendering** (search + level/type filter + structured fetch/http/db) — `BreadcrumbList.tsx`: free-text search, level + type filters, structured http (`METHOD url [status]` colored), navigation (`from → to`), local timestamps — headless-verified
- [x] **resolve-in-next-release** — see Phase 2 state-actions line above
- [x] **"View raw JSON"** link on an event — `RawEventDialog.tsx`: dialog over the full stored `data` with copy-to-clipboard + download-as-file — headless-verified

## shadcn/ui `dashboard-01` adoption (whole-app restyle) — in progress
Adopt shadcn's official ready-made block conventions across the app: real `Sidebar`/`SidebarInset`,
the `Chart` area/interactive pattern, `SectionCards`, `Badge`/`Table`/`Tabs`/`Avatar`/`Separator`/
`Breadcrumb`, and a decluttered issue-detail page. Full token migration to shadcn's standard
vocabulary; issues list rebuilt on `@tanstack/react-table` (DataTable). Plan: full-migration +
full-DataTable (user-confirmed). Verified per phase with gates + headless screenshots (light+dark).
- [x] **Phase 0 — foundations (no visual change)**: rewrote `styles.css` to shadcn standard tokens
  (background/foreground/card/popover/primary/secondary/muted/accent/destructive/border/input/ring +
  full `sidebar-*` + `chart-1..5`) mapped onto the existing mauve OKLCH values (light+dark); kept
  severity/code tokens + radius/fonts; `@custom-variant dark` repointed at `data-theme`. Scripted,
  prefix-anchored token sweep across `ui/src` (84 files: `bg-surface`→`bg-card`, `text-fg`→
  `text-foreground`, `text-muted`→`text-muted-foreground`, `*-accent`→`*-primary`, `*-elevated`→
  `*-accent`, `ring-accent`→`ring-ring`, `bg-bg`→`bg-background`). Installed missing primitives
  (badge/separator/avatar/tabs/toggle-group/sheet/sidebar/table/skeleton/alert/breadcrumb/sonner) +
  `use-mobile` hook; reconciled: sidebar Tooltip→`TooltipRoot`, sonner off `next-themes`, `.ts(x)`
  import extensions stripped, CLI's neutral-HSL sidebar CSS removed. `card.tsx` gained full
  composition (Header/Title/Description/Action/Content/Footer) with the shadcn vertical rhythm gated
  on `CardHeader` presence so existing `<Card className="p-3">` call sites keep parity. `chart.tsx`
  replaced with the official shadcn Chart (ChartContainer/ChartStyle/ChartConfig/ChartTooltipContent/
  ChartLegend) extended into a compatible superset (`height`, `valueFormatter`, `hideSwatch`,
  `chartCursor`) so Bars/CrashFreeBars/CheckBars/UptimeBars work unchanged. Gates green (biome/tsc/
  vitest 35/build); headless-verified parity on dashboard (light), settings + issues (dark), login.
- [x] **Phase 1 — app shell / sidebar**: rebuilt `AppShell` on the real shadcn `Sidebar`
  (`SidebarProvider` + `Sidebar collapsible="icon"` + `SidebarInset`): brand header, global nav
  (Dashboard/Projects), the active/last project's sub-nav group, global Settings pinned bottom, and an
  account/logout footer. New `SiteHeader` (sidebar toggle + `Separator` + the page breadcrumb trail)
  replaces the old inline trigger. `Breadcrumbs` is now a header *registrar* (publishes crumbs to a
  `stores/header` store, renders nothing) so pages + `PageHeader` keep declaring `<Breadcrumbs items>`
  unchanged. Retired `stores/nav` + the bespoke left Drawer. Gates green; headless-verified expanded /
  icon-collapsed / mobile-Sheet, light+dark, with active states.
- [x] **Phase 2 — dashboard**: KPI row rebuilt as shadcn **SectionCards** (Card composition +
  subtle `from-primary/5 to-card` gradient); event-volume rebuilt as the signature **filled
  AreaChart** (official `ChartContainer`/`ChartConfig` → `--color-count`/`--chart-1`, gradient defs,
  `CartesianGrid`, date `XAxis`, `ChartTooltipContent`) — range driven by the existing `DateRangeMenu`
  (no redundant in-chart toggle); per-project breakdown → shadcn **Table**; top-issues counts →
  **Badge**; crash-free kept as a themed bar strip. `WidgetCard` uses `CardHeader`/`CardContent`.
  Verified with 27 seeded events (harness now ingests envelopes): area chart, KPIs, badges, table —
  light + dark.
- [x] **Phase 3 — issues list → shadcn DataTable**: new `IssuesDataTable` on `@tanstack/react-table`
  (core row model + row selection) rendered with the shadcn `Table`. Column defs for select/issue/
  last-seen/age/trend/events/users/priority/assignee with responsive `hidden … table-cell` classes;
  header swaps to the bulk-action bar while rows are selected. All bespoke behavior preserved: server
  toolbar/filters/saved-searches/keyset "load more", optimistic priority+assignee, 6 bulk actions
  (priority/resolve/mute/unmute/merge/clear), unread dots, per-level bar, batch sparkline + 24h/14d
  toggle. Row navigates on click except within `[data-no-rownav]` islands; the title is a real Link.
  Route selection moved from a `Set` to TanStack `rowSelection`. dnd row-drag intentionally omitted
  (issues are server-sorted). Gates green; headless-verified: render, select-all→bulk-bar swap,
  row-click nav, light+dark.
- [x] **Phase 4 — issue-detail redesign**: decluttered the 983-line page. Header meta line now uses
  shadcn **Badges** (level color-coded + status/substatus) instead of hand-rolled pills. The long
  left-column stack is organized into **Tabs** — Stack trace (highlights + stacktrace + event-nav +
  attachments), Breadcrumbs, Tags, Context (feature-flags + contexts grid + trace waterfall +
  packages + extra + request/user/sdk), Grouping — with triggers shown only when that section has
  content (`hasContext` flag; breadcrumbs/tags/grouping conditional). The Events&Users series chart +
  action bar stay above the tabs; the right rail (Details/Comments/Activity/People/Similar) is
  unchanged (already collapsible + mobile Drawer). Gates green; headless-verified: header badges,
  tab switching (aria-selected + panel content), light+dark. _Right-rail Sheet swap deferred — the
  existing Drawer works._
- [x] **Phase 5 — finish**: `StatusBadge`/`SubstatusBadge`/`MonitorStatusBadge` now wrap the shadcn
  `Badge` (unified shape; semantic colors kept; fixed a latent `bg-danger`→`bg-error` typo in the
  escalating substatus). `sonner` `<Toaster>` mounted at the app root (`__root.tsx`). Docs updated:
  `ui-style-spec.md` (standard-token table + shadcn/dashboard-01 component conventions) + this file +
  `roadmap.md`.
- [x] **Phase 6 — post-review polish** (user feedback pass): fixed the systemic bare-`rounded`=10px
  bug (radius override made checkboxes/menus render circular) — swept bare `rounded`→`rounded-sm`
  (24 files) + checkbox `rounded-[4px]`; issues-DataTable bulk-action + load-more buttons → shadcn
  `Button`; softened table row lines (`border-border/60`, less "gridded"); stronger input outlines
  (`--color-input` dark 15%→22% / light 0.915→0.875) for readability; issue-detail right rail
  rebuilt as a cohesive stack of shadcn Cards via a shared `RailSection` (Details/Comments/Activity/
  People/Suspect commits+flags/Feedback/Similar), removed the redundant "Stack trace" heading, the
  resolved-in-release + source-mapped pills → `Badge`, and the Events&Users range selector → shadcn
  `ToggleGroup` with Card composition; converted the last hand-rolled tables (performance, profiling)
  to the shadcn `Table`. Gates green; headless-verified light+dark. _Remaining nicety: `Empty`/
  `Skeleton` primitives (existing empty-states already use bordered cards)._
- [x] **Phase 7 — base color → neutral**: swapped the mauve palette for shadcn's **"neutral"** base
  (zero-chroma grayscale) per user preference. Stripped the plum chroma/hue from every grayscale
  token in `styles.css` (both `@theme` dark + `:root[data-theme="light"]`) while preserving all
  tuned lightness values (grayed light canvas `0.948`, border/input weights, card pop); severity,
  chart, and code-syntax tokens kept untouched. `ui-style-spec.md` updated. Gates green (tsc/build/
  vitest); headless-verified dashboard + issues list + issue detail, light+dark.
- [x] **Phase 8 — overflow + header-card polish** (user feedback): fixed a horizontal page scrollbar
  on the issues list — a long issue title forced the table past the viewport. Root causes: (1)
  `SidebarInset` was a flex child without `min-w-0`, so wide content grew the track and scrolled the
  whole page; added `min-w-0`. (2) The issue-title column didn't truncate — made it the flexible
  column (`max-w-0` cell) with `min-w-0` on the flex parents so the title ellipsizes. Verified 0
  page/table overflow at 1024–2560px. Also wrapped the issue-detail **header** (title + stats +
  action bar) in a `Card`, and turned the Priority & Assignee controls into labeled buttons
  (`showLabel`, white `bg-card` + border) matching the Resolve/Archive height. Gates green; headless
  light+dark. Resolved state now renders a green "✓ Resolved" status label + a white `outline`
  "Unresolve" button beside it (was a single black Unresolve button).
- [x] **Phase 9 — mobile overflow** (user feedback): the issue-detail "Events & affected users"
  header (title + 4 long "Last 24 hours"… range buttons in a non-wrapping `justify-between` row)
  overflowed on mobile. Fixed: header now stacks (`flex-col sm:flex-row`) and the range toggle uses
  compact labels (`24h`/`7d`/`14d`/`30d` — new `period_short_*` keys en+vi; the long phrasing stays
  in the DateRangeMenu dropdown) + `max-w-full flex-wrap`. Verified 0 page overflow at 375/390/414px.
  Also compacted the detail header for mobile: the culprit wraps to its own full-width line on mobile
  (inline on desktop) so it stays readable, the Resolve/Archive/subscribe-bell cluster no longer
  wraps (only "Mark reviewed" may drop below), and the Events/Users headline stats stack onto their
  own line under the title on mobile (`flex-col sm:flex-row`). The Archive button is icon-only on
  mobile (label + caret `hidden sm:inline`, with an `aria-label`) so the cluster never overflows —
  sized to a 30×30 square (`max-sm:w-8 max-sm:px-0!`) matching the subscribe bell's `icon-sm`.
- [x] **Phase 10 — auth pages → shadcn `login-02` style**: reworked the shared `AuthLayout` into the
  two-column `login-02` split — brand top-left + centered form on the left, full-height cover panel
  on the right (`lg:block`). Cover is a CSP-safe branded gradient (logo + name + `auth_panel_tagline`,
  en+vi) instead of login-02's external `<img>`. Dropped the block's social/signup/forgot elements
  (N/A for a self-hosted, invite-based app); kept email/password + TOTP + error handling. Applies to
  login, setup, and accept-invite. Gates green; headless-verified login (desktop light+dark, mobile)
  and the setup wizard.
- [x] **Phase 11 — forgot/reset-password flow** (full-stack): mirrors the invite pattern.
  - Backend: migration `0043_password_reset_tokens` (only the SHA-256 hash is stored, like
    sessions/recovery-codes); `auth.RequestPasswordReset` / `CheckResetToken` / `ResetPassword`
    (single-use, 1h `PasswordResetTTL`, supersedes prior tokens, invalidates ALL sessions on reset
    via new `DeleteUserSessions`); public routes `POST /auth/forgot-password`, `GET
    /auth/reset-password/:token`, `POST /auth/reset-password`. Forgot always 200 (no account
    enumeration). Email via new `notify.SendPasswordReset` (log-only fallback when no SMTP).
  - Frontend: "Forgot your password?" link on login (login-02 placement), `/forgot-password` +
    `/reset-password` routes (validate-on-load → form → done/invalid states) in the AuthLayout card;
    `api.forgotPassword`/`checkResetToken`/`resetPassword`; i18n en+vi.
  - OpenAPI: the 3 endpoints documented. Tests: 6 new `auth` service tests (flow, no-enumeration,
    expiry, weak-pw non-consuming, supersede, garbage token). Gates green; **E2E-verified** (forgot
    → scrape logged link → validate → reset → old-pw 401 / new-pw 200; token single-use).
- [x] **Phase 12 — email templates → Go templates + reusable components**: new
  `internal/notify/email` package renders every email (password reset, issue/monitor/mention
  alerts, and the Phase-11 alert-channel emails) from ONE reusable component set — a `notification`
  template composed of `{{define}}` header/footer/button partials — driven by a structured
  `email.Notification{Heading, Body, Meta, Button, Footnote}`. Styling mirrors the neutral shadcn
  palette but is table markup + fully-inline CSS so it survives legacy clients (Outlook). Each render
  emits BOTH HTML and a plain-text fallback; `notify.Sender` now takes a `Message{Subject, HTML,
  Text}` and ships **multipart/alternative** (text-only when no HTML). `notify` + `alerts` both map
  their events onto `email.Notification`. HTML auto-escapes user content (issue titles). Tests: email
  render/escaping/button-omission + multipart `buildMessage`; updated notify/alerts sender fakes.
  Visually verified (headless render of reset + issue emails); reset E2E still green.
- [x] **issue-detail UI/UX redesign** (ui-ux-pro-max "data-dense dashboard" pass, kept neutral/shadcn
  + the no-tabs Sentry-style vertical spread): **skeleton** loading placeholder matching the layout
  (`IssueDetailSkeleton`) replaces the full-screen spinner (no content jump); a sticky **"On this
  page" jump-nav** under the site header (anchor chips to the sections actually rendered, smooth-scroll
  respecting reduced-motion, `scroll-mt-28` targets, **scroll-spy** highlights the active section's
  chip) — not tabs, every section stays rendered; a **condensed primary action** (Resolve/Unresolve)
  surfaces in that bar once the header scrolls out of view (desktop); the metadata **right rail is
  sticky** on desktop (pins under the nav, scrolls internally when tall); consistent section anchors/ids.
  The nav bar is a solid `bg-card` surface and the active chip a filled `bg-primary` pill for contrast
  against the gray canvas. New i18n (en/vi). Gates green; headless-verified desktop light+dark (full +
  scrolled/sticky, scroll-spy) + mobile.

## Phase 17 — API token management pages (Personal + Organization) ☑
- [x] **Personal tokens** page: promoted the personal access tokens (`api_tokens`, `/account/tokens`,
  Bearer→user) out of the Security page into a dedicated `/settings/tokens` page — create (name) →
  shown-once value with **copy-to-clipboard**, list (name, created, last used), revoke. Shared
  `TokenManager` component powers both token pages.
- [x] **Organization tokens** (NEW, admin-only): org-scoped tokens not tied to a user, for
  CI/automation. Migration `0045_org_tokens` (id, name, token_hash UNIQUE, created_by, created_at,
  last_used_at); `auth` gained `OrgToken` + `CreateOrgToken`/`ListOrgTokens`/`RevokeOrgToken`;
  **`AuthenticateToken` now resolves personal → org tokens**: an org bearer token authenticates as a
  synthetic admin principal (`User.ID = "orgtok:"+id`, audited by token id; a valid personal token for
  an inactive user is still rejected rather than falling through). Admin-only routes `/org-tokens` +
  `/settings/org-tokens` page + settings sub-nav tab (admin).
- [x] **CSRF skip for Bearer**: the `/api/_` CSRF middleware now skips `Authorization: Bearer`
  requests (header auth isn't CSRF-vulnerable) so token clients can POST/PATCH/DELETE — org tokens are
  useless for CI otherwise.
- [x] tests (auth service create/list/revoke + Bearer dual-resolution + inactive-user rejection) +
  OpenAPI (`/org-tokens` + `OrgToken` schema) + i18n (en/vi). **E2E-verified**: org token → admin
  `GET /members` 200; personal token → `GET /auth/me`; garbage → 401; both pages screenshot-verified.
- [x] **CSRF skip for Bearer**: the `/api/_` CSRF middleware skips `Authorization: Bearer` requests
  (header auth isn't CSRF-vulnerable) so token clients can POST/PATCH/DELETE.

### Phase 17.1 — Token permission scopes + create dialog ☑
- [x] **Scopes** (Sentry-style): both token types now carry permission scopes (migration
  `0046_token_scopes` adds `org_tokens.scopes`; `api_tokens.scopes` already existed from 0001). Catalog
  in `internal/auth/scopes.go`: `event:{read,write,admin}`, `project:{read,write,admin,releases}`,
  `org:{read,write,admin}` with transitive implication (admin ⊃ write ⊃ read; project:write also grants
  project:releases). `HasAnyScope` treats an **empty scope set as unrestricted** — legacy tokens and
  session logins are unaffected (back-compat).
- [x] **Enforcement is bearer-only** (`scope`/`scopeMethod` middleware; session/role governs cookie
  auth). Reads gated at group level, writes per-route: `/issues` event:*, merge → event:admin;
  `/projects` reads project:read + per-route writes (artifact upload → project:releases); `/releases`
  writes → project:releases; `/org`,`/teams` org:*; `/members` org:read/org:admin. Scopes **only narrow**
  — a token never exceeds its principal's role.
- [x] **`denyBearer`**: account self-management (`/account/*`) and token administration (`/org-tokens`,
  `/account/tokens`) are session-only, so a narrow token can't escalate by minting a broader one or
  changing the owner's credentials.
- [x] **Create dialog**: the inline create form became a modal `Dialog` with a grouped scope picker
  (checkbox + verbatim scope string + description) and a name field; requires ≥1 scope. List rows show
  scope `Badge`s (or "Full access" when unrestricted). Scopes plumbed through `api.ts`, `TokenManager`,
  and a shared `tokenScopes.ts` catalog; OpenAPI gains a `TokenScope` enum + `scopes` on token schemas
  and create bodies (token-mgmt paths marked session-only).
- [x] tests (`scopes_test.go`: sanitize, hierarchy, round-trip persistence). **E2E-verified** (13
  assertions): org:read reads members but can't write/read projects; project:read reads projects only;
  org:admin implies org:read; empty scopes unrestricted; `denyBearer` blocks Bearer token-minting;
  personal event:read hits `/auth/me` but is denied `/projects`; scopes persist in list payload; create
  dialog + scope badges screenshot-verified (light).

## Phase 18 — Source Maps management page (project) ☑
- [x] Backend: extended `internal/sourcemaps` with `ListReleases` (per-release summary — count, total
  size, most-recent upload; `GET /projects/:id/artifacts` was per-release only, no project-wide view)
  and `Delete` (reclaims the blob when unreferenced — see blob-GC below). New routes
  `GET /projects/:id/artifact-releases` (project:read) and `DELETE /projects/:id/artifacts/:artifactId`
  (project:releases). Migration N/A (reuses 0008 table).
- [x] UI: new project page `/projects/$projectId/source-maps` — two-pane (releases list → files
  table), per-file type `Badge` (minified/source map) + size + uploaded time + delete (inline
  confirm). Multi-file **upload dialog**: release field (prefilled from selection) + multi `<input
  type=file>`; type auto-detected from `.map` extension; uploads each file (base64) sequentially.
  Added **Source Maps** sidebar nav item (FileCode2) between Releases and Monitors.
- [x] `api.ts` (`ArtifactRelease` type + `listArtifactReleases`/`deleteArtifact`), i18n en+vi, OpenAPI
  (`ArtifactRelease` schema + the paths). Tests: `sourcemaps/repo_test.go` (release grouping +
  scoped delete + not-found). **Headless-verified**: populated page (light+dark), upload dialog,
  empty state; `artifact-releases` payload confirmed (grouped counts/sizes).
- [x] **Zip upload**: `POST /projects/:id/artifact-bundle` (project:releases) extracts a zip
  server-side — `.js/.mjs/.cjs/.jsbundle`→minified, `.map`→sourcemap, other files skipped; returns
  `{uploaded, skipped, artifacts}`. Decompression-bomb guarded (per-file `maxBytes`, per-archive
  `maxZipTotalBytes`=256 MiB, `maxZipEntries`=4096, limited-reader). The upload dialog accepts `.zip`
  (shown with an "archive" badge) alongside loose files, routing each to the right endpoint.
- [x] **Download**: `GET …/artifacts/:artifactId/download` (single file, attachment) and
  `GET …/artifact-bundle?release=` (whole release re-zipped); UI adds a per-file download icon + a
  "Download all" button (session-cookie anchor hrefs).
- [x] **Blob GC**: deleting an artifact reclaims its blob **iff** no row in any table sharing the
  content-addressed store (`sourcemap_artifacts`, `events`, `profiles`, `event_attachments`) still
  references the key (`repo.BlobReferenced` + `blob.Store.Delete`) — no orphans, no corrupting a
  shared attachment/profile/event. **Headless-verified**: zip extract (2 uploaded / 1 skipped),
  single + bundle download, blob-file count 3→2 on delete, and a zip uploaded through the dialog.

## Phase 19 — Project soft-delete (30-day grace) + restore ☑
- [x] Migration 0049: `projects.pending_delete_at` (nullable ms) + index. NULL = active.
- [x] `projects` domain: `Delete` stamps `pending_delete_at` (idempotent — keeps the original
  schedule), `Restore` clears it, `List` hides pending projects, `ListPendingDelete` for the trash
  view, `ResolveForIngest` excludes pending (ingest rejected immediately). `PurgeExpired` hard-deletes
  projects past the grace window (`DefaultPurgeGraceDays` = 30, `Config.PurgeGraceDays`). The
  **purge is an explicit multi-table sweep** (`repo.Purge`): FK enforcement is off in this app, so
  ON DELETE CASCADE can't be relied on — it deletes across every project-scoped table (direct
  project_id + transitive via issue/event/release/monitor/rule + scope-based `event_buckets`),
  children before parents, in one transaction; orphaned blobs are then reclaimed by the Tier-1 blob
  GC. `purge_at` (pending + grace) surfaced in the API for the countdown.
- [x] Retention sweeper runs `PurgeExpired` on its clock (`SetProjectPurger`).
- [x] HTTP (admin): `DELETE /projects/:id` (schedule), `POST /:id/restore`, `GET /projects/pending-delete`.
- [x] UI: project Settings "Danger zone" → delete (confirm dialog); a "Pending deletion" section on
  the projects list with per-project purge countdown + **Restore**. api.ts + i18n (en/vi) + OpenAPI
  (`delete`/`restore`/`pending-delete` paths + `pending_delete_at`/`purge_at` on Project).
- [x] **Access guard**: a soft-deleted project must be fully unreachable, not just hidden. Added
  `requireProjectActive` middleware on the `/projects/:id/*` group — it 404s pending (or missing)
  projects for every sub-resource (detail, issues, dashboard, monitors, edit, …), exempting the
  collection routes, `DELETE` (idempotent), and `/restore`. It parses the id from the path because
  group middleware runs before Fiber binds `:id`. Frontend: `useProject` drops the cache entry and
  redirects to `/projects` on a 404 (kills direct-URL access + stale switcher clicks); the sidebar
  refetches its list on navigation and forgets a deleted `last`-project; delete/restore call
  `invalidateProject`. `service.Get` stays permissive for internal callers (e.g. alert-name lookup).
- [x] Tests: lifecycle (delete→hidden/ingest-rejected→restore, idempotent re-delete), `AccessState`,
  purge completeness + cross-project isolation. **Headless-verified**: sweeper purged an expired
  project (404, ingest 403); soft-delete set purge_at +30d, hid it, rejected ingest; **every pending
  sub-resource endpoint 404s while an active sibling stays 200**; direct URL to a pending project
  redirects to /projects; the switcher excludes it; restore returns it to the active list.

## Phase 20 — Notification emails: richer alerts + weekly report ☑
- [x] **Alert emails carry event detail** (Sentry-style). `notify.Alert` gained an event snapshot
  (environment, event id, timestamp, exception type/value, top stack frames, tags, user); the digest
  populates it from the parsed event (`alertFrames` = crashing-frame-first, capped; `alertTags` =
  sorted, capped). Threaded through `alerts.Event` (persisted in the delivery payload) into the
  email: a monospace **Exception** block (type + value + frames, in-app frames badged), a **Tags**
  pill grid, and User/When meta rows. `email.Notification` extended; HTML + text templates updated.
- [x] **Weekly report email** (`internal/report`). Org-wide digest of the past week — errors,
  transactions, new/unresolved issues, crash-free, a **daily-events column bar chart**, an
  **errors-by-project horizontal bar chart**, top issues, and slowest transactions — reusing
  `dashboards.Overview("")`. Sent to all active members at the start of each week; **skipped when the
  week had no events**. Idempotent via `report_runs` (migration 0050) so a restart/extra tick never
  double-sends. Charts are **CSS/HTML only** (no SVG/JS) so they render in every mail client, with a
  distinct categorical color per bar.
- [x] Config: `WEEKLY_REPORT_ENABLED`, `WEEKLY_REPORT_HOUR`, and `REPORT_WEEK_START`
  (monday…sunday or 0-6) — the configurable first day of the week sets both the reporting window and
  the send day. Wired a background scheduler in `cmd/server` (hourly tick, like the other sweepers).
- [x] Tests: email render (exception/frames/tags + report bars/colors), report build (skip-empty,
  full content, per-bar colors), `weekStartOnOrBefore` (Monday/Sunday/boundary). **Verified**: the
  enriched alert email delivered through the live pipeline to Mailpit; report + alert emails rendered
  and screenshotted (light).

## Phase 21 — Per-user email language (i18n emails) ☑
- [x] Persist `users.locale` (migration 0051, default 'en'); `auth.NormalizeLocale` +
  `SupportedLocales` (en, vi). Profile update carries an optional `locale` (pointer → omit leaves it
  unchanged); new `POST /api/_/account/locale` sets it standalone. `toUserView` + OpenAPI updated.
- [x] Server-side email catalog `internal/notify/email/i18n.go` (en + vi) with `T`/`Tf` + a `t`
  template func and `GroupByLocale`. All email templates (notification + report + shared partials)
  and every Go-built string (alert verbs/headings/meta/subjects, report title/segments/subject,
  password-reset, mentions) are localized. Footer note removed; "Sentry" dropped from the footer.
- [x] Emails render per recipient: alerts, weekly report, mentions group recipients by their stored
  locale (`LocaleFunc` resolver wired from `cmd/server` via `ListUsers`) and render + send once per
  language; password reset uses the target user's locale. Unknown/non-member addresses → default.
- [x] UI: the language switcher now also persists the choice to the account (`api.setLocale`) so the
  UI language and email language stay in sync.
- [x] Tests: catalog fallback + vi rendering (alert + report templates), alerts `notification`/
  `subjectFor` vi, report per-locale send (vi subject + body), `NormalizeLocale`. Verified: vi alert
  + vi weekly-report emails rendered and screenshotted; migrations apply clean (schema v51).

## Branding, config & delivery polish
- [x] **Mascot everywhere**: favicon pack (`ui/public/favicon-*` + `site.webmanifest`) wired in
  `index.html`; shared `Logo` component replaces the lucide-`Bug` brand mark in the sidebar header +
  auth cover panel; email header shows the hosted mascot via `email.SetLogoURL` (falls back to a text
  badge when unset — clients strip `data:` URIs so it must be hosted). Headless-verified.
- [x] **Responsive settings**: the account-settings tab bar (8 tabs when admin) now scrolls
  horizontally instead of overflowing the page (`overflow-x-auto`, edge-bleed padding, `whitespace-
  nowrap`/`shrink-0` tabs). Verified at 390px: nav scrolls (720→390) with 0 px page overflow. Project
  settings + sub-pages already use `min-w-0`/`truncate` (no tables).
- [x] **Configurable site title**: removed the hardcoded `<title>`; the tab name comes from runtime
  config `SITE_TITLE` (→ `window.__ENV__.VITE_SITE_TITLE`, surfaced by `cmd/run`; `clientEnv.siteTitle`
  + `useDocumentTitle` default "Go Bug Tracker"). Verified: `SITE_TITLE=Acme Error Tracker` → tab +
  per-route titles. Documented in `.env.example`.
- [x] **SMTP via `wneessen/go-mail`**: replaced hand-rolled `net/smtp` + MIME builder with go-mail
  (`buildMsg` → multipart/alternative). New `SMTP_USE_SSL` env → implicit TLS (SMTPS/465); otherwise
  opportunistic STARTTLS (upgrade if offered, else plaintext for local mailpit). Auth auto-negotiated
  when a username is set. Tests: `buildMsg` MIME (text-only vs multipart) via `WriteTo`, sender
  selection. Live-verified: ingest → alert email delivered to mailpit (HTML+text, mascot logo).

## Reverse-proxy & retention (bugsink-parity config)
- [x] **Real client IP behind a proxy**: `TRUST_PROXY_HEADERS` + `PROXY_HEADER`
  (X-Forwarded-For | X-Real-IP) + `TRUSTED_PROXIES` (CIDRs; empty = trust
  unconditionally) wired into `fiber.Config` (ProxyHeader/EnableTrustedProxyCheck/
  TrustedProxies). Fixes geo-IP, audit/login IP, and affected-user IP recording the
  proxy address instead of the client. Config tests + live-verified (XFF request from
  a trusted loopback logs `203.0.113.7`).
- [x] **Age-based error retention**: `MAX_EVENT_AGE_DAYS` (0 = off) — the retention
  sweeper deletes error events older than N days across all projects, preserving
  first-seen/regression markers (`never_evict`) and repairing denormalized counts.
  Complements the per-project count cap. Unit test (`TestSweepAgeAll`) + `.env.example`.

## Geo-IP: Atlas sidecar
- [x] **Atlas geo sidecar** (github.com/alisinabh/atlas): optional `ATLAS_URL` →
  `geoip.NewAtlasResolver` queries `GET /geoip/lookup/City/{ip}` and parses the
  GeoIP2 City payload (country iso/name, top subdivision, city). `geoip.Chain`
  prefers Atlas for public IPs (IPv4 **and** IPv6), falling back to the CSV
  resolver (which still labels private/local IPs); private/unparseable IPs
  short-circuit with no network call. Tests: httptest parse + not-found +
  private-skip + transport-error miss + chain ordering/fallback. `.env.example`
  + a commented, MaxMind-instructed `atlas` service in `docker-compose.yaml`.
  Live-verified: ingest with a public IP → digest queried Atlas → stored event
  user geo = the Atlas response.

## CI / release
- [x] GitHub Actions: push to `main` → `nightly` when `cmd/`, `internal/`, `migrations/`, `ui/`,
  Go modules, or Docker files change (doc-only commits skipped); semver tag `v*` → `:latest` +
  `:{{version}}`; manual `workflow_dispatch` requires an explicit image tag and publishes that tag.
