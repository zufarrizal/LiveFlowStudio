package runtime

import (
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
)

const goalBroadcastDebounce = 100 * time.Millisecond

type pendingLikeGoal struct {
	event    domain.NormalizedEvent
	total    int64
	add      int64
	hasTotal bool
}

type goalRuntime struct {
	syncMu    sync.Mutex
	synced    map[domain.GoalMetric]bool
	activeMu  sync.RWMutex
	active    map[domain.GoalMetric]bool
	likeMu    sync.Mutex
	pending   pendingLikeGoal
	broadcast chan struct{}
}

func newGoalRuntime() *goalRuntime {
	return &goalRuntime{
		synced:    make(map[domain.GoalMetric]bool),
		active:    make(map[domain.GoalMetric]bool),
		broadcast: make(chan struct{}, 1),
	}
}

func (g *goalRuntime) requestBroadcast() {
	select {
	case g.broadcast <- struct{}{}:
	default:
	}
}

func (g *goalRuntime) drainBroadcastRequests() {
	for {
		select {
		case <-g.broadcast:
		default:
			return
		}
	}
}
