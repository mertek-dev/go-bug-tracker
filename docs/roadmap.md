# Roadmap

Phased path to the full product (`docs/steering/product-vision.md`). Each phase is independently
shippable and leaves the app working. Granular checklist in `docs/tasks.md`. Update this file when a
phase completes; tick boxes in `tasks.md` as you go.

Legend: ☐ not started · ◐ in progress · ☑ done

---

## Phase 0 — Foundations ☑
**Goal:** a runnable, tested skeleton you can log into and create a project in.
- `internal/config`, `internal/log`, `internal/ids`.
- `internal/storage/sqlite` (open, WAL, golang-migrate runner) + `cmd/server migrate`.
- `internal/jobs` durable SQLite queue + bounded worker pool (retry/backoff).
- `internal/transport/http` Fiber app, middleware (request-id, logging, recover), `/healthz`.
- **Frontend serving (not embedded)**: serve built `ui/dist` as files from `DIST_DIR` (Fiber
  filesystem middleware, SPA fallback); `cmd/run` entrypoint injects runtime env (`env.js`) at
  container boot. Frontend changes never recompile the backend.
- `internal/auth`: users, argon2id, sessions, login/logout, CSRF, **first-run setup wizard**
  (`/setup` when no users) + optional `BOOTSTRAP_ADMIN_*` env pre-seed.
- `internal/projects`: project CRUD, **numeric `project_number` sequence**, `project_keys`
  (sentry_key) + DSN rendering (`BASE_URL` + project_number + key).
- UI shell: app layout, setup wizard, login page, project list/create, project settings (DSN + snippet).
**Exit:** `make dev` runs; first-run setup creates admin; create a project; copy its DSN.
Migrations apply. CI gates green.

## Phase 1 — Error ingestion core ◐  ← the compatibility milestone (core done)
**Goal:** a real Sentry SDK can send errors and they become grouped issues.
**Status:** core complete + live-verified (envelope/store ingest → queue → digest → grouped issue;
auth, content-encoding, idempotency, atomic counters). Remaining: capture real-SDK fixtures for
compat hardening; quota/429 lands in Phase 3.
- `internal/ingest`: DSN/auth resolution, quota check stub, content-encoding decode (gzip/deflate/br)
  with dual size caps, **streaming envelope parser**, legacy `/store/` handler, persist raw items.
- Enqueue digest jobs; `200 {"id":…}` responses; `400/403/413` matrix.
- `internal/digest`: consume jobs, normalize, **grouping** (`docs/steering/grouping.md`), create
  `Issue`/`Grouping`/`Event`, denormalized columns + counts, `first_seen` turning point.
- Compatibility fixtures in `testdata/` from python/go/js/node SDKs; end-to-end ingest test.
**Exit:** point `sentry-python` + `@sentry/node` at a project DSN → issues appear correctly grouped
with readable stacktraces. Duplicate `event_id` is idempotent.

## Phase 2 — Issue experience ☑
**Goal:** triage errors in the UI.
**Status:** complete + live-verified — issue list (status tabs, **search**: free-text FTS5 +
`key:value` tags), issue detail (stacktrace in-app/system + context line, tags, **breadcrumbs**,
**context cards**, **request/user panels**, **activity timeline**, **volume sparkline**, stats),
resolve/ignore + regression, **assignment** (`/users` picker), **comments** thread, and a basic
**email-on-new-issue / regression** hook (`internal/notify`, best-effort from the digest worker).
Phase 2 follow-ups (issue-experience polish) now **complete**: Highlights panel (editable per-project
field paths), ordered Culture/SDK/Session/Trace-details context cards, geo/IP enrichment
(`internal/geoip`, optional `GEOIP_CSV` + private-IP classification), richer breadcrumbs
(search + level/type filters + structured http/navigation), resolve-in-next-release, and the
"View raw JSON" event dialog. Event-to-event navigation also shipped (neighbors).
- Issue list: filters (`status/level/environment/release/query`), cursor pagination, sort, volume
  sparkline, severity treatment.
- Issue detail: latest/specific event, stacktrace (in-app vs system, highlighted line, context),
  breadcrumbs, tags, contexts, request/user; event-to-event navigation; activity timeline.
