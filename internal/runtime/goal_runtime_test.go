package runtime

import (
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestGoalBroadcastRequestsAreCoalesced(t *testing.T) {
	updates := make(chan struct{}, 4)
	service := newAuthorizedTestService(t, func(topic string, _ interface{}) {
		if topic == "goals.updated" {
			updates <- struct{}{}
		}
	}, nil)

	service.requestGoalBroadcast()
	time.Sleep(goalBroadcastDebounce / 5)
	for index := 0; index < 100; index++ {
		service.requestGoalBroadcast()
	}

	select {
	case <-updates:
	case <-time.After(time.Second):
		t.Fatal("coalesced Goal broadcast was not emitted")
	}
	select {
	case <-updates:
		t.Fatal("a burst of Goal changes emitted more than one frontend broadcast")
	case <-time.After(2 * goalBroadcastDebounce):
	}
}

func TestRankedOverlayWidgetEntriesSelectsTopEntries(t *testing.T) {
	ranking := make(map[string]domain.OverlayWidgetEntry, 100)
	for index := 1; index <= 100; index++ {
		username := "viewer-" + leftPadNumber(index, 3)
		ranking[username] = domain.OverlayWidgetEntry{Username: username, Value: int64(index)}
	}

	entries := rankedOverlayWidgetEntries(ranking, 20)
	if len(entries) != 20 {
		t.Fatalf("top ranking length=%d, want 20", len(entries))
	}
	for index, entry := range entries {
		want := int64(100 - index)
		if entry.Value != want {
			t.Fatalf("entry %d value=%d, want %d", index, entry.Value, want)
		}
	}
	if len(ranking) != 100 {
		t.Fatalf("ranking source was mutated: len=%d", len(ranking))
	}
}

func TestRankedOverlayWidgetEntriesUsesUsernameForStableTies(t *testing.T) {
	ranking := map[string]domain.OverlayWidgetEntry{
		"zeta":  {Username: "Zeta", Value: 10},
		"alpha": {Username: "Alpha", Value: 10},
		"beta":  {Username: "Beta", Value: 10},
	}

	entries := rankedOverlayWidgetEntries(ranking, 2)
	if len(entries) != 2 || entries[0].Username != "Alpha" || entries[1].Username != "Beta" {
		t.Fatalf("tie order=%+v, want Alpha then Beta", entries)
	}
}

func TestWidgetRuntimeUpdatesRankingIncrementally(t *testing.T) {
	widgets := newWidgetRuntime()
	widgets.stateMu.Lock()
	for index := 1; index <= 100; index++ {
		username := "viewer-" + leftPadNumber(index, 3)
		widgets.updateRanking(domain.WidgetTopLiker, "id:"+username, "username:"+username, domain.OverlayWidgetEntry{
			UserID: username, Username: username, Value: int64(index),
		}, 20)
	}
	entries := append([]domain.OverlayWidgetEntry(nil), widgets.entries[domain.WidgetTopLiker]...)
	widgets.stateMu.Unlock()

	if len(entries) != 20 {
		t.Fatalf("incremental top ranking length=%d, want 20", len(entries))
	}
	for index, entry := range entries {
		want := int64(100 - index)
		if entry.Value != want {
			t.Fatalf("entry %d value=%d, want %d", index, entry.Value, want)
		}
	}
}

func BenchmarkRankedOverlayWidgetEntriesTop20Of10000(b *testing.B) {
	ranking := make(map[string]domain.OverlayWidgetEntry, 10_000)
	for index := 1; index <= 10_000; index++ {
		username := "viewer-" + leftPadNumber(index, 5)
		ranking[username] = domain.OverlayWidgetEntry{Username: username, Value: int64(index)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if entries := rankedOverlayWidgetEntries(ranking, 20); len(entries) != 20 {
			b.Fatalf("top ranking length=%d, want 20", len(entries))
		}
	}
}

func BenchmarkWidgetRuntimeIncrementalTop20Of10000(b *testing.B) {
	widgets := newWidgetRuntime()
	ranking := widgets.rankings[domain.WidgetTopLiker]
	for index := 1; index <= 10_000; index++ {
		username := "viewer-" + leftPadNumber(index, 5)
		ranking["id:"+username] = domain.OverlayWidgetEntry{UserID: username, Username: username, Value: int64(index)}
	}
	candidates := rankedOverlayWidgetCandidates(ranking, 20)
	for _, candidate := range candidates {
		widgets.topKeys[domain.WidgetTopLiker] = append(widgets.topKeys[domain.WidgetTopLiker], candidate.key)
		widgets.entries[domain.WidgetTopLiker] = append(widgets.entries[domain.WidgetTopLiker], candidate.entry)
	}
	entry := ranking["id:viewer-10000"]
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		entry.Value++
		widgets.updateRanking(domain.WidgetTopLiker, "id:viewer-10000", "username:viewer-10000", entry, 20)
	}
}

func leftPadNumber(value, width int) string {
	result := ""
	for value > 0 {
		result = string(rune('0'+value%10)) + result
		value /= 10
	}
	for len(result) < width {
		result = "0" + result
	}
	return result
}
