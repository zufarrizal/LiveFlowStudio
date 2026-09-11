package engine

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

type fakeRepo struct {
	enabled                 bool
	repeatComboDelaySeconds float64
	actions                 []domain.Action
	rules                   []domain.EventRule
}

func (f *fakeRepo) ActionsEnabled(context.Context) (bool, error) { return f.enabled, nil }
func (f *fakeRepo) RepeatGiftComboDelaySeconds(context.Context) (float64, error) {
	return f.repeatComboDelaySeconds, nil
}
func (f *fakeRepo) ListActions(context.Context) ([]domain.Action, error)       { return f.actions, nil }
func (f *fakeRepo) ListEventRules(context.Context) ([]domain.EventRule, error) { return f.rules, nil }

type fakeOverlay struct {
	mu   sync.Mutex
	jobs []domain.ExecutionJob
	err  error
}

type fakeContextOverlay struct {
	fakeOverlay
	contextValue interface{}
}

type blockingOverlay struct {
	started chan struct{}
	release chan struct{}
}

type testContextKey string

func (f *fakeContextOverlay) EnqueueContext(ctx context.Context, job domain.ExecutionJob) error {
	f.contextValue = ctx.Value(testContextKey("execution-context"))
	return f.Enqueue(job)
}

func (f *fakeOverlay) Enqueue(job domain.ExecutionJob) error {
	f.mu.Lock()
	f.jobs = append(f.jobs, job)
	f.mu.Unlock()
	return f.err
}
func (f *fakeOverlay) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.jobs) }
func (f *fakeOverlay) first() domain.ExecutionJob {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jobs[0]
}
func (f *fakeOverlay) last() domain.ExecutionJob {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jobs[len(f.jobs)-1]
}

func (f *blockingOverlay) Enqueue(domain.ExecutionJob) error {
	f.started <- struct{}{}
	<-f.release
	return nil
}

type fakeMonitor struct{}

func (fakeMonitor) Add(string, string, string, string) {}

func TestFollowExecutesOnceAndDropsDuplicate(t *testing.T) {
	action := domain.Action{ID: "a1", Name: "Welcome", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100, EffectSettings: map[string]interface{}{"alertText": "Hello {username}!", "alertColor": "#ffffff"}}
	rule := domain.EventRule{ID: "r1", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{"a1"}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFollow: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	event := domain.NormalizedEvent{ProviderMessageID: 42, SessionID: "room", ReceivedAt: time.Now(), Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "u1", UniqueID: "simulated_user"}}
	engine.Process(context.Background(), event)
	engine.Process(context.Background(), event)
	if output.count() != 1 {
		t.Fatalf("expected one job, got %d", output.count())
	}
	if output.first().Volume != 100 {
		t.Fatalf("expected Action volume in overlay job, got %d", output.first().Volume)
	}
	if output.first().Settings["alertText"] != "Hello {username}!" || output.first().Context["username"] == "" {
		t.Fatalf("simulator job lost Alert settings or user context: %+v", output.first())
	}
}

func TestFollowExecutesOncePerViewerPerLiveRoom(t *testing.T) {
	action := domain.Action{ID: "follow-action", Name: "Follow", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "follow-rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFollow: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room-a", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "viewer-1", UniqueID: "viewer"}})
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 2, SessionID: "room-a", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "viewer-1", UniqueID: "viewer"}})
	if output.count() != 1 {
		t.Fatalf("unfollow and follow again in the same room must execute once; jobs=%d", output.count())
	}

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 3, SessionID: "room-b", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "viewer-1", UniqueID: "viewer"}})
	if output.count() != 2 {
		t.Fatalf("the same viewer may trigger Follow again in a new room; jobs=%d", output.count())
	}
}

