package sentry

import (
	"encoding/json"
	"time"
)

// Contexts holds the structured context objects on an event. Only the trace
// context is typed (for performance + error↔trace linking); the rest of the
// contexts stay in the raw JSON.
type Contexts struct {
	Trace *TraceContext `json:"trace"`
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
