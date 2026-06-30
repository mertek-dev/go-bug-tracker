package geoip

import (
	"strings"
	"testing"
)

const sampleCSV = `start_ip,end_ip,country_code,country_name
1.0.0.0,1.0.0.255,AU,Australia
8.8.8.0,8.8.8.255,US,United States
81.2.69.0,81.2.69.255,GB,United Kingdom
`

func loadResolver(t *testing.T) *csvResolver {
	t.Helper()
	r := &csvResolver{}
	if err := r.load(strings.NewReader(sampleCSV)); err != nil {
		t.Fatalf("load: %v", err)
	}
	return r
}

func TestResolverLookupPublic(t *testing.T) {
	r := loadResolver(t)
	cases := []struct {
		ip, cc string
		ok     bool
	}{
		{"8.8.8.8", "US", true},
		{"81.2.69.142", "GB", true},
		{"1.0.0.50", "AU", true},
		{"9.9.9.9", "", false},      // outside any range
		{"not-an-ip", "", false},    // unparseable
		{"2001:db8::1", "", false},  // public IPv6, no data
	}
	for _, c := range cases {
		loc, ok := r.Lookup(c.ip)
		if ok != c.ok || loc.CountryCode != c.cc {
			t.Errorf("Lookup(%q) = (%q, %v), want (%q, %v)", c.ip, loc.CountryCode, ok, c.cc, c.ok)
		}
	}
}

func TestResolverPrivateIPs(t *testing.T) {
	r := loadResolver(t)
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "192.168.0.5", "172.16.9.9", "100.64.0.1"} {
		loc, ok := r.Lookup(ip)
		if !ok || loc.Country != "Local network" {
			t.Errorf("Lookup(%q) = (%+v, %v), want Local network", ip, loc, ok)
		}
	}
}

func TestEnrichSetsGeo(t *testing.T) {
	e := NewEnricher(loadResolver(t))
	raw := []byte(`{"user":{"ip_address":"81.2.69.142","email":"a@b.c"}}`)
	out, changed, err := e.EnrichEventJSON(raw)
	if err != nil || !changed {
		t.Fatalf("enrich: changed=%v err=%v", changed, err)
	}
	if !strings.Contains(string(out), `"country_code":"GB"`) {
		t.Errorf("missing geo in %s", out)
	}
}

func TestEnrichHonorsExistingGeo(t *testing.T) {
	e := NewEnricher(loadResolver(t))
	raw := []byte(`{"user":{"ip_address":"8.8.8.8","geo":{"country_code":"FR"}}}`)
	_, changed, err := e.EnrichEventJSON(raw)
	if err != nil || changed {
		t.Fatalf("should not overwrite existing geo: changed=%v err=%v", changed, err)
	}
}

func TestEnrichNoUserOrIP(t *testing.T) {
	e := NewEnricher(loadResolver(t))
	for _, raw := range []string{`{"level":"error"}`, `{"user":{"email":"a@b.c"}}`} {
		_, changed, err := e.EnrichEventJSON([]byte(raw))
		if err != nil || changed {
			t.Errorf("raw %s: changed=%v err=%v, want no change", raw, changed, err)
		}
	}
}

func TestNilResolverNoOp(t *testing.T) {
	e := NewEnricher(nil)
	raw := []byte(`{"user":{"ip_address":"8.8.8.8"}}`)
	_, changed, err := e.EnrichEventJSON(raw)
	if err != nil || changed {
		t.Errorf("nil resolver should no-op: changed=%v err=%v", changed, err)
	}
}
