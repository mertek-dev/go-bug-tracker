// Package blob is a content-addressed blob store on the local filesystem for large
// payloads (full event JSON over the inline threshold, attachments, replay-free
// artifacts, uploaded source maps). Keyed by content hash under DATA_DIR.
package blob
