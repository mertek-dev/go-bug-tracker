package issues

import (
	"strconv"
	"strings"
	"unicode"
)

// Boolean search grammar. A query is a boolean expression over predicates:
//
//	term            key:value | !key:value | -key:value | is:<x> | bareword
//	expr            or
//	or              and ( "OR" and )*
//	and             unary ( ["AND"] unary )*      // adjacent terms AND implicitly
//	unary           term | "(" or ")"
//
// OR binds looser than the implicit AND, and parentheses group. `assigned:` is
// resolved + applied by the transport layer (as an outer AND), so it isn't a
// predicate here. nowMS anchors relative date predicates (age:-24h). Returns a
// WHERE fragment + args (empty when the query has no predicates).
func parseSearchSQL(query string, nowMS int64) (string, []any) {
	p := &searchParser{toks: tokenizeSearch(query), nowMS: nowMS}
	frag, args := p.parseOr()
	return frag, args
}

// tokenizeSearch splits a query into tokens: parentheses are standalone, double
// quotes group (and are dropped, keeping inner spaces), whitespace separates.
func tokenizeSearch(q string) []string {
	var toks []string
	var cur strings.Builder
	inQuote := false
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for _, r := range q {
		switch {
		case inQuote:
			if r == '"' {
				inQuote = false
			} else {
				cur.WriteRune(r)
			}
		case r == '"':
			inQuote = true
		case r == '(' || r == ')':
			flush()
			toks = append(toks, string(r))
		case unicode.IsSpace(r):
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return toks
}

type searchParser struct {
	toks  []string
	pos   int
	nowMS int64
}

func (p *searchParser) peek() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return ""
}

func (p *searchParser) next() string {
	t := p.peek()
	p.pos++
	return t
}

func (p *searchParser) parseOr() (string, []any) {
	frag, args := p.parseAnd()
	for strings.EqualFold(p.peek(), "OR") {
		p.next()
		r, ra := p.parseAnd()
		switch {
		case frag == "":
			frag, args = r, ra
		case r == "":
			// nothing on the right; keep the left
		default:
			frag = "(" + frag + " OR " + r + ")"
			args = append(args, ra...)
		}
	}
	return frag, args
}

func (p *searchParser) parseAnd() (string, []any) {
	var frags []string
	var args []any
	for {
		t := p.peek()
		if t == "" || t == ")" || strings.EqualFold(t, "OR") {
			break
		}
		if strings.EqualFold(t, "AND") {
			p.next()
			continue
		}
		f, a := p.parseUnary()
		if f != "" {
			frags = append(frags, f)
			args = append(args, a...)
		}
	}
	switch len(frags) {
	case 0:
		return "", nil
	case 1:
		return frags[0], args
	default:
		return "(" + strings.Join(frags, " AND ") + ")", args
	}
}

func (p *searchParser) parseUnary() (string, []any) {
	if p.peek() == "(" {
		p.next()
		f, a := p.parseOr()
		if p.peek() == ")" {
			p.next()
		}
		return f, a
	}
	t := p.next()
	neg := false
	// A leading "-" on a key:value term is negation, but a bare "-24h"-style value
	// only appears after a "key:", so it's safe to strip here for whole terms.
	for strings.HasPrefix(t, "!") || strings.HasPrefix(t, "-") {
		neg = true
		t = t[1:]
	}
	f, a := p.termSQL(t)
	if neg && f != "" {
		f = "NOT (" + f + ")"
	}
	return f, a
}

// dateColumns / numberColumns map magnitude/age filter keys to their issue column.
var dateColumns = map[string]string{
	"age": "first_seen", "firstSeen": "first_seen", "firstseen": "first_seen",
	"lastSeen": "last_seen", "lastseen": "last_seen", "timestamp": "last_seen",
}
var numberColumns = map[string]string{
	"timesSeen": "times_seen", "timesseen": "times_seen",
	"userCount": "users_seen", "usercount": "users_seen",
}

// termSQL turns one leaf term into a SQL predicate fragment + args.
func (p *searchParser) termSQL(t string) (string, []any) {
	if t == "" {
		return "", nil
	}
	if i := strings.Index(t, ":"); i > 0 && i < len(t)-1 {
		key, val := t[:i], t[i+1:]
		switch {
		case key == "is":
			return isSQL(val)
		case dateColumns[key] != "":
			return dateSQL(dateColumns[key], val, p.nowMS)
		case numberColumns[key] != "":
			return numberSQL(numberColumns[key], val)
		}
		return "EXISTS (SELECT 1 FROM issue_tags it WHERE it.issue_id = issues.id AND it.key = ? AND it.value = ?)",
			[]any{key, val}
	}
	w := sanitizeFTS(t)
	if w == "" {
		return "", nil
	}
	return "issues.id IN (SELECT issue_id FROM issues_fts WHERE issues_fts MATCH ?)", []any{w + "*"}
}

// splitOp peels a leading comparison operator (>=, <=, >, <) off a value.
func splitOp(v string) (op, rest string) {
	for _, o := range []string{">=", "<=", ">", "<"} {
		if strings.HasPrefix(v, o) {
			return o, v[len(o):]
		}
	}
	return "", v
}

// relativeMS parses a relative duration like "24h", "7d", "30m", "2w" into ms.
func relativeMS(s string) (int64, bool) {
	if len(s) < 2 {
		return 0, false
	}
	unit := s[len(s)-1]
	n, err := strconv.ParseInt(s[:len(s)-1], 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	switch unit {
	case 'm':
		return n * 60_000, true
	case 'h':
		return n * 3_600_000, true
	case 'd':
		return n * 86_400_000, true
	case 'w':
		return n * 7 * 86_400_000, true
	}
	return 0, false
}

// dateSQL builds an age/last-seen predicate. Relative values anchor at nowMS:
// the "-" sign (or "<"/"<=") means "newer than" (column >= now-d), and "+"
// (or ">"/">=") means "older than" (column <= now-d). Unparseable → no-op.
func dateSQL(col, val string, nowMS int64) (string, []any) {
	op, rest := splitOp(val)
	older := op == ">" || op == ">="
	newer := op == "<" || op == "<="
	if op == "" {
		switch {
		case strings.HasPrefix(rest, "+"):
			older, rest = true, rest[1:]
		case strings.HasPrefix(rest, "-"):
			newer, rest = true, rest[1:]
		default:
			newer = true // bare "age:24h" → within the last 24h
		}
	}
	d, ok := relativeMS(rest)
	if !ok {
		return "1=1", nil
	}
	threshold := nowMS - d
	if older {
		return "issues." + col + " <= ?", []any{threshold}
	}
	_ = newer
	return "issues." + col + " >= ?", []any{threshold}
}

// numberSQL builds a times_seen / users_seen comparison. A bare value means ">=".
func numberSQL(col, val string) (string, []any) {
	op, rest := splitOp(val)
	n, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return "1=1", nil
	}
	sqlOp := map[string]string{">": ">", "<": "<", ">=": ">=", "<=": "<="}[op]
	if sqlOp == "" {
		sqlOp = ">="
	}
	return "issues." + col + " " + sqlOp + " ?", []any{n}
}

// isSQL maps an is:<value> predicate to SQL. Unknown values are lenient no-ops.
func isSQL(val string) (string, []any) {
	switch val {
	case StatusUnresolved, StatusResolved, StatusIgnored:
		return "issues.status = ?", []any{val}
	case "archived", "muted":
		return "issues.status = ?", []any{StatusIgnored}
	case SubstatusNew, SubstatusOngoing, SubstatusRegressed, SubstatusEscalating:
		return "issues.substatus = ?", []any{val}
	case "assigned":
		return "issues.assignee_id IS NOT NULL", nil
	case "unassigned":
		return "issues.assignee_id IS NULL", nil
	}
	return "1=1", nil
}
