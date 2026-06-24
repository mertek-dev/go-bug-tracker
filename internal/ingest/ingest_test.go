package ingest

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestParseAuthHeader(t *testing.T) {
	got := ParseAuthHeader("Sentry sentry_version=7, sentry_key=abc123, sentry_client=sentry.python/2.0")
	if got["sentry_key"] != "abc123" {
		t.Errorf("sentry_key = %q", got["sentry_key"])
	}
	if got["sentry_version"] != "7" {
		t.Errorf("sentry_version = %q", got["sentry_version"])
	}
	// scheme prefix optional + case-insensitive
	if ParseAuthHeader("sentry_key=xyz")["sentry_key"] != "xyz" {
		t.Error("missing-scheme parse failed")
	}
}

func TestParseDSN(t *testing.T) {
	key, proj, ok := ParseDSN("https://abc123@bugs.example.com/42")
	if !ok || key != "abc123" || proj != "42" {
		t.Fatalf("ParseDSN = (%q,%q,%v)", key, proj, ok)
	}
	if _, _, ok := ParseDSN("not a dsn"); ok {
		t.Error("expected failure on garbage DSN")
	}
}

func TestResolveSentryKey(t *testing.T) {
	if k := ResolveSentryKey("Sentry sentry_key=fromheader", "", ""); k != "fromheader" {
		t.Errorf("header priority failed: %q", k)
	}
	if k := ResolveSentryKey("", "fromquery", ""); k != "fromquery" {
		t.Errorf("query fallback failed: %q", k)
	}
	if k := ResolveSentryKey("", "", "https://fromdsn@host/1"); k != "fromdsn" {
		t.Errorf("dsn fallback failed: %q", k)
	}
}

// item builds a length-delimited envelope item.
func item(typ, payload string) string {
	return fmt.Sprintf("{\"type\":%q,\"length\":%d}\n%s\n", typ, len(payload), payload)
}

func TestParseEnvelope(t *testing.T) {
	eventPayload := `{"message":"hello","level":"error"}`
	env := `{"event_id":"9ec79c33","dsn":"https://k@h/42"}` + "\n" +
		item("event", eventPayload) +
		item("attachment", "somebytes")

	var items []struct {
		typ     string
		payload string
	}
	eh, err := ParseEnvelope(strings.NewReader(env), 1<<20, func(h ItemHeader, p []byte) error {
		items = append(items, struct {
			typ     string
			payload string
		}{h.Type, string(p)})
		return nil
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if eh.EventID != "9ec79c33" || eh.DSN != "https://k@h/42" {
		t.Fatalf("envelope header = %+v", eh)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	if items[0].typ != "event" || items[0].payload != eventPayload {
		t.Errorf("event item = %+v", items[0])
	}
	if items[1].typ != "attachment" || items[1].payload != "somebytes" {
		t.Errorf("attachment item = %+v", items[1])
	}
}

func TestParseEnvelopeNewlineDelimited(t *testing.T) {
	// Item without a `length` header runs to the next newline.
	env := "{}\n" + `{"type":"event"}` + "\n" + `{"message":"x"}` + "\n"
	var payloads []string
	if _, err := ParseEnvelope(strings.NewReader(env), 1<<20, func(_ ItemHeader, p []byte) error {
		payloads = append(payloads, string(p))
		return nil
	}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(payloads) != 1 || payloads[0] != `{"message":"x"}` {
		t.Fatalf("payloads = %v", payloads)
	}
}

func TestParseEnvelopeItemTooLarge(t *testing.T) {
	env := "{}\n" + item("event", strings.Repeat("x", 100))
	_, err := ParseEnvelope(strings.NewReader(env), 10, func(ItemHeader, []byte) error { return nil })
	if !errors.Is(err, ErrItemTooLarge) {
		t.Fatalf("err = %v, want ErrItemTooLarge", err)
	}
}

func TestDecodeGzipRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write([]byte("hello compressed"))
	_ = zw.Close()

	r, err := DecodeContentEncoding("gzip", &buf)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	got, _ := io.ReadAll(r)
	if string(got) != "hello compressed" {
		t.Fatalf("got %q", got)
	}
}

func TestLimitReader(t *testing.T) {
	r := LimitReader(strings.NewReader(strings.Repeat("x", 100)), 10)
	_, err := io.ReadAll(r)
	if !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("err = %v, want ErrBodyTooLarge", err)
	}
	// within limit: fine
	r2 := LimitReader(strings.NewReader("short"), 10)
	if got, err := io.ReadAll(r2); err != nil || string(got) != "short" {
		t.Fatalf("within-limit read = (%q, %v)", got, err)
	}
}
