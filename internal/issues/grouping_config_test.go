package issues

import (
	"testing"

	"go-bug-tracker/internal/sentry"
)

func excTxn(typ, value, txn string) *sentry.Event {
	return &sentry.Event{
		Transaction: txn,
		Exception:   &sentry.ExceptionInterface{Values: []sentry.Exception{{Type: typ, Value: value}}},
	}
}

func TestParameterizeMessageGroupsVariants(t *testing.T) {
	a := excTxn("NotFound", "User 123 not found", "GET /u")
	b := excTxn("NotFound", "User 456 not found", "GET /u")

	off := GroupingConfig{}
	if ComputeGroupingCfg(a, off).Hash == ComputeGroupingCfg(b, off).Hash {
		t.Fatal("without parameterization, distinct numbers should group apart")
	}

	on := GroupingConfig{ParameterizeMessage: true}
	ga, gb := ComputeGroupingCfg(a, on), ComputeGroupingCfg(b, on)
	if ga.Hash != gb.Hash {
		t.Fatalf("with parameterization, variants should group together: %q vs %q", ga.Key, gb.Key)
	}
	if ga.Value != "User {int} not found" {
		t.Fatalf("value = %q, want parameterized", ga.Value)
	}
}

func TestParameterizeTokens(t *testing.T) {
	got := parameterize("order 42 for a@b.com at 10.0.0.1 id 550e8400-e29b-41d4-a716-446655440000")
	want := "order {int} for {email} at {ip} id {uuid}"
	if got != want {
		t.Fatalf("parameterize = %q, want %q", got, want)
	}
}

func TestFingerprintRuleOverridesGrouping(t *testing.T) {
	cfg := GroupingConfig{Rules: []FingerprintRule{
		{Value: "*timeout*", Fingerprint: []string{"network-timeout"}},
	}}
	a := excTxn("FetchError", "Connection timeout after 30s", "GET /a")
	b := excTxn("RequestError", "Read timeout occurred", "POST /b")
	ga := DescribeGroupingCfg(a, cfg)
	gb := DescribeGroupingCfg(b, cfg)
	if ga.Method != "fingerprint_rule" {
		t.Fatalf("method = %q, want fingerprint_rule", ga.Method)
	}
	if ga.Hash != gb.Hash {
		t.Fatal("both timeout errors should group together under the rule")
	}
	// A non-matching event keeps default grouping.
	c := excTxn("ValueError", "bad input", "GET /a")
	if DescribeGroupingCfg(c, cfg).Method != "default" {
		t.Fatal("non-matching event should use default grouping")
	}
}

func TestFingerprintRuleBeatsSDKFingerprint(t *testing.T) {
	cfg := GroupingConfig{Rules: []FingerprintRule{
		{Type: "DBError", Fingerprint: []string{"db"}},
	}}
	e := excTxn("DBError", "deadlock", "GET /x")
	e.Fingerprint = []string{"sdk-supplied"}
	if DescribeGroupingCfg(e, cfg).Method != "fingerprint_rule" {
		t.Fatal("server rule should take precedence over the SDK fingerprint")
	}
}

func TestGlobMatch(t *testing.T) {
	cases := []struct {
		pat, s string
		want   bool
	}{
		{"", "anything", true},
		{"*", "anything", true},
		{"*timeout*", "Connection timeout x", true},
		{"Type*", "TypeError", true},
		{"*Error", "TypeError", true},
		{"DBError", "dberror", true}, // case-insensitive
		{"DBError", "OtherError", false},
	}
	for _, c := range cases {
		if got := globMatch(c.pat, c.s); got != c.want {
			t.Errorf("globMatch(%q,%q) = %v, want %v", c.pat, c.s, got, c.want)
		}
	}
}
