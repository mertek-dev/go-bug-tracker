package geoip

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// atlasResolver resolves public IPs against an Atlas sidecar
// (github.com/alisinabh/atlas) — a self-hosted MaxMind-backed HTTP geo service.
// It handles public IPv4 *and* IPv6 (unlike the IPv4-only CSV); private/reserved
// and unparseable IPs are skipped (no network call) so the CSV fallback can
// still label them "Local network".
type atlasResolver struct {
	base   string // e.g. http://atlas:8080 (no trailing slash)
	client *http.Client
}

// NewAtlasResolver builds a Resolver backed by an Atlas instance at baseURL.
// It queries the City edition; missing/partial data (or any transport error)
// yields ok=false so a chained fallback resolver can take over.
func NewAtlasResolver(baseURL string) Resolver {
	return &atlasResolver{
		base:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client: &http.Client{Timeout: 3 * time.Second},
	}
}

// atlasResponse mirrors Atlas's GET /geoip/lookup/City/{ip} payload:
// {"results": {"<ip>": <GeoIP2 City>}, "database_build_epoch": N}. The City
// object follows the maxminddb::geoip2 layout (localized name maps under "en").
type atlasResponse struct {
	Results map[string]atlasCity `json:"results"`
}

type atlasCity struct {
	Country      atlasPlace   `json:"country"`
	City         atlasPlace   `json:"city"`
	Subdivisions []atlasPlace `json:"subdivisions"`
}

type atlasPlace struct {
	ISOCode string            `json:"iso_code"`
	Names   map[string]string `json:"names"`
}

func (p atlasPlace) name() string {
	if n, ok := p.Names["en"]; ok {
		return n
	}
	for _, n := range p.Names { // any locale beats nothing
		return n
	}
	return ""
}

func (a *atlasResolver) Lookup(ip string) (Location, bool) {
	ip = strings.TrimSpace(ip)
	parsed := net.ParseIP(ip)
	if parsed == nil || isPrivate(parsed) {
		return Location{}, false // let the CSV fallback classify private/local IPs
	}

	u := fmt.Sprintf("%s/geoip/lookup/City/%s", a.base, url.PathEscape(ip))
	resp, err := a.client.Get(u)
	if err != nil {
		return Location{}, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Location{}, false
	}

	var out atlasResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Location{}, false
	}
	// Results is keyed by IP; there's a single entry for a single-IP query.
	for _, c := range out.Results {
		loc := Location{
			CountryCode: strings.ToUpper(c.Country.ISOCode),
			Country:     c.Country.name(),
			City:        c.City.name(),
		}
		if len(c.Subdivisions) > 0 {
			loc.Region = c.Subdivisions[0].name() // top-level subdivision (state/province)
		}
		if loc.CountryCode == "" && loc.Country == "" && loc.City == "" && loc.Region == "" {
			return Location{}, false // entry present but empty → fall back
		}
		return loc, true
	}
	return Location{}, false
}

// chainResolver tries each resolver in order, returning the first hit. Used to
// put Atlas ahead of the CSV fallback.
type chainResolver struct{ resolvers []Resolver }

// Chain returns a Resolver that consults the given resolvers in order and
// returns the first successful lookup (nil resolvers are skipped).
func Chain(resolvers ...Resolver) Resolver {
	kept := make([]Resolver, 0, len(resolvers))
	for _, r := range resolvers {
		if r != nil {
			kept = append(kept, r)
		}
	}
	return chainResolver{resolvers: kept}
}

func (c chainResolver) Lookup(ip string) (Location, bool) {
	for _, r := range c.resolvers {
		if loc, ok := r.Lookup(ip); ok {
			return loc, ok
		}
	}
	return Location{}, false
}
