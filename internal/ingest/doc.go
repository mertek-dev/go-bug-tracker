// Package ingest implements the Sentry-compatible intake: DSN/auth resolution,
// quota enforcement (429), content-encoding decoding with dual size caps, and the
// streaming envelope parser. It persists raw items and enqueues a digest job — it
// performs NO grouping or storage of issues/events itself. See
// docs/steering/ingestion-protocol.md.
package ingest
