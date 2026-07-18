package cloudoverlay_test

import (
	"context"
	"os"
	"testing"
	"time"

	"LiveFlowStudio/internal/accesscontrol"
	"LiveFlowStudio/internal/cloudoverlay"
	"LiveFlowStudio/internal/domain"
)

func TestLiveSupabaseBroadcastWhenRequested(t *testing.T) {
	if os.Getenv("LIVEFLOW_TEST_CLOUD_OVERLAY") != "1" {
		t.Skip("set LIVEFLOW_TEST_CLOUD_OVERLAY=1 to send a transient test broadcast")
	}
	publisher, err := cloudoverlay.New(accesscontrol.DefaultProjectURL, accesscontrol.DefaultPublishableKey, cloudoverlay.DefaultBaseURL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = publisher.Publish(ctx, "waletagensi", domain.ExecutionJob{
		ID: "integration-" + time.Now().UTC().Format("20060102150405.000000000"),
		Screen: 1, Duration: 10, Volume: 100,
		Effects:  []domain.EffectType{domain.EffectAnimation, domain.EffectAlert},
		Settings: map[string]interface{}{"animation": "Hearts", "alertText": "Cloud overlay connection successful!", "alertColor": "#ffffff"},
		Context:  map[string]string{"username": "waletagensi"}, CreatedAt: time.Now().UTC(),
	}, 20)
	if err != nil {
		t.Fatal(err)
	}
}
