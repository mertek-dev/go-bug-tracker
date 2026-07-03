// Package sentry holds the wire types for the Sentry event payload (protocol v7)
// that SDKs send, plus parsing helpers. These are shared by the ingest parser,
// the grouping logic, and the digest stage. See docs/steering/ingestion-protocol.md.
package sentry

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Level is the severity of an event.
type Level string

const (
	LevelFatal   Level = "fatal"
	LevelError   Level = "error"
	LevelWarning Level = "warning"
	LevelInfo    Level = "info"
	LevelDebug   Level = "debug"
)

// Event is the subset of the Sentry v7 event payload we consume. The raw JSON is
// always preserved separately; this typed view is for grouping + denormalization.
type Event struct {
	EventID     string          `json:"event_id"`
	Timestamp   json.RawMessage `json:"timestamp"` // epoch seconds (number) or RFC3339 string
	Platform    string          `json:"platform"`
	Level       Level           `json:"level"`
	Logger      string          `json:"logger"`
	Transaction string          `json:"transaction"`
	ServerName  string          `json:"server_name"`
	Release     string          `json:"release"`
	Dist        string          `json:"dist"`
	Environment string          `json:"environment"`

	Message     string              `json:"message"` // legacy top-level message
	Logentry    *LogEntry           `json:"logentry"`
	Exception   *ExceptionInterface `json:"exception"`
	Fingerprint []string            `json:"fingerprint"`
	Tags        Tags                `json:"tags"`
	User        *User               `json:"user"`
	Contexts    *Contexts           `json:"contexts"`
	Request     *Request            `json:"request"`

	// Performance (type == "transaction").
	Type           string          `json:"type"`
	StartTimestamp json.RawMessage `json:"start_timestamp"`
	Spans          []Span          `json:"spans"`

	SDK *SDK `json:"sdk"`
}

// Request is the HTTP request context of an event. Headers reuses the tolerant
// Tags decoding (object or array-of-pairs). Used by inbound filters (user-agent
// → crawler/legacy-browser; url → localhost).
type Request struct {
	URL     string `json:"url"`
	Method  string `json:"method"`
	Headers Tags   `json:"headers"`
}

