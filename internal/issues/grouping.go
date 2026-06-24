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

// ComputeGrouping derives the deterministic grouping for an event: extract
// type+value, compose the default key (or apply a custom fingerprint with
// "{{ default }}" substitution), then hash. Runs in the digest stage.
func ComputeGrouping(e *sentry.Event) GroupingResult {
	typ, value := typeAndValue(e)

	transaction := strings.TrimSpace(e.Transaction)
	if transaction == "" {
		transaction = noTxn
	}

	defaultKey := defaultGrouper(typ, value, transaction)
	key := applyFingerprint(e.Fingerprint, defaultKey)

	sum := sha256.Sum256([]byte(key))
	return GroupingResult{
		Key:         key,
		Hash:        hex.EncodeToString(sum[:]),
		Type:        typ,
		Value:       value,
		Transaction: transaction,
	}
}

// typeAndValue extracts the (type, value) used for grouping + the issue title.
func typeAndValue(e *sentry.Event) (string, string) {
	if ex := e.MainException(); ex != nil {
		// Synthetic exceptions have a meaningless type — group by crash function.
		if ex.Mechanism != nil && ex.Mechanism.Synthetic {
			if fn := crashFunction(e); fn != "" {
				return trim(fn, maxTypeLen), ""
			}
		}
		return trim(orDefault(ex.Type, "Error"), maxTypeLen), trim(ex.Value, maxValueLen)
	}

	// No exception: fall back to the log message.
	msg := ""
	if e.Logentry != nil {
		msg = firstNonEmpty(e.Logentry.Formatted, e.Logentry.Message)
	}
	msg = firstNonEmpty(msg, e.Message)
	return trim(orDefault(msg, "Error"), maxTypeLen), ""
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
