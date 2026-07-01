# UI style spec

Canonical design reference. Tokens live in `ui/src/styles.css` as Tailwind v4 `@theme` variables;
this doc explains intent. The product is a **dense developer tool** (Sentry/Linear lineage):
information-rich, fast, calm. Dark-first, with a light theme. Visual language follows
**shadcn/ui (latest)**, base color **"mauve"** (near-monochrome with a subtle plum undertone):
a light mauve-gray canvas with **white, softly-rounded cards** (light) / near-black canvas with
slightly-lighter cards (dark), a **dark-plum primary** (inverts to light on dark), and a generous
radius scale. Values are OKLCH from shadcn's `r/colors/mauve.json`.

## Personality

Precise, technical, low-chrome. Color is reserved for **meaning** (severity, state), not decoration.
Monospace is a first-class type — stacktraces, IDs, code, payloads. Motion is subtle and respects
`prefers-reduced-motion`.

## Color tokens (dark-first `@theme`; light overrides under `:root[data-theme="light"]`)

All OKLCH (shadcn "mauve"). Dark = `@theme` default; light overrides.

| Token | Dark | Light | Role |
|-------|------|-------|------|
| `--color-bg`         | `0.145 0.008 326` | `0.965 0.003 325.6` | app canvas + input fills |
| `--color-surface`    | `0.212 0.019 322.12` | `1 0 0` (white) | cards / dialogs / menus / tooltips |
| `--color-elevated`   | `0.263 0.024 320.12` | `0.93 0.005 325.6` | hover / selected / tracks |
| `--color-border`     | `1 0 0 / 12%` | `0.915 0.005 325.62` | borders / dividers |
| `--color-fg`         | `0.985 0 0` | `0.205 0.015 322` | primary text |
| `--color-muted`      | `0.711 0.019 323.02` | `0.542 0.034 322.5` | secondary text |
| `--color-accent`     | `0.922 0.005 325.62` | `0.212 0.019 322.12` | primary (dark-plum; inverts on dark) |
| `--color-accent-fg`  | `0.212 0.019 322.12` | `0.985 0 0` | text on accent |
| `--color-accent-soft`| `0.263 0.024 320.12` | `0.94 0.006 322` | soft accent background |

Light = **white cards on a light-gray canvas** (inputs/code use the gray `--color-bg` so they read
as inset wells on the white card). Dark = slightly-lighter cards on a near-black canvas.

### Severity (the load-bearing palette — color + icon + label together)
| Level | Color | Icon hint |
|-------|-------|-----------|
| `fatal`   | `#c026d3` (magenta) | skull/zap |
| `error`   | `#ef4444` (red)     | x-circle |
| `warning` | `#f59e0b` (amber)   | alert-triangle |
| `info`    | `#3b82f6` (blue)    | info |
| `debug`   | `#8b94a7` (grey)    | bug |

### State
| State | Color |
|-------|-------|
| unresolved | `--color-text-primary` |
| resolved   | `#22c55e` (green) |
| ignored/muted | `--color-text-muted` |
| regressed  | `#ef4444` (red) |

> Never signal with color alone (colorblind safety) — always pair with icon + text label.

## Typography

- **Sans**: Inter (or `system-ui` fallback) for UI.
- **Mono**: `ui-monospace, "JetBrains Mono", "SF Mono", Menlo, monospace` for code/stack/IDs.
- Type scale (rem): `xs .8125 / sm .9375 / base 1 / lg 1.125 / xl 1.375 / 2xl 1.75`. Line-height
  1.45–1.55. Slightly negative tracking on UI sans; none on mono.
- Base `font-size: 15px`. Tabular numerals for counts/metrics.

## Spacing & layout

- 4px spacing base (Tailwind default). Dense tables: 8–10px row padding.
- Radius: shadcn scale off `--radius: 0.625rem` — `rounded-xl` cards, `rounded-md` inputs/buttons,
  `rounded-full` pills/badges. (Tailwind's `--radius-sm/md/lg/xl` are remapped in `@theme`.)
- Shadow: minimal — cards carry `shadow-sm`; menus/dialogs/tooltips `shadow-lg`.
- App layout: left nav (projects + sections) · main column · optional right detail rail.

## Components (shadcn/ui base)

- **Issue row**: severity stripe/icon · title (type + value, mono for type) · culprit (muted) ·
  tags · last-seen (relative) · events count (tabular) · mini volume sparkline · assignee avatar.
- **Stacktrace**: frames collapsible; **in-app frames expanded**, system frames collapsed/dimmed;
  crashing frame open by default; offending `context_line` highlighted; pre/post context dimmed;
  per-frame `filename:lineno` in mono; "raw" toggle.
- **Badges**: severity, environment, release; small, mono for release/version.
- **Charts**: thin sparklines + calm bar series; severity colors; no gradients.
- **Empty state (no events yet)**: show the project DSN + a copy-paste SDK init snippet for the
  detected platform, and a "waiting for first event" pulse.
- **Skeletons** for list/detail loads (not spinners).

## Forms: dialog vs. dedicated page

Pick the container by how much the form asks for — never inline a create form above a
list/table.

- **shadcn Dialog (modal)** — for a *small* form (a few fields), e.g. "New uptime check",
  "New team", "Invite member". Keep the list visible behind it; submit closes the dialog and
  refreshes the list.
- **Dedicated page/route** — for a form with *many* fields or multi-step setup, e.g. "New project"
  (`/projects/new`). Give it its own breadcrumb + page header.
- **Do NOT** push a form panel above the page content (the old Monitors "new uptime check" did
  this — replaced with a dialog). It shifts the list and reads as a layout glitch.
- Where it helps, let the dialog **validate/test against the backend before saving** (e.g. the
  uptime dialog's "Test endpoint" button polls the URL and shows the result inline).

## Affordances & a11y

- `cursor-pointer` on every clickable; `disabled:cursor-not-allowed`.
- Visible focus rings everywhere; full keyboard nav; issue list supports `j/k` (optional).
- Contrast ≥ 4.5:1 both themes. See `.agents/skills/accessibility/SKILL.md`.

## Motion

- 120–180ms ease for hovers/expands; respect `prefers-reduced-motion`. No attention-seeking motion.
