package timers

import (
	"context"
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
)

type Repository interface {
	ListTimers(context.Context) ([]domain.TimerRule, error)
}
type Executor interface {
	ExecuteAction(context.Context, string, domain.NormalizedEvent) error
}
type Monitor interface {
	Add(kind, title, detail, status string)
}

type Manager struct {
	repo     Repository
	executor Executor
	monitor  Monitor
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	live     bool
	rules    []domain.TimerRule
	workers  map[string]context.CancelFunc
}

func New(repo Repository, executor Executor, monitor Monitor) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{repo: repo, executor: executor, monitor: monitor, ctx: ctx, cancel: cancel, workers: map[string]context.CancelFunc{}}
}
func (m *Manager) Close() {
	m.cancel()
	m.mu.Lock()
	for _, cancel := range m.workers {
		cancel()
	}
	m.workers = map[string]context.CancelFunc{}
	m.mu.Unlock()
}

func (m *Manager) Reload(ctx context.Context) error {
	rules, err := m.repo.ListTimers(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.rules = rules
	m.restartLocked()
	m.mu.Unlock()
	return nil
}
func (m *Manager) SetLive(live bool) { m.mu.Lock(); m.live = live; m.restartLocked(); m.mu.Unlock() }
func (m *Manager) restartLocked() {
	for _, cancel := range m.workers {
		cancel()
	}
	m.workers = map[string]context.CancelFunc{}
	if !m.live {
		return
	}
	for _, rule := range m.rules {
		if !rule.Active {
			continue
		}
		workerCtx, cancel := context.WithCancel(m.ctx)
		m.workers[rule.ID] = cancel
		go m.run(workerCtx, rule)
	}
}
func (m *Manager) run(ctx context.Context, rule domain.TimerRule) {
	ticker := time.NewTicker(time.Duration(rule.Interval) * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := m.executor.ExecuteAction(ctx, rule.ActionID, domain.NormalizedEvent{Trigger: "timer", ReceivedAt: time.Now().UTC()}); err != nil {
				m.monitor.Add("timer", "Timer action failed", err.Error(), "warning")
			} else {
				m.monitor.Add("timer", "Timer action executed", rule.ActionID, "success")
			}
		}
	}
}
