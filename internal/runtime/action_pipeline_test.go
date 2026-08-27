package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestAudioOnlyActionRunsCompletePipeline(t *testing.T) {
	player := newRecordingAudioPlayer()
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.LocalAudioPlayer = player
	})
	if err := os.MkdirAll(service.audioDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	asset := "standalone.mp3"
	if err := os.WriteFile(filepath.Join(service.audioDirectory, asset), []byte("ID3-standalone-audio"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	action, err := service.SaveAction(ctx, domain.Action{
		Name: "Standalone local sound", Enabled: true, Effects: []domain.EffectType{domain.EffectAudio},
		Screen: 1, Duration: 1, Volume: 37, EffectSettings: map[string]interface{}{"audioAsset": asset},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEventRule(ctx, domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID},
	}); err != nil {
		t.Fatal(err)
	}

	if err := service.Simulate(domain.TriggerFollow, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case playback := <-player.requests:
		if playback.Path != filepath.Join(service.audioDirectory, asset) || playback.Volume != 37 {
			t.Fatalf("audio-only playback=%+v", playback)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("audio-only Action did not reach the local audio player")
	}
}

func TestDisabledEffectConfigurationDoesNotBlockIndependentActiveEffect(t *testing.T) {
	service := newTestService(t, nil, nil)
	saved, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Independent goal", Enabled: true,
		Effects:         []domain.EffectType{domain.EffectAudio, domain.EffectPicture, domain.EffectGoal},
		DisabledEffects: []domain.EffectType{domain.EffectAudio, domain.EffectPicture},
		Screen:          1, Duration: 1, Volume: 100,
		EffectSettings: map[string]interface{}{"goalMetric": string(domain.GoalCustom1), "goalOperation": "add", "goalValue": 1},
	})
	if err != nil {
		t.Fatalf("disabled effects blocked the active Goal effect: %v", err)
	}
	if active := domain.ActiveActionEffects(saved); len(active) != 1 || active[0] != domain.EffectGoal {
		t.Fatalf("active effects=%v, want Goal only", active)
	}
}

func TestSimulatedEventRunsCompleteActionPipeline(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)
	ctx := context.Background()
	before := goalCurrentValue(t, service, domain.GoalCustom1)

	action, err := service.SaveAction(ctx, domain.Action{
		Name:     "Simulator Goal Action",
		Enabled:  true,
		Effects:  []domain.EffectType{domain.EffectGoal},
		Screen:   1,
		Duration: 1,
		Volume:   100,
		EffectSettings: map[string]interface{}{
			"goalMetric":    string(domain.GoalCustom1),
			"goalOperation": "add",
			"goalValue":     float64(2),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEventRule(ctx, domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID},
	}); err != nil {
		t.Fatal(err)
	}

	jobs := make(chan domain.ActionExecutionItem, 4)
	effects := make(chan domain.ActionEffectExecutionItem, 3)
	audits := make(chan domain.NormalizedEvent, 1)
	service.emit = func(topic string, value interface{}) {
		switch topic {
		case "action.execution":
			if item, ok := value.(domain.ActionExecutionItem); ok {
				jobs <- item
			}
		case "action.effect.execution":
			if item, ok := value.(domain.ActionEffectExecutionItem); ok {
				effects <- item
			}
		case "tiktok.audit":
			if item, ok := value.(domain.NormalizedEvent); ok {
				audits <- item
			}
		}
	}

	if err := service.Simulate(domain.TriggerFollow, ""); err != nil {
		t.Fatal(err)
	}
	jobID := ""
	for _, want := range []domain.ActionExecutionStatus{domain.ActionExecutionQueued, domain.ActionExecutionRunning, domain.ActionExecutionSuccess} {
		select {
		case item := <-jobs:
			if item.ActionID != action.ID || item.Status != want {
				t.Fatalf("job update=%+v, want action=%q status=%q", item, action.ID, want)
			}
			if jobID == "" {
				jobID = item.JobID
			} else if item.JobID != jobID {
				t.Fatalf("job lifecycle changed ID from %q to %q", jobID, item.JobID)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for job status %q", want)
		}
	}
	for _, want := range []domain.ActionExecutionStatus{domain.ActionExecutionRunning, domain.ActionExecutionSuccess} {
		select {
		case item := <-effects:
			if item.JobID != jobID || item.Effect != domain.EffectGoal || item.Status != want {
				t.Fatalf("effect update=%+v, want job=%q status=%q", item, jobID, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for Goal effect status %q", want)
		}
	}
	records := service.ActionExecutionRecords()
	if len(records) != 1 {
		t.Fatalf("execution snapshot records=%d, want 1", len(records))
	}
	if records[0].Execution.JobID != jobID || records[0].Execution.Status != domain.ActionExecutionSuccess {
		t.Fatalf("execution snapshot=%+v, want completed job %q", records[0].Execution, jobID)
	}
	if len(records[0].Effects) != 1 || records[0].Effects[0].Status != domain.ActionExecutionSuccess {
		t.Fatalf("effect snapshot=%+v, want one successful Goal effect", records[0].Effects)
	}
	if got := goalCurrentValue(t, service, domain.GoalCustom1); got != before+2 {
		t.Fatalf("custom Goal current=%d, want %d", got, before+2)
	}
	select {
	case event := <-audits:
		t.Fatalf("simulated event leaked into raw TikTok Audit Log: %+v", event)
	case <-time.After(50 * time.Millisecond):
	}
	service.ClearCloudAuth(ctx)
	if records := service.ActionExecutionRecords(); len(records) != 0 {
		t.Fatalf("execution snapshot retained %d record(s) after auth was cleared", len(records))
	}
}

func goalCurrentValue(t *testing.T, service *Service, metric domain.GoalMetric) int64 {
	t.Helper()
	goals, err := service.ListGoals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range goals {
		if goal.Metric == metric {
			return goal.Current
		}
	}
	t.Fatalf("Goal %q was not found", metric)
	return 0
}
