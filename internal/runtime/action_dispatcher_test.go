package runtime

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestActionDispatcherKeepsTargetOrderWithoutBlockingOtherTargets(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan string, 3)
	releaseFirst := make(chan struct{})
	var mu sync.Mutex
	order := make([]string, 0, 3)
	dispatcher := newActionDispatcher(ctx, 8, 3, func(_ context.Context, job domain.ExecutionJob) error {
		started <- job.ID
		if job.ID == "first" {
			<-releaseFirst
		}
		mu.Lock()
		order = append(order, job.ID)
		mu.Unlock()
		return nil
	}, func(job domain.ExecutionJob) []string {
		return []string{job.Context["target"]}
	}, nil, nil)
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), time.Second)
		defer closeCancel()
		_ = dispatcher.Close(closeCtx)
	}()

	if err := dispatcher.Dispatch(ctx, domain.ExecutionJob{ID: "first", Context: map[string]string{"target": "minecraft"}}); err != nil {
		t.Fatal(err)
	}
	if got := waitDispatchStart(t, started); got != "first" {
		t.Fatalf("first started job=%q", got)
	}
	for _, job := range []domain.ExecutionJob{
		{ID: "second", Context: map[string]string{"target": "minecraft"}},
		{ID: "other", Context: map[string]string{"target": "overlay:1"}},
	} {
		if err := dispatcher.Dispatch(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	if got := waitDispatchStart(t, started); got != "other" {
		t.Fatalf("unrelated target did not bypass blocked target: got %q", got)
	}
	select {
	case got := <-started:
		t.Fatalf("same target started before predecessor completed: %s", got)
	case <-time.After(30 * time.Millisecond):
	}
	close(releaseFirst)
	if got := waitDispatchStart(t, started); got != "second" {
		t.Fatalf("second same-target job=%q", got)
	}
	waitForDispatchCondition(t, time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(order) == 3
	})
}

func TestDefaultActionDispatcherStartsEveryAcceptedActionConcurrently(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const limit = 16
	started := make(chan string, limit)
	release := make(chan struct{})
	dispatcher := newActionDispatcher(ctx, limit, 0, func(_ context.Context, job domain.ExecutionJob) error {
		started <- job.ID
		<-release
		return nil
	}, nil, nil, nil)

	for index := 0; index < limit; index++ {
		if err := dispatcher.Dispatch(ctx, domain.ExecutionJob{ID: fmt.Sprintf("job-%d", index)}); err != nil {
			t.Fatal(err)
		}
	}
	for index := 0; index < limit; index++ {
		_ = waitDispatchStart(t, started)
	}

	close(release)
	closeCtx, closeCancel := context.WithTimeout(context.Background(), time.Second)
	defer closeCancel()
	if err := dispatcher.Close(closeCtx); err != nil {
		t.Fatal(err)
	}
}

func TestActionExecutionTargetsOnlySerializeKeystrokeActions(t *testing.T) {
	service := &Service{}
	parallelEffects := []domain.EffectType{
		domain.EffectAnimation,
		domain.EffectAudio,
		domain.EffectMinecraft,
		domain.EffectGoal,
	}
	if targets := service.actionExecutionTargets(domain.ExecutionJob{ID: "parallel", Effects: parallelEffects}); len(targets) != 0 {
		t.Fatalf("parallel Action targets=%v, want no shared target", targets)
	}
	if targets := service.actionExecutionTargets(domain.ExecutionJob{
		ID:      "keyboard",
		Effects: []domain.EffectType{domain.EffectAudio, domain.EffectKeystroke, domain.EffectMinecraft},
	}); !reflect.DeepEqual(targets, []string{"keystroke"}) {
		t.Fatalf("keystroke Action targets=%v, want one global keystroke target", targets)
	}
}

func TestActionDispatcherQueueIsBounded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	dispatcher := newActionDispatcher(ctx, 1, 1, func(context.Context, domain.ExecutionJob) error {
		started <- struct{}{}
		<-release
		return nil
	}, nil, nil, nil)
	if err := dispatcher.Dispatch(ctx, domain.ExecutionJob{ID: "first"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first job did not start")
	}
	if err := dispatcher.Dispatch(ctx, domain.ExecutionJob{ID: "overflow"}); err == nil {
		t.Fatal("queue accepted more jobs than its configured limit")
	}
	close(release)
	closeCtx, closeCancel := context.WithTimeout(context.Background(), time.Second)
	defer closeCancel()
	if err := dispatcher.Close(closeCtx); err != nil {
		t.Fatal(err)
	}
}

