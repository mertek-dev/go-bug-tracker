// Package digest is the asynchronous processing stage. A worker pool consumes
// queued ingest jobs and performs grouping/fingerprinting, denormalization, event
// and issue persistence, retention eviction, regression detection, and alert
// dispatch. This is where all slow work lives, off the HTTP ingest path.
package digest