func TestSimulatedFollowCanRunRepeatedly(t *testing.T) {
	action := domain.Action{ID: "follow-action", Name: "Follow", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "follow-rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFollow: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	event := domain.NormalizedEvent{Simulated: true, SessionID: "simulator", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "simulated-user", UniqueID: "simulated_user"}}
	engine.Process(context.Background(), event)
	engine.Process(context.Background(), event)
	if output.count() != 2 {
		t.Fatalf("Event Simulator must remain repeatable; jobs=%d", output.count())
	}
}

func TestSaweriaCombinedSourcesExecuteOncePerIncomingEvent(t *testing.T) {
	action := domain.Action{ID: "saweria", Name: "Saweria", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	legacyAction := domain.Action{ID: "legacy-media", Name: "Legacy Media", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rules := []domain.EventRule{
		{ID: "both", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerSaweria, Condition: "alert+mediashare|minimum:10000", AllActionIDs: []string{action.ID}, Priority: 0},
		{ID: "legacy", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerSaweriaMediaShare, Condition: "minimum:10000", AllActionIDs: []string{legacyAction.ID}, Priority: 10},
	}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action, legacyAction}, rules: rules}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerSaweria: true, domain.TriggerSaweriaMediaShare: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	media := domain.NormalizedEvent{
		ProviderEventID: "media-1", SessionID: "saweria:test", Trigger: domain.TriggerSaweriaMediaShare,
		SaweriaAmount: 10000, SaweriaCurrency: "IDR", User: domain.UserContext{ID: "donator", UniqueID: "Ayu", Nickname: "Ayu"},
		MediaType: "yt", MediaTitle: "Requested Video", MediaURL: "https://www.youtube.com/watch?v=video123",
	}
	engine.Process(context.Background(), media)
	engine.Process(context.Background(), media)
	if output.count() != 1 {
		t.Fatalf("expected one winning and deduplicated MediaShare Action, got %d", output.count())
	}
	if output.first().ActionID != action.ID {
		t.Fatalf("expected one combined Saweria rule to win, got %q", output.first().ActionID)
	}
	for key, want := range map[string]string{"mediatype": media.MediaType, "mediatitle": media.MediaTitle, "mediaurl": media.MediaURL} {
		if got := output.first().Context[key]; got != want {
			t.Fatalf("MediaShare %s context=%q, want %q", key, got, want)
		}
	}
	donation := media
	donation.ProviderEventID = "alert-1"
	donation.Trigger = domain.TriggerSaweriaDonation
	donation.Comment = "Spawn zombie now"
	engine.Process(context.Background(), donation)
	if output.count() != 2 {
		t.Fatalf("expected the same rule to accept Alert once, got %d total Actions", output.count())
	}
	if got := output.last().Context["message"]; got != donation.Comment {
		t.Fatalf("Saweria message context=%q, want %q", got, donation.Comment)
	}
	for key, want := range map[string]string{"donator": "Ayu", "amount": "10000", "currency": "IDR"} {
		if got := output.last().Context[key]; got != want {
			t.Fatalf("Saweria %s context=%q, want %q", key, got, want)
		}
	}
	for _, key := range []string{"username", "nickname", "comment"} {
		if got := output.last().Context[key]; got != "" {
			t.Fatalf("TikTok-only %s context=%q, want empty for Saweria event", key, got)
		}
	}
}

func TestEventContextLeavesSaweriaFieldsEmptyForTikTokEvent(t *testing.T) {
	event := domain.NormalizedEvent{Trigger: domain.TriggerChat, Comment: "hello from TikTok", User: domain.UserContext{UniqueID: "ayu_live", Nickname: "Ayu Live"}}
	context := eventContext(event)
	for _, key := range []string{"donator", "amount", "currency", "message"} {
		if got := context[key]; got != "" {
			t.Fatalf("Saweria-only %s context=%q, want empty for TikTok event", key, got)
		}
	}
	for key, want := range map[string]string{"username": event.User.UniqueID, "nickname": event.User.Nickname, "comment": event.Comment} {
		if got := context[key]; got != want {
			t.Fatalf("TikTok %s context=%q, want %q", key, got, want)
		}
	}
}

func TestLikesAccumulateSeparatelyPerViewerID(t *testing.T) {
	action := domain.Action{ID: "like-action", Name: "Like threshold", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "like-rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerLikes, Condition: "15", AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerLikes: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerLikes, LikeCount: 8, User: domain.UserContext{ID: "viewer-a", UniqueID: "alpha"}})
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 2, SessionID: "room", Trigger: domain.TriggerLikes, LikeCount: 7, User: domain.UserContext{ID: "viewer-b", UniqueID: "bravo"}})
	if output.count() != 0 {
		t.Fatalf("likes from different viewers were combined; jobs=%d", output.count())
	}
	key := likeAccumulatorKey{sessionID: "room", ruleID: rule.ID, viewerID: "id:viewer-a"}
	engine.mu.Lock()
	state := engine.likeAccumulators[key]
	state.lastSeen = time.Now().Add(-2 * time.Hour)
	engine.likeAccumulators[key] = state
	engine.mu.Unlock()

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 3, SessionID: "room", Trigger: domain.TriggerLikes, LikeCount: 7, User: domain.UserContext{ID: "viewer-a", UniqueID: "alpha-renamed"}})
	if output.count() != 1 {
		t.Fatalf("viewer A should keep its room-scoped remainder and cross the threshold once; jobs=%d", output.count())
	}
	if got := output.last().Context["username"]; got != "alpha-renamed" {
		t.Fatalf("Action context username=%q, want the current viewer username", got)
	}

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 4, SessionID: "room", Trigger: domain.TriggerLikes, LikeCount: 8, User: domain.UserContext{ID: "viewer-b", UniqueID: "bravo"}})
	if output.count() != 2 {
		t.Fatalf("viewer B should cross its own threshold once; jobs=%d", output.count())
	}
}

