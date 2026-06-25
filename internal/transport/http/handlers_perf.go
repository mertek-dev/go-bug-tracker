package http

import (
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/perf"
)

type txStatView struct {
	Transaction string  `json:"transaction"`
	Op          string  `json:"op,omitempty"`
	Count       int64   `json:"count"`
	AvgMs       float64 `json:"avg_ms"`
	P50         float64 `json:"p50"`
	P75         float64 `json:"p75"`
	P95         float64 `json:"p95"`
	P99         float64 `json:"p99"`
	Tpm         float64 `json:"tpm"`
}

// handleListPerformance returns per-transaction-name stats over the last `hours`.
func (s *Server) handleListPerformance(c *fiber.Ctx) error {
	hours, _ := strconv.Atoi(c.Query("hours"))
	if hours <= 0 || hours > 24*30 {
		hours = 24
	}
	sinceMS := time.Now().UnixMilli() - int64(hours)*3_600_000
	stats, err := s.perf.ListTransactions(c.UserContext(), c.Params("id"), sinceMS, float64(hours)*60)
	if err != nil {
		return err
	}
	out := make([]txStatView, 0, len(stats))
	for _, t := range stats {
		out = append(out, txStatView{
			Transaction: t.Transaction, Op: t.Op, Count: t.Count, AvgMs: t.AvgMs,
			P50: t.P50, P75: t.P75, P95: t.P95, P99: t.P99, Tpm: t.Tpm,
		})
	}
	return ok(c, out)
}

type traceSpanView struct {
	SpanID        string  `json:"span_id"`
	ParentSpanID  string  `json:"parent_span_id,omitempty"`
	Op            string  `json:"op,omitempty"`
	Description   string  `json:"description,omitempty"`
	Status        string  `json:"status,omitempty"`
	StartMs       float64 `json:"start_ms"`
	EndMs         float64 `json:"end_ms"`
	DurationMs    float64 `json:"duration_ms"`
	IsTransaction bool    `json:"is_transaction"`
	Transaction   string  `json:"transaction,omitempty"`
}

type traceErrorView struct {
	EventID string `json:"event_id"`
	IssueID string `json:"issue_id"`
	Type    string `json:"type"`
	Value   string `json:"value,omitempty"`
	Level   string `json:"level"`
}

type traceView struct {
	TraceID string           `json:"trace_id"`
	Spans   []traceSpanView  `json:"spans"`
	Errors  []traceErrorView `json:"errors"`
}

// handleGetTrace returns a trace's spans (waterfall) + any errors on the trace.
func (s *Server) handleGetTrace(c *fiber.Ctx) error {
	t, err := s.perf.GetTrace(c.UserContext(), c.Params("id"), c.Params("traceId"))
	if err != nil {
		if errors.Is(err, perf.ErrTraceNotFound) {
			return apiErr(fiber.StatusNotFound, "trace_not_found", "trace not found")
		}
		return err
	}
	v := traceView{TraceID: t.TraceID, Spans: make([]traceSpanView, 0, len(t.Spans)), Errors: make([]traceErrorView, 0, len(t.Errors))}
	for _, sp := range t.Spans {
		v.Spans = append(v.Spans, traceSpanView{
			SpanID: sp.SpanID, ParentSpanID: sp.ParentSpanID, Op: sp.Op, Description: sp.Description,
			Status: sp.Status, StartMs: sp.StartMs, EndMs: sp.EndMs, DurationMs: sp.DurationMs,
			IsTransaction: sp.IsTransaction, Transaction: sp.Transaction,
		})
	}
	for _, e := range t.Errors {
		v.Errors = append(v.Errors, traceErrorView{
			EventID: e.EventID, IssueID: e.IssueID, Type: e.Type, Value: e.Value, Level: e.Level,
		})
	}
	return ok(c, v)
}
