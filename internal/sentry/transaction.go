package sentry

import (
	"encoding/json"
	"time"
)

// Contexts holds the structured context objects on an event. The trace context
// drives performance + error↔trace linking; the browser/os/runtime/device
// contexts are decoded so they can be promoted to searchable tags (see
// Event.DerivedTags). Anything else stays in the raw JSON, discarded.
type Contexts struct {
	Trace   *TraceContext   `json:"trace"`
	Browser *VersionContext `json:"browser"`
	OS      *VersionContext `json:"os"`
	Runtime *VersionContext `json:"runtime"`
	Device  *DeviceContext  `json:"device"`
}

// VersionContext is a named+versioned context (browser, os, runtime). Sentry
// promotes both a bare tag ("Chrome 120.0") and a ".name" tag ("Chrome").
type VersionContext struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Label renders the "Name Version" tag value (just the name when unversioned).
func (v *VersionContext) Label() string {
	if v == nil {
		return ""
	}
	if v.Version == "" {
		return v.Name
	}
	if v.Name == "" {
		return v.Version
	}
	return v.Name + " " + v.Version
}

// DeviceContext is the device hardware context, promoted to device.* tags.
type DeviceContext struct {
	Family string `json:"family"`
	Model  string `json:"model"`
	Brand  string `json:"brand"`
	Arch   string `json:"arch"`
}

// TraceContext links an event or transaction into a distributed trace.
type TraceContext struct {
	TraceID      string `json:"trace_id"`
	SpanID       string `json:"span_id"`
	ParentSpanID string `json:"parent_span_id"`
	Op           string `json:"op"`
	Status       string `json:"status"`
	Description  string `json:"description"`
}

// Span is one timed operation within a transaction's trace.
type Span struct {
	SpanID         string          `json:"span_id"`
	ParentSpanID   string          `json:"parent_span_id"`
	TraceID        string          `json:"trace_id"`
	Op             string          `json:"op"`
	Description    string          `json:"description"`
	Status         string          `json:"status"`
	StartTimestamp json.RawMessage `json:"start_timestamp"`
	Timestamp      json.RawMessage `json:"timestamp"`
}

// IsTransaction reports whether this event is a performance transaction.
func (e *Event) IsTransaction() bool { return e.Type == "transaction" }

// Trace returns the event's trace context, or nil.
func (e *Event) Trace() *TraceContext {
	if e.Contexts == nil {
		return nil
	}
	return e.Contexts.Trace
}

// TraceID returns the event's trace id (from contexts.trace), or "".
func (e *Event) TraceID() string {
	if t := e.Trace(); t != nil {
		return t.TraceID
	}
	return ""
}

// StartTime parses the transaction start_timestamp (mirrors Event.Time).
func (e *Event) StartTime() time.Time { return parseTimestamp(e.StartTimestamp) }

// Start / End parse a span's timestamps.
func (s *Span) Start() time.Time { return parseTimestamp(s.StartTimestamp) }
func (s *Span) End() time.Time   { return parseTimestamp(s.Timestamp) }
