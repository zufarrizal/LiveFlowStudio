package engine

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

type fakeRepo struct {
	enabled  bool
	actions  []domain.Action
	rules    []domain.EventRule
	balances map[string]int64
	levels   map[string]int
	setup    domain.SetupSettings
}

func (f *fakeRepo) ActionsEnabled(context.Context) (bool, error)               { return f.enabled, nil }
func (f *fakeRepo) ListActions(context.Context) ([]domain.Action, error)       { return f.actions, nil }
func (f *fakeRepo) ListEventRules(context.Context) ([]domain.EventRule, error) { return f.rules, nil }
func (f *fakeRepo) SetupSettings(context.Context) (domain.SetupSettings, error) {
	if f.setup.CurrencyName == "" {
		return domain.DefaultSetupSettings(), nil
	}
	return f.setup, nil
}
func (f *fakeRepo) AdjustPoints(_ context.Context, user string, add, remove int64, _ bool) (int64, error) {
	if f.balances == nil {
		f.balances = map[string]int64{}
	}
	f.balances[user] += add - remove
	return f.balances[user], nil
}
func (f *fakeRepo) PointBalance(_ context.Context, user string) (int64, error) {
	return f.balances[user], nil
}
func (f *fakeRepo) PointLevel(_ context.Context, user string) (int, error) {
	return f.levels[user], nil
}

type fakeOverlay struct {
	mu   sync.Mutex
	jobs []domain.ExecutionJob
}

func (f *fakeOverlay) Enqueue(job domain.ExecutionJob) error {
	f.mu.Lock()
	f.jobs = append(f.jobs, job)
	f.mu.Unlock()
	return nil
}
func (f *fakeOverlay) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.jobs) }
func (f *fakeOverlay) first() domain.ExecutionJob {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jobs[0]
}

type fakeMonitor struct{}

func (fakeMonitor) Add(string, string, string, string) {}

func TestFollowExecutesOnceAndDropsDuplicate(t *testing.T) {
	action := domain.Action{ID: "a1", Name: "Welcome", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100, EffectSettings: map[string]interface{}{"alertText": "Hello {username}!", "alertColor": "#ffffff"}}
	rule := domain.EventRule{ID: "r1", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{"a1"}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}, levels: map[string]int{}}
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

func TestPCOnlyEffectDoesNotEnterOverlayQueue(t *testing.T) {
	action := domain.Action{ID: "tts", Name: "Speak", Enabled: true, Effects: []domain.EffectType{domain.EffectTTS}, Screen: 1, Duration: 1, Volume: 100}
	rule := domain.EventRule{ID: "rule", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{"tts"}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}, levels: map[string]int{}}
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
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}, levels: map[string]int{}}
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

func TestGiftComboRepeatModesUseDeltaAndResetAtFinal(t *testing.T) {
	base := domain.Action{ID: "once", Name: "Once", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	repeat := base
	repeat.ID = "repeat"
	repeat.Name = "Repeat"
	repeat.RepeatGiftCombo = true
	rule := domain.EventRule{ID: "gift", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rose", AllActionIDs: []string{"once", "repeat"}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{base, repeat}, rules: []domain.EventRule{rule}, levels: map[string]int{}}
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
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}, levels: map[string]int{}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerGiftSpecific: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerGiftSpecific, GiftID: 5655, GiftName: "Rose", GiftGroupID: 10, GiftCount: 3, GiftCoins: 3, User: domain.UserContext{ID: "u1"}})
	if output.count() != 3 {
		t.Fatalf("expected three executions for a gift delta of three, got %d", output.count())
	}
}

func TestSpecificGiftRuleSuppressesMatchingMinimumCoinRule(t *testing.T) {
	specificAction := domain.Action{ID: "specific-action", Name: "Specific", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	minimumAction := domain.Action{ID: "minimum-action", Name: "Minimum", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100}
	rules := []domain.EventRule{
		{ID: "minimum", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftMinimum, Condition: "10", AllActionIDs: []string{minimumAction.ID}, Priority: 0},
		{ID: "specific", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific, Condition: "Rosa", AllActionIDs: []string{specificAction.ID}, Priority: 10},
	}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{specificAction, minimumAction}, rules: rules, levels: map[string]int{}}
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
	repo := &fakeRepo{enabled: true, actions: []domain.Action{low, high}, rules: rules, levels: map[string]int{}}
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
	repo := &fakeRepo{enabled: true, actions: []domain.Action{specific, minimumLow, minimumHigh}, rules: rules, levels: map[string]int{}}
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
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}, levels: map[string]int{}}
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
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}, levels: map[string]int{}}
	output := &fakeOverlay{}
	engine := New(repo, output, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFirstActivity: true})
	_ = engine.Refresh(context.Background())
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "s", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "u"}})
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 2, SessionID: "s", Trigger: domain.TriggerShare, User: domain.UserContext{ID: "u"}})
	if output.count() != 1 {
		t.Fatalf("expected one first-activity job, got %d", output.count())
	}
}

func TestAutomaticPointsUsesSubscriberBonusAndFractionCarry(t *testing.T) {
	settings := domain.DefaultSetupSettings()
	settings.PointsPerShareEnabled = true
	settings.PointsPerShare = 1.5
	settings.SubscriberBonusPercent = 100
	repo := &fakeRepo{enabled: true, balances: map[string]int64{}, levels: map[string]int{}, setup: settings}
	engine := New(repo, &fakeOverlay{}, fakeMonitor{}, domain.CapabilitySet{domain.TriggerShare: true})
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	event := domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "s", Trigger: domain.TriggerShare, User: domain.UserContext{ID: "subscriber", Subscriber: true}}
	engine.Process(context.Background(), event)
	if repo.balances["subscriber"] != 3 {
		t.Fatalf("expected subscriber to receive 3 points, got %d", repo.balances["subscriber"])
	}
	settings.SubscriberBonusPercent = 0
	settings.PointsPerShare = 0.5
	repo.setup = settings
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	event.User = domain.UserContext{ID: "fractional"}
	event.ProviderMessageID = 2
	engine.Process(context.Background(), event)
	event.ProviderMessageID = 3
	engine.Process(context.Background(), event)
	if repo.balances["fractional"] != 1 {
		t.Fatalf("expected fractional carry to award one point, got %d", repo.balances["fractional"])
	}
}

func TestPointsAwardedObserverIncludesActionPoints(t *testing.T) {
	action := domain.Action{ID: "points", Name: "Award Points", Enabled: true, Effects: []domain.EffectType{domain.EffectTTS}, Screen: 1, Duration: 1, Volume: 100, PointsAdd: 5}
	rule := domain.EventRule{ID: "follow-points", Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID}}
	repo := &fakeRepo{enabled: true, actions: []domain.Action{action}, rules: []domain.EventRule{rule}, balances: map[string]int64{}, levels: map[string]int{}}
	engine := New(repo, &fakeOverlay{}, fakeMonitor{}, domain.CapabilitySet{domain.TriggerFollow: true})
	var awarded int64
	engine.SetPointsAwardedObserver(func(_ context.Context, value int64) { awarded += value })
	if err := engine.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.Process(context.Background(), domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "viewer"}})
	if awarded != 5 {
		t.Fatalf("points observer received %d, want 5", awarded)
	}
}
