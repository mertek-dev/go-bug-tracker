package ingest

import (
	"compress/gzip"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/andybalholm/brotli"
)

// ErrBodyTooLarge is returned by the limit reader once the decoded stream exceeds
// its cap (decompression-bomb guard).
var ErrBodyTooLarge = errors.New("decoded body too large")

// DecodeContentEncoding wraps r with the decompressor for the given
// Content-Encoding (gzip, deflate/zlib, br), or returns r unchanged for
// identity/empty. See docs/steering/ingestion-protocol.md.
func DecodeContentEncoding(encoding string, r io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "identity":
		return r, nil
	case "gzip":
		return gzip.NewReader(r)
	case "deflate":
		return zlib.NewReader(r)
	case "br":
		return brotli.NewReader(r), nil
	default:
		return nil, fmt.Errorf("unsupported content-encoding %q", encoding)
	}
}

// LimitReader yields ErrBodyTooLarge once more than max bytes are read.
func LimitReader(r io.Reader, max int64) io.Reader {
	return &limitReader{r: r, remaining: max}
}

type limitReader struct {
	r         io.Reader
	remaining int64
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.remaining < 0 {
		return 0, ErrBodyTooLarge
	}
	if int64(len(p)) > l.remaining+1 {
		p = p[:l.remaining+1]
	}
	n, err := l.r.Read(p)
	l.remaining -= int64(n)
	if l.remaining < 0 {
		return n, ErrBodyTooLarge
	}
	return n, err
}
