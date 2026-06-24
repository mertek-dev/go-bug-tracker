package sourcemaps

import (
	"context"
	"encoding/json"
	"path"
	"strings"
)

// contextWindow is how many surrounding source lines to attach to a resolved frame.
const contextWindow = 5

// ResolveEventJSON rewrites minified JS stack frames in a raw event to their
// original source using the release's uploaded source maps. It returns the
// (possibly rewritten) JSON and whether any frame changed. It is best-effort:
// on any problem it leaves the event untouched. Safe to call for any platform —
// it no-ops when the release has no source maps.
func (s *Service) ResolveEventJSON(ctx context.Context, projectID string, raw []byte) ([]byte, bool, error) {
	var event map[string]any
	if err := json.Unmarshal(raw, &event); err != nil {
		return raw, false, nil
	}
	release, _ := event["release"].(string)
	if release == "" {
		return raw, false, nil
	}

	arts, err := s.repo.List(ctx, projectID, release)
	if err != nil {
		return raw, false, err
	}
	hasSourceMap := false
	for _, a := range arts {
		if a.Type == TypeSourceMap {
			hasSourceMap = true
			break
		}
	}
	if !hasSourceMap {
		return raw, false, nil
	}

	r := &frameResolver{ctx: ctx, svc: s, projectID: projectID, release: release, cache: map[string]*sourceMap{}}
	changed := r.walk(event)
	if !changed {
		return raw, false, nil
	}
	out, err := json.Marshal(event)
	if err != nil {
		return raw, false, nil
	}
	return out, true, nil
}

type frameResolver struct {
	ctx       context.Context
	svc       *Service
	projectID string
	release   string
	cache     map[string]*sourceMap // keyed by minified base name; nil = lookup failed
}

// walk visits every exception stacktrace frame and resolves it.
func (r *frameResolver) walk(event map[string]any) bool {
	exc, ok := event["exception"].(map[string]any)
	if !ok {
		return false
	}
	values, ok := exc["values"].([]any)
	if !ok {
		return false
	}
	changed := false
	for _, v := range values {
		ex, ok := v.(map[string]any)
		if !ok {
			continue
		}
		st, ok := ex["stacktrace"].(map[string]any)
		if !ok {
			continue
		}
		frames, ok := st["frames"].([]any)
		if !ok {
			continue
		}
		for _, f := range frames {
			frame, ok := f.(map[string]any)
			if !ok {
				continue
			}
			if r.resolveFrame(frame) {
				changed = true
			}
		}
	}
	return changed
}

func (r *frameResolver) resolveFrame(frame map[string]any) bool {
	lineno, ok := toInt(frame["lineno"])
	if !ok || lineno < 1 {
		return false
	}
	colno, _ := toInt(frame["colno"])

	ref, _ := frame["abs_path"].(string)
	if ref == "" {
		ref, _ = frame["filename"].(string)
	}
	base := minifiedBase(ref)
	if base == "" {
		return false
	}

	sm := r.sourceMapFor(base)
	if sm == nil {
		return false
	}

	// Sentry/V8 columns are 1-based; source maps are 0-based.
	genCol := colno - 1
	if genCol < 0 {
		genCol = 0
	}
	pos, ok := sm.resolve(lineno-1, genCol)
	if !ok {
		return false
	}

	frame["filename"] = pos.Source
	frame["abs_path"] = pos.Source
	frame["lineno"] = pos.Line + 1
	frame["colno"] = pos.Col + 1
	if pos.hasName && pos.Name != "" {
		frame["function"] = pos.Name
	}
	if line, pre, post := sm.sourceContext(pos.srcIndex, pos.Line, contextWindow); line != "" || len(pre) > 0 || len(post) > 0 {
		frame["context_line"] = line
		frame["pre_context"] = toAnySlice(pre)
		frame["post_context"] = toAnySlice(post)
	}
	frame["resolved"] = true
	return true
}

// sourceMapFor finds + parses the source map for a minified base name, caching
// the result (including negative lookups) for the duration of the event.
func (r *frameResolver) sourceMapFor(base string) *sourceMap {
	if sm, seen := r.cache[base]; seen {
		return sm
	}
	r.cache[base] = nil // cache negative by default
	art, err := r.svc.repo.FindSourceMap(r.ctx, r.projectID, r.release, base)
	if err != nil {
		return nil
	}
	data, err := r.svc.blob.Get(r.ctx, art.BlobKey)
	if err != nil {
		return nil
	}
	sm, err := parseSourceMap(data)
	if err != nil {
		return nil
	}
	r.cache[base] = sm
	return sm
}

// minifiedBase extracts the file base name from a frame path/URL, dropping any
// query string or fragment.
func minifiedBase(ref string) string {
	if ref == "" {
		return ""
	}
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref = ref[:i]
	}
	return path.Base(ref)
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}

func toAnySlice(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}
