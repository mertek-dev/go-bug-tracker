package ingest

import (
	"net/url"
	"strings"
)

// (net/url is used by ParseDSN.)

// ParseAuthHeader parses an X-Sentry-Auth header value, e.g.
//
//	"Sentry sentry_version=7, sentry_key=abc123, sentry_client=sentry.python/2.0"
//
// into a map of its key=value pairs. The leading "Sentry " scheme is optional.
func ParseAuthHeader(v string) map[string]string {
	out := map[string]string{}
	v = strings.TrimSpace(v)
	if len(v) >= 7 && strings.EqualFold(v[:7], "sentry ") {
		v = v[7:]
	}
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, val, ok := strings.Cut(part, "=")
		if ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(val)
		}
	}
	return out
}

// ParseDSN extracts the public key (sentry_key) and the project id path segment
// from a DSN: {scheme}://{public_key}[:secret]@{host}/{project_id}. The secret
// is deprecated and ignored.
func ParseDSN(dsn string) (publicKey, projectID string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(dsn))
	if err != nil || u.User == nil {
		return "", "", false
	}
	publicKey = u.User.Username()
	projectID = strings.Trim(u.Path, "/")
	if i := strings.LastIndex(projectID, "/"); i >= 0 {
		projectID = projectID[i+1:]
	}
	if publicKey == "" || projectID == "" {
		return "", "", false
	}
	return publicKey, projectID, true
}

// ResolveSentryKey finds the public key from (in priority order) the X-Sentry-Auth
// header, the `sentry_key` query parameter, or the envelope `dsn` header.
func ResolveSentryKey(authHeader, querySentryKey, envelopeDSN string) string {
	if authHeader != "" {
		if k := ParseAuthHeader(authHeader)["sentry_key"]; k != "" {
			return k
		}
	}
	if querySentryKey != "" {
		return querySentryKey
	}
	if envelopeDSN != "" {
		if k, _, ok := ParseDSN(envelopeDSN); ok {
			return k
		}
	}
	return ""
}
