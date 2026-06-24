package sourcemaps

import (
	"encoding/json"
	"testing"
)

func TestVLQRoundTrip(t *testing.T) {
	for _, v := range []int{0, 1, -1, 15, 16, 17, -16, 1000, -1000, 123456, -123456} {
		enc := encodeVLQ(nil, v)
		got, next, err := decodeVLQ(string(enc), 0)
		if err != nil {
			t.Fatalf("decode %d: %v", v, err)
		}
		if got != v {
			t.Fatalf("round-trip %d → %d", v, got)
		}
		if next != len(enc) {
			t.Fatalf("next = %d, want %d", next, len(enc))
		}
	}
}

// buildMappings encodes a single generated line of segments. Each segment is
// the absolute tuple (genCol, srcIdx, srcLine, srcCol, nameIdx); this helper
// converts to the relative VLQ form the spec uses.
func buildMappings(segs [][5]int) string {
	var out []byte
	var prevSrc, prevLine, prevCol, prevName int
	genCol := 0
	for i, s := range segs {
		if i > 0 {
			out = append(out, ',')
		}
		out = encodeVLQ(out, s[0]-genCol)
		out = encodeVLQ(out, s[1]-prevSrc)
		out = encodeVLQ(out, s[2]-prevLine)
		out = encodeVLQ(out, s[3]-prevCol)
		out = encodeVLQ(out, s[4]-prevName)
		genCol, prevSrc, prevLine, prevCol, prevName = s[0], s[1], s[2], s[3], s[4]
	}
	return string(out)
}

func fixtureMap(t *testing.T) *sourceMap {
	t.Helper()
	doc := map[string]any{
		"version":        3,
		"sources":        []string{"app.ts"},
		"names":          []string{"foo", "crash"},
		"sourcesContent": []string{"line0\nline1\nline2\nline3\nline4\nline5 crash\nline6\nline7"},
		// gen col 0 → app.ts:0:0 (foo); gen col 10 → app.ts:5:2 (crash)
		"mappings": buildMappings([][5]int{{0, 0, 0, 0, 0}, {10, 0, 5, 2, 1}}),
	}
	data, _ := json.Marshal(doc)
	sm, err := parseSourceMap(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return sm
}

func TestResolvePicksSegmentByColumn(t *testing.T) {
	sm := fixtureMap(t)

	// Column 3 falls in the first segment.
	p, ok := sm.resolve(0, 3)
	if !ok || p.Source != "app.ts" || p.Line != 0 || p.Col != 0 || p.Name != "foo" {
		t.Fatalf("resolve(0,3) = %+v ok=%v", p, ok)
	}
	// Column 12 falls in the second segment.
	p, ok = sm.resolve(0, 12)
	if !ok || p.Source != "app.ts" || p.Line != 5 || p.Col != 2 || p.Name != "crash" {
		t.Fatalf("resolve(0,12) = %+v ok=%v", p, ok)
	}
	// Out-of-range generated line.
	if _, ok := sm.resolve(9, 0); ok {
		t.Fatal("resolve on missing line should fail")
	}
}

func TestSourceContextWindow(t *testing.T) {
	sm := fixtureMap(t)
	line, pre, post := sm.sourceContext(0, 5, 2)
	if line != "line5 crash" {
		t.Fatalf("context line = %q", line)
	}
	if len(pre) != 2 || pre[0] != "line3" || pre[1] != "line4" {
		t.Fatalf("pre = %v", pre)
	}
	if len(post) != 2 || post[0] != "line6" || post[1] != "line7" {
		t.Fatalf("post = %v", post)
	}
}
