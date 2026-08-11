package runtime

import (
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/redact"
)

const defaultActionExecutionHistoryLimit = 100

type actionExecutionHistory struct {
	mu             sync.RWMutex
	limit          int
	generation     uint64
	terminalCount  int
	order          []string
	items          map[string]domain.ActionExecutionItem
	effects        map[string]map[int]domain.ActionEffectExecutionItem
	active         map[string]struct{}
	jobGenerations map[string]uint64
}

func newActionExecutionHistory(limit int) *actionExecutionHistory {
	if limit <= 0 {
		limit = defaultActionExecutionHistoryLimit
	}
	return &actionExecutionHistory{
		limit:          limit,
		items:          make(map[string]domain.ActionExecutionItem, limit),
		effects:        make(map[string]map[int]domain.ActionEffectExecutionItem, limit),
		active:         make(map[string]struct{}),
		jobGenerations: make(map[string]uint64),
	}
}

func (h *actionExecutionHistory) RecordExecution(item domain.ActionExecutionItem) bool {
	if h == nil || item.JobID == "" {
		return false
	}
	item.EffectTypes = append([]domain.EffectType(nil), item.EffectTypes...)
	item.Detail = redact.Diagnostic(item.Detail)

	h.mu.Lock()
	defer h.mu.Unlock()
	jobGeneration, tracked := h.jobGenerations[item.JobID]
	if !tracked {
		jobGeneration = h.generation
		h.jobGenerations[item.JobID] = jobGeneration
	}
	if jobGeneration != h.generation {
		if isTerminalExecutionStatus(item.Status) {
			delete(h.jobGenerations, item.JobID)
		}
		return false
	}
	if current, exists := h.items[item.JobID]; exists && !newerExecutionStatus(current.Status, current.UpdatedAt, item.Status, item.UpdatedAt) {
		return false
	}
	current, existed := h.items[item.JobID]
	wasTerminal := existed && isTerminalExecutionStatus(current.Status)
	isTerminal := isTerminalExecutionStatus(item.Status)
	h.items[item.JobID] = item
	h.moveToFront(item.JobID, existed)
	if isTerminal {
		delete(h.active, item.JobID)
		delete(h.jobGenerations, item.JobID)
		if !wasTerminal {
			h.terminalCount++
		}
	} else {
		h.active[item.JobID] = struct{}{}
	}
	h.pruneTerminalRecords()
	return true
}

func (h *actionExecutionHistory) RecordEffect(item domain.ActionEffectExecutionItem) bool {
	if h == nil || item.JobID == "" || item.EffectIndex < 0 {
		return false
	}
	item.Detail = redact.Diagnostic(item.Detail)
	h.mu.Lock()
	defer h.mu.Unlock()
	generation, tracked := h.jobGenerations[item.JobID]
	if tracked && generation != h.generation {
		return false
	}
	if _, exists := h.items[item.JobID]; !exists {
		// Preserve the live event contract for direct/internal effect execution.
		// A tracked job from an older auth generation was already rejected above.
		return !tracked
	}
	byIndex := h.effects[item.JobID]
	if byIndex == nil {
		byIndex = make(map[int]domain.ActionEffectExecutionItem)
		h.effects[item.JobID] = byIndex
	}
	if current, exists := byIndex[item.EffectIndex]; exists && !newerExecutionStatus(current.Status, current.UpdatedAt, item.Status, item.UpdatedAt) {
		return false
	}
	byIndex[item.EffectIndex] = item
	return true
}

func (h *actionExecutionHistory) List() []domain.ActionExecutionRecord {
	if h == nil {
		return []domain.ActionExecutionRecord{}
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	records := make([]domain.ActionExecutionRecord, 0, len(h.order))
	for _, jobID := range h.order {
		execution, exists := h.items[jobID]
		if !exists {
			continue
		}
		execution.EffectTypes = append([]domain.EffectType(nil), execution.EffectTypes...)
		effectsByIndex := h.effects[jobID]
		effects := make([]domain.ActionEffectExecutionItem, 0, len(effectsByIndex))
		for effectIndex := 0; effectIndex < len(execution.EffectTypes); effectIndex++ {
			if effect, exists := effectsByIndex[effectIndex]; exists {
				effects = append(effects, effect)
			}
		}
		records = append(records, domain.ActionExecutionRecord{Execution: execution, Effects: effects})
	}
	return records
}

func (h *actionExecutionHistory) Clear() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.generation++
	h.terminalCount = 0
	h.order = nil
	h.items = make(map[string]domain.ActionExecutionItem, h.limit)
	h.effects = make(map[string]map[int]domain.ActionEffectExecutionItem, h.limit)
	h.active = make(map[string]struct{})
	h.mu.Unlock()
}

func (h *actionExecutionHistory) pruneTerminalRecords() {
	for h.terminalCount > h.limit {
		removed := false
		for index := len(h.order) - 1; index >= 0; index-- {
			jobID := h.order[index]
			if _, active := h.active[jobID]; active {
				continue
			}
			h.order = append(h.order[:index], h.order[index+1:]...)
			delete(h.items, jobID)
			delete(h.effects, jobID)
			delete(h.jobGenerations, jobID)
			h.terminalCount--
			removed = true
			break
		}
		if !removed {
			return
		}
	}
}

func (h *actionExecutionHistory) moveToFront(jobID string, existed bool) {
	if existed {
		for index, existingID := range h.order {
			if existingID != jobID {
				continue
			}
			copy(h.order[index:], h.order[index+1:])
			h.order = h.order[:len(h.order)-1]
			break
		}
	}
	h.order = append(h.order, "")
	copy(h.order[1:], h.order[:len(h.order)-1])
	h.order[0] = jobID
}

func newerExecutionStatus(currentStatus domain.ActionExecutionStatus, currentTime time.Time, nextStatus domain.ActionExecutionStatus, nextTime time.Time) bool {
	currentRank := actionExecutionStatusRank(currentStatus)
	nextRank := actionExecutionStatusRank(nextStatus)
	if nextRank != currentRank {
		return nextRank > currentRank
	}
	return nextTime.After(currentTime)
}

func actionExecutionStatusRank(status domain.ActionExecutionStatus) int {
	switch status {
	case domain.ActionExecutionRunning:
		return 1
	case domain.ActionExecutionSuccess, domain.ActionExecutionFailed, domain.ActionExecutionCancelled:
		return 2
	default:
		return 0
	}
}

func isTerminalExecutionStatus(status domain.ActionExecutionStatus) bool {
	return status == domain.ActionExecutionSuccess || status == domain.ActionExecutionFailed || status == domain.ActionExecutionCancelled
}
