package issues

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"go-bug-tracker/internal/sentry"
)

// Grouping limits and separators (see docs/steering/grouping.md).
const (
	maxTypeLen  = 128
	maxValueLen = 1024
	groupSep    = " ⋄ "
	noTxn       = "<no transaction>"
)

// GroupingResult is the outcome of grouping an event.
type GroupingResult struct {
	Key         string // human-readable composed grouping key
	Hash        string // sha256(Key), hex
	Type        string // calculated_type (denormalized onto Issue/Event)
	Value       string // calculated_value
	Transaction string // resolved transaction/culprit
}

// GroupingComponent is one labeled part that contributed to the grouping key.
type GroupingComponent struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// GroupingInfo explains how an event was grouped — the data behind the issue
// detail's "why was this grouped" panel.
type GroupingInfo struct {
	// Method: "default" | "custom_fingerprint" | "synthetic".
	Method      string              `json:"method"`
	Hash        string              `json:"hash"`
	Key         string              `json:"key"`
	Type        string              `json:"type"`
	Value       string              `json:"value"`
	Transaction string              `json:"transaction"`
	// Fingerprint is the SDK-supplied custom fingerprint, when one drove grouping.
	Fingerprint []string            `json:"fingerprint,omitempty"`
	// Components are the labeled parts that composed the grouping key, in order.
	Components []GroupingComponent `json:"components"`
}

// ComputeGrouping derives the deterministic grouping for an event using the
// default (no server-side config) rules. Convenience over ComputeGroupingCfg.
func ComputeGrouping(e *sentry.Event) GroupingResult {
	return ComputeGroupingCfg(e, GroupingConfig{})
}

// ComputeGroupingCfg derives the grouping for an event under a project's
// server-side GroupingConfig (fingerprint rules + message parameterization).
func ComputeGroupingCfg(e *sentry.Event, cfg GroupingConfig) GroupingResult {
	g := DescribeGroupingCfg(e, cfg)
	return GroupingResult{
		Key:         g.Key,
		Hash:        g.Hash,
		Type:        g.Type,
		Value:       g.Value,
		Transaction: g.Transaction,
	}
}

// DescribeGrouping computes the grouping breakdown using the default rules.
func DescribeGrouping(e *sentry.Event) GroupingInfo {
	return DescribeGroupingCfg(e, GroupingConfig{})
}

// DescribeGroupingCfg computes the grouping and a human breakdown of how it was
// derived, honoring a project's server-side config. Precedence for the
// fingerprint: first matching server rule → SDK fingerprint → default key.
func DescribeGroupingCfg(e *sentry.Event, cfg GroupingConfig) GroupingInfo {
	typ, value, synthetic := typeAndValue(e)

	// Message parameterization (grouping enhancement): normalize volatile tokens
	// so messages differing only in ids/numbers group together. Applies to the
	// value (and the message itself for message-only events).
	if cfg.ParameterizeMessage {
		value = parameterize(value)
		if e.MainException() == nil {
			typ = parameterize(typ)
		}
	}

	transaction := strings.TrimSpace(e.Transaction)
	if transaction == "" {
		transaction = noTxn
	}

	defaultKey := defaultGrouper(typ, value, transaction)

	// A matching server-side rule wins over the SDK fingerprint.
	var ruleFP []string
	for _, r := range cfg.Rules {
		if r.matches(typ, value, transaction) {
			ruleFP = r.Fingerprint
			break
		}
	}
	fingerprint := ruleFP
	if fingerprint == nil {
		fingerprint = e.Fingerprint
	}

	key := applyFingerprint(fingerprint, defaultKey)
	sum := sha256.Sum256([]byte(key))

	info := GroupingInfo{
		Hash:        hex.EncodeToString(sum[:]),
		Key:         key,
		Type:        typ,
		Value:       value,
		Transaction: transaction,
	}
	switch {
	case len(ruleFP) > 0:
		info.Method = "fingerprint_rule"
		info.Fingerprint = ruleFP
		info.Components = fingerprintComponents(ruleFP, defaultKey)
	case len(e.Fingerprint) > 0:
		info.Method = "custom_fingerprint"
		info.Fingerprint = e.Fingerprint
		info.Components = fingerprintComponents(e.Fingerprint, defaultKey)
	case synthetic:
		info.Method = "synthetic"
		info.Components = []GroupingComponent{
			{Name: "crash-function", Value: typ},
			{Name: "transaction", Value: transaction},
		}
	default:
		info.Method = "default"
		info.Components = []GroupingComponent{{Name: "type", Value: typ}}
		if value != "" {
			info.Components = append(info.Components,
				GroupingComponent{Name: "value", Value: value})
		}
		info.Components = append(info.Components,
			GroupingComponent{Name: "transaction", Value: transaction})
	}
	return info
}

// fingerprintComponents describes the parts of a fingerprint, expanding the
// "{{ default }}" token to the computed default key.
func fingerprintComponents(fingerprint []string, defaultKey string) []GroupingComponent {
	out := make([]GroupingComponent, 0, len(fingerprint))
	for _, p := range fingerprint {
		switch strings.TrimSpace(p) {
		case "{{ default }}", "{{default}}":
			out = append(out, GroupingComponent{Name: "default", Value: defaultKey})
		default:
			out = append(out, GroupingComponent{Name: "fingerprint", Value: p})
		}
	}
	return out
}

// typeAndValue extracts the (type, value) used for grouping + the issue title,
// and whether the synthetic-exception (crash-function) path was taken.
func typeAndValue(e *sentry.Event) (typ, value string, synthetic bool) {
	if ex := e.MainException(); ex != nil {
		// Synthetic exceptions have a meaningless type — group by crash function.
		if ex.Mechanism != nil && ex.Mechanism.Synthetic {
			if fn := crashFunction(e); fn != "" {
				return trim(fn, maxTypeLen), "", true
			}
		}
		return trim(orDefault(ex.Type, "Error"), maxTypeLen), trim(ex.Value, maxValueLen), false
	}

	// No exception: fall back to the log message.
	msg := ""
	if e.Logentry != nil {
		msg = firstNonEmpty(e.Logentry.Formatted, e.Logentry.Message)
	}
	msg = firstNonEmpty(msg, e.Message)
	return trim(orDefault(msg, "Error"), maxTypeLen), "", false
}

func defaultGrouper(typ, value, transaction string) string {
	return title(typ, value) + groupSep + transaction
}

func title(typ, value string) string {
	if value == "" {
		return typ
	}
	return typ + ": " + value
}

// Title composes the human-readable issue title from a type and value.
func Title(typ, value string) string { return title(typ, value) }

// applyFingerprint joins a custom fingerprint, substituting the {{ default }}
// token with the auto-computed default key.
func applyFingerprint(fingerprint []string, defaultKey string) string {
	if len(fingerprint) == 0 {
		return defaultKey
	}
	parts := make([]string, 0, len(fingerprint))
	for _, p := range fingerprint {
		switch strings.TrimSpace(p) {
		case "{{ default }}", "{{default}}":
			parts = append(parts, defaultKey)
		default:
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, groupSep)
}

// crashFunction returns the function name of the crashing frame, if any.
func crashFunction(e *sentry.Event) string {
	if f := e.CrashFrame(); f != nil {
		return f.Function
	}
	return ""
}

// Title is the human-readable issue title for a grouping result.
func (g GroupingResult) Title() string { return title(g.Type, g.Value) }

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// trim truncates to n runes (never splitting a multi-byte rune).
func trim(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
