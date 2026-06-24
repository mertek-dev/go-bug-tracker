package issues

import (
	"testing"

	"go-bug-tracker/internal/sentry"
)

func boolp(b bool) *bool { return &b }

func exc(typ, value string) *sentry.Event {
	return &sentry.Event{
		Transaction: "GET /users/{id}",
		Exception: &sentry.ExceptionInterface{
			Values: []sentry.Exception{{Type: typ, Value: value}},
		},
	}
}

func TestSameErrorGroupsTogether(t *testing.T) {
	a := ComputeGrouping(exc("ValueError", "invalid input"))
	b := ComputeGrouping(exc("ValueError", "invalid input"))
	if a.Hash != b.Hash {
		t.Fatalf("identical errors produced different hashes: %s vs %s", a.Hash, b.Hash)
	}
	if a.Title() != "ValueError: invalid input" {
		t.Errorf("title = %q", a.Title())
	}
}

func TestDifferentErrorsGroupApart(t *testing.T) {
	a := ComputeGrouping(exc("ValueError", "invalid input"))
	b := ComputeGrouping(exc("TypeError", "invalid input"))
	c := ComputeGrouping(exc("ValueError", "other message"))
	if a.Hash == b.Hash {
		t.Error("different exception types grouped together")
	}
	if a.Hash == c.Hash {
		t.Error("different exception values grouped together")
	}
}

func TestTransactionAffectsGrouping(t *testing.T) {
	a := exc("ValueError", "x")
	b := exc("ValueError", "x")
	b.Transaction = "POST /orders"
	if ComputeGrouping(a).Hash == ComputeGrouping(b).Hash {
		t.Error("different transactions should group apart")
	}
}

func TestUsesLastExceptionInChain(t *testing.T) {
	e := &sentry.Event{
		Exception: &sentry.ExceptionInterface{Values: []sentry.Exception{
			{Type: "OuterError", Value: "wrap"},
			{Type: "RootError", Value: "cause"},
		}},
	}
	g := ComputeGrouping(e)
	if g.Type != "RootError" {
		t.Fatalf("type = %q, want RootError (last in chain)", g.Type)
	}
}

func TestSyntheticUsesCrashFunction(t *testing.T) {
	e := &sentry.Event{
		Exception: &sentry.ExceptionInterface{Values: []sentry.Exception{{
			Type:      "SIGABRT",
			Mechanism: &sentry.Mechanism{Synthetic: true},
			Stacktrace: &sentry.Stacktrace{Frames: []sentry.Frame{
				{Function: "main", InApp: boolp(true)},
				{Function: "handleRequest", InApp: boolp(true)},
			}},
		}}},
	}
	g := ComputeGrouping(e)
	if g.Type != "handleRequest" {
		t.Fatalf("synthetic type = %q, want crash function handleRequest", g.Type)
	}
}

func TestLogMessageFallback(t *testing.T) {
	e := &sentry.Event{Logentry: &sentry.LogEntry{Formatted: "disk almost full"}}
	g := ComputeGrouping(e)
	if g.Type != "disk almost full" || g.Value != "" {
		t.Fatalf("logmessage grouping = (%q,%q)", g.Type, g.Value)
	}
	// no transaction → "<no transaction>"
	if g.Transaction != noTxn {
		t.Errorf("transaction = %q, want %q", g.Transaction, noTxn)
	}
}

func TestFingerprintOverride(t *testing.T) {
	base := exc("ValueError", "x")
	custom := exc("ValueError", "x")
	custom.Fingerprint = []string{"my-group"}
	if ComputeGrouping(base).Hash == ComputeGrouping(custom).Hash {
		t.Error("custom fingerprint should change the group")
	}

	// Two different errors with the same custom fingerprint group together.
	a := exc("ValueError", "x")
	a.Fingerprint = []string{"checkout-failure"}
	b := exc("TypeError", "y")
	b.Fingerprint = []string{"checkout-failure"}
	if ComputeGrouping(a).Hash != ComputeGrouping(b).Hash {
		t.Error("same custom fingerprint should group together")
	}
}

func TestFingerprintDefaultToken(t *testing.T) {
	// "{{ default }}" expands to the default key, so a prefix + default still
	// distinguishes by type/value/transaction.
	a := exc("ValueError", "x")
	a.Fingerprint = []string{"prefix", "{{ default }}"}
	b := exc("TypeError", "y")
	b.Fingerprint = []string{"prefix", "{{ default }}"}
	if ComputeGrouping(a).Hash == ComputeGrouping(b).Hash {
		t.Error("{{ default }} should still incorporate type/value")
	}
	plain := ComputeGrouping(exc("ValueError", "x"))
	withDefault := ComputeGrouping(a)
	if plain.Hash == withDefault.Hash {
		t.Error("prefix + {{ default }} should differ from the bare default")
	}
}

func TestTrimLongValues(t *testing.T) {
	long := make([]rune, 2000)
	for i := range long {
		long[i] = 'x'
	}
	g := ComputeGrouping(exc("E", string(long)))
	if len([]rune(g.Value)) != maxValueLen {
		t.Fatalf("value len = %d, want %d", len([]rune(g.Value)), maxValueLen)
	}
}
