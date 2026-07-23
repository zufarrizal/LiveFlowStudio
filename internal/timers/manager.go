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
	repo       Repository
	executor   Executor
	monitor    Monitor
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.Mutex
	live       bool
	rules      []domain.TimerRule
	workers    map[string]context.CancelFunc
	nextFire   map[string]time.Time
	remaining  map[string]time.Duration
	generation uint64
	unit       time.Duration
}

func New(repo Repository, executor Executor, monitor Monitor) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		repo: repo, executor: executor, monitor: monitor, ctx: ctx, cancel: cancel,
		workers: map[string]context.CancelFunc{}, nextFire: map[string]time.Time{},
		remaining: map[string]time.Duration{}, unit: time.Minute,
	}
}
func (m *Manager) Close() {
	m.cancel()
	m.mu.Lock()
	m.stopWorkersLocked()
	m.mu.Unlock()
}

func (m *Manager) Reload(ctx context.Context) error {
	rules, err := m.repo.ListTimers(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.rules = rules
	m.removeStaleSchedulesLocked()
	m.restartLocked()
	m.mu.Unlock()
	return nil
}
func (m *Manager) SetLive(live bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.live == live {
		return
	}
	if !live {
		now := time.Now()
		for id, next := range m.nextFire {
			m.remaining[id] = maxDuration(0, next.Sub(now))
		}
		m.nextFire = map[string]time.Time{}
	}
	m.live = live
	m.restartLocked()
}

func (m *Manager) restartLocked() {
	m.stopWorkersLocked()
	if !m.live {
		return
	}
	m.generation++
	generation := m.generation
	now := time.Now()
	for _, rule := range m.rules {
		if !rule.Active {
			continue
		}
		interval := time.Duration(rule.Interval) * m.unit
		delay := interval
		if remaining, ok := m.remaining[rule.ID]; ok {
			delay = minDuration(remaining, interval)
			delete(m.remaining, rule.ID)
		} else if next, ok := m.nextFire[rule.ID]; ok {
			delay = minDuration(maxDuration(0, next.Sub(now)), interval)
		}
		m.nextFire[rule.ID] = now.Add(delay)
		workerCtx, cancel := context.WithCancel(m.ctx)
		m.workers[rule.ID] = cancel
		go m.run(workerCtx, rule, generation, delay, interval)
	}
}

func (m *Manager) stopWorkersLocked() {
	for _, cancel := range m.workers {
		cancel()
	}
	m.workers = map[string]context.CancelFunc{}
}

func (m *Manager) removeStaleSchedulesLocked() {
	active := make(map[string]bool, len(m.rules))
	for _, rule := range m.rules {
		if rule.Active {
			active[rule.ID] = true
		}
	}
	for id := range m.nextFire {
		if !active[id] {
			delete(m.nextFire, id)
		}
	}
	for id := range m.remaining {
		if !active[id] {
			delete(m.remaining, id)
		}
	}
}

func (m *Manager) run(ctx context.Context, rule domain.TimerRule, generation uint64, firstDelay, interval time.Duration) {
	timer := time.NewTimer(firstDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := m.executor.ExecuteAction(ctx, rule.ActionID, domain.NormalizedEvent{Trigger: "timer", ReceivedAt: time.Now().UTC()}); err != nil {
				if ctx.Err() == nil {
					m.monitor.Add("timer", "Timer action failed", err.Error(), "warning")
				}
			} else {
				m.monitor.Add("timer", "Timer action executed", rule.ActionID, "success")
			}
			m.mu.Lock()
			if !m.live || m.generation != generation {
				m.mu.Unlock()
				return
			}
			m.nextFire[rule.ID] = time.Now().Add(interval)
			m.mu.Unlock()
			timer.Reset(interval)
		}
	}
}

func minDuration(left, right time.Duration) time.Duration {
	if left < right {
		return left
	}
	return right
}

func maxDuration(left, right time.Duration) time.Duration {
	if left > right {
		return left
	}
	return right
}
