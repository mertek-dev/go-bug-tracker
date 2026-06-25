package sentry

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Profile is a captured profile in Sentry's "sample format" v1 — the
// transaction-tied sampling profiler. The raw payload is preserved separately
// (stored as a blob); this typed view drives storage metadata + flamegraph
// aggregation in internal/profiles. See docs/steering/ingestion-protocol.md.
type Profile struct {
	EventID     string          `json:"event_id"`
	Version     string          `json:"version"`
	Platform    string          `json:"platform"`
	Release     string          `json:"release"`
	Environment string          `json:"environment"`
	Timestamp   json.RawMessage `json:"timestamp"`

	Profile ProfileBody `json:"profile"`

	// SDKs send either a single `transaction` object or a `transactions` array
	// (older payloads). Txn() normalizes the two.
	Transaction  *ProfileTransaction  `json:"transaction"`
	Transactions []ProfileTransaction `json:"transactions"`
}

// ProfileBody holds the deduplicated frames/stacks and the time-ordered samples.
type ProfileBody struct {
	Samples        []ProfileSample       `json:"samples"`
	Stacks         [][]int               `json:"stacks"` // each stack: frame indices, leaf→root
	Frames         []ProfileFrame        `json:"frames"`
	ThreadMetadata map[string]ThreadMeta `json:"thread_metadata"`
}

// ProfileSample is one stack capture at a point in time on a thread.
type ProfileSample struct {
	StackID             int     `json:"stack_id"`
	ThreadID            FlexStr `json:"thread_id"`
	ElapsedSinceStartNS uint64  `json:"elapsed_since_start_ns"`
}

// ProfileFrame is one deduplicated frame referenced by stacks.
type ProfileFrame struct {
	Function string `json:"function"`
	Filename string `json:"filename"`
	AbsPath  string `json:"abs_path"`
	Module   string `json:"module"`
	Package  string `json:"package"`
	Lineno   int    `json:"lineno"`
	Colno    int    `json:"colno"`
	InApp    *bool  `json:"in_app"`
}

// ThreadMeta names a thread.
type ThreadMeta struct {
	Name     string `json:"name"`
	Priority int    `json:"priority"`
}

// ProfileTransaction links a profile to the transaction it was captured under.
type ProfileTransaction struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	TraceID         string   `json:"trace_id"`
	ActiveThreadID  FlexStr  `json:"active_thread_id"`
	RelativeStartNS FlexUint `json:"relative_start_ns"`
	RelativeEndNS   FlexUint `json:"relative_end_ns"`
}

// Txn returns the effective transaction (single form preferred, else the first
// of the array form), or nil.
func (p *Profile) Txn() *ProfileTransaction {
	if p.Transaction != nil {
		return p.Transaction
	}
	if len(p.Transactions) > 0 {
		return &p.Transactions[0]
	}
	return nil
}

// ParseProfile unmarshals a raw profile payload into the typed view.
func ParseProfile(raw []byte) (*Profile, error) {
	var p Profile
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// FlexStr unmarshals a JSON string OR number into a string. SDKs send thread ids
// and active_thread_id as either form.
type FlexStr string

func (f *FlexStr) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = FlexStr(s)
		return nil
	}
	*f = FlexStr(strings.TrimSpace(string(b)))
	return nil
}

func (f FlexStr) String() string { return string(f) }

// FlexUint unmarshals a JSON number OR numeric string into a uint64. SDKs send
// relative_*_ns as decimal strings (nanoseconds overflow JS numbers).
type FlexUint uint64

func (f *FlexUint) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	s := strings.Trim(string(b), `"`)
	if s == "" {
		return nil
	}
	if n, err := strconv.ParseUint(s, 10, 64); err == nil {
		*f = FlexUint(n)
		return nil
	}
	if fl, err := strconv.ParseFloat(s, 64); err == nil && fl >= 0 {
		*f = FlexUint(uint64(fl))
		return nil
	}
	return nil // tolerate junk
}
