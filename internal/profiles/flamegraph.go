package profiles

import (
	"sort"
	"strconv"

	"go-bug-tracker/internal/sentry"
)

// FlameNode is one node in an aggregated flamegraph (icicle) tree. Value is the
// number of samples whose call stack passes through this node (the subtree
// weight); Self is the number of samples where this node is the leaf (the
// innermost executing frame). Widths in the UI are Value/root.Value.
type FlameNode struct {
	Name     string       `json:"name"`
	File     string       `json:"file,omitempty"`
	Line     int          `json:"line,omitempty"`
	InApp    bool         `json:"in_app"`
	Value    int64        `json:"value"`
	Self     int64        `json:"self"`
	Children []*FlameNode `json:"children,omitempty"`
}

// ThreadInfo summarizes one thread present in a profile (for the thread picker).
type ThreadInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SampleCount int64  `json:"sample_count"`
}

// Flamegraph is the aggregated tree for one thread plus the list of all threads.
type Flamegraph struct {
	ThreadID    string       `json:"thread_id"`
	Threads     []ThreadInfo `json:"threads"`
	Root        *FlameNode   `json:"root"`
	SampleCount int64        `json:"sample_count"`
}

// BuildFlamegraph aggregates a profile's samples for one thread into an icicle
// tree. The thread defaults to the transaction's active thread, falling back to
// the busiest thread. Stacks are stored leaf→root; we walk them root→leaf so the
// tree roots at the entrypoint. Aggregation lives here (server-side) — the
// frontend only renders the returned tree.
func BuildFlamegraph(pf *sentry.Profile, threadID string) *Flamegraph {
	body := pf.Profile

	counts := map[string]int64{}
	for _, s := range body.Samples {
		counts[s.ThreadID.String()]++
	}
	threads := make([]ThreadInfo, 0, len(counts))
	for id, c := range counts {
		name := id
		if m, ok := body.ThreadMetadata[id]; ok && m.Name != "" {
			name = m.Name
		}
		threads = append(threads, ThreadInfo{ID: id, Name: name, SampleCount: c})
	}
	sort.Slice(threads, func(i, j int) bool {
		if threads[i].SampleCount != threads[j].SampleCount {
			return threads[i].SampleCount > threads[j].SampleCount
		}
		return threads[i].ID < threads[j].ID
	})

	if threadID == "" {
		if tx := pf.Txn(); tx != nil && tx.ActiveThreadID.String() != "" {
			threadID = tx.ActiveThreadID.String()
		} else if len(threads) > 0 {
			threadID = threads[0].ID
		}
	}

	root := &FlameNode{Name: "all", InApp: true}
	// child lookup keyed by parent then frame index (frames are deduplicated, so
	// a frame index is a stable identity within the profile).
	childIdx := map[*FlameNode]map[int]*FlameNode{}
	ensureChild := func(parent *FlameNode, fi int, fr sentry.ProfileFrame) *FlameNode {
		m := childIdx[parent]
		if m == nil {
			m = map[int]*FlameNode{}
			childIdx[parent] = m
		}
		if n, ok := m[fi]; ok {
			return n
		}
		n := &FlameNode{Name: frameLabel(fr), File: fr.Filename, Line: fr.Lineno, InApp: frameInApp(fr)}
		m[fi] = n
		parent.Children = append(parent.Children, n)
		return n
	}

	var sampleCount int64
	for _, s := range body.Samples {
		if s.ThreadID.String() != threadID {
			continue
		}
		if s.StackID < 0 || s.StackID >= len(body.Stacks) {
			continue
		}
		stack := body.Stacks[s.StackID]
		sampleCount++
		root.Value++
		cur := root
		for i := len(stack) - 1; i >= 0; i-- { // leaf→root stored; descend root→leaf
			fi := stack[i]
			if fi < 0 || fi >= len(body.Frames) {
				continue
			}
			cur = ensureChild(cur, fi, body.Frames[fi])
			cur.Value++
		}
		cur.Self++ // innermost frame of this sample (or root if the stack was empty)
	}

	sortFlame(root)
	return &Flamegraph{ThreadID: threadID, Threads: threads, Root: root, SampleCount: sampleCount}
}

