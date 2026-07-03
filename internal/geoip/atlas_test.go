package geoip

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// atlasServer returns a stub Atlas that answers /geoip/lookup/City/{ip} for the
// given IP→JSON map; unknown IPs get an empty results object. It records hits.
func atlasServer(t *testing.T, byIP map[string]string) (*httptest.Server, *int) {
	t.Helper()
	hits := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/geoip/lookup/City/", func(w http.ResponseWriter, r *http.Request) {
		hits++
		ip := strings.TrimPrefix(r.URL.Path, "/geoip/lookup/City/")
		body, ok := byIP[ip]
		if !ok {
			body = `{"results":{},"database_build_epoch":1}`
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestAtlasResolverParsesCity(t *testing.T) {
	srv, hits := atlasServer(t, map[string]string{
		"81.2.69.142": `{"results":{"81.2.69.142":{
			"country":{"iso_code":"gb","names":{"en":"United Kingdom"}},
			"city":{"names":{"en":"London"}},
			"subdivisions":[{"iso_code":"ENG","names":{"en":"England"}}]
		}},"database_build_epoch":1700000000}`,
	})
	r := NewAtlasResolver(srv.URL)

	loc, ok := r.Lookup("81.2.69.142")
	if !ok {
		t.Fatal("expected a hit")
	}
	if loc.CountryCode != "GB" || loc.Country != "United Kingdom" ||
		loc.Region != "England" || loc.City != "London" {
		t.Fatalf("loc = %+v, want GB/United Kingdom/England/London", loc)
	}

	// Unknown IP → empty results → miss.
	if _, ok := r.Lookup("8.8.8.8"); ok {
		t.Error("empty results should be a miss")
	}

	// Private + unparseable IPs short-circuit without any network call.
	before := *hits
	if _, ok := r.Lookup("10.0.0.1"); ok {
		t.Error("private IP should not resolve via atlas")
	}
	if _, ok := r.Lookup("nope"); ok {
		t.Error("unparseable IP should be a miss")
	}
	if *hits != before {
		t.Errorf("private/invalid IPs should skip the network (hits went %d→%d)", before, *hits)
	}
}

func TestAtlasResolverTransportErrorIsMiss(t *testing.T) {
	// Point at a closed port → connection refused → miss (not a panic).
	r := NewAtlasResolver("http://127.0.0.1:1")
	if _, ok := r.Lookup("8.8.8.8"); ok {
		t.Error("transport error should yield a miss")
	}
}

// fakeResolver returns a fixed result for the configured IP only.
type fakeResolver struct {
	ip  string
	loc Location
}

func (f fakeResolver) Lookup(ip string) (Location, bool) {
	if ip == f.ip {
		return f.loc, true
	}
	return Location{}, false
}

func TestChainPrefersFirstThenFallsBack(t *testing.T) {
	atlas := fakeResolver{ip: "1.1.1.1", loc: Location{CountryCode: "AU", Country: "Atlas"}}
	csv := fakeResolver{ip: "2.2.2.2", loc: Location{CountryCode: "US", Country: "CSV"}}
	chain := Chain(atlas, csv)

	// First resolver wins.
	if loc, ok := chain.Lookup("1.1.1.1"); !ok || loc.Country != "Atlas" {
		t.Errorf("1.1.1.1 = (%+v, %v), want Atlas hit", loc, ok)
	}
	// Falls back to the second when the first misses.
	if loc, ok := chain.Lookup("2.2.2.2"); !ok || loc.Country != "CSV" {
		t.Errorf("2.2.2.2 = (%+v, %v), want CSV fallback", loc, ok)
	}
	// Both miss.
	if _, ok := chain.Lookup("9.9.9.9"); ok {
		t.Error("unknown IP should miss both")
	}
	// nil resolvers are skipped.
	if _, ok := Chain(nil, csv, nil).Lookup("2.2.2.2"); !ok {
		t.Error("nil resolvers should be skipped, not fail")
	}
}
