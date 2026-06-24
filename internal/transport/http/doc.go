// Package http is the ONLY package that imports Fiber. It wires the app, routes,
// and middleware (request ID, logging, session/auth, CSRF, error envelope), mounts
// the Sentry-compatible ingest routes under /api/{project_id}/, serves the REST API
// for the SPA, and (in production) serves ui/dist as static files from DIST_DIR.
package http
