package auth

import (
	"crypto/rand"
	"encoding/base64"
)

// newToken returns a 256-bit URL-safe random token, used as an opaque session id.
func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
