package ingest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// ErrItemTooLarge is returned when an envelope item exceeds the configured cap.
var ErrItemTooLarge = errors.New("envelope item too large")

// EnvelopeHeader is the (optional) first line of an envelope.
type EnvelopeHeader struct {
	EventID string `json:"event_id"`
	DSN     string `json:"dsn"`
}

// ItemHeader precedes each envelope item's payload.
type ItemHeader struct {
	Type           string `json:"type"`
	Length         *int64 `json:"length"`
	ContentType    string `json:"content_type"`
	AttachmentType string `json:"attachment_type"`
	Filename       string `json:"filename"`
}

// ParseEnvelope reads a Sentry envelope from r, invoking handle for each item.
// Parsing is streaming: one item is held in memory at a time. maxItemBytes caps
// each item's payload (→ ErrItemTooLarge). The grammar is:
//
//	Headers "\n" { ItemHeaders "\n" Payload "\n"? }
//
// Item payloads are length-delimited when the item header has `length`, else they
// run to the next newline. See docs/steering/ingestion-protocol.md.
func ParseEnvelope(r io.Reader, maxItemBytes int64, handle func(ItemHeader, []byte) error) (EnvelopeHeader, error) {
	br := bufio.NewReader(r)

	line, err := readLine(br)
	if err != nil && !errors.Is(err, io.EOF) {
		return EnvelopeHeader{}, err
	}
	var eh EnvelopeHeader
	if len(bytes.TrimSpace(line)) > 0 {
		if err := json.Unmarshal(line, &eh); err != nil {
			return EnvelopeHeader{}, fmt.Errorf("envelope header: %w", err)
		}
	}

	for {
		hline, herr := readLine(br)
		if len(bytes.TrimSpace(hline)) == 0 {
			if herr != nil { // EOF (or error) with no more header → done
				return eh, nil
			}
			continue // tolerate stray blank line
		}

		var ih ItemHeader
		if err := json.Unmarshal(hline, &ih); err != nil {
			return eh, fmt.Errorf("item header: %w", err)
		}

		var payload []byte
		if ih.Length != nil {
			if *ih.Length > maxItemBytes {
				return eh, ErrItemTooLarge
			}
			payload = make([]byte, *ih.Length)
			if _, err := io.ReadFull(br, payload); err != nil {
				return eh, fmt.Errorf("item payload: %w", err)
			}
			// Consume the optional trailing newline.
			if b, err := br.ReadByte(); err == nil && b != '\n' {
				_ = br.UnreadByte()
			}
		} else {
			pline, perr := readLine(br)
			if perr != nil && !errors.Is(perr, io.EOF) {
				return eh, perr
			}
			if int64(len(pline)) > maxItemBytes {
				return eh, ErrItemTooLarge
			}
			payload = pline
		}

		if err := handle(ih, payload); err != nil {
			return eh, err
		}

		if herr != nil { // header line ended at EOF and we've handled its item
			return eh, nil
		}
	}
}

// readLine reads through the next '\n', returning the line without the trailing
// newline. A final line without a newline is returned with io.EOF.
func readLine(br *bufio.Reader) ([]byte, error) {
	line, err := br.ReadBytes('\n')
	line = bytes.TrimRight(line, "\n")
	line = bytes.TrimRight(line, "\r")
	return line, err
}
