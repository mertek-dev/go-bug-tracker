// Default runtime config. In production the cmd/run entrypoint overwrites this
// file at container boot with the real VITE_* values. Keeping a valid default
// here means /env.js always serves JS (never a 404 that falls back to HTML).
window.__ENV__ = window.__ENV__ || {};
