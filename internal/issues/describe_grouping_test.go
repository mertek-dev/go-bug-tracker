package issues

import (
	"testing"

	"go-bug-tracker/internal/sentry"
)

func TestDescribeGroupingDefault(t *testing.T) {
	g := DescribeGrouping(exc("ValueError", "bad input"))
	if g.Method != "default" {
		t.Fatalf("method = %q, want default", g.Method)
	}
	if g.Hash != ComputeGrouping(exc("ValueError", "bad input")).Hash {
		t.Fatal("DescribeGrouping hash must match ComputeGrouping")
	}
	// Components: type, value, transaction.
	if len(g.Components) != 3 || g.Components[0].Name != "type" ||
		g.Components[1].Name != "value" || g.Components[2].Name != "transaction" {
		t.Fatalf("components = %+v", g.Components)
	}
	if g.Components[2].Value != "GET /users/{id}" {
		t.Fatalf("transaction component = %q", g.Components[2].Value)
	}
}

func TestDescribeGroupingNoValueOmitsValueComponent(t *testing.T) {
	g := DescribeGrouping(exc("PanicError", ""))
	for _, c := range g.Components {
		if c.Name == "value" {
			t.Fatalf("value component should be omitted when value empty: %+v", g.Components)
		}
	}
}

func TestDescribeGroupingCustomFingerprint(t *testing.T) {
	e := exc("ValueError", "bad input")
	e.Fingerprint = []string{"{{ default }}", "tenant-42"}
	g := DescribeGrouping(e)
	if g.Method != "custom_fingerprint" {
		t.Fatalf("method = %q, want custom_fingerprint", g.Method)
	}
	if len(g.Fingerprint) != 2 {
		t.Fatalf("fingerprint = %v", g.Fingerprint)
	}
	if g.Components[0].Name != "default" || g.Components[1].Value != "tenant-42" {
		t.Fatalf("components = %+v", g.Components)
	}
}

func TestDescribeGroupingSynthetic(t *testing.T) {
	e := &sentry.Event{
		Transaction: "main",
		Exception: &sentry.ExceptionInterface{
			Values: []sentry.Exception{{
				Type:      "SIGSEGV",
				Mechanism: &sentry.Mechanism{Synthetic: true},
				Stacktrace: &sentry.Stacktrace{
					Frames: []sentry.Frame{{Function: "crashHere"}},
				},
			}},
		},
	}
	g := DescribeGrouping(e)
	if g.Method != "synthetic" {
		t.Fatalf("method = %q, want synthetic", g.Method)
	}
	if g.Type != "crashHere" {
		t.Fatalf("type = %q, want crashHere", g.Type)
	}
}
