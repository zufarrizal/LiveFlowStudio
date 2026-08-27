package hostcounter

import (
	"context"
	"net/http"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

func TestGiftFinalSnapshotAndDeduplication(t *testing.T) {
	server := newServer(context.Background(), "127.0.0.1:0", "test-token")
	server.SessionStarted("room-1", "creator", time.Now())
	event := domain.NormalizedEvent{
		ProviderMessageID: 10,
		SessionID:         "room-1",
		ReceivedAt:        time.Now(),
		Trigger:           domain.TriggerGiftSpecific,
		GiftCoins:         25,
		GiftFinal:         true,
	}
	server.GiftFinal(event)
	server.GiftFinal(event)
	server.mu.RLock()
	snapshot := server.snapshotLocked(false)
	server.mu.RUnlock()
	if snapshot.Data.SessionCoinsTotal != 25 {
		t.Fatalf("duplicate gift changed the total: %+v", snapshot.Data)
	}
	if snapshot.Data.RoomID != "room-1" || snapshot.Data.TikTokUsername != "creator" {
		t.Fatalf("snapshot lost session identity: %+v", snapshot.Data)
	}

	server.SetState("disconnected")
	server.SessionStarted("room-1", "creator", time.Now())
	server.mu.RLock()
	reconnected := server.snapshotLocked(false)
	server.mu.RUnlock()
	if reconnected.Data.SessionCoinsTotal != 25 || reconnected.Data.LiveState != "connected" {
		t.Fatalf("same-room reconnect did not preserve state: %+v", reconnected.Data)
	}
}

func TestHistoricalSimulatedAndNonFinalGiftsAreIgnored(t *testing.T) {
	server := newServer(context.Background(), "127.0.0.1:0", "test-token")
	server.SessionStarted("room-1", "creator", time.Now())
	base := domain.NormalizedEvent{SessionID: "room-1", Trigger: domain.TriggerGiftSpecific, GiftCoins: 50, GiftFinal: true}
	for _, event := range []domain.NormalizedEvent{
		func() domain.NormalizedEvent { value := base; value.Historical = true; return value }(),
		func() domain.NormalizedEvent { value := base; value.Simulated = true; return value }(),
		func() domain.NormalizedEvent { value := base; value.GiftFinal = false; return value }(),
		func() domain.NormalizedEvent { value := base; value.SessionID = "old-room"; return value }(),
	} {
		server.GiftFinal(event)
	}
	server.mu.RLock()
	total := server.coinsTotal
	server.mu.RUnlock()
	if total != 0 {
		t.Fatalf("ignored gifts changed total to %d", total)
	}
}

func TestSnapshotEndpointRequiresBearerToken(t *testing.T) {
	server := newServer(context.Background(), "127.0.0.1:0", "test-token")
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close(context.Background()) })
	request, _ := http.NewRequest(http.MethodGet, "http://"+server.Address()+"/api/host-counter/v1/snapshot", nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated snapshot returned %d", response.StatusCode)
	}
	request, _ = http.NewRequest(http.MethodGet, "http://"+server.Address()+"/api/host-counter/v1/snapshot", nil)
	request.Header.Set("Authorization", "Bearer test-token")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("authenticated snapshot returned %d", response.StatusCode)
	}
}
