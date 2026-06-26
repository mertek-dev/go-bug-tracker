package monitors

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"syscall"
)

// SSRFGuard validates uptime targets against server-side request forgery. By
// default it rejects URLs that resolve to private/loopback/link-local addresses;
// allowPrivate (MONITOR_ALLOW_PRIVATE_TARGETS) lifts that for trusted self-hosted
// deployments that legitimately monitor internal services.
type SSRFGuard struct {
	allowPrivate bool
	resolver     *net.Resolver
}

func NewSSRFGuard(allowPrivate bool) *SSRFGuard {
	return &SSRFGuard{allowPrivate: allowPrivate, resolver: net.DefaultResolver}
}

// ValidateURL checks the scheme and (unless allowPrivate) that no resolved IP is
// in a blocked range. The poller additionally guards the actual dial via control.
func (g *SSRFGuard) ValidateURL(ctx context.Context, raw string) error {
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

// control is a net.Dialer.Control hook: it runs after DNS resolution with the
// concrete IP about to be dialed, so it also defends against DNS rebinding and
// redirects to internal addresses.
func (g *SSRFGuard) control(_, address string, _ syscall.RawConn) error {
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
