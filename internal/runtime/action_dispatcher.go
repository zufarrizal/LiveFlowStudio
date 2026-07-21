package runtime

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"

	"LiveFlowStudio/internal/domain"
)

const (
	defaultActionDispatchLimit = 2048
	defaultActionConcurrency   = 8
)

type actionDispatchMonitor interface {
	Add(kind, title, detail, status string)
}

type actionDispatchRequest struct {
	ctx     context.Context
	job     domain.ExecutionJob
	targets []string
}

type actionDispatchCompletion struct {
	targets []string
}

type actionDispatcher struct {
	ctx           context.Context
	cancel        context.CancelFunc
	execute       func(context.Context, domain.ExecutionJob) error
	targets       func(domain.ExecutionJob) []string
	monitor       actionDispatchMonitor
	queue         chan actionDispatchRequest
	completed     chan actionDispatchCompletion
	wake          chan struct{}
	slots         chan struct{}
	stopped       chan struct{}
	maxConcurrent int
	wg            sync.WaitGroup
	generationMu  sync.RWMutex
	generationCtx context.Context
	generationEnd context.CancelFunc
}

func newActionDispatcher(
	parent context.Context,
	limit int,
	maxConcurrent int,
	execute func(context.Context, domain.ExecutionJob) error,
	targets func(domain.ExecutionJob) []string,
	monitor actionDispatchMonitor,
) *actionDispatcher {
	if limit <= 0 {
		limit = defaultActionDispatchLimit
	}
	if maxConcurrent <= 0 {
		maxConcurrent = defaultActionConcurrency
	}
	ctx, cancel := context.WithCancel(parent)
	generationCtx, generationEnd := context.WithCancel(ctx)
	dispatcher := &actionDispatcher{
		ctx: ctx, cancel: cancel, execute: execute, targets: targets, monitor: monitor,
		queue: make(chan actionDispatchRequest, limit), completed: make(chan actionDispatchCompletion, maxConcurrent),
		wake: make(chan struct{}, 1), slots: make(chan struct{}, limit), stopped: make(chan struct{}),
		maxConcurrent: maxConcurrent, generationCtx: generationCtx, generationEnd: generationEnd,
	}
	go dispatcher.run()
	return dispatcher
}

func (d *actionDispatcher) Dispatch(ctx context.Context, job domain.ExecutionJob) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-d.ctx.Done():
		return errors.New("action dispatcher is stopped")
	default:
	}
	select {
	case d.slots <- struct{}{}:
	default:
		return fmt.Errorf("action queue is full (limit %d)", cap(d.slots))
	}

	d.generationMu.RLock()
	generationCtx := d.generationCtx
	d.generationMu.RUnlock()
	var rawTargets []string
	if d.targets != nil {
		rawTargets = d.targets(job)
	}
	targets := uniqueSortedTargets(rawTargets)
	if len(targets) == 0 {
		targets = []string{"action:" + job.ID}
	}
	request := actionDispatchRequest{ctx: generationCtx, job: job, targets: targets}
	select {
	case d.queue <- request:
		return nil
	case <-ctx.Done():
		d.releaseSlot()
		return ctx.Err()
	case <-d.ctx.Done():
		d.releaseSlot()
		return errors.New("action dispatcher is stopped")
	}
}

// Reset cancels active work and drops queued work from the previous LIVE room.
func (d *actionDispatcher) Reset() {
	d.generationMu.Lock()
	d.generationEnd()
	d.generationCtx, d.generationEnd = context.WithCancel(d.ctx)
	d.generationMu.Unlock()
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *actionDispatcher) Close(ctx context.Context) error {
	d.cancel()
	select {
	case <-d.stopped:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *actionDispatcher) run() {
	defer close(d.stopped)
	pending := make([]actionDispatchRequest, 0)
	activeTargets := make(map[string]struct{})
	activeJobs := 0
	for {
		pending = d.schedule(pending, activeTargets, &activeJobs)
		select {
		case <-d.ctx.Done():
			d.generationMu.Lock()
			d.generationEnd()
			d.generationMu.Unlock()
			d.wg.Wait()
			return
		case request := <-d.queue:
			pending = append(pending, request)
		case completion := <-d.completed:
			for _, target := range completion.targets {
				delete(activeTargets, target)
			}
			if activeJobs > 0 {
				activeJobs--
			}
		case <-d.wake:
		}
	}
}

func (d *actionDispatcher) schedule(pending []actionDispatchRequest, activeTargets map[string]struct{}, activeJobs *int) []actionDispatchRequest {
	blockedTargets := make(map[string]struct{})
	remaining := pending[:0]
	for index, request := range pending {
		if request.ctx.Err() != nil {
			d.releaseSlot()
			continue
		}
		if *activeJobs >= d.maxConcurrent {
			remaining = append(remaining, pending[index:]...)
			break
		}
		conflict := false
		for _, target := range request.targets {
			if _, active := activeTargets[target]; active {
				conflict = true
			}
			if _, blocked := blockedTargets[target]; blocked {
				conflict = true
			}
		}
		if conflict {
			remaining = append(remaining, request)
			for _, target := range request.targets {
				blockedTargets[target] = struct{}{}
			}
			continue
		}
		for _, target := range request.targets {
			activeTargets[target] = struct{}{}
		}
		(*activeJobs)++
		d.wg.Add(1)
		go d.executeRequest(request)
	}
	return remaining
}

func (d *actionDispatcher) executeRequest(request actionDispatchRequest) {
	defer d.wg.Done()
	defer d.releaseSlot()
	err := d.execute(request.ctx, request.job)
	if err != nil && !errors.Is(err, context.Canceled) && d.monitor != nil {
		d.monitor.Add("action", "Action rejected", err.Error(), "warning")
	}
	select {
	case d.completed <- actionDispatchCompletion{targets: request.targets}:
	case <-d.ctx.Done():
	}
}

func (d *actionDispatcher) releaseSlot() {
	select {
	case <-d.slots:
	default:
	}
}

func uniqueSortedTargets(targets []string) []string {
	seen := make(map[string]struct{}, len(targets))
	result := make([]string, 0, len(targets))
	for _, target := range targets {
		if target == "" {
			continue
		}
		if _, exists := seen[target]; exists {
			continue
		}
		seen[target] = struct{}{}
		result = append(result, target)
	}
	sort.Strings(result)
	return result
}

func (s *Service) actionExecutionTargets(job domain.ExecutionJob) []string {
	targets := make([]string, 0, len(job.Effects))
	for _, effect := range job.Effects {
		switch {
		case domain.IsOverlayEffect(effect):
			targets = append(targets, "overlay:"+strconv.Itoa(job.Screen))
		case effect == domain.EffectMinecraft:
			targets = append(targets, "minecraft")
		case effect == domain.EffectKeystroke && s.queueKeysByScreen.Load():
			targets = append(targets, "keystroke:"+strconv.Itoa(job.Screen))
		case effect == domain.EffectGoal:
			targets = append(targets, "goals")
		default:
			targets = append(targets, "local:"+job.ID)
		}
	}
	return targets
}

func (s *Service) executeDispatchedAction(ctx context.Context, job domain.ExecutionJob) error {
	sourceSession := job.Context["_sessionId"]
	if sourceSession != "" && sourceSession != "simulator" && sourceSession != "action-preview" {
		s.mu.RLock()
		activeSession := s.sessionID
		s.mu.RUnlock()
		if activeSession == "" || sourceSession != activeSession {
			return context.Canceled
		}
	}
	return s.engine.ExecuteJob(ctx, job)
}
