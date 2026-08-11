package runtime

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestActionExecutionHistoryReconcilesLifecycleAndEffects(t *testing.T) {
	history := newActionExecutionHistory(2)
	started := time.Date(2026, 8, 10, 1, 2, 3, 0, time.UTC)
	execution := domain.ActionExecutionItem{
		JobID: "job-1", ActionID: "action-1", ActionName: "Welcome", Status: domain.ActionExecutionQueued,
		EffectTypes: []domain.EffectType{domain.EffectAudio, domain.EffectAudio}, CreatedAt: started, UpdatedAt: started,
	}
	history.RecordEffect(domain.ActionEffectExecutionItem{JobID: execution.JobID, EffectIndex: 0, Status: domain.ActionExecutionRunning, UpdatedAt: started})
	history.RecordExecution(execution)

	running := execution
	running.Status = domain.ActionExecutionRunning
	running.UpdatedAt = started.Add(time.Second)
	history.RecordExecution(running)
	history.RecordEffect(domain.ActionEffectExecutionItem{
		JobID: execution.JobID, EffectIndex: 0, Effect: domain.EffectAudio, Label: "Play Audio",
		Status: domain.ActionExecutionRunning, Detail: "Effect is running", UpdatedAt: started.Add(2 * time.Second),
	})
	history.RecordEffect(domain.ActionEffectExecutionItem{
		JobID: execution.JobID, EffectIndex: 0, Effect: domain.EffectAudio, Label: "Play Audio",
		Status: domain.ActionExecutionSuccess, Detail: "Playback started", UpdatedAt: started.Add(3 * time.Second),
	})
	history.RecordEffect(domain.ActionEffectExecutionItem{
		JobID: execution.JobID, EffectIndex: 1, Effect: domain.EffectAudio, Label: "Play Audio",
		Status: domain.ActionExecutionFailed, Detail: "Playback failed", UpdatedAt: started.Add(3 * time.Second),
	})

	stale := execution
	stale.UpdatedAt = started.Add(4 * time.Second)
	history.RecordExecution(stale)
	history.RecordEffect(domain.ActionEffectExecutionItem{
		JobID: execution.JobID, EffectIndex: 0, Effect: domain.EffectAudio,
		Status: domain.ActionExecutionRunning, Detail: "stale", UpdatedAt: started.Add(4 * time.Second),
	})

	records := history.List()
	if len(records) != 1 {
		t.Fatalf("records=%d, want 1", len(records))
	}
	if records[0].Execution.Status != domain.ActionExecutionRunning {
		t.Fatalf("execution status=%q, want running", records[0].Execution.Status)
	}
	if len(records[0].Effects) != 2 || records[0].Effects[0].Status != domain.ActionExecutionSuccess || records[0].Effects[1].Status != domain.ActionExecutionFailed {
		t.Fatalf("effects=%+v, want repeated audio effects preserved by index", records[0].Effects)
	}

	records[0].Execution.EffectTypes[0] = domain.EffectVideo
	if got := history.List()[0].Execution.EffectTypes[0]; got != domain.EffectAudio {
		t.Fatalf("snapshot mutation changed history effect type to %q", got)
	}
}

func TestActionExecutionHistoryBoundsAndClearsRecords(t *testing.T) {
	history := newActionExecutionHistory(2)
	started := time.Date(2026, 8, 10, 1, 2, 3, 0, time.UTC)
	for index := 1; index <= 3; index++ {
		history.RecordExecution(domain.ActionExecutionItem{
			JobID: fmt.Sprintf("job-%d", index), Status: domain.ActionExecutionSuccess,
			UpdatedAt: started.Add(time.Duration(index) * time.Second),
		})
	}
	records := history.List()
	if len(records) != 2 || records[0].Execution.JobID != "job-3" || records[1].Execution.JobID != "job-2" {
		t.Fatalf("bounded records=%+v, want job-3 then job-2", records)
	}
	history.Clear()
	if records := history.List(); len(records) != 0 {
		t.Fatalf("records after clear=%d, want 0", len(records))
	}
}

func TestActionExecutionHistoryDoesNotPruneActiveExecutions(t *testing.T) {
	history := newActionExecutionHistory(1)
	started := time.Date(2026, 8, 10, 1, 2, 3, 0, time.UTC)
	for index := 1; index <= 3; index++ {
		history.RecordExecution(domain.ActionExecutionItem{
			JobID: fmt.Sprintf("active-%d", index), Status: domain.ActionExecutionRunning,
			UpdatedAt: started.Add(time.Duration(index) * time.Second),
		})
	}
	for index := 1; index <= 2; index++ {
		history.RecordExecution(domain.ActionExecutionItem{
			JobID: fmt.Sprintf("complete-%d", index), Status: domain.ActionExecutionSuccess,
			UpdatedAt: started.Add(time.Duration(10+index) * time.Second),
		})
	}
	records := history.List()
	if len(records) != 4 {
		t.Fatalf("records=%d, want 3 active plus 1 recent terminal", len(records))
	}
	wanted := map[string]bool{"active-1": false, "active-2": false, "active-3": false, "complete-2": false}
	for _, record := range records {
		if _, exists := wanted[record.Execution.JobID]; exists {
			wanted[record.Execution.JobID] = true
		}
	}
	for jobID, found := range wanted {
		if !found {
			t.Errorf("record %q was pruned", jobID)
		}
	}
}