// Header returns a request header by case-insensitive name ("" if absent).
func (r *Request) Header(name string) string {
	if r == nil {
		return ""
	}
	for k, v := range r.Headers {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// User is the event's affected-user context. Distinct users drive the "users
// seen" count on an issue.
type User struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Username  string `json:"username"`
	IPAddress string `json:"ip_address"`
}

// Key returns the stable identifier used to count distinct users, preferring
// id > email > username > ip_address (Sentry's precedence). Empty when the
// event carries no user identity.
func (u *User) Key() string {
	if u == nil {
		return ""
	}
	for _, s := range []string{u.ID, u.Email, u.Username, u.IPAddress} {
		if s != "" {
			return s
		}
	}
	return ""
}

// Tags is a map of event tags. Sentry sends tags either as an object
// (`{"k": "v"}`) or an array of pairs (`[["k","v"], ...]`), with values that may
// not be strings — this unmarshals both forms tolerantly into a string map.
type Tags map[string]string

func (t *Tags) UnmarshalJSON(b []byte) error {
	*t = Tags{}
	var obj map[string]any
	if err := json.Unmarshal(b, &obj); err == nil {
		for k, v := range obj {
			(*t)[k] = tagString(v)
		}
		return nil
	}
	var arr [][]any
	if err := json.Unmarshal(b, &arr); err == nil {
		for _, p := range arr {
			if len(p) == 2 {
				(*t)[tagString(p[0])] = tagString(p[1])
			}
		}
	}
	return nil // tolerate anything else
}

func tagString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// DerivedTags returns Sentry-style "promoted" tags synthesized from the event's
// structured fields and contexts (transaction, url, server_name, http.method,
// sdk.*, browser(.name), os(.name), runtime(.name), device(.family/brand/arch),
// user.email/id/username). These make the well-known search keys filterable even
// when the SDK didn't send them as explicit tags. Only non-empty values are
// included. Explicit event tags take precedence over these (applied by the
// caller); the map is safe to mutate.
func (e *Event) DerivedTags() map[string]string {
	tags := map[string]string{}
	set := func(k, v string) {
		if v != "" {
			tags[k] = v
		}
	}
	set("transaction", e.Transaction)
	set("server_name", e.ServerName)
	if e.Request != nil {
		set("url", e.Request.URL)
		set("http.method", e.Request.Method)
	}
	if e.SDK != nil {
		set("sdk.name", e.SDK.Name)
		set("sdk.version", e.SDK.Version)
	}
	if e.User != nil {
		set("user.id", e.User.ID)
		set("user.email", e.User.Email)
		set("user.username", e.User.Username)
	}
	if c := e.Contexts; c != nil {
		if b := c.Browser; b != nil {
			set("browser", b.Label())
			set("browser.name", b.Name)
		}
		if o := c.OS; o != nil {
			set("os", o.Label())
			set("os.name", o.Name)
		}
		if r := c.Runtime; r != nil {
			set("runtime", r.Label())
			set("runtime.name", r.Name)
		}
		if d := c.Device; d != nil {
			set("device", d.Model)
			set("device.family", d.Family)
			set("device.brand", d.Brand)
			set("device.arch", d.Arch)
		}
	}
	return tags
}

// LogEntry is a structured log message (preferred over the legacy `message`).
type LogEntry struct {
	Message   string `json:"message"`
	Formatted string `json:"formatted"`
}

// ExceptionInterface wraps the chain of exceptions on an event.
type ExceptionInterface struct {
	Values []Exception `json:"values"`
}

// Exception is one entry in the exception chain.
type Exception struct {
	Type       string      `json:"type"`
	Value      string      `json:"value"`
	Module     string      `json:"module"`
	Mechanism  *Mechanism  `json:"mechanism"`
	Stacktrace *Stacktrace `json:"stacktrace"`
}

// Mechanism describes how an exception was captured.
type Mechanism struct {
	Type      string `json:"type"`
	Synthetic bool   `json:"synthetic"`
}

// Stacktrace is an ordered list of frames (oldest first, crashing frame last).
type Stacktrace struct {
	Frames []Frame `json:"frames"`
}

// Frame is one stack frame.
type Frame struct {
	Filename    string `json:"filename"`
	AbsPath     string `json:"abs_path"`
	Module      string `json:"module"`
	Function    string `json:"function"`
	Lineno      int    `json:"lineno"`
	Colno       int    `json:"colno"`
	InApp       *bool  `json:"in_app"`
	ContextLine string `json:"context_line"`
}

// SDK identifies the client that sent the event.
type SDK struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ParseEvent unmarshals a raw event payload into the typed view.
func ParseEvent(raw []byte) (*Event, error) {
	var e Event
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// MainException returns the last (most specific) exception in the chain, or nil.
func (e *Event) MainException() *Exception {
	if e.Exception == nil || len(e.Exception.Values) == 0 {
		return nil
	}
	return &e.Exception.Values[len(e.Exception.Values)-1]
}

// CrashFrame returns the frame where the crash occurred — the last in-app frame
// if any, otherwise the last frame — across the exception chain, or nil.
func (e *Event) CrashFrame() *Frame {
	if e.Exception == nil {
		return nil
	}
	for i := len(e.Exception.Values) - 1; i >= 0; i-- {
		st := e.Exception.Values[i].Stacktrace
		if st == nil || len(st.Frames) == 0 {
			continue
		}
		for j := len(st.Frames) - 1; j >= 0; j-- {
			if f := st.Frames[j]; f.InApp != nil && *f.InApp {
				return &st.Frames[j]
			}
		}
		return &st.Frames[len(st.Frames)-1]
	}
	return nil
}

// Time parses the event timestamp (epoch seconds as a number, or an RFC3339
// string). Returns the zero time if absent/unparseable.
func (e *Event) Time() time.Time { return parseTimestamp(e.Timestamp) }

// parseTimestamp parses a Sentry timestamp: epoch seconds (number) or an
// RFC3339 string. Returns the zero time if absent/unparseable.
func parseTimestamp(raw json.RawMessage) time.Time {
	if len(raw) == 0 {
		return time.Time{}
	}
	var num float64
	if err := json.Unmarshal(raw, &num); err == nil {
		sec := int64(num)
		return time.Unix(sec, int64((num-float64(sec))*1e9)).UTC()
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
			if t, err := time.Parse(layout, str); err == nil {
				return t.UTC()
			}
		}
	}
	return time.Time{}
}