- State: resolve / resolve-in-next-release / mute(until) / unmute / **regression** reopen; assign;
  comments.
- `event_tags` + per-issue `issue_tags` rollup for tag filters; `event_buckets` rollup for volume
  sparklines; **FTS5** index for free-text `query=`. Basic **email-on-new-issue / regression** hook.
**Exit:** an on-call dev can find (by tag/text), read, assign, comment on, and resolve an error.

## Phase 3 — Quota, rate limiting & retention ☑
**Goal:** bounded resource use under sustained/bursty load.
**Status:** complete + live-verified — fixed-window quota (`internal/quota`, per-project + global,
5min/hour/month) rejects over-budget ingest with `429` + `X-Sentry-Rate-Limits` + `Retry-After`;
retention sweeper (`internal/retention`) evicts oldest/most-irrelevant events over
`retention_max_events` while preserving `never_evict` first-seen/regression markers and repairing
denormalized counts; `client_report` discarded events are counted and surfaced (with quota usage +
`is_quota_exceeded`) via `GET /projects/:id/ingest-stats`.
- Quota enforcement (per-project + global, 5min/hour/month) → `429` + `X-Sentry-Rate-Limits`.
- Retention eviction by relevance once over `retention_max_events`; preserve first-seen/regression
  (`never_evict`). Background ticker sweep job.
- `client_report` accounting; ingest metrics surfaced.
**Exit:** a flood is shed with 429s without stalling; disk stays bounded at the configured cap. ✓

## Phase 4 — JS source maps ☑
**Goal:** readable stacktraces for minified JS.
**Status:** complete + live-verified — content-addressed blob store
(`internal/storage/blob`); per-release artifact upload/list API
(`POST/GET /projects/:id/artifacts`, `internal/sourcemaps` + migration 0008); a Base64-VLQ v3
resolver that rewrites minified frames to original file/line/col/function + source context, applied
in the digest **before** grouping + storage (so issues group on, and the UI shows, original frames);
UI `source-mapped` badge + per-frame indicator + source context in the stacktrace.
- Artifact upload API (per release): `source` + `sourcemap`, stored in blob store.
- Source-map resolution in digest: minified frame → original file/line/col/function + source context.
- Grouping uses resolved frames. UI shows original frames with an indicator.
**Exit:** a `@sentry/react` production error shows original source frames, not minified. ✓
(verified: `app.min.js:1:11 in n` → `src/checkout.ts:6 in total` with source context)

## Phase 5 — Settings & account management ☑
**Goal:** a real Settings area — manage your profile, add/manage users, and manage teams. Scope
decision (locked): **single organization, global roles (`admin` | `member`), no per-team access
isolation.** (Lifts the "no invites / no member management" gap; multi-org + per-team RBAC stay out.)
**Status:** complete + live + headless-verified — Profile (name/email/password), Security (sessions,
**2FA TOTP** with QR + login enforcement, **API tokens** + Bearer auth), Members (invite→accept,
roles, guards), Teams (CRUD + project reassignment), Organization settings, and server-side
`requireAdmin` authz, plus one-time **2FA recovery codes**, and a **forgot/reset-password** flow
(hashed single-use token, 1h TTL, emailed link, all sessions invalidated on reset).
- **Settings shell**: a `/settings` area with sub-nav (Profile · Security · Members · Teams ·
  Organization); admin-only sections gated by the global role.
- **Profile**: change display name + email + password; view + revoke active sessions.
- **Security**: 2FA (TOTP) enroll/verify + API token management. (These two account bits used to live
  under Hardening; they belong here.)
- **Members**: invite users (signed invite link or admin-set temp password), member list, global
  role (`admin`/`member`), deactivate/remove. (Closes the "no way to add a second user" gap.)
- **Teams**: management UI — create / rename / delete teams, assign projects (no per-team
  membership; teams stay an organizational grouping).
- **Organization**: single-org settings — org name + defaults (default team, default retention).
- **Enforce** the global role server-side on mutating admin endpoints (members, teams, org, project
  delete) — first real authz beyond "authenticated".
**Exit:** an admin can invite a teammate, who sets a password, signs in, edits their profile, and is
restricted from admin-only settings.