func TestActionDispatcherResetDropsPreviousSessionWork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan string, 3)
	dispatcher := newActionDispatcher(ctx, 4, 1, func(jobCtx context.Context, job domain.ExecutionJob) error {
		started <- job.ID
		if job.ID == "old-active" {
			<-jobCtx.Done()
			return jobCtx.Err()
		}
		return nil
	}, func(domain.ExecutionJob) []string { return []string{"minecraft"} }, nil, nil)
	if err := dispatcher.Dispatch(ctx, domain.ExecutionJob{ID: "old-active"}); err != nil {
		t.Fatal(err)
	}
	if got := waitDispatchStart(t, started); got != "old-active" {
		t.Fatalf("started=%q", got)
	}
	if err := dispatcher.Dispatch(ctx, domain.ExecutionJob{ID: "old-pending"}); err != nil {
		t.Fatal(err)
	}
	dispatcher.Reset()
	if err := dispatcher.Dispatch(ctx, domain.ExecutionJob{ID: "new-room"}); err != nil {
		t.Fatal(err)
	}
	if got := waitDispatchStart(t, started); got != "new-room" {
		t.Fatalf("previous session work was not dropped; started=%q", got)
	}
	select {
	case got := <-started:
		t.Fatalf("unexpected old queued job executed: %q", got)
	case <-time.After(30 * time.Millisecond):
	}
	closeCtx, closeCancel := context.WithTimeout(context.Background(), time.Second)
	defer closeCancel()
	if err := dispatcher.Close(closeCtx); err != nil {
		t.Fatal(err)
	}
}

func TestActionDispatcherReportsExecutionLifecycle(t *testing.T) {
	for _, test := range []struct {
		name       string
		executeErr error
		final      domain.ActionExecutionStatus
	}{
		{name: "success", final: domain.ActionExecutionSuccess},
		{name: "failed", executeErr: errors.New("command failed"), final: domain.ActionExecutionFailed},
		{name: "cancelled", executeErr: context.Canceled, final: domain.ActionExecutionCancelled},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			updates := make(chan domain.ActionExecutionItem, 3)
			dispatcher := newActionDispatcher(ctx, 4, 1, func(context.Context, domain.ExecutionJob) error {
				return test.executeErr
			}, nil, func(item domain.ActionExecutionItem) {
				updates <- item
			}, nil)

			job := domain.ExecutionJob{ID: "job-1", ActionID: "action-1", Name: "Spawn zombie", Effects: []domain.EffectType{domain.EffectMinecraft}}
			if err := dispatcher.Dispatch(ctx, job); err != nil {
				t.Fatal(err)
			}

			for _, want := range []domain.ActionExecutionStatus{domain.ActionExecutionQueued, domain.ActionExecutionRunning, test.final} {
				select {
				case got := <-updates:
					if got.Status != want {
						t.Fatalf("status=%q, want %q", got.Status, want)
					}
					if got.JobID != job.ID || got.ActionName != job.Name || got.Target != "Minecraft" {
						t.Fatalf("unexpected execution item: %+v", got)
					}
				case <-time.After(time.Second):
					t.Fatalf("timed out waiting for %q status", want)
				}
			}

			closeCtx, closeCancel := context.WithTimeout(context.Background(), time.Second)
			defer closeCancel()
			if err := dispatcher.Close(closeCtx); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestActionSessionRequiresTikTokRoom(t *testing.T) {
	for _, test := range []struct {
		name          string
		sourceSession string
		want          bool
	}{
		{name: "empty", sourceSession: "", want: false},
		{name: "simulator", sourceSession: "simulator", want: false},
		{name: "action preview", sourceSession: "action-preview", want: false},
		{name: "Saweria", sourceSession: "saweria:stream-hash", want: false},
		{name: "Saweria with whitespace", sourceSession: "  saweria:stream-hash  ", want: false},
		{name: "TikTok room", sourceSession: "room-123", want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := actionSessionRequiresTikTokRoom(test.sourceSession); got != test.want {
				t.Fatalf("actionSessionRequiresTikTokRoom(%q)=%t, want %t", test.sourceSession, got, test.want)
			}
		})
	}
}

func waitDispatchStart(t *testing.T, started <-chan string) string {
	t.Helper()
	select {
	case value := <-started:
		return value
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for dispatched job")
		return ""
	}
}

func waitForDispatchCondition(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for dispatcher condition")
}
