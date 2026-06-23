// Package jobs provides a bounded worker pool and a durable (SQLite-backed) job
// queue with retries and backoff, used by the digest stage and by scheduled work
// (retention sweeps, monitor checks, alert delivery).
package jobs
