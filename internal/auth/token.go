package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// newToken returns a 256-bit URL-safe random token, used as an opaque session id.
func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// tokenAlphabet is the 62-char base62 set used for the user-facing part of API
// tokens: strictly alphanumeric so the value contains no '-' or '_' (only the
// single '_' separating the "gbt"/"gbto" prefix from this part).
const tokenAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// newAlphanumToken returns a 43-char base62 random string (~256 bits of entropy).
// It uses rejection sampling (discarding byte values ≥ 248 = 4×62) so every
// character is uniformly distributed with no modulo bias.
func newAlphanumToken() string {
	const n = 43
	out := make([]byte, n)
	buf := make([]byte, n)
	for i := 0; i < n; {
		_, _ = rand.Read(buf)
		for _, b := range buf {
			if b < 248 {
				out[i] = tokenAlphabet[b%62]
				i++
				if i == n {
					break
				}
			}
		}
	}
	return string(out)
}

// hashToken returns the hex SHA-256 of a raw token (only the hash is persisted).
func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
