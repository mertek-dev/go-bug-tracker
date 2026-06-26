package monitors

import (
	"encoding/json"
	"sync"
)

// Hub is a tiny in-process pub/sub for monitor status changes, fanned out to
// per-project SSE subscribers. The scheduler publishes; the HTTP layer streams.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan []byte]struct{} // projectID → subscriber channels
}

func NewHub() *Hub {
	return &Hub{subs: map[string]map[chan []byte]struct{}{}}
}

// Subscribe registers a subscriber for a project. Returns the channel to read
// and a cancel func that unsubscribes + closes the channel.
func (h *Hub) Subscribe(projectID string) (<-chan []byte, func()) {
	ch := make(chan []byte, 16)
	h.mu.Lock()
	if h.subs[projectID] == nil {
		h.subs[projectID] = map[chan []byte]struct{}{}
	}
	h.subs[projectID][ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			if m := h.subs[projectID]; m != nil {
				delete(m, ch)
				if len(m) == 0 {
					delete(h.subs, projectID)
				}
			}
			h.mu.Unlock()
			close(ch)
		})
	}
	return ch, cancel
}

// Publish fans a JSON-encoded event out to a project's subscribers. Slow
// subscribers are skipped (non-blocking) rather than stalling the scheduler.
func (h *Hub) Publish(projectID string, v any) {
	if h == nil {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[projectID] {
		select {
		case ch <- b:
		default:
		}
	}
}
