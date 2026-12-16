package runtime

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/apperrors"
	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/redact"
)

const (
	defaultActionDispatchLimit = 2048
	// Every accepted Action may start immediately. The bounded dispatch limit
	// remains the safety valve for pathological event bursts.
	defaultActionConcurrency = defaultActionDispatchLimit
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
	observe       func(domain.ActionExecutionItem)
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
	observe func(domain.ActionExecutionItem),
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
		ctx: ctx, cancel: cancel, execute: execute, targets: targets, observe: observe, monitor: monitor,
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
		err := apperrors.Wrap(apperrors.Temporary, "Action queue", fmt.Errorf("limit %d reached", cap(d.slots)))
		d.report(job, domain.ActionExecutionFailed, err.Error())
		return err
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = time.Now().UTC()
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
	d.report(job, domain.ActionExecutionQueued, "Waiting for an available execution slot")
	select {
	case d.queue <- request:
		return nil
	case <-ctx.Done():
		d.releaseSlot()
		d.report(job, domain.ActionExecutionCancelled, "Execution was cancelled before queueing")
		return ctx.Err()
	case <-d.ctx.Done():
		d.releaseSlot()
		d.report(job, domain.ActionExecutionCancelled, "Application is shutting down")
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
			d.report(request.job, domain.ActionExecutionCancelled, "LIVE room changed before execution")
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
	d.report(request.job, domain.ActionExecutionRunning, "Action is running")
	err := d.execute(request.ctx, request.job)
	switch {
	case err == nil:
		d.report(request.job, domain.ActionExecutionSuccess, "Action completed")
	case errors.Is(err, context.Canceled):
		d.report(request.job, domain.ActionExecutionCancelled, "Execution was cancelled")
	default:
		detail := apperrors.Describe(err)
		d.report(request.job, domain.ActionExecutionFailed, detail)
		if d.monitor != nil {
			d.monitor.Add("action", "Action rejected", detail, "warning")
		}
	}
	select {
	case d.completed <- actionDispatchCompletion{targets: request.targets}:
	case <-d.ctx.Done():
	}
}

func (d *actionDispatcher) report(job domain.ExecutionJob, status domain.ActionExecutionStatus, detail string) {
	if d.observe == nil {
		return
	}
	createdAt := job.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	d.observe(domain.ActionExecutionItem{
		JobID:       job.ID,
		ActionID:    job.ActionID,
		ActionName:  job.Name,
		Status:      status,
		Target:      actionExecutionTargetLabel(job),
		Detail:      redact.Diagnostic(detail),
		EffectTypes: append([]domain.EffectType(nil), job.Effects...),
		CreatedAt:   createdAt,
		UpdatedAt:   time.Now().UTC(),
	})
}

func actionExecutionTargetLabel(job domain.ExecutionJob) string {
	labels := make([]string, 0, len(job.Effects))
	seen := make(map[string]struct{}, len(job.Effects))
	for _, effect := range job.Effects {
		label := actionEffectTargetLabel(job, effect)
		if _, exists := seen[label]; exists {
			continue
		}
		seen[label] = struct{}{}
		labels = append(labels, label)
	}
	if len(labels) == 0 {
		return "Local PC"
	}
	return strings.Join(labels, " + ")
}

func actionEffectTargetLabel(job domain.ExecutionJob, effect domain.EffectType) string {
	switch {
	case domain.IsOverlayEffect(effect):
		return "Screen " + strconv.Itoa(job.Screen)
	case effect == domain.EffectAudio:
		return "Local audio"
	case effect == domain.EffectWebhook:
		return "Webhook"
	case effect == domain.EffectMinecraft:
		return "Minecraft"
	case effect == domain.EffectKeystroke:
		return "Keystroke"
	case effect == domain.EffectGoal:
		return "Goal"
	default:
		return "Local PC"
	}
}

func actionEffectLabel(effect domain.EffectType) string {
	switch effect {
	case domain.EffectAnimation:
		return "Display an Animation"
	case domain.EffectPicture:
		return "Display an Image or GIF"
	case domain.EffectAudio:
		return "Play a Local Sound"
	case domain.EffectVideo:
		return "Display a Local Video"
	case domain.EffectYouTube:
		return "Display a YouTube Video"
	case domain.EffectAlert:
		return "Display a Viewer Alert"
	case domain.EffectWebhook:
		return "Send a Webhook Request"
	case domain.EffectMinecraft:
		return "Run Minecraft Commands"
	case domain.EffectKeystroke:
		return "Press Keyboard Shortcuts"
	case domain.EffectGoal:
		return "Adjust a Custom Goal"
	default:
		return string(effect)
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
	targets := make([]string, 0, 3)
	if pacedActionSequenceDelay(job) > 0 {
		// Repeated tests and gift combos share one pacing target so Action jobs
		// generated by the same sequence cannot start on top of each other.
		targets = append(targets, "paced-sequence")
	}
	for _, effect := range job.Effects {
		if effect == domain.EffectKeystroke {
			// The keyboard is a single shared device. Keep the lock for the
			// lifetime of the whole Action so the next keystroke Action cannot
			// interleave with any remaining effects from this one.
			targets = append(targets, "keystroke")
			break
		}
	}
	for _, effect := range job.Effects {
		if domain.IsOverlayEffect(effect) {
			// One overlay screen presents one visual at a time. Retaining this
			// target through the visual duration keeps gift-combo bursts in the
			// Action dispatcher instead of overflowing the screen queue.
			targets = append(targets, "overlay:"+strconv.Itoa(job.Screen))
			break
		}
	}
	// Webhooks, Minecraft, audio, and goals intentionally have no shared target and may
	// execute concurrently when the same Action has no overlay or keystroke.
	return targets
}

func (s *Service) executeDispatchedAction(ctx context.Context, job domain.ExecutionJob) (executionErr error) {
	defer func() {
		s.engine.CompleteAction(job.ID, executionErr)
	}()
	sourceSession := job.Context["_sessionId"]
	if actionSessionRequiresTikTokRoom(sourceSession) {
		s.mu.RLock()
		activeSession := s.sessionID
		s.mu.RUnlock()
		if activeSession == "" || sourceSession != activeSession {
			return context.Canceled
		}
	}
	executionErr = s.engine.ExecuteJob(ctx, job)
	if executionErr != nil {
		return executionErr
	}
	duration := actionTargetHoldDuration(job)
	if duration <= 0 {
		return nil
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func actionTargetHoldDuration(job domain.ExecutionJob) time.Duration {
	duration := time.Duration(0)
	if len(domain.OverlayEffects(job.Effects)) > 0 {
		duration = time.Duration(job.Duration) * time.Second
		if duration <= 0 {
			duration = time.Second
		}
	}
	duration += pacedActionSequenceDelay(job)
	return duration
}

func pacedActionSequenceDelay(job domain.ExecutionJob) time.Duration {
	raw := strings.TrimSpace(job.Context[domain.ExecutionContextPacedSequenceDelaySeconds])
	seconds, err := strconv.ParseFloat(raw, 64)
	if err != nil || domain.ValidateRepeatGiftComboDelaySeconds(seconds) != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

func actionSessionRequiresTikTokRoom(sourceSession string) bool {
	sourceSession = strings.TrimSpace(sourceSession)
	return sourceSession != "" &&
		sourceSession != "simulator" &&
		sourceSession != domain.ActionPreviewSessionID &&
		!strings.HasPrefix(sourceSession, "saweria:")
}
