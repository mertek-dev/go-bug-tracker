// Package netguard defends outbound requests against server-side request
// forgery (SSRF). It rejects URLs that resolve to private/loopback/link-local
// addresses and provides a net.Dialer.Control hook that re-checks the concrete
// IP at dial time (defeating DNS rebinding + redirects to internal hosts).
// Shared by the uptime monitor poller and the alert webhook sender.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"syscall"
)

// Guard validates outbound targets. allowPrivate lifts the private-range block
// for trusted self-hosted deployments that legitimately reach internal hosts.
type Guard struct {
	allowPrivate bool
	resolver     *net.Resolver
}

// New builds a guard.
func New(allowPrivate bool) *Guard {
	return &Guard{allowPrivate: allowPrivate, resolver: net.DefaultResolver}
}

// AllowPrivate reports whether private targets are permitted.
func (g *Guard) AllowPrivate() bool { return g.allowPrivate }

// ValidateURL checks the scheme and (unless allowPrivate) that no resolved IP is
// in a blocked range. Callers should also wire Control into their dialer.
func (g *Guard) ValidateURL(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("only http and https URLs are allowed")
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("missing host")
	}
	if g.allowPrivate {
		return nil
	}
	ips, err := g.resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("cannot resolve host: %w", err)
	}
	for _, ip := range ips {
		if blockedIP(ip.IP) {
			return fmt.Errorf("target resolves to a blocked address (%s)", ip.IP)
		}
	}
	return nil
}

// Control is a net.Dialer.Control hook: it runs after DNS resolution with the
// concrete IP about to be dialed.
func (g *Guard) Control(_, address string, _ syscall.RawConn) error {
	if g.allowPrivate {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip != nil && blockedIP(ip) {
		return fmt.Errorf("blocked connection to %s", ip)
	}
	return nil
}

// blockedIP reports whether an IP is in a range we refuse to connect to.
func blockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast()
}