## Phase 6 — Releases & health ☑
**Goal:** know which release is healthy.
**Status:** complete + live-verified end-to-end. Release registry (auto-registered from events in the
digest and from sessions in the recorder; denormalized counts survive eviction). `session`/`sessions`
envelope ingestion → hourly `session_aggregates`, with `session_users` dedup for distinct users.
Computed on read: **crash-free sessions, crash-free users, adoption**. **Deploys** (`deploys` table,
`GET`/`POST /releases/:id/deploys`). **Per-release regression signal** (`?regressed_in=` via the
`regressed` turning points). UI: releases list (crash-free column) + detail (6-stat health card,
deploys list + record form, "Regressions in this release", issues). Plus a fix for digest
`SQLITE_BUSY` deadlocks under bursts (`_txlock=immediate`).
Verified live: 10 sessions/1 crashed → 90% crash-free sessions; 10 users/1 crashed → 90% crash-free
users; resolve→re-fire shows up under regressions; deploy recorded.
**Exit:** crash-free % (sessions + users) and adoption per release; "regressed in X" is visible. ✓

## Phase 7 — Performance & tracing ☑
**Goal:** transactions and distributed traces.
**Status:** complete + verified. `transaction` envelope items → `transactions`/`spans` (migration 0019),
ingested via a separate `perf` job (SDK-sampled, stored in full, no server resampling). Reads:
`GET /projects/:id/performance` (per-transaction p50/75/95/99 + throughput) and
`GET /projects/:id/traces/:traceId` (span waterfall + errors on the trace, linked via `events.trace_id`).
UI: Performance table + op-colored trace waterfall + error→trace link. Perf data evicted on
`perf_retention_days` (separate sweep). Live-verified: percentiles correct, waterfall assembled,
error linked to its trace.
- Transaction/span ingestion; trace assembly via `trace_id`/`parent_span_id`. Volume is controlled by
  the SDK's `traceSampleRate`; we store sampled transactions in full and evict perf data on its own
  shorter clock (`perf_retention_days`), independent of error retention.
- Performance list (slow transactions, p50/75/95/99, throughput); trace waterfall view; link
  errors ↔ traces via `contexts.trace`.
**Exit:** a traced request shows its span waterfall and links to any errors on the same trace; perf
data stays bounded under high transaction volume.

## Phase 8 — Profiling ☑
**Goal:** flamegraphs for slow code.
**Status:** complete + live + headless-verified. `profile` envelope items (Sentry sample format v1)
→ separate `digest_profile` job (SDK-sampled, stored in full, bypasses the event quota); raw profile
JSON in the content-addressed blob store, metadata + trace/transaction linkage in `profiles`
(migration 0022, idempotent on `(project,event_id)`). Aggregation is server-side: samples→stacks→
frames fold into a per-thread icicle tree (stacks reversed leaf→root, weights = sample count). Reads:
`GET /projects/:id/profiles` (`?trace=` for the trace→profile link) and `…/profiles/:id` (`?thread=`)
→ metadata + flamegraph. UI: Profiling list + a self-contained click-to-zoom `Flamegraph`
(hover total/self %, in-app vs system shading), sidebar sub-nav, "View profile →" on the trace page.
Profiles evict on their own clock (`profile_retention_days`). Live-verified: envelope → list +
correct tree (`all→wsgi_app→dispatch→checkout_view→{calc_totals→db_query, render_template→json_encode}`).
- `profile` ingestion + blob storage; aggregation; flamegraph UI tied to transactions.
**Exit:** open a slow transaction → view its flamegraph. ✓
_Deferred:_ cross-transaction **aggregate** flamegraph (merge all profiles for one transaction name).