func TestLikesPreserveRemainderAndRepeatForLargePackets(t *testing.T) {
	action := domain.Action{ID: "like-action", Name: "Like threshold", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "like-rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerLikes, Condition: "15", AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerLikes: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room-a", Trigger: domain.TriggerLikes, LikeCount: 35, User: domain.UserContext{ID: "viewer"}})
	if output.count() != 2 {
		t.Fatalf("35 likes with threshold 15 should run twice; jobs=%d", output.count())
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 2, SessionID: "room-a", Trigger: domain.TriggerLikes, LikeCount: 10, User: domain.UserContext{ID: "viewer"}})
	if output.count() != 3 {
		t.Fatalf("the 5-like remainder plus 10 likes should run once; jobs=%d", output.count())
	}

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 3, SessionID: "room-b", Trigger: domain.TriggerLikes, LikeCount: 5, User: domain.UserContext{ID: "viewer"}})
	if output.count() != 3 {
		t.Fatalf("a different room must not inherit the old remainder; jobs=%d", output.count())
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 4, SessionID: "room-b", Trigger: domain.TriggerLikes, LikeCount: 10, User: domain.UserContext{ID: "viewer"}})
	if output.count() != 4 {
		t.Fatalf("room-b should cross its own threshold; jobs=%d", output.count())
	}

	engine.ResetSession()
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 5, SessionID: "room-b", Trigger: domain.TriggerLikes, LikeCount: 5, User: domain.UserContext{ID: "viewer"}})
	if output.count() != 4 {
		t.Fatalf("session reset must clear the viewer remainder; jobs=%d", output.count())
	}
}

func TestLikesLimitAbnormalSinglePacketBurst(t *testing.T) {
	action := domain.Action{ID: "like-action", Name: "Like threshold", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "like-rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerLikes, Condition: "1", AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerLikes: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerLikes, LikeCount: 10_000, User: domain.UserContext{ID: "viewer"}})
	if output.count() != maxLikeRuleExecutionsPerPacket {
		t.Fatalf("abnormal Likes packet produced %d jobs, want capped %d", output.count(), maxLikeRuleExecutionsPerPacket)
	}
}

func TestDistinctMatchingRulesMayRunTheSameAction(t *testing.T) {
	action := domain.Action{ID: "shared-action", Name: "Shared", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rules := []domain.EventRule{
		{ID: "rule-a", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}},
		{ID: "rule-b", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}},
	}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: rules}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFollow: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "viewer"}})
	if output.count() != 2 {
		t.Fatalf("two distinct matching Events should each run their Action; jobs=%d", output.count())
	}
}

