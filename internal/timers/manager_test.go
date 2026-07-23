package timers

import (
	"context"
	"sync"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

type timerTestRepository struct {
	rules []domain.TimerRule
}

func (r *timerTestRepository) ListTimers(context.Context) ([]domain.TimerRule, error) {
	return append([]domain.TimerRule(nil), r.rules...), nil
}

type timerTestExecutor struct {
	mu    sync.Mutex
	times []time.Time
}

func (e *timerTestExecutor) ExecuteAction(context.Context, string, domain.NormalizedEvent) error {
	e.mu.Lock()
	e.times = append(e.times, time.Now())
	e.mu.Unlock()
	return nil
}

func (e *timerTestExecutor) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.times)
}

type timerTestMonitor struct{}

func (timerTestMonitor) Add(string, string, string, string) {}

func TestSetLiveSameStateDoesNotRestartTimer(t *testing.T) {
	repo := &timerTestRepository{rules: []domain.TimerRule{{ID: "timer-1", ActionID: "action-1", Active: true, Interval: 1}}}
	executor := &timerTestExecutor{}
	manager := New(repo, executor, timerTestMonitor{})
	manager.unit = 80 * time.Millisecond
	defer manager.Close()
	if err := manager.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	manager.SetLive(true)
	time.Sleep(45 * time.Millisecond)
	manager.SetLive(true)
	waitForTimerCount(t, executor, 1, 70*time.Millisecond)
}

func TestTimerPreservesRemainingDelayAcrossReconnect(t *testing.T) {
	repo := &timerTestRepository{rules: []domain.TimerRule{{ID: "timer-1", ActionID: "action-1", Active: true, Interval: 1}}}
	executor := &timerTestExecutor{}
	manager := New(repo, executor, timerTestMonitor{})
	manager.unit = 100 * time.Millisecond
	defer manager.Close()
	if err := manager.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	manager.SetLive(true)
	time.Sleep(65 * time.Millisecond)
	manager.SetLive(false)
	time.Sleep(60 * time.Millisecond)
	if executor.count() != 0 {
		t.Fatal("paused timer executed while disconnected")
	}
	manager.SetLive(true)
	waitForTimerCount(t, executor, 1, 70*time.Millisecond)
}

func waitForTimerCount(t *testing.T, executor *timerTestExecutor, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if executor.count() >= want {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timer count=%d, want at least %d", executor.count(), want)
}