## Phase 9 — Monitors (crons + uptime) ☑
**Goal:** alert on jobs that didn't run and endpoints that went down.
**Status:** complete + live + headless-verified. `check_in` envelope items → a
`digest_check_in` job (bypasses event quota) that auto-creates the monitor from
inline `monitor_config` and is idempotent `in_progress→ok/error`. A background
`Scheduler` (one goroutine, like the retention sweeper) marks **missed**
(past-due + `checkin_margin`, advancing next-expected so each slot alerts once)
and **timeout** (`in_progress` beyond `max_runtime`), and runs the
**SSRF-guarded uptime poller** (blocks private/loopback by default,
`MONITOR_ALLOW_PRIVATE_TARGETS` opt-in; dial-time IP control defeats DNS-rebind/
redirects) on each tick, recording up/down history (capped) and alerting on
transitions. Dependency-free 5-field crontab (+interval) `Next()`. Alerts route
through the existing notify/email seam. UI: Monitors list + cron/uptime detail
(check-in & poll history, uptime %, enable/disable, delete) + sidebar sub-nav.
Migration 0023 (`monitors`/`check_ins`/`uptime_results`).
- Cron `check_in` ingestion; schedule evaluation (missed/late/timeout) via scheduled job.
- Uptime checks + HTTP poller (SSRF-guarded) + status history.
- Monitors UI + alert integration.
**Exit:** a missed cron and a downed URL both raise alerts with history. ✓
_Deferred:_ a public non-envelope check-in HTTP endpoint (`/cron/{slug}/{status}`);
crontab "late" as distinct from "missed"; per-monitor alert recipients/rules (Phase 10).

## Phase 10 — Dashboards ☑
**Goal:** at-a-glance health.
**Status:** complete + live + headless-verified, in two stages.
**Stage 1 (aggregation + built-in Overview):** `internal/dashboards` is a pure read layer over the
existing rollups (event_buckets / session_aggregates / transactions / issues / uptime_results)
computing, for a selectable window, windowed KPIs (events, new + unresolved issues, crash-free
sessions, p95 latency, throughput, uptime %), an event-volume + a crash-free-sessions time-series
(hourly buckets for short windows, daily for long), and top issues (by volume) + slowest
transactions (by p95). `GET /projects/:id/dashboard` + a cross-project global `GET /dashboard`
(per-project breakdown). UI: a project **Overview** + a global **Dashboard** (shared
`DashboardView` — KPI cards, volume + crash-free charts reusing the hoverable `Bars`, top
lists, per-project table, relative/absolute period selector) + sidebar nav.
**Stage 2 (configurable custom dashboards):** `dashboards` + `dashboard_widgets` (migration 0025);
every widget renders from the same windowed Overview payload (no per-widget queries), so a saved
dashboard is a layout/config layer over Stage 1. Widget types: kpi (pick metric) · event_volume ·
crash_free · top_issues · top_txns · projects. CRUD: `GET/POST /projects/:id/dashboards`,
`GET/POST /dashboards` (global), `GET/PATCH/DELETE /dashboards/:id` (PATCH replaces the whole
widget set; server validates type/width/config, reassigns positions). UI: a dashboard switcher
(built-in Overview + custom dashboards + "New dashboard"), and an edit mode with rename ·
add/remove · drag-reorder · half/full width toggle · per-KPI metric select, persisted in one PATCH.
- Time-series aggregation (event volume, top issues, trends, crash-free over time). ✓
- Dashboard with configurable widgets; project + global views. ✓
**Exit:** a dashboard summarizes a project's health over a selectable period. ✓