func TestFailedActionReleasesItsCooldownReservation(t *testing.T) {
	action := domain.Action{ID: "cooldown-action", Name: "Cooldown", Enabled: true, Effects: []domain.EffectType{domain.EffectMinecraft}, Screen: 1, Duration: 1, Volume: 100, GlobalCooldown: 60, UserCooldown: 60}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}}
	engine := New(repo, &fakeOverlay{}, fakeMonitor{}, nil)
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	attempts := 0
	var accepted domain.ExecutionJob
	engine.SetJobDispatcher(func(_ context.Context, job domain.ExecutionJob) error {
		attempts++
		if attempts == 1 {
			return errors.New("queue full")
		}
		accepted = job
		return nil
	})
	event := domain.NormalizedEvent{SessionID: "room", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "viewer"}}

	if err := engine.ExecuteAction(context.Background(), action.ID, event); err == nil {
		t.Fatal("expected first queue attempt to fail")
	}
	if err := engine.ExecuteAction(context.Background(), action.ID, event); err != nil {
		t.Fatalf("queue rejection incorrectly consumed cooldown: %v", err)
	}
	engine.CompleteAction(accepted.ID, errors.New("Minecraft failed"))
	if err := engine.ExecuteAction(context.Background(), action.ID, event); err != nil {
		t.Fatalf("failed asynchronous Action incorrectly consumed cooldown: %v", err)
	}
	engine.CompleteAction(accepted.ID, nil)
	if err := engine.ExecuteAction(context.Background(), action.ID, event); err == nil {
		t.Fatal("successful Action should retain its cooldown")
	}
}

func TestPCOnlyEffectDoesNotEnterOverlayQueue(t *testing.T) {
	action := domain.Action{ID: "tts", Name: "Speak", Enabled: true, Effects: []domain.EffectType{domain.EffectTTS}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{"tts"}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	executed := 0
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFollow: true})
	engine.SetEffectExecutor(func(_ context.Context, job domain.ExecutionJob) error {
		executed++
		if len(job.Effects) != 1 || job.Effects[0] != domain.EffectTTS {
			t.Fatalf("local executor received wrong effects: %v", job.Effects)
		}
		return nil
	})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "user"}})
	if output.count() != 0 || executed != 1 {
		t.Fatalf("overlay jobs=%d local executions=%d", output.count(), executed)
	}
}

func TestAudioAndMinecraftEffectsRunOnlyOnLocalExecutor(t *testing.T) {
	action := domain.Action{ID: "mixed", Name: "Sound and command", Enabled: true, Effects: []domain.EffectType{domain.EffectAudio, domain.EffectMinecraft}, Screen: 2, Duration: 1, Volume: 75}
	rule := domain.EventRule{ID: "rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{"mixed"}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFollow: true})
	executed := 0
	engine.SetEffectExecutor(func(_ context.Context, job domain.ExecutionJob) error {
		executed++
		if !reflect.DeepEqual(job.Effects, []domain.EffectType{domain.EffectAudio, domain.EffectMinecraft}) {
			t.Fatalf("local executor received wrong effects: %v", job.Effects)
		}
		return nil
	})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 2, SessionID: "room", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "user"}})
	if output.count() != 0 || executed != 1 {
		t.Fatalf("overlay jobs=%d local executions=%d", output.count(), executed)
	}
}

func TestConfiguredDispatcherDefersJobExecution(t *testing.T) {
	action := domain.Action{ID: "queued", Name: "Queued", Enabled: true, Effects: []domain.EffectType{domain.EffectMinecraft}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	executed := 0
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFollow: true})
	engine.SetEffectExecutor(func(context.Context, domain.ExecutionJob) error {
		executed++
		return nil
	})
	var queued domain.ExecutionJob
	engine.SetJobDispatcher(func(_ context.Context, job domain.ExecutionJob) error {
		queued = job
		return nil
	})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 3, SessionID: "room", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "user"}})
	if queued.ActionID != action.ID || executed != 0 {
		t.Fatalf("job was not deferred: queued=%+v executed=%d", queued, executed)
	}
	if err := engine.ExecuteJob(context.Background(), queued); err != nil {
		t.Fatal(err)
	}
	if executed != 1 {
		t.Fatalf("queued job executions=%d, want 1", executed)
	}
}