func TestActionExecutionHistoryRejectsLateUpdatesAfterClear(t *testing.T) {
	history := newActionExecutionHistory(10)
	now := time.Now().UTC()
	history.RecordExecution(domain.ActionExecutionItem{JobID: "old-job", Status: domain.ActionExecutionRunning, EffectTypes: []domain.EffectType{domain.EffectAudio}, UpdatedAt: now})
	history.Clear()
	history.RecordEffect(domain.ActionEffectExecutionItem{JobID: "old-job", EffectIndex: 0, Effect: domain.EffectAudio, Status: domain.ActionExecutionSuccess, UpdatedAt: now.Add(time.Second)})
	history.RecordExecution(domain.ActionExecutionItem{JobID: "old-job", Status: domain.ActionExecutionCancelled, UpdatedAt: now.Add(2 * time.Second)})
	history.RecordExecution(domain.ActionExecutionItem{JobID: "new-job", Status: domain.ActionExecutionQueued, UpdatedAt: now.Add(3 * time.Second)})

	records := history.List()
	if len(records) != 1 || records[0].Execution.JobID != "new-job" {
		t.Fatalf("records after clear=%+v, want only new-job", records)
	}
}

func TestActionExecutionHistoryRedactsSnapshotDetails(t *testing.T) {
	history := newActionExecutionHistory(10)
	now := time.Now().UTC()
	history.RecordExecution(domain.ActionExecutionItem{
		JobID: "job-secret", Status: domain.ActionExecutionRunning,
		Detail: `Post "https://private.example/action?access_token=top-secret": dial tcp`, UpdatedAt: now,
	})
	records := history.List()
	if len(records) != 1 {
		t.Fatalf("records=%d, want 1", len(records))
	}
	if detail := records[0].Execution.Detail; strings.Contains(detail, "private.example") || strings.Contains(detail, "top-secret") {
		t.Fatalf("snapshot detail was not redacted: %q", detail)
	}
}

func TestServiceDoesNotEmitLateExecutionUpdatesAfterHistoryClear(t *testing.T) {
	topics := make([]string, 0, 2)
	service := &Service{
		executionHistory: newActionExecutionHistory(10),
		emit: func(topic string, _ interface{}) {
			topics = append(topics, topic)
		},
	}
	now := time.Now().UTC()
	service.publishActionExecution(domain.ActionExecutionItem{
		JobID: "old-job", Status: domain.ActionExecutionRunning,
		EffectTypes: []domain.EffectType{domain.EffectAudio}, UpdatedAt: now,
	})
	service.resetActionExecutionHistory()
	service.publishActionEffect(domain.ExecutionJob{ID: "old-job"}, 0, domain.EffectAudio, domain.ActionExecutionSuccess, "late effect")
	service.publishActionExecution(domain.ActionExecutionItem{JobID: "old-job", Status: domain.ActionExecutionCancelled, UpdatedAt: now.Add(time.Second)})
	service.publishActionExecution(domain.ActionExecutionItem{JobID: "new-job", Status: domain.ActionExecutionQueued, UpdatedAt: now.Add(2 * time.Second)})

	if len(topics) != 2 || topics[0] != "action.execution" || topics[1] != "action.execution" {
		t.Fatalf("emitted topics=%v, want only old running and new queued parent events", topics)
	}
	records := service.ActionExecutionRecords()
	if len(records) != 1 || records[0].Execution.JobID != "new-job" {
		t.Fatalf("snapshot records=%+v, want only new-job", records)
	}
}

func TestExecutionHistoryResetSerializesWithInFlightEmit(t *testing.T) {
	emitStarted := make(chan struct{})
	releaseEmit := make(chan struct{})
	service := &Service{
		executionHistory: newActionExecutionHistory(10),
		emit: func(string, interface{}) {
			close(emitStarted)
			<-releaseEmit
		},
	}
	publishDone := make(chan struct{})
	go func() {
		defer close(publishDone)
		service.publishActionExecution(domain.ActionExecutionItem{JobID: "old-job", Status: domain.ActionExecutionRunning, UpdatedAt: time.Now().UTC()})
	}()
	<-emitStarted

	resetDone := make(chan struct{})
	go func() {
		defer close(resetDone)
		service.resetActionExecutionHistory()
	}()
	select {
	case <-resetDone:
		t.Fatal("history reset completed between record and emit")
	case <-time.After(25 * time.Millisecond):
	}
	close(releaseEmit)
	<-publishDone
	<-resetDone
	if records := service.ActionExecutionRecords(); len(records) != 0 {
		t.Fatalf("history retained %d record(s) after serialized reset", len(records))
	}
}

func TestActionExecutionHistorySupportsConcurrentWritersAndSnapshots(t *testing.T) {
	history := newActionExecutionHistory(25)
	var workers sync.WaitGroup
	for index := 0; index < 100; index++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			jobID := fmt.Sprintf("job-%03d", index)
			now := time.Now().UTC()
			running := domain.ActionExecutionItem{JobID: jobID, Status: domain.ActionExecutionRunning, EffectTypes: []domain.EffectType{domain.EffectGoal}, UpdatedAt: now}
			history.RecordExecution(running)
			history.RecordEffect(domain.ActionEffectExecutionItem{JobID: jobID, EffectIndex: 0, Effect: domain.EffectGoal, Status: domain.ActionExecutionSuccess, UpdatedAt: now.Add(time.Millisecond)})
			running.Status = domain.ActionExecutionSuccess
			running.UpdatedAt = now.Add(2 * time.Millisecond)
			history.RecordExecution(running)
			_ = history.List()
		}(index)
	}
	workers.Wait()
	if records := history.List(); len(records) != 25 {
		t.Fatalf("records=%d, want bounded limit 25", len(records))
	}
}