## Phase 11 — Alerting engine ☑
**Goal:** flexible, multi-channel, reliable alerts.
**Status:** complete. Stage 2 (Slack) + Stage 3 (UI) shipped on top of Stage 1. Slack is a full
OAuth app: install via `GET /projects/:id/slack/connect` → `…/api/slack/oauth/callback` (signed
state) stores a workspace token as a slack channel; alerts post Block Kit messages with **Resolve /
Ignore / View** buttons; the signed interactivity webhook (`POST /api/slack/interactions`, verified
against `SLACK_SIGNING_SECRET`) performs the issue action and updates the message via response_url.
UI: a project **Alerts** page (sidebar Bell) — rules + channels CRUD (dialogs), per-channel **Test**,
delivery log, and **Connect Slack**. Requires `SLACK_CLIENT_ID`/`SLACK_CLIENT_SECRET`/
`SLACK_SIGNING_SECRET` + a registered Slack app whose redirect + interactivity URLs point at this
server (the only part not exercisable on localhost; the signature/state/action logic is verified by
forging a correctly-signed request). _Stage-1 status below._ `internal/alerts` is a per-project rule engine that
implements the existing `notify.IssueNotifier`/`MonitorNotifier` seams (so digest + monitors
dispatch into it unchanged). Rules match a trigger (new_issue / regression / unmute / volume_spike /
monitor_fail) with environment + min-level conditions, rate-limit per dedup key to avoid storms,
and fan each match out to channels, recording every fan-out as a durable **Delivery** (the log)
processed by a retrying jobs worker (reuses the queue's exp-backoff). Channels: **Email** (reuses
the SMTP sender) + **Webhook** (generic + Sentry-compatible payload, optional HMAC signature).
`volume_spike` is evaluated by a background scheduler over `event_buckets`. Defaults are seeded
once per project (a Members email channel + new_issue/regression rules honoring the legacy
alert_on_* flags). Migration 0026 (`alert_channels` / `alert_rules` / `alert_rule_targets` /
`alert_deliveries`). Rule/channel CRUD + delivery-log + test-channel endpoints; secrets redacted on
read. — verified: ingest → new issue → email + signed webhook both delivered + logged `sent`.
**Remaining:** Stage 2 — **Slack** full OAuth app + interactive resolve/ignore/assign actions
(signed interactivity endpoint). Stage 3 — project-settings **UI** (channels + rules + delivery log).
True multi-event **batching/digest** (beyond per-key rate-limiting) is a later refinement.
- Alert rule model + evaluation (new_issue, regression, unmute, volume_spike, monitor_fail) with
  env/threshold conditions and rate-limited delivery. ✓
- Channels: **Email** ✓, **Webhook** (generic + Sentry-compatible payload) ✓, **Slack** (OAuth app + resolve/ignore/view actions) ✓.
- Delivery via jobs with retry/backoff ✓; digest/batching to avoid storms (rate-limit ✓; multi-event batching is a later refinement); delivery log ✓ + UI ✓.
**Exit:** per-project rules fan out to email/webhook/slack reliably, with a delivery log. ✓
_Deferred:_ multi-event digest batching (beyond per-key rate-limiting).

## Phase 12 — Hardening & operability ◐
**Goal:** production-grade.
**Status (in progress):** **data scrubbing** + **security headers/CSP** shipped + verified.
`internal/scrub` walks the raw event JSON and redacts values whose key looks like a credential
(password/token/authorization/cookie/credit_card/…) or whose value matches a credit-card pattern or
a per-project custom regex, replacing them with `[Filtered]`. It runs in the digest **before**
grouping + storage (a `Scrubber` seam mirroring the source-map resolver), so secrets never persist.
Per-project config (migration 0027: `scrub_defaults` + `scrub_fields`/`scrub_regexes` JSON) is
editable in project settings; defaults on. Security middleware sets CSP (SPA-compatible, allows the
Google-font hosts), X-Frame-Options, X-Content-Type-Options, Referrer-Policy, Permissions-Policy on
every response. _Verified: ingest a secret-laden event → stored data redacted, no plaintext in the
blob; SPA loads with 0 CSP violations._
Also shipped + verified: an **audit log** (`internal/audit` → `audit_log`, migration 0028)
recording security/admin actions (auth, members, teams, projects, org, alert rules/channels, tokens,
2FA, monitors) with actor/IP/request-id, exposed admin-only at `GET /audit-log` + an Audit log
settings tab. The SSRF guard was extracted into a shared `internal/netguard` and now also protects
the **alert webhook sender** (blocks private/loopback unless `ALERT_WEBHOOK_ALLOW_PRIVATE_TARGETS`).
Backup/restore documented (`docs/operations/backup-restore.md`); index/N+1 pass reviewed (indexes
cover the hot paths).
**Remaining:** a formal security-review pass. **Deferred (optional):** Postgres adapter.
- Server-side **data scrubbing** rules ✓, audit log + UI ✓.
- Security headers/CSP ✓, SSRF allowlist (webhook sender) ✓, backup/restore docs ✓, perf/index pass ✓.
- **Optional:** Postgres adapter behind the repository interface for higher volume. (deferred)
**Exit:** security review passes; documented backup/restore ✓; optional Postgres works (deferred).

