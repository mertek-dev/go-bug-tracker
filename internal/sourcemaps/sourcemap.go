package sourcemaps

import (
	"encoding/json"
	"fmt"
	"strings"
)

// sourceMap is a parsed Source Map v3 document with decoded mappings.
type sourceMap struct {
	Version        int      `json:"version"`
	Sources        []string `json:"sources"`
	SourcesContent []string `json:"sourcesContent"`
	Names          []string `json:"names"`
	Mappings       string   `json:"mappings"`
	SourceRoot     string   `json:"sourceRoot"`

	lines [][]segment // decoded mappings, indexed by generated line (0-based)
}

// segment is one mapping entry on a generated line.
type segment struct {
	genCol  int
	srcIdx  int
	srcLine int
	srcCol  int
	nameIdx int
	hasSrc  bool
	hasName bool
}

// originalPos is a resolved source location.
type originalPos struct {
	Source   string
	Line     int // 0-based
	Col      int // 0-based
	Name     string
	hasName  bool
	srcIndex int
}

func parseSourceMap(data []byte) (*sourceMap, error) {
	var m sourceMap
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("sourcemap: parse: %w", err)
	}
	if m.Version != 0 && m.Version != 3 {
		return nil, fmt.Errorf("sourcemap: unsupported version %d", m.Version)
	}
	if err := m.decodeMappings(); err != nil {
		return nil, err
	}
	return &m, nil
}

// decodeMappings expands the VLQ "mappings" string into per-line segments.
// Per the spec, the generated-column field resets each line; the source index,
// original line/column, and name index are cumulative across the whole document.
func (m *sourceMap) decodeMappings() error {
	var srcIdx, srcLine, srcCol, nameIdx int
	for _, lineStr := range strings.Split(m.Mappings, ";") {
		var segs []segment
		genCol := 0
		for _, segStr := range strings.Split(lineStr, ",") {
			if segStr == "" {
				continue
			}
			fields, err := decodeSegment(segStr)
			if err != nil {
				return err
			}
			genCol += fields[0]
			seg := segment{genCol: genCol}
			if len(fields) >= 4 {
				srcIdx += fields[1]
				srcLine += fields[2]
				srcCol += fields[3]
				seg.srcIdx, seg.srcLine, seg.srcCol, seg.hasSrc = srcIdx, srcLine, srcCol, true
			}
			if len(fields) >= 5 {
				nameIdx += fields[4]
				seg.nameIdx, seg.hasName = nameIdx, true
			}
			segs = append(segs, seg)
		}
		m.lines = append(m.lines, segs)
	}
	return nil
}

func decodeSegment(s string) ([]int, error) {
	var fields []int
	pos := 0
	for pos < len(s) {
		v, next, err := decodeVLQ(s, pos)
		if err != nil {
			return nil, err
		}
		fields = append(fields, v)
		pos = next
	}
	if len(fields) != 1 && len(fields) != 4 && len(fields) != 5 {
		return nil, fmt.Errorf("sourcemap: segment has %d fields", len(fields))
	}
	return fields, nil
}

// resolve maps a generated (line, col) — both 0-based — to an original position.
// It picks the last segment on the line whose generated column is <= col.
func (m *sourceMap) resolve(genLine, genCol int) (originalPos, bool) {
	if genLine < 0 || genLine >= len(m.lines) {
		return originalPos{}, false
	}
	segs := m.lines[genLine]
	var best *segment
	for i := range segs {
		if segs[i].genCol <= genCol {
			best = &segs[i]
		} else {
			break
		}
	}
	if best == nil || !best.hasSrc || best.srcIdx < 0 || best.srcIdx >= len(m.Sources) {
		return originalPos{}, false
	}
	pos := originalPos{
		Source:   m.sourceName(best.srcIdx),
		Line:     best.srcLine,
		Col:      best.srcCol,
		srcIndex: best.srcIdx,
	}
	if best.hasName && best.nameIdx >= 0 && best.nameIdx < len(m.Names) {
		pos.Name = m.Names[best.nameIdx]
		pos.hasName = true
	}
	return pos, true
}

func (m *sourceMap) sourceName(i int) string {
	name := m.Sources[i]
	if m.SourceRoot != "" {
		return strings.TrimRight(m.SourceRoot, "/") + "/" + strings.TrimPrefix(name, "/")
	}
	return name
}

// sourceContext returns (contextLine, pre, post) around a 0-based line in the
// original source, using `window` lines of surrounding context.
func (m *sourceMap) sourceContext(srcIdx, line, window int) (string, []string, []string) {
	if srcIdx < 0 || srcIdx >= len(m.SourcesContent) {
		return "", nil, nil
	}
	content := m.SourcesContent[srcIdx]
	if content == "" {
		return "", nil, nil
	}
	lines := strings.Split(content, "\n")
	if line < 0 || line >= len(lines) {
		return "", nil, nil
	}
	var pre, post []string
	for i := line - window; i < line; i++ {
		if i >= 0 {
			pre = append(pre, lines[i])
		}
	}
	for i := line + 1; i <= line+window && i < len(lines); i++ {
		post = append(post, lines[i])
	}
	return lines[line], pre, post
}