func TestDisabledEffectsAreExcludedFromDispatchedJob(t *testing.T) {
	action := domain.Action{
		ID: "partially-disabled", Name: "Partially disabled", Enabled: true,
		Effects:         []domain.EffectType{domain.EffectAlert, domain.EffectAudio, domain.EffectMinecraft},
		DisabledEffects: []domain.EffectType{domain.EffectAlert, domain.EffectMinecraft},
		Screen:          1, Duration: 4, Volume: 100,
	}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}}
	engine := New(repo, &fakeOverlay{}, fakeMonitor{}, domain.CapabilitySet{})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	var captured domain.ExecutionJob
	engine.SetJobDispatcher(func(_ context.Context, job domain.ExecutionJob) error {
		captured = job
		return nil
	})
	if err := engine.ExecuteAction(context.Background(), action.ID, domain.NormalizedEvent{SessionID: "test"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(captured.Effects, []domain.EffectType{domain.EffectAudio}) || captured.Duration != 4 {
		t.Fatalf("dispatched job includes disabled effects: %+v", captured)
	}
}

func TestExecuteJobReportsOverlayFailureAndStillRunsLocalEffects(t *testing.T) {
	overlayErr := errors.New("overlay unavailable")
	output := &fakeOverlay{err: overlayErr}
	engine := New(&fakeRepo{}, output, fakeMonitor{}, nil)
	localExecutions := 0
	engine.SetEffectExecutor(func(context.Context, domain.ExecutionJob) error {
		localExecutions++
		return nil
	})
	var updates []domain.ActionEffectExecutionItem
	engine.SetEffectObserver(func(job domain.ExecutionJob, index int, effect domain.EffectType, status domain.ActionExecutionStatus, detail string) {
		updates = append(updates, domain.ActionEffectExecutionItem{JobID: job.ID, EffectIndex: index, Effect: effect, Status: status, Detail: detail})
	})

	job := domain.ExecutionJob{ID: "mixed-job", Effects: []domain.EffectType{domain.EffectAlert, domain.EffectAudio}}
	err := engine.ExecuteJob(context.Background(), job)
	if !errors.Is(err, overlayErr) {
		t.Fatalf("error=%v, want overlay failure", err)
	}
	if localExecutions != 1 {
		t.Fatalf("local executions=%d, want 1", localExecutions)
	}
	wantStatuses := []domain.ActionExecutionStatus{domain.ActionExecutionRunning, domain.ActionExecutionFailed}
	if len(updates) != len(wantStatuses) {
		t.Fatalf("overlay updates=%+v", updates)
	}
	for index, want := range wantStatuses {
		if updates[index].EffectIndex != 0 || updates[index].Effect != domain.EffectAlert || updates[index].Status != want {
			t.Fatalf("update %d=%+v, want status %q", index, updates[index], want)
		}
	}
}

func TestExecuteJobRunsOverlayAndLocalEffectsConcurrently(t *testing.T) {
	output := &blockingOverlay{started: make(chan struct{}, 1), release: make(chan struct{})}
	engine := New(&fakeRepo{}, output, fakeMonitor{}, nil)
	localStarted := make(chan struct{}, 1)
	engine.SetEffectExecutor(func(context.Context, domain.ExecutionJob) error {
		localStarted <- struct{}{}
		return nil
	})

	result := make(chan error, 1)
	go func() {
		result <- engine.ExecuteJob(context.Background(), domain.ExecutionJob{
			ID:      "parallel-overlay-local",
			Effects: []domain.EffectType{domain.EffectAlert, domain.EffectAudio},
		})
	}()

	select {
	case <-output.started:
	case <-time.After(time.Second):
		t.Fatal("overlay effect did not start")
	}
	select {
	case <-localStarted:
	case <-time.After(time.Second):
		t.Fatal("local effect waited for the blocked overlay effect")
	}
	close(output.release)
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Action did not finish after overlay was released")
	}
}