---

## Error-tracking depth (gap analysis vs Sentry's issue page)

These phases close the feature gap between our issue experience and Sentry's. They are
**depth on errors** rather than new product breadth, so they can interleave with Phases 6–12 —
triage (Phase 13) in particular is a natural follow-on to Phase 2. Numbered for tracking, not strict
ordering.

## Phase 13 — Issue triage & workflow depth ☑
**Goal:** triage at scale the way Sentry does — priority, escalation, user impact, fast event nav.
**Done:** priority (level-default + auto-derive from volume/users/escalation, manual override locks it)
with sort+filter; substatus `new|ongoing|escalating|regressed` + Archive-until (escalating / N events /
time) with digest + sweeper auto-reopen + escalation detection; per-issue user impact (distinct
users-affected, sort/filter); event-to-event navigation; tag value distribution; per-issue
events+users time-series; saved searches; **advanced search grammar** (`is:`/`assigned:`/`!`negation +
boolean `OR`/`AND`/parentheses + date/numeric key filters) with full autosuggest (dynamic values from
`GET /projects/:id/tags/:key/values`, grouped headers, `has:`→keys, date templates, chip-edit,
caret/negation-aware, key descriptions); seen-by / participants / subscriptions + `@mention`. Deferred
niceties: Sentry's "recommended" event heuristic, a separate Tags page, per-issue env-dimensioned
series, richer in-input boolean UI.
- **Priority** (`high|medium|low`): auto-derived (level + volume + user impact + trend) with manual
  override; filter + sort by priority.
- **Substatus & escalation**: `new | ongoing | escalating | regressed`; generalize mute into
  **Archive** with archive-until conditions (until escalating / until N events / until a time);
  escalation detection from volume trend.
