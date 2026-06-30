// Package geoip provides dependency-free, offline IP → location enrichment for
// the user context. It needs no cgo and no third-party database driver: an
// operator points GEOIP_CSV at a free IP-range CSV (e.g. db-ip.com lite or
// MaxMind's GeoLite2 CSV export, reduced to IPv4 ranges) and the digest worker
// stamps each event's user with the resolved country. Private/reserved IPs are
// recognized without any data file.
package geoip

import (
	"encoding/csv"
	"io"
	"net"
	"os"
	"sort"
	"strings"
)

// Location is the resolved geo for an IP. Empty fields are omitted by callers.
type Location struct {
	CountryCode string `json:"country_code,omitempty"`
	Country     string `json:"country_name,omitempty"`
	Region      string `json:"region,omitempty"`
	City        string `json:"city,omitempty"`
}

// Resolver maps an IP address to a Location. Lookup returns ok=false when the IP
// can't be placed (not parseable, IPv6 without data, or a public IP outside the
// loaded ranges).
type Resolver interface {
	Lookup(ip string) (Location, bool)
}

// rangeEntry is one IPv4 range [start,end] (inclusive, as uint32) → location.
type rangeEntry struct {
	start, end uint32
	loc        Location
}

// csvResolver answers lookups from a sorted set of IPv4 ranges plus built-in
// private/reserved-network detection. The zero value (no ranges) still labels
// private IPs, so it is useful even without a data file.
type csvResolver struct {
	ranges []rangeEntry // sorted by start
}

// NewResolver builds a Resolver from an optional CSV file. The CSV columns are
// start_ip, end_ip, country_code[, country_name[, region[, city]]]; a header row
// is auto-detected and skipped. A blank path (or unreadable file) yields a
// resolver that still classifies private IPs but resolves no public ones.
func NewResolver(path string) (Resolver, error) {
	r := &csvResolver{}
	if strings.TrimSpace(path) == "" {
		return r, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return r, err
	}
	defer func() { _ = f.Close() }()
	if err := r.load(f); err != nil {
		return r, err
	}
	return r, nil
}

func (r *csvResolver) load(src io.Reader) error {
	cr := csv.NewReader(src)
	cr.FieldsPerRecord = -1 // tolerate variable column counts
	cr.ReuseRecord = true
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if len(rec) < 3 {
			continue
		}
		start, ok1 := ipv4ToUint(strings.TrimSpace(rec[0]))
		end, ok2 := ipv4ToUint(strings.TrimSpace(rec[1]))
		if !ok1 || !ok2 {
			continue // header row or IPv6 — skip
		}
		if end < start {
			start, end = end, start
		}
		e := rangeEntry{start: start, end: end}
		e.loc.CountryCode = strings.ToUpper(strings.TrimSpace(rec[2]))
		if len(rec) > 3 {
			e.loc.Country = strings.TrimSpace(rec[3])
		}
		if len(rec) > 4 {
			e.loc.Region = strings.TrimSpace(rec[4])
		}
		if len(rec) > 5 {
			e.loc.City = strings.TrimSpace(rec[5])
		}
		r.ranges = append(r.ranges, e)
	}
	sort.Slice(r.ranges, func(i, j int) bool { return r.ranges[i].start < r.ranges[j].start })
	return nil
}

func (r *csvResolver) Lookup(ip string) (Location, bool) {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return Location{}, false
	}
	if isPrivate(parsed) {
		return Location{CountryCode: "", Country: "Local network"}, true
	}
	v4 := parsed.To4()
	if v4 == nil {
		return Location{}, false // IPv6 public — no offline data
	}
	n := uint32(v4[0])<<24 | uint32(v4[1])<<16 | uint32(v4[2])<<8 | uint32(v4[3])
	// Rightmost range whose start <= n, then check n <= end.
	i := sort.Search(len(r.ranges), func(i int) bool { return r.ranges[i].start > n })
	if i == 0 {
		return Location{}, false
	}
	e := r.ranges[i-1]
	if n <= e.end {
		return e.loc, true
	}
	return Location{}, false
}

func ipv4ToUint(s string) (uint32, bool) {
	ip := net.ParseIP(s)
	if ip == nil {
		return 0, false
	}
	v4 := ip.To4()
	if v4 == nil {
		return 0, false
	}
	return uint32(v4[0])<<24 | uint32(v4[1])<<16 | uint32(v4[2])<<8 | uint32(v4[3]), true
}

// isPrivate reports whether an IP is in a private, loopback, link-local,
// unspecified, or carrier-grade-NAT range (i.e. not publicly geolocatable).
func isPrivate(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	// 100.64.0.0/10 — CGNAT (not flagged by IsPrivate).
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
	}
	return false
}
