package runtime

import (
	"context"
	"testing"

	"LiveFlowStudio/internal/domain"
)

func TestExecuteEffectsReportsEachResultAndContinuesAfterFailure(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)
	updates := make(chan domain.ActionEffectExecutionItem, 4)
	service.emit = func(topic string, value interface{}) {
		if topic != "action.effect.execution" {
			return
		}
		item, ok := value.(domain.ActionEffectExecutionItem)
		if ok {
			updates <- item
		}
	}

	job := domain.ExecutionJob{
		ID:      "mixed-job",
		Name:    "Mixed Action",
		Effects: []domain.EffectType{domain.EffectAudio, domain.EffectGoal},
		Settings: map[string]interface{}{
			"goalMetric":    string(domain.GoalCustom1),
			"goalOperation": "add",
			"goalValue":     float64(1),
		},
	}
	if err := service.executeEffects(context.Background(), job); err == nil {
		t.Fatal("missing audio should make the job fail")
	}

	want := []struct {
		effect domain.EffectType
		status domain.ActionExecutionStatus
	}{
		{domain.EffectAudio, domain.ActionExecutionRunning},
		{domain.EffectAudio, domain.ActionExecutionFailed},
		{domain.EffectGoal, domain.ActionExecutionRunning},
		{domain.EffectGoal, domain.ActionExecutionSuccess},
	}
	for index, expected := range want {
		item := <-updates
		if item.JobID != job.ID || item.EffectIndex != index/2 || item.Effect != expected.effect || item.Status != expected.status {
			t.Fatalf("update %d=%+v, want effect=%q status=%q", index, item, expected.effect, expected.status)
		}
	}
}
