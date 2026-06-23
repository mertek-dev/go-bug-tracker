---
name: frontend-design
description: Design-system guidance for the go-bug-tracker UI
---

# Design guidance

- The canonical reference is `docs/ui-style-spec.md` (tokens, type scale, spacing, components).
- This is a **dense, data-heavy developer tool** (think Sentry/Linear): information density over
  whitespace-luxury, but never cramped. Monospace for code/stacktraces/IDs.
- **Severity is a first-class visual axis.** `fatal/error/warning/info/debug` get consistent color
  + icon treatment everywhere they appear (list, detail, badges, charts).
- **Stacktraces** are the hero surface: collapsible frames, in-app vs system frames distinguished,
  the crashing frame expanded by default, source context with the offending line highlighted.
- Prefer skeleton loaders over spinners for lists. Empty states explain how to send the first event
  (show the DSN + a copy-paste snippet).
- Charts/sparklines for event volume; keep them calm (no gradients-for-decoration).
- Every clickable element gets `cursor-pointer`; disabled gets `disabled:cursor-not-allowed`.
