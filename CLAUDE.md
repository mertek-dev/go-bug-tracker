# Claude / AI assistant — project rules

`go-bug-tracker` — a self-hosted, lightweight, **Sentry-SDK-compatible** error & performance
tracker. Go (Fiber) backend, React (TanStack Router) frontend in `ui/`. This file mirrors
`.cursor/rules/` for Claude Code and other tools that read `CLAUDE.md`.

## Stack (enforce)

| Area        | Choice |
|-------------|--------|
| Backend     | **Go** (Fiber v2). No Node/Bun server for core APIs. |
| Ingestion   | **Sentry envelope protocol** (`/api/{project_id}/envelope/` + legacy `/store/`). See `docs/steering/ingestion-protocol.md`. |
| DB          | **SQLite** (`modernc.org/sqlite`, cgo-free, WAL). Migrations via **golang-migrate** in `migrations/`. Postgres is a later-phase adapter. |
| API docs    | **OpenAPI 3** — `docs/openapi.yaml` is the contract. |
| Frontend    | **React 19 + Vite** in `ui/`, **TanStack Router** (file-based), **Bun** package manager. |
| UI styling  | **Tailwind v4** (`@theme` tokens) + **shadcn/ui** primitives. |
| UI state    | **Zustand** (cross-route), **nuqs** (URL/search state), **TanStack Form** (multi-field forms). |
| Validation  | **Zod** on the client; Go struct validation + JSON-schema for event payloads on the server. |
| i18n        | **paraglide-js** — see the i18n section. en is canonical, vi mirrors it. |
| Lint/format | **Biome** in `ui/` (NOT ESLint/Prettier). `go vet` + `gofmt` for Go. |
| Tests       | Go stdlib `testing`; **Vitest** + Testing Library in `ui/`. |

## Architecture boundaries (hard rules)

- `internal/transport/http/` is the **ONLY** package that imports `github.com/gofiber/fiber/v2`.
  Domain packages never import Fiber or the transport layer.
- Every domain package takes `context.Context` on all I/O calls.
- **Ingest ≠ Digest.** The HTTP ingest path only authenticates, enforces quota, parses the
  envelope, and persists raw items to disk/queue — then returns fast. Grouping, storage, and
  alerting happen asynchronously in the **digest** worker. Never do grouping inline in the handler.
- The frontend never parses envelopes, groups issues, or symbolicates. That stays in Go.

## Do not

- Add `package-lock.json`, `pnpm-lock.yaml`, or `yarn.lock` under `ui/`. Bun only.
- Introduce `react-router`. TanStack Router only.
- Block the ingest HTTP handler on grouping/DB-heavy work — enqueue to the digest worker instead.
- Trust SDK-supplied `project_id` without verifying `sentry_key` against the project. (The DSN path
  is the numeric `project_number`, not the internal ULID.)
- Allocate `short_id` or bump denormalized counters with read-then-write — use atomic
  `UPDATE … RETURNING` / `SET x = x + ?` (SQLite is single-writer; digest workers race otherwise).
- `go:embed` the SPA into the binary. The built `ui/dist` is served as **plain files** from
  `DIST_DIR` (Fiber filesystem middleware); the `cmd/run` entrypoint injects runtime env (`env.js`,
  `window.__ENV__`) at container boot. A frontend change must never recompile the Go binary.
- Decompress request bodies without enforcing BOTH compressed and decompressed size limits
  (decompression-bomb guard — see `docs/steering/ingestion-protocol.md`).
- Add Session Replay or native (dSYM/PDB) symbolication without an explicit scope change — they are
  deliberately out of scope (`docs/steering/product-vision.md`). (Teams exist as an organizational
  grouping, but per-team membership/RBAC is intentionally deferred — don't add access isolation
  without a scope change.)

## i18n — paraglide-js (mandatory for ALL user-visible UI strings)

- Runtime: **paraglide-js**. Source-of-truth message files: `ui/messages/<locale>.json`.
- Generated bundle: `ui/src/translate/messages.js` (auto-built by the Vite plugin; **do not edit
  or commit edits to** `ui/src/translate/`).
- Workflow when adding/changing a user-visible string:
  1. Add the key to **every** locale file (`en.json` first, then `vi.json`).
  2. snake_case keys scoped by feature (e.g. `issue_list_empty`, `login_invalid_credentials`).
  3. Parameter slots use ICU braces: `"...at least {min} characters"`.
  4. Use in TSX: `import { m } from '#/translate/messages.js'` → `{m.issue_list_empty()}`.
  5. **Zod messages are user-visible** — source them from `m.*`.
  6. Never hardcode user-visible English in `.tsx`/`.ts`.

## Workflow rules (mandatory)

1. **Read `docs/roadmap.md` and `docs/tasks.md` BEFORE starting work.**
2. **Update `docs/tasks.md` AFTER each finished step** — tick `[x]`, `[~]` in-progress, `[-]` dropped (one-line note).
3. **When a phase completes**, update `docs/roadmap.md`.
4. **Tests ship with code.** No feature change without tests.
5. **Frontend gates** (run frequently while editing `ui/`):
   - `bun run format` · `bunx biome check` · `bun run test` · `bunx tsc --noEmit`
6. **Backend gates** before declaring a Go task done:
   - `go build ./...` · `go vet ./...` · `go test ./...` (add `-race` for concurrency-sensitive code)
   - `bunx @redocly/cli lint docs/openapi.yaml` if the API changed.
7. **OpenAPI is the contract**: any handler change ships with the matching `docs/openapi.yaml` change in the same step.

## Working agreement (durable preferences)

Full detail in `.cursor/rules/working-agreement.mdc`.

- **Full product, not an MVP.** Build the complete Sentry-compatible surface, phased on the roadmap;
  never propose a cut-down MVP.
- **Never auto-commit.** Change + verify freely but leave it uncommitted; summarize and *offer* to
  commit, then wait for the explicit go-ahead. `git commit`/`push` only when asked in that message.
- **Keep roadmap + tasks current every session** (not only on phase completion) — see rule 2–3 above.
- **Verify UI changes headlessly** before declaring done: system Chrome (`/Applications/Google
  Chrome.app/Contents/MacOS/Google Chrome`) + `puppeteer-core` (headless, `--no-sandbox
  --disable-gpu`), serve `DIST_DIR=ui/dist` from a clean `env -i` (so `.env` `BOOTSTRAP_ADMIN_*`
  doesn't skip the setup wizard), wait on text/selectors (TanStack client nav ≠ real navigation),
  then Read the screenshot PNG.

When unsure, read `.cursor/rules/working-agreement.mdc`, `tech-stack-core.mdc`, `backend-go.mdc`,
`frontend-ui.mdc`, `docs/steering/*`, and `docs/ui-style-spec.md`.
