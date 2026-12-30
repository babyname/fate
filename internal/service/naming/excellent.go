// Package naming provides the name generation service pipeline.
package naming

import (
	"container/heap"
	"math/rand"
	"sort"
	"sync"
)

const excellentTableCapacity = 10000
const maxShownNames = 100

// ExcellentEntry represents a named candidate in the excellent table.
type ExcellentEntry struct {
	Char1       string  `json:"char1"`
	Char2       string  `json:"char2"`
	Score       float64 `json:"score"`
	Grade       string  `json:"grade"`
	WuXing1     string  `json:"wu_xing1"`
	WuXing2     string  `json:"wu_xing2"`
	HasPoetry   bool    `json:"has_poetry"`
	WuGeScore   float64 `json:"wu_ge_score"`
	WenHuaScore float64 `json:"wen_hua_score"`
	YinYunScore float64 `json:"yin_yun_score"`
}

// entryBetter defines the deterministic ordering used for both final ranking
// and heap replacement. It never depends on traversal order or input order.
func entryBetter(a, b ExcellentEntry) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	if a.WuGeScore != b.WuGeScore {
		return a.WuGeScore > b.WuGeScore
	}
	if a.WenHuaScore != b.WenHuaScore {
		return a.WenHuaScore > b.WenHuaScore
	}
	if a.YinYunScore != b.YinYunScore {
		return a.YinYunScore > b.YinYunScore
	}
	if a.Char1 != b.Char1 {
		return a.Char1 < b.Char1
	}
	return a.Char2 < b.Char2
}

type excellentMinHeap []ExcellentEntry

func (h excellentMinHeap) Len() int           { return len(h) }
func (h excellentMinHeap) Less(i, j int) bool { return h[i].Score < h[j].Score }
func (h excellentMinHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *excellentMinHeap) Push(x any)        { *h = append(*h, x.(ExcellentEntry)) }
func (h *excellentMinHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// ExcellentTable is a thread-safe, heap-backed collection of top-scored name candidates.
type ExcellentTable struct {
	mu      sync.RWMutex
	h       excellentMinHeap
	entries []ExcellentEntry
	shown   map[string]bool
	seen    map[string]bool
	cap     int
}

// NewExcellentTable creates a new empty excellent table.
func NewExcellentTable() *ExcellentTable {
	return &ExcellentTable{
		h:     make(excellentMinHeap, 0, excellentTableCapacity),
		shown: make(map[string]bool),
		seen:  make(map[string]bool),
		cap:   excellentTableCapacity,
	}
}

// TryPush attempts to insert an entry into the table.
// Duplicate entries (same Char1+Char2) are silently ignored.
func (t *ExcellentTable) TryPush(entry ExcellentEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()

	key := entry.Char1 + entry.Char2
	if t.seen[key] {
		return
	}
	t.seen[key] = true

	if len(t.h) < t.cap {
		heap.Push(&t.h, entry)
		return
	}

	if entryBetter(entry, t.h[0]) {
		heap.Pop(&t.h)
		heap.Push(&t.h, entry)
	}
}

// Finalize locks the table, sorts entries by score descending, and frees heap memory.
func (t *ExcellentTable) Finalize() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.entries = make([]ExcellentEntry, len(t.h))
	copy(t.entries, t.h)
	sort.SliceStable(t.entries, func(i, j int) bool {
		return entryBetter(t.entries[i], t.entries[j])
	})
	t.h = nil
	t.seen = nil
}

// HeapLen returns the current number of entries in the heap (before finalization).
func (t *ExcellentTable) HeapLen() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.h)
}

// SortedPreview returns top N entries sorted by score descending.
// This is only valid before Finalize() and is slower than TopN() because it
// sorts the heap on each call. It is intended for streaming batch snapshots.
func (t *ExcellentTable) SortedPreview(n int) []ExcellentEntry {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if len(t.h) == 0 {
		return nil
	}

	// Copy all heap entries and sort descending.
	all := make([]ExcellentEntry, len(t.h))
	copy(all, t.h)
	sort.SliceStable(all, func(i, j int) bool {
		return entryBetter(all[i], all[j])
	})

	if n > len(all) {
		n = len(all)
	}
	return all[:n]
}

// TopN returns the top n entries by score.
func (t *ExcellentTable) TopN(n int) []ExcellentEntry {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if n > len(t.entries) {
		n = len(t.entries)
	}
	if n <= 0 {
		return nil
	}
	result := make([]ExcellentEntry, n)
	copy(result, t.entries[:n])
	return result
}

// Explore returns a randomized sample of unshown eligible entries.
func (t *ExcellentTable) Explore(count int, filter func(ExcellentEntry) bool) []ExcellentEntry {
	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.shown) >= maxShownNames {
		return nil
	}

	var eligible []int
	for i, e := range t.entries {
		key := e.Char1 + e.Char2
		if t.shown[key] {
			continue
		}
		if filter != nil && !filter(e) {
			continue
		}
		eligible = append(eligible, i)
	}

	rand.Shuffle(len(eligible), func(i, j int) {
		eligible[i], eligible[j] = eligible[j], eligible[i]
	})

	remaining := maxShownNames - len(t.shown)
	if count > remaining {
		count = remaining
	}
	if count > len(eligible) {
		count = len(eligible)
	}

	result := make([]ExcellentEntry, count)
	for i := 0; i < count; i++ {
		result[i] = t.entries[eligible[i]]
		t.shown[t.entries[eligible[i]].Char1+t.entries[eligible[i]].Char2] = true
	}
	return result
}

// MarkShown marks an entry as shown (for Explore tracking).
func (t *ExcellentTable) MarkShown(char1, char2 string) {
	t.mu.Lock()
	t.shown[char1+char2] = true
	t.mu.Unlock()
}

// AllEntries returns all finalized entries (before finalization this returns nil).
func (t *ExcellentTable) AllEntries() []ExcellentEntry {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.entries
}

// FilteredPage applies filter to entries after skipping the first `skip` ranked
// entries, and returns the requested page plus the total number of matches.
func (t *ExcellentTable) FilteredPage(skip, pageOffset, limit int, filter func(ExcellentEntry) bool) ([]ExcellentEntry, int) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	base := min(max(skip, 0), len(t.entries))
	matched := make([]ExcellentEntry, 0, len(t.entries)-base)
	for _, e := range t.entries[base:] {
		if filter == nil || filter(e) {
			matched = append(matched, e)
		}
	}
	total := len(matched)
	if pageOffset < 0 || pageOffset >= total || limit <= 0 {
		return nil, total
	}
	end := min(pageOffset+limit, total)
	return matched[pageOffset:end], total
}

// Len returns the total number of finalized entries.
func (t *ExcellentTable) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.entries)
}

// ShownCount returns the number of entries marked as shown.
func (t *ExcellentTable) ShownCount() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.shown)
}
