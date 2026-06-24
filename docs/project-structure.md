# Project structure

```
.
├── cmd/
│   ├── server/                 # bootstrap: config→db→migrate→services→http+workers; `migrate` subcommand
│   └── run/                    # container entrypoint: inject runtime env (env.js) into dist, then exec server
├── internal/                   # backend (no imports outside the repo's domain rules)
│   ├── config/                 # env parsing + validation
│   ├── log/                    # slog setup
│   ├── ids/                    # ULID generation
│   ├── storage/
│   │   ├── sqlite/             # connection (WAL), golang-migrate runner — only place with SQLite-isms
│   │   └── blob/               # content-addressed blob store (large payloads, artifacts)
│   ├── jobs/                   # durable SQLite-backed queue + worker pool (retry/backoff)
│   ├── ingest/                 # Sentry intake: auth, quota, decode, streaming envelope parser
│   ├── digest/                 # async: group, store, retain, regression, fire alerts
│   ├── projects/               # projects + DSN keys (sentry_key)
│   ├── issues/                 # Issue, Grouping, grouping algorithm, state machine
│   ├── events/                 # Event storage + retention/eviction
│   ├── performance/            # transactions, spans, traces, profiles
│   ├── releases/               # releases, deploys, sessions, release health
│   ├── monitors/               # cron check-ins + uptime checks
│   ├── dashboards/             # time-series aggregation
│   ├── sourcemaps/             # JS artifact storage + frame resolution
│   ├── alerts/                 # alert rules + email/webhook/slack delivery
│   ├── auth/                   # users, password (argon2id), sessions, API tokens
│   └── transport/http/         # Fiber app, routes, middleware, handlers, error envelope (ONLY Fiber importer)
│       ├── app.go              #   app construction + embedded SPA
│       ├── routes.go           #   route registration (ingest + /api/_ app API)
│       ├── middleware.go       #   request-id, logging, recover, session/auth, CSRF
│       ├── error.go            #   domain error → HTTP envelope
│       └── handlers/           #   one file per resource group
├── migrations/                 # golang-migrate NNNN_name.{up,down}.sql
├── ui/                         # React 19 + Vite + TanStack Router (Bun, Biome)
│   ├── src/
│   │   ├── main.tsx            #   router bootstrap
│   │   ├── styles.css          #   Tailwind v4 @theme tokens (docs/ui-style-spec.md)
│   │   ├── routes/             #   file-based routes (issues, performance, releases, monitors, dashboards, settings, login)
│   │   ├── components/         #   reusable components
│   │   │   └── ui/             #   shadcn/ui primitives
│   │   ├── env.ts             #   runtime config reader (window.__ENV__ + import.meta.env fallback)
│   │   ├── lib/                #   api client (typed to docs/openapi.yaml), helpers
│   │   ├── stores/             #   Zustand (auth, ui, selection)
│   │   ├── translate/          #   paraglide generated bundle (do not edit)
│   │   └── routeTree.gen.ts    #   generated route tree (do not edit)
│   ├── messages/               #   i18n source: en.json (canonical), vi.json
│   ├── public/                 #   static assets
│   ├── package.json · vite.config.ts · tsconfig.json · biome.json · bun.lock
│   └── dist/                   #   build output (gitignored; served as files via DIST_DIR, NOT embedded)
├── docs/
│   ├── steering/               #   product-vision, architecture, domain-model, ingestion-protocol,
│   │                           #   grouping, api-conventions, security-model, testing-strategy
│   ├── roadmap.md · tasks.md · project-structure.md · openapi.yaml · ui-style-spec.md
├── data/                       # runtime: SQLite (+WAL), blobs, artifacts (gitignored)
├── .agents/skills/             # AI assistant skills (golang-patterns, golang-testing, frontend-design, accessibility, sentry-protocol)
├── .cursor/rules/              # stack rules (mirrored in CLAUDE.md)
├── .claude/                    # Claude Code settings/permissions
├── CLAUDE.md · Makefile · Dockerfile · docker-compose.yaml · concurrently.yaml · .air.toml
├── .env.example · .gitignore · go.mod · go.sum · README.md
```

## Boundary rules (enforced)
- `internal/transport/http` is the **only** Fiber importer. Domain packages never import it.
- Domain packages take `context.Context` on all I/O; no global state.
- SQLite-specific SQL stays in `storage/sqlite` and per-domain `repo_sqlite.go`.
- The ingest HTTP handler does no grouping/DB-heavy work — it enqueues to `digest`.
- The frontend never parses envelopes, groups, or symbolicates.