- **Per-issue user impact**: capture user identity per event → distinct **users-affected** count +
  stat, sort/filter by users (the screenshot's "Users 13").
- **Event-to-event navigation**: older / newer / first / latest / **recommended** event picker on
  the detail (the deferred Phase 2 item).
- **Tag value distribution**: per-tag breakdown with percentages (e.g. `browser 38% Chrome`,
  `environment 100% production`) + a dedicated Tags view (All / Custom / Application / Client / Other)
  and a top-tags sidebar.
- **Per-issue events + users time-series** with environment + date-range filters (upgrades the 24h
  sparkline to the screenshot's dual chart).
- **Saved searches / custom views** ("All Views"): named, reusable issue filters.
- **Advanced search grammar**: `is:unresolved assigned:me level:error environment:prod` qualifiers +
  boolean operators (beyond today's free-text + `key:value`). _Query-input autosuggest is partially
  done (key + enum-value completion); remaining: continue suggesting after a value commits (suggest
  the next key), **dynamic value completion from real data** (needs `GET /projects/:id/tags/:key/values`),
  `has:`-suggests-keys, relative-date/operator hints for date keys, grouped headers + key descriptions,
  and caret-aware / click-to-edit chips. See `docs/tasks.md`._
- **Seen-by / participants / subscriptions**: who viewed ("People"), subscribe/unsubscribe,
  `@mention` in comments.
**Exit:** an on-call engineer can prioritize, archive-until-escalating, see user impact, page through
events, and slice by tag distribution — all from the issue page.

## Phase 14 — Grouping intelligence & noise control ◐
**Goal:** explain and control grouping; drop noise before it costs storage.
**Status:** mostly done — **grouping-info "why grouped"** panel, **inbound filters** (crawler/legacy/
localhost/release/message, dropped in the digest), **server-side fingerprint rules + message
parameterization**, **issue merge** (transactional repoint + aggregate-merge) and **similar issues**
all shipped + verified. **Unmerge** is the remaining piece (needs per-grouping aggregate recomputation).
- **Grouping info UI** ("why was this grouped"): grouping config, hash, fingerprint values +
  variants (the screenshot's "Event Grouping Information" panel).
- **Merge / unmerge** issues (manual) + **similar issues** surfacing (heuristic similarity).
- **Custom fingerprint rules** (server-side fingerprinting config) + grouping enhancements (in-app
  frame selection, message parameterization of numbers/UUIDs).
- **Inbound filters**: drop events before storage by web crawler, legacy browser, localhost,
  denylisted error message / release (complements Phase 12 scrubbing).
**Exit:** an operator can see why events grouped, merge/split groups, tune fingerprinting, and filter
out known-noise sources.

## Phase 15 — Source context & integrations ◐
**Goal:** connect frames to code and issues to the rest of the toolchain.
**Status:** mostly done — **stack-frame local variables**, **code mapping** ("open in repo" links),
**event attachments & screenshots**, and **suspect commits** (release commits → blame by frame-file
match) all shipped + verified. Only **external issue trackers** remain — deferred (reverses a
product-vision non-goal; needs a scope decision first).
- **Code mapping**: map stack-frame paths → source repo (GitHub/GitLab); "open in repo" links on
  frames; the screenshot's "Set up Code Mapping".
- **Suspect commits**: associate a release's commits → blame the likely-causing commit + author
  (builds on Phase 6 releases + repo integration).
- **Stack-frame local variables** (`vars`) rendering when the SDK sends them.
- **Event attachments & screenshots**: store (blob store exists) + view.
- **External issue trackers** (GitHub / Jira / Linear): create + link issues from an issue
  (⚠️ **reverses a current non-goal** in `product-vision.md` — needs a scope decision first).
**Exit:** a frame links to its source line, a regression names the suspect commit, and an issue can be
pushed to the team's tracker.

## Phase 16 — User feedback & feature flags ☑
**Goal:** richer event context — what the user said, and what flags were on.
**Status:** complete — **user feedback** (DSN-authed submit + per-project inbox + issue panel, linked
via the event), **feature-flag evaluations** (a flags panel on the issue detail), and the flag-change
**suspect signal** (changes derived from the event stream → surfaced on issues that followed) all
shipped + verified.
- **User Feedback**: feedback widget endpoint + crash-report feedback linked to events/issues; a
  feedback inbox (the left-nav "User Feedback").
- **Feature flags**: capture flag evaluations in event context; show a flags panel; surface a recent
  flag change as a suspect signal ("View all tags and feature flags").
**Exit:** a crash can carry the user's description and the feature-flag state at the time it happened.

### Issue-experience polish (Phase 2 follow-ups) ☑ — DONE
Smaller enrichments visible in the screenshot, not worth their own phase, now shipped: **Highlights**
panel (curated, editable key fields) · **Culture / SDK / session / Trace-details** context cards ·
**geo/IP enrichment** of the user · richer **breadcrumb rendering** (search + level/type filter +
structured fetch/http/db entries) · **resolve-in-next-release** · **"View raw JSON"** event dialog.

### UI: shadcn/ui `dashboard-01` adoption ☑ — DONE
Whole-app restyle to match shadcn's official `dashboard-01` block. Migrated the entire token system
to shadcn's **standard vocabulary** (background/card/primary/muted-foreground/accent/sidebar-*/
chart-1..5) mapped onto the existing "mauve" palette; adopted the real `Sidebar` shell (icon-rail +
mobile Sheet + `SiteHeader` breadcrumb), the official `Chart` (filled area-chart dashboard),
`SectionCards` KPIs, a `@tanstack/react-table` **DataTable** for the issues list, a `Tabs`-organized
**issue-detail** page with `Badge`s, and `sonner` toasts. Shipped in phases (foundations → shell →
dashboard → issues → issue-detail → sweep), each verified headlessly (light + dark). See
`docs/ui-style-spec.md` and the "shadcn/ui `dashboard-01` adoption" section in `docs/tasks.md`.
_Deferred (low-value polish): converting the remaining hand-rolled tables (monitors/releases/
settings/perf/profiling/feedback/alerts) to the shadcn `Table`, and `Empty`/`Skeleton` primitives._

### Still explicitly out of scope
Session Replay · native (dSYM/PDB) symbolication · **AI assistant** (Sentry's "Seer Autofix") ·
per-team RBAC. See `docs/steering/product-vision.md`.

---

### Cross-cutting (every phase)
Tests ship with code · OpenAPI updated with API changes · `docs/tasks.md` ticked · i18n keys for new
UI strings · gates green.
