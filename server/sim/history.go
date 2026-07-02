package sim

// History is a fixed-capacity ring buffer of past world states keyed by tick. It
// is used for lag compensation: when validating an action a client took some
// ticks ago, the server rewinds to how the world looked at that tick.
type History struct {
	buf  []*World
	cap  int
	head int // index of the most recently written entry
	n    int // number of valid entries
}

// NewHistory creates a history buffer holding up to capacity past worlds.
func NewHistory(capacity int) *History {
	if capacity < 1 {
		capacity = 1
	}
	return &History{buf: make([]*World, capacity), cap: capacity}
}

// Push records a snapshot of the world's current state.
func (h *History) Push(w *World) {
	snap := w.Clone()
	h.head = (h.head + 1) % h.cap
	h.buf[h.head] = snap
	if h.n < h.cap {
		h.n++
	}
}

// At returns the recorded world for the given tick, or nil if it is outside the
// retained window.
func (h *History) At(tick uint64) *World {
	for i := 0; i < h.n; i++ {
		idx := (h.head - i + h.cap) % h.cap
		if h.buf[idx] != nil && h.buf[idx].Tick == tick {
			return h.buf[idx]
		}
	}
	return nil
}

// Newest returns the most recently pushed world, or nil.
func (h *History) Newest() *World {
	if h.n == 0 {
		return nil
	}
	return h.buf[h.head]
}

// Oldest returns the oldest retained world, or nil.
func (h *History) Oldest() *World {
	if h.n == 0 {
		return nil
	}
	idx := (h.head - (h.n - 1) + h.cap) % h.cap
	return h.buf[idx]
}