// sortFlame orders each node's children by descending weight (then name) for a
// stable, heaviest-first layout.
func sortFlame(n *FlameNode) {
	sort.Slice(n.Children, func(i, j int) bool {
		if n.Children[i].Value != n.Children[j].Value {
			return n.Children[i].Value > n.Children[j].Value
		}
		return n.Children[i].Name < n.Children[j].Name
	})
	for _, c := range n.Children {
		sortFlame(c)
	}
}

// frameLabel is the display name for a frame: function, falling back to
// module/filename, then "<unknown>".
func frameLabel(fr sentry.ProfileFrame) string {
	if fr.Function != "" {
		return fr.Function
	}
	if fr.Module != "" {
		return fr.Module
	}
	if fr.Filename != "" {
		return fr.Filename
	}
	if fr.Package != "" {
		return fr.Package
	}
	return "<unknown>"
}

func frameInApp(fr sentry.ProfileFrame) bool {
	return fr.InApp != nil && *fr.InApp
}

// AggregateFlamegraph is a single icicle tree merging the samples of many
// profiles for one transaction name (Sentry's "aggregate" view). Unlike a
// per-profile flamegraph there is no thread picker: each profile contributes its
// transaction (active) thread, falling back to its busiest thread.
type AggregateFlamegraph struct {
	Transaction  string     `json:"transaction"`
	ProfileCount int        `json:"profile_count"` // profiles that contributed ≥1 sample
	SampleCount  int64      `json:"sample_count"`
	Truncated    bool       `json:"truncated"` // more profiles matched than were merged
	Root         *FlameNode `json:"root"`
}

// chooseThread picks the thread to represent a profile: the transaction's active
// thread if known, else the busiest thread (deterministic tie-break by id).
func chooseThread(pf *sentry.Profile) string {
	if tx := pf.Txn(); tx != nil && tx.ActiveThreadID.String() != "" {
		return tx.ActiveThreadID.String()
	}
	counts := map[string]int64{}
	for _, s := range pf.Profile.Samples {
		counts[s.ThreadID.String()]++
	}
	best, bestC := "", int64(-1)
	for id, c := range counts {
		if c > bestC || (c == bestC && (best == "" || id < best)) {
			best, bestC = id, c
		}
	}
	return best
}

// BuildAggregateFlamegraph merges each profile's representative-thread samples
// into one tree. Because frame indices differ per profile, children are keyed by
// a stable frame identity (label + file + line) so the same function collapses
// across profiles. Value/Self sum across all merged samples.
func BuildAggregateFlamegraph(txn string, profiles []*sentry.Profile, truncated bool) *AggregateFlamegraph {
	root := &FlameNode{Name: "all", InApp: true}
	// child lookup keyed by parent then frame-identity string.
	childKey := map[*FlameNode]map[string]*FlameNode{}
	ensureChild := func(parent *FlameNode, fr sentry.ProfileFrame) *FlameNode {
		key := frameLabel(fr) + "\x00" + fr.Filename + "\x00" + strconv.Itoa(fr.Lineno)
		m := childKey[parent]
		if m == nil {
			m = map[string]*FlameNode{}
			childKey[parent] = m
		}
		if n, ok := m[key]; ok {
			return n
		}
		n := &FlameNode{Name: frameLabel(fr), File: fr.Filename, Line: fr.Lineno, InApp: frameInApp(fr)}
		m[key] = n
		parent.Children = append(parent.Children, n)
		return n
	}

	var total int64
	merged := 0
	for _, pf := range profiles {
		if pf == nil {
			continue
		}
		body := pf.Profile
		threadID := chooseThread(pf)
		if threadID == "" {
			continue
		}
		contributed := false
		for _, s := range body.Samples {
			if s.ThreadID.String() != threadID {
				continue
			}
			if s.StackID < 0 || s.StackID >= len(body.Stacks) {
				continue
			}
			stack := body.Stacks[s.StackID]
			total++
			root.Value++
			contributed = true
			cur := root
			for i := len(stack) - 1; i >= 0; i-- { // leaf→root stored; descend root→leaf
				fi := stack[i]
				if fi < 0 || fi >= len(body.Frames) {
					continue
				}
				cur = ensureChild(cur, body.Frames[fi])
				cur.Value++
			}
			cur.Self++
		}
		if contributed {
			merged++
		}
	}

	sortFlame(root)
	return &AggregateFlamegraph{
		Transaction:  txn,
		ProfileCount: merged,
		SampleCount:  total,
		Truncated:    truncated,
		Root:         root,
	}
}