func TestExecuteJobPassesExecutionContextToOverlay(t *testing.T) {
	output := &fakeContextOverlay{}
	engine := New(&fakeRepo{}, output, fakeMonitor{}, nil)
	ctx := context.WithValue(context.Background(), testContextKey("execution-context"), "room-1")
	if err := engine.ExecuteJob(ctx, domain.ExecutionJob{ID: "overlay-job", Effects: []domain.EffectType{domain.EffectAlert}}); err != nil {
		t.Fatal(err)
	}
	if output.contextValue != "room-1" {
		t.Fatalf("overlay context value=%v", output.contextValue)
	}
}

func TestGiftComboRepeatModesUseDeltaAndResetAtFinal(t *testing.T) {
	base := domain.Action{ID: "once", Name: "Once", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	repeat := base
	repeat.ID = "repeat"
	repeat.Name = "Repeat"
	repeat.RepeatGiftCombo = true
	rule := domain.EventRule{ID: "gift", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rose", AllActionIDs: []string{"once", "repeat"}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{base, repeat}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	nonFinal := domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerGiftSpecific, GiftID: 5655, GiftName: "Rose", GiftGroupID: 10, GiftCount: 1, GiftCoins: 982, GiftFinal: false, User: domain.UserContext{ID: "u1"}}
	engine.Process(context.Background(), nonFinal)
	if output.count() != 2 {
		t.Fatalf("expected once and repeat actions on first gift, got %d", output.count())
	}
	second := nonFinal
	second.ProviderMessageID = 2
	second.GiftCoins = 983
	engine.Process(context.Background(), second)
	if output.count() != 3 {
		t.Fatalf("expected only repeat action for the second combo increment, got %d", output.count())
	}
	third := nonFinal
	third.ProviderMessageID = 3
	third.GiftCoins = 984
	engine.Process(context.Background(), third)
	if output.count() != 4 {
		t.Fatalf("expected cumulative diamonds to add only one repeat execution, got %d", output.count())
	}
	final := nonFinal
	final.ProviderMessageID = 4
	final.GiftFinal = true
	final.GiftCount = 0
	final.GiftCoins = 984
	engine.Process(context.Background(), final)
	if output.count() != 4 {
		t.Fatalf("expected final marker to close combo without another execution, total jobs=%d", output.count())
	}
	nextCombo := nonFinal
	nextCombo.ProviderMessageID = 5
	nextCombo.GiftGroupID = 11
	nextCombo.GiftCoins = 1
	engine.Process(context.Background(), nextCombo)
	if output.count() != 6 {
		t.Fatalf("expected same gifter to execute once and repeat again for a new combo, total jobs=%d", output.count())
	}
}

func TestRepeatGiftComboRunsOncePerNewGiftDelta(t *testing.T) {
	action := domain.Action{ID: "repeat", Name: "Repeat", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100, RepeatGiftCombo: true}
	rule := domain.EventRule{ID: "gift", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rose", AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, repeatComboDelaySeconds: 0.125, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerGiftSpecific, GiftID: 5655, GiftName: "Rose", GiftGroupID: 10, GiftCount: 3, GiftCoins: 3, User: domain.UserContext{ID: "u1"}})
	if output.count() != 3 {
		t.Fatalf("expected three executions for a gift delta of three, got %d", output.count())
	}
	if got := output.first().Context[domain.ExecutionContextPacedSequenceDelaySeconds]; got != "0.125" {
		t.Fatalf("repeat combo delay=%q, want 0.125", got)
	}
}

func TestRepeatGiftComboCanDisablePacingWithoutBreakingCooldownBypass(t *testing.T) {
	action := domain.Action{
		ID: "repeat", Name: "Repeat", Enabled: true,
		Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
		RepeatGiftCombo: true, GlobalCooldown: 60, UserCooldown: 60,
	}
	rule := domain.EventRule{ID: "gift", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rose", AllActionIDs: []string{action.ID}}
	output := &fakeOverlay{}
	engine := New(&fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{
		ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerGiftSpecific,
		GiftID: 5655, GiftName: "Rose", GiftGroupID: 10, GiftCount: 3,
		User: domain.UserContext{ID: "u1"},
	})
	if output.count() != 3 {
		t.Fatalf("unpacing repeat combo queued %d jobs, want 3 despite cooldown", output.count())
	}
	output.mu.Lock()
	defer output.mu.Unlock()
	for index, job := range output.jobs {
		if marker := job.Context[domain.ExecutionContextPacedSequenceDelaySeconds]; marker != "" {
			t.Fatalf("unpacing repeat combo job %d delay=%q, want empty", index+1, marker)
		}
	}
}

func TestExecuteActionRepeatedQueuesPacedBatchThroughItsOwnCooldown(t *testing.T) {
	action := domain.Action{
		ID: "preview", Name: "Repeated Preview", Enabled: true,
		Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
		GlobalCooldown: 60, UserCooldown: 60,
	}
	output := &fakeOverlay{}
	engine := New(&fakeRepo{enabled: true, repeatComboDelaySeconds: 0.125, actions: []domain.Action{action}}, output, fakeMonitor{}, nil)
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	event := domain.NormalizedEvent{
		SessionID: domain.ActionPreviewSessionID, Simulated: true,
		User: domain.UserContext{ID: "simulated-user", UniqueID: "simulated_user"},
	}
	if err := engine.ExecuteActionRepeated(context.Background(), action.ID, event, 3); err != nil {
		t.Fatal(err)
	}
	if output.count() != 3 {
		t.Fatalf("repeated Action test queued %d jobs, want 3", output.count())
	}
	output.mu.Lock()
	defer output.mu.Unlock()
	for index, job := range output.jobs {
		if job.Context[domain.ExecutionContextPacedSequenceDelaySeconds] != "0.125" {
			t.Fatalf("repeated Action job %d is missing the configured delay", index+1)
		}
	}
}

func TestRepeatGiftComboKeepsAcceptedComboRunningThroughCooldown(t *testing.T) {
	action := domain.Action{
		ID: "repeat", Name: "Repeat", Enabled: true,
		Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
		RepeatGiftCombo: true, GlobalCooldown: 60, UserCooldown: 60,
	}
	rule := domain.EventRule{ID: "gift", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rose", AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	first := domain.NormalizedEvent{
		ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerGiftSpecific,
		GiftID: 5655, GiftName: "Rose", GiftGroupID: 10, GiftCount: 3,
		User: domain.UserContext{ID: "u1"},
	}
	engine.Process(context.Background(), first)
	if output.count() != 3 {
		t.Fatalf("accepted combo delta executed %d Actions, want 3 despite cooldown", output.count())
	}

	continued := first
	continued.ProviderMessageID = 2
	continued.GiftCount = 1
	engine.Process(context.Background(), continued)
	if output.count() != 4 {
		t.Fatalf("continued combo executed %d total Actions, want 4 despite cooldown", output.count())
	}
	final := continued
	final.ProviderMessageID = 3
	final.GiftCount = 0
	final.GiftFinal = true
	engine.Process(context.Background(), final)

	otherCombo := first
	otherCombo.ProviderMessageID = 4
	otherCombo.GiftGroupID = 11
	otherCombo.GiftCount = 1
	engine.Process(context.Background(), otherCombo)
	if output.count() != 4 {
		t.Fatalf("new combo bypassed active cooldown: total Actions=%d, want 4", output.count())
	}
	reusedGroup := first
	reusedGroup.ProviderMessageID = 5
	engine.Process(context.Background(), reusedGroup)
	if output.count() != 4 {
		t.Fatalf("finalized combo retained its cooldown bypass: total Actions=%d, want 4", output.count())
	}
}

func TestSpecificGiftRuleSuppressesMatchingMinimumCoinRule(t *testing.T) {
	specificAction := domain.Action{ID: "specific-action", Name: "Specific", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	minimumAction := domain.Action{ID: "minimum-action", Name: "Minimum", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rules := []domain.EventRule{
		{ID: "minimum", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftMinimum, Condition: "10", AllActionIDs: []string{minimumAction.ID}, Priority: 0},
		{ID: "specific", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rosa", AllActionIDs: []string{specificAction.ID}, Priority: 10},
	}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{specificAction, minimumAction}, rules: rules}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true, domain.TriggerGiftMinimum: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerGiftSpecific, GiftID: 8913, GiftName: "Rosa", GiftGroupID: 10, GiftCount: 1, GiftCoins: 10, User: domain.UserContext{ID: "u1"}})
	if output.count() != 1 {
		t.Fatalf("expected one winning gift Event, got %d Actions", output.count())
	}
	if output.first().ActionID != specificAction.ID {
		t.Fatalf("specific gift Event did not win: %+v", output.first())
	}
}

func TestHighestPrioritySpecificGiftRuleWins(t *testing.T) {
	low := domain.Action{ID: "low", Name: "Low", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	high := domain.Action{ID: "high", Name: "High", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rules := []domain.EventRule{
		{ID: "specific-low", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "8913", AllActionIDs: []string{low.ID}, Priority: 20},
		{ID: "specific-high", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rosa", AllActionIDs: []string{high.ID}, Priority: 2},
	}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{low, high}, rules: rules}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 2, SessionID: "room", Trigger: domain.TriggerGiftSpecific, GiftID: 8913, GiftName: "Rosa", GiftCount: 1, GiftCoins: 10, User: domain.UserContext{ID: "u1"}})
	if output.count() != 1 {
		t.Fatalf("expected one Specific Gift winner, got %d Actions", output.count())
	}
	if output.first().ActionID != high.ID {
		t.Fatalf("highest-priority Specific Gift Event did not win: %+v", output.first())
	}
}

func TestMinimumCoinRuleIsFallbackWhenNoSpecificGiftMatches(t *testing.T) {
	specific := domain.Action{ID: "specific", Name: "Specific", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	minimumLow := domain.Action{ID: "minimum-low", Name: "Minimum Low", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	minimumHigh := domain.Action{ID: "minimum-high", Name: "Minimum High", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rules := []domain.EventRule{
		{ID: "specific-galaxy", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Galaxy", AllActionIDs: []string{specific.ID}, Priority: 0},
		{ID: "minimum-low", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftMinimum, Condition: "1", AllActionIDs: []string{minimumLow.ID}, Priority: 20},
		{ID: "minimum-high", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftMinimum, Condition: "10", AllActionIDs: []string{minimumHigh.ID}, Priority: 2},
	}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{specific, minimumLow, minimumHigh}, rules: rules}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true, domain.TriggerGiftMinimum: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 3, SessionID: "room", Trigger: domain.TriggerGiftSpecific, GiftID: 8913, GiftName: "Rosa", GiftCount: 1, GiftCoins: 10, User: domain.UserContext{ID: "u1"}})
	if output.count() != 1 {
		t.Fatalf("expected one Minimum coin fallback, got %d Actions", output.count())
	}
	if output.first().ActionID != minimumHigh.ID {
		t.Fatalf("highest-priority Minimum coin fallback did not win: %+v", output.first())
	}
}

func TestRepeatGiftComboExecutesNewGiftIncludedInFinalEvent(t *testing.T) {
	action := domain.Action{ID: "repeat", Name: "Repeat", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100, RepeatGiftCombo: true}
	rule := domain.EventRule{ID: "gift", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rose", AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerGiftSpecific, GiftName: "Rose", GiftGroupID: 10, GiftCount: 1, GiftCoins: 2, GiftFinal: true, User: domain.UserContext{ID: "u1"}})
	if output.count() != 1 {
		t.Fatalf("expected final event containing a new gift to execute once, got %d", output.count())
	}
}

func TestFirstActivityOnlyMatchesOncePerUser(t *testing.T) {
	action := domain.Action{ID: "a", Name: "First", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "r", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFirstActivity, AllActionIDs: []string{"a"}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFirstActivity: true})
	_ = engine.Refresh(context.Background())
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "s", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "u"}})
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 2, SessionID: "s", Trigger: domain.TriggerShare, User: domain.UserContext{ID: "u"}})
	if output.count() != 1 {
		t.Fatalf("expected one first-activity job, got %d", output.count())
	}
}
