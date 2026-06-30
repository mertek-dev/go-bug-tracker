package geoip

import "encoding/json"

// Enricher stamps an event's user context with a resolved geo location.
type Enricher struct{ r Resolver }

// NewEnricher wraps a Resolver. A nil resolver yields an enricher that never
// changes events (safe no-op), so callers don't need their own nil checks.
func NewEnricher(r Resolver) *Enricher { return &Enricher{r: r} }

// EnrichEventJSON resolves the event's user IP to a location and writes it to
// user.geo, returning the (possibly) modified JSON and whether it changed. It is
// a no-op when there is no user IP, when user.geo is already populated, or when
// the IP can't be placed — so it never overwrites SDK/relay-supplied geo. Run it
// before data-scrubbing so geo derives from the real IP even if the IP itself is
// later redacted (Sentry keeps country while dropping the raw address).
func (e *Enricher) EnrichEventJSON(raw []byte) ([]byte, bool, error) {
	if e == nil || e.r == nil {
		return raw, false, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return raw, false, err
	}
	user, ok := doc["user"].(map[string]any)
	if !ok {
		return raw, false, nil
	}
	if existing, ok := user["geo"].(map[string]any); ok && len(existing) > 0 {
		return raw, false, nil // honor SDK/relay-provided geo
	}
	ip, _ := user["ip_address"].(string)
	if ip == "" {
		return raw, false, nil
	}
	loc, found := e.r.Lookup(ip)
	if !found {
		return raw, false, nil
	}
	geo := map[string]any{}
	if loc.CountryCode != "" {
		geo["country_code"] = loc.CountryCode
	}
	if loc.Country != "" {
		geo["country_name"] = loc.Country
	}
	if loc.Region != "" {
		geo["region"] = loc.Region
	}
	if loc.City != "" {
		geo["city"] = loc.City
	}
	if len(geo) == 0 {
		return raw, false, nil
	}
	user["geo"] = geo
	doc["user"] = user
	out, err := json.Marshal(doc)
	if err != nil {
		return raw, false, err
	}
	return out, true, nil
}
