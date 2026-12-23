package capture

import (
	"image"
	"image/color"
	"slices"
	"sync"
)

const maxHistoryEntries = 10

// HistoryEntry is one in-memory screenshot selection history record. It is
// never persisted to disk.
type HistoryEntry struct {
	Frame       *image.NRGBA
	Rect        PixelRect
	DisplayID   uint32
	Bounds      LogicalRect
	ScaleFactor float64
}

// History is a bounded in-memory selection history queue (at most 10 entries)
// with cursor navigation. Evicted frames are dropped so their memory can be
// reclaimed by the GC.
type History struct {
	mu       sync.Mutex
	max      int
	entries  []*HistoryEntry
	cursor   int
	disabled bool
	budget   int
	shelf    []*image.NRGBA // explicit, finished images; never used by Older/Newer
	colors   []color.NRGBA  // confirmed annotation colors, newest first
}

func (h *History) recentColors() []color.NRGBA {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.colors)
}

func (h *History) rememberColor(c color.NRGBA) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c.A = 255 // Opacity is a separate tool setting.
	if i := slices.Index(h.colors, c); i >= 0 {
		h.colors = slices.Delete(h.colors, i, i+1)
	}
	h.colors = slices.Insert(h.colors, 0, c)
	h.colors = h.colors[:min(5, len(h.colors))]
}

// NewHistory creates a bounded history queue. max values <= 0 default to 10 and
// values above 10 are capped at 10.
func NewHistory(max int) *History {
	if max <= 0 || max > maxHistoryEntries {
		max = maxHistoryEntries
	}
	return &History{max: max, budget: 128 << 20}
}

// Configure sets a shared pixel budget. Explicit shelf items take priority
// over automatic raw frames. Disabling history only clears the latter.
func (h *History) Configure(enabled bool, budget int) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.disabled, h.budget = !enabled, max(0, budget)
	for h.availableLocked() < 0 {
		h.shelf = slices.Delete(h.shelf, 0, 1)
	}
	h.trimLocked()
}

func (h *History) availableLocked() int {
	n := h.budget
	for _, img := range h.shelf {
		n -= cap(img.Pix)
	}
	return n
}

func (h *History) trimLocked() {
	left := h.availableLocked()
	for i := len(h.entries) - 1; i >= 0; i-- {
		left -= cap(h.entries[i].Frame.Pix)
		if h.disabled || left < 0 || len(h.entries)-i > h.max {
			h.entries = slices.Delete(h.entries, 0, i+1)
			h.cursor = len(h.entries)
			break
		}
	}
}

// Forget also removes any other selections backed by this raw frame.
func (h *History) Forget(frame *image.NRGBA) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = slices.DeleteFunc(h.entries, func(e *HistoryEntry) bool { return e.Frame == frame })
	h.cursor = len(h.entries)
}

// Store accepts only immutable rendered images. Never silently evict a
// manually saved item to make room for another.
func (h *History) Store(img *image.NRGBA) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if slices.Contains(h.shelf, img) {
		return true
	}
	if img == nil || img.Rect.Empty() || len(h.shelf) >= maxHistoryEntries || cap(img.Pix) > h.availableLocked() {
		return false
	}
	h.shelf = append(h.shelf, img)
	h.trimLocked()
	return true
}

func (h *History) ShelfSpace() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.shelf) >= maxHistoryEntries {
		return 0
	}
	return h.availableLocked()
}

func (h *History) Shelf() []*image.NRGBA {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.shelf)
}

func (h *History) RemoveStored(img *image.NRGBA) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if i := slices.Index(h.shelf, img); i >= 0 {
		h.shelf = slices.Delete(h.shelf, i, i+1)
	}
}

// Max returns the configured bound.
func (h *History) Max() int {
	if h == nil {
		return 0
	}
	return h.max
}

// Push appends a new entry, truncating any forward history after the cursor.
// Oldest entries beyond the bound are evicted and their frame references are
// cleared.
func (h *History) Push(entry HistoryEntry) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.disabled || entry.Frame == nil || cap(entry.Frame.Pix) > h.availableLocked() {
		return
	}
	if h.cursor < len(h.entries) {
		h.entries = slices.Delete(h.entries, h.cursor+1, len(h.entries))
	}
	h.entries = append(h.entries, &entry)
	h.trimLocked()
	h.cursor = len(h.entries)
}

// Older moves the cursor back one entry and returns it. The first call after
// pushing returns the most recent entry.
func (h *History) Older() (HistoryEntry, bool) {
	if h == nil {
		return HistoryEntry{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.entries) == 0 || h.cursor == 0 {
		return HistoryEntry{}, false
	}
	if h.cursor > len(h.entries) {
		h.cursor = len(h.entries)
	}
	h.cursor--
	return copyHistoryEntry(h.entries[h.cursor]), true
}

// Newer moves the cursor forward one entry and returns it.
func (h *History) Newer() (HistoryEntry, bool) {
	if h == nil {
		return HistoryEntry{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.entries) == 0 || h.cursor+1 >= len(h.entries) {
		return HistoryEntry{}, false
	}
	h.cursor++
	return copyHistoryEntry(h.entries[h.cursor]), true
}

// ResetCursor places the cursor after the newest entry so the next Older call
// returns the latest history item.
func (h *History) ResetCursor() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.cursor = len(h.entries)
	h.mu.Unlock()
}

// Len returns the number of entries currently retained.
func (h *History) Len() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.entries)
}

// Entries returns copies of all retained entries in chronological order.
func (h *History) Entries() []HistoryEntry {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]HistoryEntry, len(h.entries))
	for i, e := range h.entries {
		out[i] = copyHistoryEntry(e)
	}
	return out
}

// Clear releases all retained frames.
func (h *History) Clear() {
	if h == nil {
		return
	}
	h.mu.Lock()
	for _, e := range h.entries {
		if e != nil {
			e.Frame = nil
		}
	}
	h.entries = nil
	h.cursor = 0
	h.mu.Unlock()
}

func copyHistoryEntry(e *HistoryEntry) HistoryEntry {
	if e == nil {
		return HistoryEntry{}
	}
	return *e
}
