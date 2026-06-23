---
name: accessibility
description: Accessibility baseline for the go-bug-tracker UI
---

# Accessibility baseline (WCAG 2.1 AA)

- Use shadcn/Radix primitives — they ship correct ARIA roles, focus management, and keyboard nav.
  Don't hand-roll dropdowns/dialogs/tabs.
- **Keyboard**: every interactive element reachable and operable by keyboard; visible focus rings
  (never `outline: none` without a replacement). Issue list is keyboard-navigable (j/k optional).
- **Color is never the only signal** — severity uses icon + label + color together (critical for
  red/green colorblindness in a tool that leans on error-red/resolved-green).
- Contrast ≥ 4.5:1 for text; verify the dark theme too.
- Images/icons that convey meaning have `aria-label`; decorative ones are `aria-hidden`.
- Forms: every input has an associated `<label>`; errors are programmatically linked and announced.
- Respect `prefers-reduced-motion` for the animations defined in `styles.css`.
