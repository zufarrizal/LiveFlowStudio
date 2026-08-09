package monitor

import (
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/redact"
	"github.com/google/uuid"
)

type Monitor struct {
	mu    sync.RWMutex
	limit int
	items []domain.MonitorItem
	push  func(domain.MonitorItem)
}

func New(limit int, push func(domain.MonitorItem)) *Monitor {
	if limit <= 0 {
		limit = 500
	}
	return &Monitor{limit: limit, push: push}
}

func (m *Monitor) Add(kind, title, detail, status string) {
	item := domain.MonitorItem{ID: uuid.NewString(), Kind: kind, Title: title, Detail: redact.Diagnostic(detail), Status: status, CreatedAt: time.Now().UTC()}
	m.mu.Lock()
	m.items = append([]domain.MonitorItem{item}, m.items...)
	if len(m.items) > m.limit {
		m.items = m.items[:m.limit]
	}
	m.mu.Unlock()
	if m.push != nil {
		m.push(item)
	}
}

func (m *Monitor) List() []domain.MonitorItem {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]domain.MonitorItem(nil), m.items...)
}

func (m *Monitor) Clear() {
	m.mu.Lock()
	m.items = nil
	m.mu.Unlock()
}
