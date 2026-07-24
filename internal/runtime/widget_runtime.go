package runtime

import (
	"container/heap"
	"sort"
	"strings"
	"sync"

	"LiveFlowStudio/internal/domain"
)

type widgetRuntime struct {
	activeMu sync.RWMutex
	active   map[domain.OverlayWidgetKind]bool
	stateMu  sync.RWMutex
	entries  map[domain.OverlayWidgetKind][]domain.OverlayWidgetEntry
	rankings map[domain.OverlayWidgetKind]map[string]domain.OverlayWidgetEntry
	topKeys  map[domain.OverlayWidgetKind][]string
}

func newWidgetRuntime() *widgetRuntime {
	return &widgetRuntime{
		active:  make(map[domain.OverlayWidgetKind]bool),
		entries: make(map[domain.OverlayWidgetKind][]domain.OverlayWidgetEntry),
		rankings: map[domain.OverlayWidgetKind]map[string]domain.OverlayWidgetEntry{
			domain.WidgetTopGifter: {},
			domain.WidgetTopLiker:  {},
		},
		topKeys: make(map[domain.OverlayWidgetKind][]string),
	}
}

type overlayRankingCandidate struct {
	key   string
	entry domain.OverlayWidgetEntry
}

type overlayRankingHeap []overlayRankingCandidate

func (h overlayRankingHeap) Len() int { return len(h) }

func (h overlayRankingHeap) Less(left, right int) bool {
	if h[left].entry.Value == h[right].entry.Value {
		return strings.ToLower(h[left].entry.Username) > strings.ToLower(h[right].entry.Username)
	}
	return h[left].entry.Value < h[right].entry.Value
}

func (h overlayRankingHeap) Swap(left, right int) { h[left], h[right] = h[right], h[left] }

func (h *overlayRankingHeap) Push(value interface{}) {
	*h = append(*h, value.(overlayRankingCandidate))
}

func (h *overlayRankingHeap) Pop() interface{} {
	old := *h
	last := len(old) - 1
	value := old[last]
	*h = old[:last]
	return value
}

func overlayRankingEntryBetter(left, right domain.OverlayWidgetEntry) bool {
	if left.Value == right.Value {
		return strings.ToLower(left.Username) < strings.ToLower(right.Username)
	}
	return left.Value > right.Value
}

type rankedOverlayEntries struct {
	keys    []string
	entries []domain.OverlayWidgetEntry
}

func (r rankedOverlayEntries) Len() int { return len(r.entries) }

func (r rankedOverlayEntries) Less(left, right int) bool {
	return overlayRankingEntryBetter(r.entries[left], r.entries[right])
}

func (r rankedOverlayEntries) Swap(left, right int) {
	r.keys[left], r.keys[right] = r.keys[right], r.keys[left]
	r.entries[left], r.entries[right] = r.entries[right], r.entries[left]
}

func rankedOverlayWidgetCandidates(ranking map[string]domain.OverlayWidgetEntry, limit int) []overlayRankingCandidate {
	if limit <= 0 || len(ranking) == 0 {
		return nil
	}
	top := make(overlayRankingHeap, 0, min(limit, len(ranking)))
	heap.Init(&top)
	for key, entry := range ranking {
		candidate := overlayRankingCandidate{key: key, entry: entry}
		if top.Len() < limit {
			heap.Push(&top, candidate)
			continue
		}
		if overlayRankingEntryBetter(entry, top[0].entry) {
			heap.Pop(&top)
			heap.Push(&top, candidate)
		}
	}
	candidates := append([]overlayRankingCandidate(nil), top...)
	sort.Slice(candidates, func(left, right int) bool {
		return overlayRankingEntryBetter(candidates[left].entry, candidates[right].entry)
	})
	return candidates
}

func rankedOverlayWidgetEntries(ranking map[string]domain.OverlayWidgetEntry, limit int) []domain.OverlayWidgetEntry {
	candidates := rankedOverlayWidgetCandidates(ranking, limit)
	entries := make([]domain.OverlayWidgetEntry, len(candidates))
	for index := range candidates {
		entries[index] = candidates[index].entry
	}
	return entries
}

// updateRanking applies a monotonic viewer total in O(limit log limit) time.
// The caller must hold stateMu.
func (w *widgetRuntime) updateRanking(kind domain.OverlayWidgetKind, key, legacyKey string, entry domain.OverlayWidgetEntry, limit int) []domain.OverlayWidgetEntry {
	ranking := w.rankings[kind]
	if ranking == nil {
		ranking = make(map[string]domain.OverlayWidgetEntry)
		w.rankings[kind] = ranking
	}
	ranking[key] = entry
	if key != legacyKey {
		delete(ranking, legacyKey)
	}

	keys := w.topKeys[kind]
	entries := w.entries[kind]
	found := -1
	for index, topKey := range keys {
		if topKey == key || topKey == legacyKey {
			found = index
			break
		}
	}
	if found >= 0 {
		keys[found] = key
		entries[found] = entry
	} else if len(entries) < limit {
		keys = append(keys, key)
		entries = append(entries, entry)
	} else if limit > 0 && overlayRankingEntryBetter(entry, entries[len(entries)-1]) {
		keys[len(keys)-1] = key
		entries[len(entries)-1] = entry
	}

	sort.Sort(rankedOverlayEntries{keys: keys, entries: entries})
	w.topKeys[kind] = keys
	w.entries[kind] = entries
	return entries
}
