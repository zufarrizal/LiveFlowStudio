package runtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"LiveFlowStudio/internal/cloudoverlay"
	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/localsecrets"
	"LiveFlowStudio/internal/store"
	"LiveFlowStudio/internal/tiktok"
	livehttp "github.com/PirateTok/live-go/http"
	"github.com/gorilla/websocket"
)

const testOverlayID = "48372615"

func openTestService(t *testing.T, emit func(string, interface{}), configure func(*Options)) *Service {
	t.Helper()
	options := Options{
		DatabasePath:   filepath.Join(t.TempDir(), "runtime.db"),
		OverlayAddress: "127.0.0.1:0",
	}
	if configure != nil {
		configure(&options)
	}
	service, err := NewWithOptions(context.Background(), emit, options)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func openTestServiceAt(t *testing.T, databasePath string) *Service {
	t.Helper()
	return openTestService(t, nil, func(options *Options) {
		options.DatabasePath = databasePath
	})
}

func newTestService(t *testing.T, emit func(string, interface{}), configure func(*Options)) *Service {
	t.Helper()
	service := openTestService(t, emit, configure)
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Errorf("close test service: %v", err)
		}
	})
	return service
}

func newAuthorizedTestService(t *testing.T, emit func(string, interface{}), configure func(*Options)) *Service {
	t.Helper()
	service := newTestService(t, emit, configure)
	authorizeServiceForTest(t, service)
	return service
}

func authorizeServiceForTest(t *testing.T, service *Service) {
	t.Helper()
	service.mu.Lock()
	service.authRequired = true
	service.authorizedUsername = "test_creator"
	service.setupUsername = "test_creator"
	service.mu.Unlock()
	if err := service.refreshEngine(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func serveTestSupabaseAssignment(writer http.ResponseWriter, request *http.Request, token, userID, username string) bool {
	if request.URL.Path != "/auth/v1/user" && request.URL.Path != "/api/account/access" {
		return false
	}
	if request.Header.Get("Authorization") != "Bearer "+token {
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return true
	}
	switch request.URL.Path {
	case "/auth/v1/user":
		_ = json.NewEncoder(writer).Encode(map[string]string{"id": userID})
	case "/api/account/access":
		_ = json.NewEncoder(writer).Encode(map[string]interface{}{"tiktok_username": username, "overlay_id": testOverlayID, "active": true, "expired": false, "session_active": true})
	}
	return true
}

func TestServiceFailsClosedBeforeAuthenticatedAssignment(t *testing.T) {
	service := newTestService(t, nil, nil)

	access, err := service.CheckTikTokUsernameAccess(context.Background(), "waletagensi")
	if err != nil {
		t.Fatal(err)
	}
	if access.Allowed {
		t.Fatal("unauthenticated username was allowed")
	}
	if err := service.SetActionsEnabled(context.Background(), true); err == nil {
		t.Fatal("unauthenticated runtime enabled the action engine")
	}
	if err := service.SetRepeatGiftComboDelaySeconds(context.Background(), "preset", 0.125); err == nil {
		t.Fatal("unauthenticated runtime changed the repeat combo delay")
	}
	if err := service.Simulate(domain.TriggerFollow, ""); err == nil {
		t.Fatal("unauthenticated runtime accepted an event simulation")
	}
	if err := service.Enqueue(domain.ExecutionJob{ID: "unauthorized", Screen: 1}); err == nil {
		t.Fatal("unauthenticated runtime accepted an overlay job")
	}
	if _, err := service.AdjustGoal(context.Background(), domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "increment", Value: 1}); err == nil {
		t.Fatal("unauthenticated runtime accepted a goal update")
	}
}

func TestServiceResetAllGoalsReturnsUpdatedSnapshot(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)

	for _, metric := range []domain.GoalMetric{domain.GoalLikes, domain.GoalCustom2} {
		if _, err := service.AdjustGoal(context.Background(), domain.GoalAdjustment{Metric: metric, Operation: "set", Value: 19}); err != nil {
			t.Fatal(err)
		}
	}
	beforeReset, err := service.ListGoals(context.Background())
	if err != nil || len(beforeReset) == 0 {
		t.Fatalf("load Goals before reset: goals=%d err=%v", len(beforeReset), err)
	}
	goals, err := service.ResetAllGoals(context.Background(), beforeReset[0].PresetID)
	if err != nil {
		t.Fatal(err)
	}
	if len(goals) != 9 {
		t.Fatalf("unexpected goal count: %d", len(goals))
	}
	for _, goal := range goals {
		if goal.Current != 0 || goal.Hidden {
			t.Fatalf("goal was not reset: %+v", goal)
		}
	}
}

func TestServiceProcessesSimulatedEventWithoutPersistingEvents(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "app.db")
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.DatabasePath = databasePath
	})

	status, err := service.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Ready || status.DatabasePath != databasePath {
		t.Fatalf("unexpected backend status: %+v", status)
	}
	if strings.HasSuffix(status.OverlayAddress, ":0") {
		t.Fatalf("overlay did not publish its bound address: %s", status.OverlayAddress)
	}

	action, err := service.SaveAction(context.Background(), domain.Action{
		Name:                       "Follow Alert",
		Enabled:                    true,
		Effects:                    []domain.EffectType{domain.EffectAlert},
		Screen:                     1,
		Duration:                   1,
		Volume:                     100,
		Fade:                       true,
		LegacyRepeatGiftComboDelay: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.SaveEventRule(context.Background(), domain.EventRule{
		Active:       true,
		Audience:     domain.AudienceEveryone,
		Trigger:      domain.TriggerFollow,
		AllActionIDs: []string{action.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Simulate(domain.TriggerFollow, ""); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, item := range service.MonitorItems() {
			if item.Title == "Action executed" && item.Detail == action.Name {
				screens := service.ListOverlayScreens()
				if screens[0].QueueDepth != 1 {
					t.Fatalf("expected one in-memory overlay job, got %+v", screens[0])
				}
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("simulated follow event was not processed")
}

func TestTikTokAuditEmitsOnlyLiveEventsWithoutPersistence(t *testing.T) {
	auditEvents := make(chan domain.NormalizedEvent, 2)
	service := newTestService(t, func(topic string, data interface{}) {
		if topic != "tiktok.audit" {
			return
		}
		if event, ok := data.(domain.NormalizedEvent); ok {
			auditEvents <- event
		}
	}, nil)
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "connected"})

	liveEvent := domain.NormalizedEvent{
		ProviderMessageID: 42,
		SessionID:         "room-1",
		ReceivedAt:        time.Now().UTC(),
		Trigger:           domain.TriggerGiftSpecific,
		User:              domain.UserContext{UniqueID: "viewer"},
		GiftID:            5655,
		GiftName:          "Rose",
		GiftCount:         2,
		GiftCoins:         2,
	}
	service.ingest <- liveEvent
	select {
	case received := <-auditEvents:
		if received.ProviderMessageID != liveEvent.ProviderMessageID || received.GiftName != "Rose" {
			t.Fatalf("unexpected audit event: %+v", received)
		}
	case <-time.After(time.Second):
		t.Fatal("live TikTok event was not emitted to the transient audit stream")
	}

	service.ingest <- domain.NormalizedEvent{Trigger: domain.TriggerFollow, Simulated: true}
	select {
	case event := <-auditEvents:
		t.Fatalf("simulated event entered the TikTok audit stream: %+v", event)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestTikTokIngestAndMinecraftActionsRunConcurrently(t *testing.T) {
	auditEvents := make(chan domain.NormalizedEvent, 4)
	service := newAuthorizedTestService(t, func(topic string, data interface{}) {
		if topic == "tiktok.audit" {
			if event, ok := data.(domain.NormalizedEvent); ok {
				auditEvents <- event
			}
		}
	}, nil)
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Slow Minecraft", Enabled: true, Effects: []domain.EffectType{domain.EffectMinecraft},
		Screen: 1, Duration: 1, Volume: 100, EffectSettings: map[string]interface{}{"minecraft": "say {username}"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEventRule(context.Background(), domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow, AllActionIDs: []string{action.ID},
	}); err != nil {
		t.Fatal(err)
	}
	started := make(chan string, 2)
	release := make(chan struct{})
	service.engine.SetEffectExecutor(func(ctx context.Context, job domain.ExecutionJob) error {
		started <- job.Context["username"]
		if job.Context["username"] == "first" {
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "connected"})
	service.ingest <- domain.NormalizedEvent{ProviderMessageID: 1, SessionID: "room-1", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "first", UniqueID: "first"}}
	if got := waitDispatchStart(t, started); got != "first" {
		t.Fatalf("first Action user=%q", got)
	}
	service.ingest <- domain.NormalizedEvent{ProviderMessageID: 2, SessionID: "room-1", Trigger: domain.TriggerFollow, User: domain.UserContext{ID: "second", UniqueID: "second"}}

	deadline := time.After(time.Second)
	for {
		select {
		case event := <-auditEvents:
			if event.ProviderMessageID == 2 {
				goto secondReceived
			}
		case <-deadline:
			t.Fatal("second TikTok event was blocked by the running Minecraft Action")
		}
	}

secondReceived:
	if got := waitDispatchStart(t, started); got != "second" {
		t.Fatalf("parallel Action user=%q", got)
	}
	close(release)
}

func TestSupabaseAuthAssignmentLocksSetupUsername(t *testing.T) {
	cloud := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if serveTestSupabaseAssignment(writer, request, "supabase-jwt", "user-1", "waletagensi") {
			return
		}
		http.NotFound(writer, request)
	}))
	defer cloud.Close()
	service := newTestService(t, nil, func(options *Options) {
		options.SupabaseURL = cloud.URL
		options.SupabasePublishableKey = "publishable-test-key"
		options.CloudOverlayURL = cloud.URL
	})

	if err := service.ConfigureCloudAuth(context.Background(), "supabase-jwt", "user-1", "@@WaletAgensi", testOverlayID); err != nil {
		t.Fatal(err)
	}
	service.mu.RLock()
	catalogUsername := service.eventCatalog.Username
	catalogVersion := service.catalogVersion
	service.mu.RUnlock()
	if catalogUsername != "waletagensi" || catalogVersion == 0 {
		t.Fatalf("successful auth did not schedule the assigned gift catalog: username=%q version=%d", catalogUsername, catalogVersion)
	}
	access, err := service.CheckTikTokUsernameAccess(context.Background(), "waletagensi")
	if err != nil || !access.Allowed {
		t.Fatalf("assigned username should be allowed: %+v, %v", access, err)
	}
	access, err = service.CheckTikTokUsernameAccess(context.Background(), "someone-else")
	if err != nil || access.Allowed {
		t.Fatalf("different username should be denied: %+v, %v", access, err)
	}

	settings, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.TikTokUsername = "someone-else"
	saved, err := service.SaveSetupSettings(context.Background(), settings)
	if err != nil {
		t.Fatal(err)
	}
	if saved.TikTokUsername != "waletagensi" {
		t.Fatalf("setup username was not locked to the Admin assignment: %+v", saved)
	}
}

func TestGoalProgressFromSimulatorAndActionPersistsInSQLite(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "goals.db")
	service := openTestServiceAt(t, databasePath)
	authorizeServiceForTest(t, service)

	if err := service.Simulate(domain.TriggerLikes, "23"); err != nil {
		service.Close()
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		goals, listErr := service.ListGoals(context.Background())
		if listErr != nil {
			service.Close()
			t.Fatal(listErr)
		}
		for _, goal := range goals {
			if goal.Metric == domain.GoalLikes && goal.Current == 23 {
				goto likesUpdated
			}
		}
		if time.Now().After(deadline) {
			service.Close()
			t.Fatal("simulated likes did not update the Like Goal")
		}
		time.Sleep(10 * time.Millisecond)
	}

likesUpdated:
	if err := service.executeEffects(context.Background(), domain.ExecutionJob{
		Name: "Increase Custom Goal", Effects: []domain.EffectType{domain.EffectGoal},
		Settings: map[string]interface{}{"goalMetric": "custom2", "goalOperation": "add", "goalValue": float64(7)},
	}); err != nil {
		service.Close()
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openTestServiceAt(t, databasePath)
	defer reopened.Close()
	goals, err := reopened.ListGoals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[domain.GoalMetric]int64{domain.GoalLikes: 23, domain.GoalCustom2: 7}
	for _, goal := range goals {
		if value, ok := want[goal.Metric]; ok {
			if goal.Current != value {
				t.Fatalf("goal %s current=%d, want %d", goal.Metric, goal.Current, value)
			}
			delete(want, goal.Metric)
		}
	}
	if len(want) != 0 {
		t.Fatalf("persisted goals were not found: %+v", want)
	}
}

func TestGoalRealtimeUpdatesEmitWithoutCloudOverlayAndCanReset(t *testing.T) {
	updates := make(chan []domain.GoalOverlay, 16)
	service := newAuthorizedTestService(t, func(topic string, data interface{}) {
		if topic != "goals.updated" {
			return
		}
		goals, ok := data.([]domain.GoalOverlay)
		if !ok {
			return
		}
		select {
		case updates <- goals:
		default:
		}
	}, nil)

	if err := service.Simulate(domain.TriggerLikes, "17"); err != nil {
		t.Fatal(err)
	}
	waitForGoalValue(t, updates, domain.GoalLikes, 17)

	reset, err := service.AdjustGoal(context.Background(), domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "reset"})
	if err != nil {
		t.Fatal(err)
	}
	if reset.Current != 0 || reset.Target != reset.InitialTarget || reset.Hidden {
		t.Fatalf("reset goal=%+v, want current=0, initial target, and visible", reset)
	}
	waitForGoalValue(t, updates, domain.GoalLikes, 0)
}

func TestGoalProgressTracksNormalizedLiveEvents(t *testing.T) {
	service := newTestService(t, nil, nil)

	for _, event := range []domain.NormalizedEvent{
		{Trigger: domain.TriggerLikes, LikeCount: 23, LikeTotal: 1234},
		{Trigger: domain.TriggerShare, ShareTotal: 18, FollowTotal: 9},
		{Trigger: domain.TriggerFollow, ShareTotal: 18, FollowTotal: 9},
		{Trigger: domain.TriggerSubscribe},
		{Trigger: domain.TriggerGiftSpecific, GiftCoins: 25, GiftFinal: true},
		{Trigger: domain.TriggerViewerCount, ViewerCount: 321},
	} {
		service.processGoalEvent(event)
	}

	want := map[domain.GoalMetric]int64{
		domain.GoalLikes: 1234, domain.GoalShares: 18, domain.GoalFollows: 9,
		domain.GoalSubscribers: 1, domain.GoalCoins: 25, domain.GoalViewers: 321,
	}
	goals, err := service.ListGoals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range goals {
		if value, ok := want[goal.Metric]; ok {
			if goal.Current != value {
				t.Fatalf("goal %s current=%d, want %d", goal.Metric, goal.Current, value)
			}
			delete(want, goal.Metric)
		}
	}
	if len(want) != 0 {
		t.Fatalf("live goal metrics were not updated: %+v", want)
	}
}

func TestLiveLikeGoalPacketsAreCoalescedWithoutLosingTotals(t *testing.T) {
	service := newTestService(t, nil, nil)
	service.queueLikeGoal(domain.NormalizedEvent{Trigger: domain.TriggerLikes, SessionID: "room-1", LikeCount: 4})
	service.queueLikeGoal(domain.NormalizedEvent{Trigger: domain.TriggerLikes, SessionID: "room-1", LikeCount: 5, LikeTotal: 100})
	service.queueLikeGoal(domain.NormalizedEvent{Trigger: domain.TriggerLikes, SessionID: "room-1", LikeCount: 3})
	service.flushLikeGoal()
	goal, err := service.store.Goal(context.Background(), domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	if goal.Current != 103 {
		t.Fatalf("coalesced Like Goal current=%d, want 103", goal.Current)
	}
}

func TestRoomSnapshotSynchronizesEveryAvailableActiveGoal(t *testing.T) {
	service := newTestService(t, nil, nil)
	service.processGoalEvent(domain.NormalizedEvent{
		Trigger: domain.TriggerViewerCount, LikeTotal: 12_345, ShareTotal: 89, FollowTotal: 45, ViewerCount: 67,
	})

	want := map[domain.GoalMetric]int64{
		domain.GoalLikes: 12_345, domain.GoalShares: 89, domain.GoalFollows: 45, domain.GoalViewers: 67,
	}
	goals, err := service.store.ListGoals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range goals {
		if value, ok := want[goal.Metric]; ok {
			if goal.Current != value {
				t.Fatalf("snapshot goal %s current=%d, want %d", goal.Metric, goal.Current, value)
			}
			delete(want, goal.Metric)
		}
	}
	if len(want) != 0 {
		t.Fatalf("room snapshot did not update metrics: %+v", want)
	}
}

func TestLikeGoalInitialTotalCatchesUpWithoutReplayingHistoricalMilestones(t *testing.T) {
	service := newTestService(t, nil, nil)
	goal, err := service.store.Goal(context.Background(), domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	goal.Target = 100_000
	goal.InitialTarget = 100_000
	goal.IncreaseBy = 100_000
	goal.WhenReached = domain.GoalIncrease
	if _, err := service.store.SaveGoal(context.Background(), goal); err != nil {
		t.Fatal(err)
	}

	service.processGoalEvent(domain.NormalizedEvent{Trigger: domain.TriggerLikes, LikeTotal: 1_000_000})
	synced, err := service.store.Goal(context.Background(), domain.GoalLikes)
	if err != nil || synced.Current != 1_000_000 || synced.Target != 1_100_000 {
		t.Fatalf("initial total was not synchronized: goal=%+v err=%v", synced, err)
	}

	service.processGoalEvent(domain.NormalizedEvent{Trigger: domain.TriggerLikes, LikeTotal: 1_100_000})
	advanced, err := service.store.Goal(context.Background(), domain.GoalLikes)
	if err != nil || advanced.Current != 1_100_000 || advanced.Target != 1_200_000 {
		t.Fatalf("next live milestone did not advance: goal=%+v err=%v", advanced, err)
	}
}

func TestSavingGoalImmediatelyCatchesTargetUpToCurrentLiveTotal(t *testing.T) {
	service := newTestService(t, nil, nil)
	ctx := context.Background()
	goal, err := service.store.Goal(ctx, domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	goal.Target = 2_000_000
	goal.InitialTarget = 2_000_000
	if _, err := service.store.SaveGoal(ctx, goal); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.store.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "sync", Value: 1_000_000}); err != nil {
		t.Fatal(err)
	}

	goal, err = service.store.Goal(ctx, domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	goal.Target = 100_000
	goal.InitialTarget = 100_000
	goal.IncreaseBy = 100_000
	goal.WhenReached = domain.GoalIncrease
	saved, err := service.SaveGoal(ctx, goal)
	if err != nil || saved.Current != 1_000_000 || saved.Target != 1_100_000 {
		t.Fatalf("saved goal did not catch up immediately: goal=%+v err=%v", saved, err)
	}
}

func TestTikTokReconnectPreservesGoalsForSameRoomAndResetsNewRoom(t *testing.T) {
	service := newTestService(t, nil, nil)
	ctx := context.Background()
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "connected"})
	goals, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := make(map[domain.GoalMetric]int64, len(goals))
	preservedTargets := make(map[domain.GoalMetric]int64, len(goals))
	for index, goal := range goals {
		goal.InitialTarget = int64(10_000 + index)
		goal.Target = 1_100_000 + int64(index)
		goal.Current = 1_000_000
		goal.Hidden = true
		want[goal.Metric] = goal.InitialTarget
		preservedTargets[goal.Metric] = goal.Target
		if _, err := service.store.SaveGoal(ctx, goal); err != nil {
			t.Fatal(err)
		}
	}

	service.handleLifecycle(tiktok.Lifecycle{State: "disconnected", SessionID: "room-1", Detail: "connection stopped"})
	preserved, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range preserved {
		if goal.Current != 1_000_000 || goal.Target != preservedTargets[goal.Metric] || !goal.Hidden {
			t.Fatalf("disconnect did not preserve same-session goal: %+v", goal)
		}
	}

	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "connected"})
	sameRoom, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range sameRoom {
		if goal.Current != 1_000_000 {
			t.Fatalf("same room reconnect reset goal: %+v", goal)
		}
	}

	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-2", Detail: "connected"})
	reset, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range reset {
		if goal.Current != 0 || goal.Target != want[goal.Metric] || goal.InitialTarget != want[goal.Metric] || goal.Hidden {
			t.Fatalf("new room did not restore goal: %+v", goal)
		}
	}
}

func TestTikTokReconnectPreservesWidgetsForSameRoomAndResetsNewRoom(t *testing.T) {
	service := newTestService(t, nil, nil)
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "connected"})
	service.processOverlayWidgetEvent(domain.NormalizedEvent{
		ProviderMessageID: 1,
		SessionID:         "room-1",
		Trigger:           domain.TriggerChat,
		Comment:           "keep this chat",
		User:              domain.UserContext{ID: "100", UniqueID: "naya", Nickname: "Naya"},
	})
	assertChatCount := func(want int) {
		t.Helper()
		for _, state := range service.ListOverlayWidgetStates() {
			if state.Kind == domain.WidgetChat && len(state.Entries) != want {
				t.Fatalf("chat entries=%d want=%d: %+v", len(state.Entries), want, state.Entries)
			}
		}
	}
	assertChatCount(1)

	service.handleLifecycle(tiktok.Lifecycle{State: "disconnected", SessionID: "room-1", Detail: "temporary disconnect"})
	assertChatCount(1)
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "reconnected"})
	assertChatCount(1)

	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-2", Detail: "new LIVE"})
	assertChatCount(0)
}

func TestTikTokReconnectAfterRestartRestoresSameRoomGoal(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "same-room.db")
	ctx := context.Background()
	first := openTestServiceAt(t, databasePath)
	first.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "connected"})
	if _, _, err := first.store.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "set", Value: 15_902}); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second := openTestServiceAt(t, databasePath)
	defer second.Close()
	second.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "connected"})
	goal, err := second.store.Goal(ctx, domain.GoalLikes)
	if err != nil || goal.Current != 15_902 {
		t.Fatalf("same-room restart did not restore Like Goal: goal=%+v err=%v", goal, err)
	}
}

func TestTikTokConnectAdoptsLegacyProgressWithoutStoredRoom(t *testing.T) {
	service := newTestService(t, nil, nil)
	ctx := context.Background()
	if _, _, err := service.store.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "set", Value: 15_977}); err != nil {
		t.Fatal(err)
	}
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-legacy", Detail: "connected"})
	goal, err := service.store.Goal(ctx, domain.GoalLikes)
	if err != nil || goal.Current != 15_977 {
		t.Fatalf("legacy Like Goal was erased: goal=%+v err=%v", goal, err)
	}
	if sessionID, err := service.store.LiveSessionID(ctx); err != nil || sessionID != "room-legacy" {
		t.Fatalf("legacy room adoption=%q err=%v", sessionID, err)
	}
}

func TestInactiveGoalsIgnoreLiveUpdatesAndResyncWhenReactivated(t *testing.T) {
	service := newTestService(t, nil, nil)
	ctx := context.Background()
	goals, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range goals {
		goal.Active = false
		if _, err := service.SaveGoal(ctx, goal); err != nil {
			t.Fatal(err)
		}
		service.adjustGoalFromEvent(ctx, goal.Metric, "add", 100, domain.NormalizedEvent{})
	}
	inactive, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range inactive {
		if goal.Current != 0 {
			t.Fatalf("inactive goal processed a live update: %+v", goal)
		}
	}

	likes, err := service.store.Goal(ctx, domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	likes.Active = true
	likes.InitialTarget = 100_000
	likes.Target = 100_000
	likes.IncreaseBy = 100_000
	likes.WhenReached = domain.GoalIncrease
	if _, err := service.SaveGoal(ctx, likes); err != nil {
		t.Fatal(err)
	}
	service.processGoalEvent(domain.NormalizedEvent{Trigger: domain.TriggerLikes, LikeTotal: 1_000_000})
	reactivated, err := service.store.Goal(ctx, domain.GoalLikes)
	if err != nil || reactivated.Current != 1_000_000 || reactivated.Target != 1_100_000 {
		t.Fatalf("reactivated goal did not resync: goal=%+v err=%v", reactivated, err)
	}
}

func TestInactiveOverlayWidgetIsRemovedFromRealtimeTargets(t *testing.T) {
	service := newTestService(t, nil, nil)
	ctx := context.Background()
	chat, err := service.store.OverlayWidget(ctx, domain.WidgetChat)
	if err != nil {
		t.Fatal(err)
	}
	chat.Active = false
	if _, err := service.SaveOverlayWidget(ctx, chat); err != nil {
		t.Fatal(err)
	}
	if targets := service.activeWidgets(domain.WidgetChat, domain.WidgetGiftFeed); len(targets) != 1 || targets[0] != domain.WidgetGiftFeed {
		t.Fatalf("unexpected active widget targets: %v", targets)
	}
	stored, err := service.store.OverlayWidget(ctx, domain.WidgetChat)
	if err != nil || stored.Active {
		t.Fatalf("inactive widget was not saved: widget=%+v err=%v", stored, err)
	}
}

func TestOverlayGalleryMirrorsRealtimeEventsWithProfilePhotos(t *testing.T) {
	service := newTestService(t, nil, nil)
	user := domain.UserContext{ID: "100", UniqueID: "naya_live", Nickname: "Naya", AvatarURL: "https://example.com/naya.jpg"}
	if _, applied := service.applyOverlayWidgetSnapshot(domain.OverlayWidgetState{Kind: domain.WidgetTopGifter, Entries: []domain.OverlayWidgetEntry{{ID: "rank-1", Username: user.UniqueID, Nickname: user.Nickname, AvatarURL: user.AvatarURL, Value: 1_000}}}); !applied {
		t.Fatal("expected current TikTok gifter snapshot to be applied")
	}
	service.processOverlayWidgetEvent(domain.NormalizedEvent{ProviderMessageID: 1, Trigger: domain.TriggerChat, Comment: "Halo LIVE!", User: user})
	service.processOverlayWidgetEvent(domain.NormalizedEvent{ProviderMessageID: 2, Trigger: domain.TriggerGiftSpecific, GiftFinal: true, GiftName: "Rose", GiftCount: 2, GiftCoins: 20, GiftImageURL: "https://example.com/rose.png", User: user})
	service.processOverlayWidgetEvent(domain.NormalizedEvent{ProviderMessageID: 3, Trigger: domain.TriggerLikes, LikeCount: 35, User: user})
	renamedUser := user
	renamedUser.UniqueID = "naya_renamed"
	renamedUser.Nickname = "Naya Renamed"
	service.processOverlayWidgetEvent(domain.NormalizedEvent{ProviderMessageID: 4, Trigger: domain.TriggerLikes, LikeCount: 15, User: renamedUser})

	states := make(map[domain.OverlayWidgetKind]domain.OverlayWidgetState)
	for _, state := range service.ListOverlayWidgetStates() {
		states[state.Kind] = state
	}
	chat := states[domain.WidgetChat].Entries
	if len(chat) != 1 || chat[0].Text != "Halo LIVE!" || chat[0].AvatarURL != user.AvatarURL {
		t.Fatalf("chat did not mirror the real user: %+v", chat)
	}
	gifts := states[domain.WidgetGiftFeed].Entries
	if len(gifts) != 1 || gifts[0].GiftName != "Rose" || gifts[0].GiftCount != 2 || gifts[0].GiftImageURL == "" {
		t.Fatalf("gift feed did not mirror the real gift: %+v", gifts)
	}
	gifters := states[domain.WidgetTopGifter].Entries
	if len(gifters) != 1 || gifters[0].Value != 1_020 || gifters[0].AvatarURL != user.AvatarURL {
		t.Fatalf("top gifter did not accumulate the real user: %+v", gifters)
	}
	likers := states[domain.WidgetTopLiker].Entries
	if len(likers) != 1 || likers[0].Value != 50 || likers[0].Username != renamedUser.UniqueID || likers[0].AvatarURL != user.AvatarURL {
		t.Fatalf("top liker did not accumulate the real user: %+v", likers)
	}

	service.resetOverlayWidgetStates()
	for _, state := range service.ListOverlayWidgetStates() {
		if len(state.Entries) != 0 {
			t.Fatalf("widget state was not reset: %+v", state)
		}
	}
}

func TestHistoricalLikesSeedTopLikerWithoutChangingGoalProgress(t *testing.T) {
	service := newTestService(t, nil, nil)
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-1", Detail: "connected"})
	service.ingest <- domain.NormalizedEvent{
		ProviderMessageID: 9, SessionID: "room-1", Trigger: domain.TriggerLikes, LikeCount: 350, LikeTotal: 1_000_000, Historical: true,
		User: domain.UserContext{ID: "200", UniqueID: "historical_liker", Nickname: "Historical Liker", AvatarURL: "https://example.com/liker.jpg"},
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		states := service.ListOverlayWidgetStates()
		var value int64
		for _, state := range states {
			if state.Kind == domain.WidgetTopLiker && len(state.Entries) > 0 {
				value = state.Entries[0].Value
			}
		}
		if value == 350 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("historical liker baseline was not applied: %d", value)
		}
		time.Sleep(10 * time.Millisecond)
	}
	goal, err := service.store.Goal(context.Background(), domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	if goal.Current != 0 {
		t.Fatalf("historical likes incorrectly changed the Goal Overlay: %+v", goal)
	}
}

func TestIngestRejectsEventsFromPreviousTikTokRoom(t *testing.T) {
	service := newTestService(t, nil, nil)
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-2", Detail: "connected"})
	service.ingest <- domain.NormalizedEvent{
		ProviderMessageID: 10, SessionID: "room-1", Trigger: domain.TriggerLikes, LikeCount: 99, LikeTotal: 99,
		User: domain.UserContext{ID: "old", UniqueID: "old_room", Nickname: "Old Room"},
	}
	time.Sleep(100 * time.Millisecond)
	goal, err := service.store.Goal(context.Background(), domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	if goal.Current != 0 {
		t.Fatalf("stale room changed Like Goal: %+v", goal)
	}
	for _, state := range service.ListOverlayWidgetStates() {
		if state.Kind == domain.WidgetTopLiker && len(state.Entries) != 0 {
			t.Fatalf("stale room changed Top Liker: %+v", state.Entries)
		}
	}
}

func waitForGoalValue(t *testing.T, updates <-chan []domain.GoalOverlay, metric domain.GoalMetric, value int64) {
	t.Helper()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case goals := <-updates:
			for _, goal := range goals {
				if goal.Metric == metric && goal.Current == value {
					return
				}
			}
		case <-deadline.C:
			t.Fatalf("goal %s did not emit realtime value %d", metric, value)
		}
	}
}

func TestGiftCatalogImageURLIsReplacedWithLocalMediaURL(t *testing.T) {
	imageServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "image/png")
		_, _ = writer.Write([]byte("\x89PNG\r\n\x1a\nlocal-catalog-gift"))
	}))
	defer imageServer.Close()

	directory := t.TempDir()
	service := newTestService(t, nil, func(options *Options) {
		options.DatabasePath = filepath.Join(directory, "gift-cache.db")
	})

	localized := service.localizeGiftImages(context.Background(), []domain.TikTokCatalogItem{{
		ID: "5655", Name: "Rose", Coins: 1, ImageURL: imageServer.URL + "/rose.png",
	}})
	if len(localized) != 1 || !strings.HasPrefix(localized[0].ImageURL, "http://"+service.overlay.Address()+"/media/gift/") {
		t.Fatalf("gift image URL was not localized: %+v", localized)
	}
	response, err := http.Get(localized[0].ImageURL)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("localized gift image returned HTTP %d", response.StatusCode)
	}
	files, err := os.ReadDir(filepath.Join(directory, "media", "gifts"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one local gift image, files=%v err=%v", files, err)
	}
}

func TestResolveEventListBoxImagesReadsOnlyLocalGiftCache(t *testing.T) {
	service := newTestService(t, nil, nil)
	if err := os.MkdirAll(service.giftDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	payload := []byte("RIFFxxxxWEBP-local-event-list-gift")
	if err := os.WriteFile(filepath.Join(service.giftDirectory, "rose.webp"), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	source := "http://" + service.overlay.Address() + "/media/gift/rose.webp"
	foreign := "http://127.0.0.1:9/media/gift/rose.webp"
	resolved, err := service.ResolveEventListBoxImages(context.Background(), []string{source, foreign})
	if err != nil {
		t.Fatal(err)
	}
	expected := "data:image/webp;base64," + base64.StdEncoding.EncodeToString(payload)
	if resolved[source] != expected {
		t.Fatalf("local gift was not embedded: %q", resolved[source])
	}
	if _, exists := resolved[foreign]; exists {
		t.Fatal("foreign image URL must not be read by the local resolver")
	}
}

func TestAudioEffectStartsNativeWindowsPlayback(t *testing.T) {
	player := newRecordingAudioPlayer()
	service := newTestService(t, nil, func(options *Options) {
		options.LocalAudioPlayer = player
	})

	if err := os.MkdirAll(service.audioDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(service.audioDirectory, "test sound.mp3"), []byte("ID3-local-audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := service.executeEffects(context.Background(), domain.ExecutionJob{
		Name: "Play test sound", Effects: []domain.EffectType{domain.EffectAudio}, Volume: 42,
		Settings: map[string]interface{}{"audioAsset": "test sound.mp3"},
	}); err != nil {
		t.Fatal(err)
	}

	select {
	case playback := <-player.requests:
		if playback.Volume != 42 || playback.Path != filepath.Join(service.audioDirectory, "test sound.mp3") {
			t.Fatalf("unexpected local audio payload: %+v", playback)
		}
	case <-time.After(time.Second):
		t.Fatal("native Windows audio player was not called")
	}
}

func TestAlertDefaultsArePersistedForSimulatorJobs(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "alert.db")
	service := openTestServiceAt(t, databasePath)
	saved, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Saved Alert", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert},
		Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		service.Close()
		t.Fatal(err)
	}
	if saved.EffectSettings["alertText"] != "Thanks for {giftname}!" || saved.EffectSettings["alertColor"] != "#dfdfdf" {
		service.Close()
		t.Fatalf("alert defaults were not saved: %+v", saved.EffectSettings)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestServiceAt(t, databasePath)
	defer reopened.Close()
	actions, err := reopened.ListActions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].EffectSettings["alertText"] != "Thanks for {giftname}!" {
		t.Fatalf("alert text did not survive SQLite reload: %+v", actions)
	}
}

func TestServicePublishesOnlyThroughCloudflareRealtime(t *testing.T) {
	unexpectedSupabaseBroadcast := make(chan string, 1)
	realtimeMessages := make(chan map[string]interface{}, 16)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case serveTestSupabaseAssignment(writer, request, "publisher-secret", "user-1", "waletagensi"):
			return
		case request.URL.Path == "/ws/overlays/"+testOverlayID+"/publisher":
			if request.Header.Get("Authorization") != "Bearer publisher-secret" {
				http.Error(writer, "unauthorized", http.StatusUnauthorized)
				return
			}
			connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
			if err != nil {
				return
			}
			defer connection.Close()
			_ = connection.WriteJSON(map[string]string{"type": "publisher.ready"})
			_ = connection.WriteJSON(cloudoverlay.ScreenStatus{Type: "screen.status", Screen: 2, Status: "ready", Subscribers: 1})
			for {
				var message map[string]interface{}
				if err := connection.ReadJSON(&message); err != nil {
					return
				}
				realtimeMessages <- message
			}
		case strings.HasPrefix(request.URL.Path, "/realtime/v1/api/broadcast/overlay:"):
			select {
			case unexpectedSupabaseBroadcast <- request.URL.Path:
			default:
			}
			writer.WriteHeader(http.StatusAccepted)
		case strings.HasPrefix(request.URL.Path, "/realtime/v1/api/broadcast/goals:"):
			select {
			case unexpectedSupabaseBroadcast <- request.URL.Path:
			default:
			}
			writer.WriteHeader(http.StatusAccepted)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	service := newTestService(t, nil, func(options *Options) {
		options.SupabaseURL = server.URL
		options.SupabasePublishableKey = "publishable-test-key"
		options.CloudOverlayURL = server.URL
	})
	if err := service.ConfigureCloudAuth(context.Background(), "publisher-secret", "user-1", "waletagensi", testOverlayID); err != nil {
		t.Fatal(err)
	}
	settings, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.TikTokUsername = "waletagensi"
	saved, err := service.SaveSetupSettings(context.Background(), settings)
	if err != nil {
		t.Fatal(err)
	}
	if saved.PublicOverlayURL != server.URL || saved.TikTokUsername != "waletagensi" {
		t.Fatalf("cloud overlay settings were not saved: %+v", saved)
	}
	if err := service.Enqueue(domain.ExecutionJob{ID: "realtime-job", Screen: 2, Effects: []domain.EffectType{domain.EffectAlert}}); err != nil {
		t.Fatal(err)
	}

	foundRealtimeJob := false
	deadline := time.After(3 * time.Second)
	for !foundRealtimeJob {
		select {
		case message := <-realtimeMessages:
			foundRealtimeJob = message["type"] == "overlay.job" && message["screen"] == float64(2)
		case <-deadline:
			t.Fatal("timed out waiting for Cloudflare realtime job")
		}
	}
	deadlineAt := time.Now().Add(2 * time.Second)
	for {
		screens := service.ListOverlayScreens()
		if screens[1].URL != server.URL+"/"+testOverlayID+"/screen/2" {
			t.Fatalf("unexpected Cloudflare Screen URL: %s", screens[1].URL)
		}
		if screens[0].Status == "waiting" && screens[1].Status == "ready" {
			break
		}
		if time.Now().After(deadlineAt) {
			t.Fatalf("Cloud Screen status was not reflected: %+v", screens[:2])
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case path := <-unexpectedSupabaseBroadcast:
		t.Fatalf("legacy Supabase Realtime broadcast was sent: %s", path)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestUsernameChangeKeepsOverlayIDAndEndsPreviousCloudRoom(t *testing.T) {
	type receivedMessage struct {
		overlayID string
		payload   map[string]interface{}
	}
	messages := make(chan receivedMessage, 32)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		token := strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer ")
		username := map[string]string{"token-old": "creator_old", "token-new": "creator_new"}[token]
		switch {
		case request.URL.Path == "/auth/v1/user" && username != "":
			_ = json.NewEncoder(writer).Encode(map[string]string{"id": "user-1"})
		case request.URL.Path == "/api/account/access" && username != "":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{"tiktok_username": username, "overlay_id": testOverlayID, "active": true, "expired": false, "session_active": true})
		case strings.HasPrefix(request.URL.Path, "/ws/overlays/") && strings.HasSuffix(request.URL.Path, "/publisher"):
			parts := strings.Split(strings.Trim(request.URL.Path, "/"), "/")
			if len(parts) != 4 {
				http.NotFound(writer, request)
				return
			}
			connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
			if err != nil {
				return
			}
			defer connection.Close()
			_ = connection.WriteJSON(map[string]string{"type": "publisher.ready"})
			for {
				var payload map[string]interface{}
				if err := connection.ReadJSON(&payload); err != nil {
					return
				}
				messages <- receivedMessage{overlayID: parts[2], payload: payload}
			}
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	service := newTestService(t, nil, func(options *Options) {
		options.SupabaseURL = server.URL
		options.SupabasePublishableKey = "publishable-test-key"
		options.CloudOverlayURL = server.URL
	})
	if err := service.ConfigureCloudAuth(context.Background(), "token-old", "user-1", "creator_old", testOverlayID); err != nil {
		t.Fatal(err)
	}
	service.handleLifecycle(tiktok.Lifecycle{State: "connected", SessionID: "room-old", Detail: "connected"})

	waitForMessage := func(messageType string) receivedMessage {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for {
			select {
			case message := <-messages:
				if message.payload["type"] == messageType {
					return message
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %s", messageType)
			}
		}
	}
	activated := waitForMessage("stream.activate")
	if activated.overlayID != testOverlayID || activated.payload["roomId"] != "room-old" {
		t.Fatalf("unexpected room activation: %+v", activated)
	}

	if err := service.ConfigureCloudAuth(context.Background(), "token-new", "user-1", "creator_new", testOverlayID); err != nil {
		t.Fatal(err)
	}
	ended := waitForMessage("stream.end")
	if ended.overlayID != testOverlayID || ended.payload["roomId"] != "room-old" {
		t.Fatalf("username switch changed the overlay ID or did not end the previous room: %+v", ended)
	}
}

func TestSupabaseControlsSavedTikTokUsername(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveTestSupabaseAssignment(w, r, "access-token", "user-1", "waletagensi") {
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	service := newTestService(t, nil, func(options *Options) {
		options.SupabaseURL = server.URL
		options.SupabasePublishableKey = "publishable-test-key"
	})

	settings := domain.DefaultSetupSettings()
	settings.TikTokUsername = "@WaletAgensi"
	unauthorized, err := service.SaveSetupSettings(context.Background(), settings)
	if err != nil || unauthorized.TikTokUsername != "" {
		t.Fatalf("unauthenticated runtime accepted a username: saved=%+v err=%v", unauthorized, err)
	}
	if err := service.ConfigureCloudAuth(context.Background(), "access-token", "user-1", "waletagensi", testOverlayID); err != nil {
		t.Fatal(err)
	}

	settings.TikTokUsername = "@WaletAgensi"
	saved, err := service.SaveSetupSettings(context.Background(), settings)
	if err != nil || saved.TikTokUsername != "waletagensi" {
		t.Fatalf("allowed username was not saved: saved=%+v err=%v", saved, err)
	}

	settings.TikTokUsername = "not-allowed"
	locked, err := service.SaveSetupSettings(context.Background(), settings)
	if err != nil || locked.TikTokUsername != "waletagensi" {
		t.Fatalf("authenticated assignment was not enforced: saved=%+v err=%v", locked, err)
	}
	stored, err := service.SetupSettings(context.Background())
	if err != nil || stored.TikTokUsername != "waletagensi" {
		t.Fatalf("denied username replaced SQLite value: stored=%+v err=%v", stored, err)
	}
	if err := service.ConnectLive("not-allowed"); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("denied username connected to TikTok: %v", err)
	}
}

func TestDisconnectKeepsStartupGiftCatalogInMemory(t *testing.T) {
	service := newTestService(t, nil, nil)
	service.mu.Lock()
	service.live = true
	service.liveUsername = "creator"
	service.eventCatalog = domain.TikTokEventCatalog{
		Username: "creator", RoomID: "123", Online: true,
		Gifts: []domain.TikTokCatalogItem{{ID: "5655", Name: "Rose", Coins: 1}},
	}
	service.mu.Unlock()

	service.DisconnectLive()
	catalog := service.EventCatalog()
	if catalog.Online || catalog.Username != "creator" || len(catalog.Gifts) != 1 || catalog.Gifts[0].ID != "5655" {
		t.Fatalf("disconnect discarded the startup gift catalog: %+v", catalog)
	}
}

func TestAutoLiveMonitorStopsCheckingAfterConnectorStarts(t *testing.T) {
	var checks atomic.Int32
	connectorStarted := make(chan struct{}, 1)
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.LiveOnlineChecker = func(context.Context, string) (bool, error) {
			checks.Add(1)
			return true, nil
		}
		options.LiveRunner = func(ctx context.Context, _ string, _ chan<- domain.NormalizedEvent) error {
			select {
			case connectorStarted <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return ctx.Err()
		}
		options.AutoLiveAuthorizer = func(context.Context, string) error { return nil }
		options.AutoLiveIntervals = []time.Duration{5 * time.Millisecond}
		options.AutoLiveRestartDelay = 5 * time.Millisecond
		options.AutoLiveJitter = func(delay time.Duration) time.Duration { return delay }
	})
	settings, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.AutoConnectTikTokLive = true
	if _, err := service.SaveSetupSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	select {
	case <-connectorStarted:
	case <-time.After(time.Second):
		t.Fatal("auto LIVE monitor did not start the connector")
	}
	time.Sleep(30 * time.Millisecond)
	if got := checks.Load(); got != 1 {
		t.Fatalf("online polling continued after connector start: %d checks", got)
	}
	service.DisconnectLive()
	time.Sleep(20 * time.Millisecond)
	if got := checks.Load(); got != 1 {
		t.Fatalf("manual disconnect did not pause automatic monitoring: %d checks", got)
	}
}

func TestDefaultAutoLiveIntervalsUseLightweightFastProbe(t *testing.T) {
	intervals := defaultAutoLiveIntervals()
	if len(intervals) != 1 || intervals[0] != 10*time.Second {
		t.Fatalf("default intervals=%v want=[10s]", intervals)
	}
}

func TestAutoLiveMonitorIgnoresLegacyDisabledSetting(t *testing.T) {
	var checks atomic.Int32
	checked := make(chan struct{}, 8)
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.LiveOnlineChecker = func(context.Context, string) (bool, error) {
			checks.Add(1)
			checked <- struct{}{}
			return false, nil
		}
		options.AutoLiveAuthorizer = func(context.Context, string) error { return nil }
		options.AutoLiveIntervals = []time.Duration{5 * time.Millisecond, 10 * time.Millisecond}
		options.AutoLiveJitter = func(delay time.Duration) time.Duration { return delay }
	})
	settings, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.AutoConnectTikTokLive = false
	if _, err := service.SaveSetupSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 3; index++ {
		select {
		case <-checked:
		case <-time.After(time.Second):
			t.Fatal("adaptive LIVE monitor did not perform the expected checks")
		}
	}
	saved, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !saved.AutoConnectTikTokLive {
		t.Fatal("legacy auto-connect setting was not migrated to always-on monitoring")
	}
}

func TestAutoLiveMonitorUsesCircuitBreakerForTikTokBlocking(t *testing.T) {
	checked := make(chan time.Time, 2)
	var checks atomic.Int32
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.LiveOnlineChecker = func(context.Context, string) (bool, error) {
			checked <- time.Now()
			if checks.Add(1) == 1 {
				return false, &livehttp.TikTokBlockedError{
					StatusCode: http.StatusTooManyRequests,
					RetryAfter: 60 * time.Millisecond,
				}
			}
			return false, nil
		}
		options.AutoLiveAuthorizer = func(context.Context, string) error { return nil }
		options.AutoLiveIntervals = []time.Duration{time.Millisecond}
		options.AutoLiveBlockedDelays = []time.Duration{40 * time.Millisecond}
		options.AutoLiveJitter = func(delay time.Duration) time.Duration { return delay }
	})
	settings, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveSetupSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	var first, second time.Time
	select {
	case first = <-checked:
	case <-time.After(time.Second):
		t.Fatal("circuit breaker test did not perform the first check")
	}
	select {
	case second = <-checked:
	case <-time.After(time.Second):
		t.Fatal("circuit breaker test did not resume checking")
	}
	if elapsed := second.Sub(first); elapsed < 55*time.Millisecond {
		t.Fatalf("TikTok blocking did not activate the circuit breaker: %s", elapsed)
	}
}

func TestAutoLiveMonitorReturnsAfterLiveEnds(t *testing.T) {
	var starts atomic.Int32
	secondConnectorStarted := make(chan struct{}, 1)
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.LiveOnlineChecker = func(context.Context, string) (bool, error) { return true, nil }
		options.LiveRunner = func(ctx context.Context, _ string, _ chan<- domain.NormalizedEvent) error {
			if starts.Add(1) == 1 {
				return tiktok.ErrLiveEnded
			}
			select {
			case secondConnectorStarted <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return ctx.Err()
		}
		options.AutoLiveAuthorizer = func(context.Context, string) error { return nil }
		options.AutoLiveIntervals = []time.Duration{5 * time.Millisecond}
		options.AutoLiveRestartDelay = 10 * time.Millisecond
		options.AutoLiveJitter = func(delay time.Duration) time.Duration { return delay }
	})
	settings, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.AutoConnectTikTokLive = true
	if _, err := service.SaveSetupSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	select {
	case <-secondConnectorStarted:
	case <-time.After(time.Second):
		t.Fatal("auto LIVE monitoring did not resume after LIVE ended")
	}
	if got := starts.Load(); got != 2 {
		t.Fatalf("unexpected connector start count: %d", got)
	}
}

func TestServiceSimulatesSelectedGiftUsingTransientCatalogMetadata(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)

	service.observeCatalog(domain.NormalizedEvent{
		SessionID: "room-1", Trigger: domain.TriggerGiftSpecific, GiftID: 777,
		GiftName: "Test Galaxy", GiftCoins: 25, GiftImageURL: "https://example.test/gift.png",
	})
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Catalog Gift Alert", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert},
		Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.SaveEventRule(context.Background(), domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific,
		Condition: "777", AllActionIDs: []string{action.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Simulate(domain.TriggerGiftSpecific, "777"); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, item := range service.MonitorItems() {
			if item.Title == "Action executed" && item.Detail == action.Name {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("selected catalog gift did not match its persisted event rule")
}

func TestServiceSimulatesGiftComboWithRandomInputIntervals(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)
	service.observeCatalog(domain.NormalizedEvent{
		SessionID: "room-1", Trigger: domain.TriggerGiftSpecific, GiftID: 777,
		GiftName: "Test Galaxy", GiftCoins: 25,
	})

	repeatAction, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Repeat Gift", Enabled: true, RepeatGiftCombo: true,
		GlobalCooldown: 60, UserCooldown: 60,
		Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	onceAction, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Once Per Combo", Enabled: true,
		Effects: []domain.EffectType{domain.EffectAlert}, Screen: 2, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEventRule(context.Background(), domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific,
		Condition: "777", AllActionIDs: []string{repeatAction.ID, onceAction.ID},
	}); err != nil {
		t.Fatal(err)
	}

	intervals := []time.Duration{250 * time.Millisecond, 900 * time.Millisecond}
	intervalIndex := 0
	service.giftSimulationInterval = func() time.Duration {
		interval := intervals[intervalIndex]
		intervalIndex++
		return interval
	}
	observedIntervals := make([]time.Duration, 0, len(intervals))
	service.giftSimulationWait = func(ctx context.Context, interval time.Duration) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		observedIntervals = append(observedIntervals, interval)
		return nil
	}

	if err := service.SimulateGiftCombo("777", 3); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(observedIntervals, intervals) {
		t.Fatalf("gift simulation intervals=%v, want %v", observedIntervals, intervals)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		records := service.ActionExecutionRecords()
		counts := map[string]int{}
		for _, record := range records {
			counts[record.Execution.ActionID]++
		}
		if counts[repeatAction.ID] == 3 && counts[onceAction.ID] == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("gift combo Action counts did not settle: %+v", service.ActionExecutionRecords())
}

func TestManualTestCountValidationAndRandomGiftIntervalBounds(t *testing.T) {
	for _, count := range []int{0, manualTestMaximumRepeats + 1} {
		if err := validateManualTestCount(count); err == nil {
			t.Fatalf("test count %d was accepted", count)
		}
	}
	for count := 0; count < 1000; count++ {
		interval := randomGiftSimulationInterval()
		if interval < simulatedGiftMinimumInterval || interval > simulatedGiftMaximumInterval {
			t.Fatalf("random gift interval %s is outside %s-%s", interval, simulatedGiftMinimumInterval, simulatedGiftMaximumInterval)
		}
	}
}

func TestServiceExecutesActionDirectly(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)

	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Direct Preview", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert},
		Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ExecuteAction(context.Background(), action.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, item := range service.MonitorItems() {
			if item.Title == "Action executed" && item.Detail == action.Name {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("direct Action execution was not recorded")
}

func TestRepeatedActionPreviewUsesGiftCountOneForEveryRun(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Gift Count Preview", Enabled: true,
		Effects:        []domain.EffectType{domain.EffectMinecraft},
		EffectSettings: map[string]interface{}{"minecraft": "say {giftcount}"},
		Screen:         1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}

	jobs := make(chan domain.ExecutionJob, 3)
	service.engine.SetJobDispatcher(func(_ context.Context, job domain.ExecutionJob) error {
		jobs <- job
		return nil
	})
	if err := service.ExecuteActionRepeated(context.Background(), action.ID, 3); err != nil {
		t.Fatal(err)
	}
	for run := 1; run <= 3; run++ {
		select {
		case job := <-jobs:
			if got := job.Context["giftcount"]; got != "1" {
				t.Fatalf("Action preview run %d giftcount=%q, want 1", run, got)
			}
		case <-time.After(time.Second):
			t.Fatalf("Action preview run %d was not queued", run)
		}
	}
}

func TestActionPreviewSuppliesDefaultPlaceholderValues(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Placeholder Preview", Enabled: true,
		Effects:        []domain.EffectType{domain.EffectMinecraft},
		EffectSettings: map[string]interface{}{"minecraft": "say {username} {nickname} {comment} {donator} {amount} {currency} {message} {giftname} {giftcount} {mediatype} {mediatitle} {mediaurl}"},
		Screen:         1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}

	jobs := make(chan domain.ExecutionJob, 1)
	service.engine.SetJobDispatcher(func(_ context.Context, job domain.ExecutionJob) error {
		jobs <- job
		return nil
	})
	if err := service.ExecuteAction(context.Background(), action.ID); err != nil {
		t.Fatal(err)
	}

	select {
	case job := <-jobs:
		want := map[string]string{
			"username": "simulated_user", "nickname": "Simulated User", "comment": "Test comment",
			"donator": "Test Donator", "amount": "10000", "currency": "IDR",
			"message": "Test donation message", "giftname": "Rose", "giftcount": "1",
			"mediatype": domain.SimulatedMediaShareType, "mediatitle": domain.SimulatedMediaShareTitle, "mediaurl": domain.SimulatedMediaShareURL,
		}
		for key, value := range want {
			if got := job.Context[key]; got != value {
				t.Fatalf("Action preview %s=%q, want %q", key, got, value)
			}
		}
	case <-time.After(time.Second):
		t.Fatal("Action preview was not queued")
	}
}

func TestManualTestDelayAppliesToActionPreviewAndGiftSimulation(t *testing.T) {
	const wantedDelay = 5 * time.Second
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.ManualTestDelay = wantedDelay
	})
	delays := make([]time.Duration, 0, 2)
	service.manualTestWait = func(ctx context.Context, delay time.Duration) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		delays = append(delays, delay)
		return nil
	}

	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Delayed Preview", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert},
		Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ExecuteAction(context.Background(), action.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.Simulate(domain.TriggerGiftSpecific, "5655"); err != nil {
		t.Fatal(err)
	}
	if err := service.Simulate(domain.TriggerFollow, ""); err != nil {
		t.Fatal(err)
	}

	if len(delays) != 2 {
		t.Fatalf("manual delay invoked %d times, want Action preview and gift simulation only", len(delays))
	}
	for index, delay := range delays {
		if delay != wantedDelay {
			t.Fatalf("manual delay %d = %s, want %s", index+1, delay, wantedDelay)
		}
	}
}

func TestSimulatedGiftExecutesMinecraftCommandEndToEnd(t *testing.T) {
	commands := make(chan string, 2)
	minecraftServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("key") != "test-key" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch request.URL.Path {
		case "/v1/server":
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"name":"Paper","version":"26.1.2-test","bukkitVersion":"test"}`))
		case "/v1/server/exec":
			if err := request.ParseForm(); err != nil {
				writer.WriteHeader(http.StatusBadRequest)
				return
			}
			commands <- request.Form.Get("command")
			_, _ = writer.Write([]byte("ok"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer minecraftServer.Close()
	parsed, err := url.Parse(minecraftServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	host, portText, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}

	service := newAuthorizedTestService(t, nil, nil)
	settings := domain.DefaultSetupSettings()
	settings.MinecraftAddress = host
	settings.MinecraftPort = port
	settings.MinecraftKey = "test-key"
	if _, err := service.SaveSetupSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Minecraft Gift", Enabled: true, Effects: []domain.EffectType{domain.EffectMinecraft},
		EffectSettings: map[string]interface{}{"minecraft": "say Gift {giftname} from {username}\ntime set day"},
		Screen:         1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.SaveEventRule(context.Background(), domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerGiftSpecific,
		Condition: "777", AllActionIDs: []string{action.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	service.observeCatalog(domain.NormalizedEvent{SessionID: "room-1", Trigger: domain.TriggerGiftSpecific, GiftID: 777, GiftName: "Test Galaxy", GiftCoins: 25})
	if err := service.Simulate(domain.TriggerGiftSpecific, "777"); err != nil {
		t.Fatal(err)
	}
	wantCommands := []string{"say Gift Test Galaxy from simulated_user", "time set day"}
	for index, want := range wantCommands {
		select {
		case command := <-commands:
			if command != want {
				t.Fatalf("command %d = %q, want %q", index+1, command, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("simulated gift did not execute Minecraft command %d", index+1)
		}
	}
}

func TestSimulatedSaweriaSourcesExecuteMatchingAction(t *testing.T) {
	service := newAuthorizedTestService(t, nil, nil)
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Saweria Alert", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert},
		Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEventRule(context.Background(), domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerSaweria,
		Condition: "alert+mediashare|exact:1000", AllActionIDs: []string{action.ID},
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.Simulate(domain.TriggerSaweriaDonation, "1000"); err != nil {
		t.Fatal(err)
	}
	if err := service.Simulate(domain.TriggerSaweriaMediaShare, "1000"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		executions := 0
		for _, item := range service.MonitorItems() {
			if item.Title == "Action executed" && item.Detail == action.Name {
				executions++
			}
		}
		if executions >= 2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("Saweria Alert and MediaShare simulations did not execute their matching Action")
}

func TestIntegrationCredentialsMigrateOutOfSQLiteAndExports(t *testing.T) {
	directory := t.TempDir()
	databasePath := filepath.Join(directory, "credentials.db")
	repository, err := store.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	settings := domain.DefaultSetupSettings()
	settings.OBSPassword = "obs-secret"              // secret-scan: allow-test-fixture
	settings.StreamerbotPassword = "streamer-secret" // secret-scan: allow-test-fixture
	settings.MinecraftKey = "minecraft-secret"
	settings.SaweriaStreamKey = "saweria-secret"
	if _, err := repository.SaveSetupSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	_ = repository.Close()

	vault := localsecrets.NewMemoryVault()
	service := newTestService(t, nil, func(options *Options) {
		options.DatabasePath = databasePath
		options.IntegrationVault = vault
	})
	loaded, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.OBSPassword != "" || loaded.StreamerbotPassword != "" || loaded.MinecraftKey != "minecraft-secret" || loaded.SaweriaStreamKey != "" ||
		!loaded.OBSPasswordConfigured || !loaded.StreamerbotPasswordConfigured || !loaded.MinecraftKeyConfigured || !loaded.SaweriaStreamKeyConfigured {
		t.Fatalf("migrated credentials did not preserve the visible ServerTap key or configured status: %+v", loaded)
	}
	migrated, err := vault.Load(localAccountOwner)
	if err != nil || migrated.OBSPassword != "obs-secret" || migrated.StreamerbotPassword != "streamer-secret" || migrated.MinecraftKey != "minecraft-secret" || migrated.SaweriaStreamKey != "saweria-secret" {
		t.Fatalf("migrated credentials were not available to the backend: credentials=%+v err=%v", migrated, err)
	}

	reopened, err := store.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := reopened.SetupSettings(context.Background())
	_ = reopened.Close()
	if err != nil {
		t.Fatal(err)
	}
	if stored.OBSPassword != "" || stored.StreamerbotPassword != "" || stored.MinecraftKey != "" || stored.SaweriaStreamKey != "" {
		t.Fatalf("credentials remained in SQLite: %+v", stored)
	}

	exportPath := filepath.Join(directory, "export.json")
	if _, err := service.ExportSettings(context.Background(), exportPath, "1.1.5-test"); err != nil {
		t.Fatal(err)
	}
	exported, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"obs-secret", "streamer-secret", "minecraft-secret", "saweria-secret"} {
		if strings.Contains(string(exported), secret) {
			t.Fatalf("configuration export leaked %q", secret)
		}
	}
}

func TestSetupCredentialsKeepServerTapKeyVisibleAndOtherCredentialsWriteOnly(t *testing.T) {
	vault := localsecrets.NewMemoryVault()
	service := newAuthorizedTestService(t, nil, func(options *Options) {
		options.IntegrationVault = vault
	})
	settings := domain.DefaultSetupSettings()
	settings.OBSPassword = "write-only-obs" // secret-scan: allow-test-fixture
	settings.MinecraftKey = "write-only-minecraft"
	saved, err := service.SaveSetupSettings(context.Background(), settings)
	if err != nil {
		t.Fatal(err)
	}
	if saved.OBSPassword != "" || saved.MinecraftKey != "write-only-minecraft" || !saved.OBSPasswordConfigured || !saved.MinecraftKeyConfigured {
		t.Fatalf("save response did not keep only the ServerTap key visible: %+v", saved)
	}

	saved.OBSAddress = "127.0.0.2"
	preserved, err := service.SaveSetupSettings(context.Background(), saved)
	if err != nil {
		t.Fatal(err)
	}
	credentials, err := vault.Load(localAccountOwner)
	if err != nil || credentials.OBSPassword != "write-only-obs" || credentials.MinecraftKey != "write-only-minecraft" || preserved.MinecraftKey != "write-only-minecraft" || !preserved.OBSPasswordConfigured || !preserved.MinecraftKeyConfigured {
		t.Fatalf("saved credentials or visible ServerTap key were not preserved: response=%+v credentials=%+v err=%v", preserved, credentials, err)
	}

	preserved.ClearMinecraftKey = true
	kept, err := service.SaveSetupSettings(context.Background(), preserved)
	if err != nil {
		t.Fatal(err)
	}
	credentials, err = vault.Load(localAccountOwner)
	if err != nil || credentials.OBSPassword != "write-only-obs" || credentials.MinecraftKey != "write-only-minecraft" || kept.MinecraftKey != "write-only-minecraft" || !kept.OBSPasswordConfigured || !kept.MinecraftKeyConfigured || kept.ClearMinecraftKey {
		t.Fatalf("ServerTap key was cleared or hidden: response=%+v credentials=%+v err=%v", kept, credentials, err)
	}
}

func TestAuthenticatedAccountsUseSeparateSetupGoalsScreensAndCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		token := strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer ")
		userID, username, overlayID := "", "", ""
		switch token {
		case "token-one":
			userID, username, overlayID = "user-one", "creator_one", "11111111"
		case "token-two":
			userID, username, overlayID = "user-two", "creator_two", "22222222"
		default:
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch request.URL.Path {
		case "/auth/v1/user":
			_ = json.NewEncoder(writer).Encode(map[string]string{"id": userID})
		case "/api/account/access":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{"tiktok_username": username, "overlay_id": overlayID, "active": true, "expired": false, "session_active": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	vault := localsecrets.NewMemoryVault()
	service := newTestService(t, nil, func(options *Options) {
		options.SupabaseURL = server.URL
		options.SupabasePublishableKey = "publishable-test-key"
		options.CloudOverlayURL = server.URL
		options.IntegrationVault = vault
	})

	if err := service.ConfigureCloudAuth(context.Background(), "token-one", "user-one", "creator_one", "11111111"); err != nil {
		t.Fatal(err)
	}
	settingsOne, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settingsOne.OBSAddress = "127.0.0.11"
	settingsOne.OBSPassword = "one-obs-secret" // secret-scan: allow-test-fixture
	settingsOne.MinecraftKey = "one-minecraft-secret"
	if _, err := service.SaveSetupSettings(context.Background(), settingsOne); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AdjustGoal(context.Background(), domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "set", Value: 41}); err != nil {
		t.Fatal(err)
	}
	if err := service.SetOverlayQueueLimit(context.Background(), 1, 7); err != nil {
		t.Fatal(err)
	}

	service.ClearCloudAuth(context.Background())
	if err := service.ConfigureCloudAuth(context.Background(), "token-two", "user-two", "creator_two", "22222222"); err != nil {
		t.Fatal(err)
	}
	settingsTwo, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settingsTwo.TikTokUsername != "creator_two" || settingsTwo.OBSAddress != "127.0.0.1" || settingsTwo.OBSPasswordConfigured ||
		settingsTwo.MinecraftKey != domain.DefaultMinecraftKey || !settingsTwo.MinecraftKeyConfigured {
		t.Fatalf("second account inherited first Setup or credentials: %+v", settingsTwo)
	}
	goalsTwo, err := service.ListGoals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range goalsTwo {
		if goal.Metric == domain.GoalLikes && goal.Current != 0 {
			t.Fatalf("second account inherited first Goal progress: %+v", goal)
		}
	}
	if screens := service.ListOverlayScreens(); len(screens) != 8 || screens[0].QueueLimit != 5 {
		t.Fatalf("second account inherited first Screen settings: %+v", screens)
	}

	settingsTwo.OBSAddress = "127.0.0.12"
	settingsTwo.OBSPassword = "two-obs-secret" // secret-scan: allow-test-fixture
	if _, err := service.SaveSetupSettings(context.Background(), settingsTwo); err != nil {
		t.Fatal(err)
	}
	service.ClearCloudAuth(context.Background())
	if err := service.ConfigureCloudAuth(context.Background(), "token-one", "user-one", "creator_one", "11111111"); err != nil {
		t.Fatal(err)
	}
	restoredOne, err := service.SetupSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if restoredOne.TikTokUsername != "creator_one" || restoredOne.OBSAddress != "127.0.0.11" || restoredOne.OBSPassword != "" || restoredOne.MinecraftKey != "one-minecraft-secret" || !restoredOne.OBSPasswordConfigured || !restoredOne.MinecraftKeyConfigured {
		t.Fatalf("first account Setup or credentials were not restored: %+v", restoredOne)
	}
	credentialsOne, err := vault.Load("user-one")
	if err != nil || credentialsOne.OBSPassword != "one-obs-secret" || credentialsOne.MinecraftKey != "one-minecraft-secret" {
		t.Fatalf("first account credentials were not isolated in the vault: credentials=%+v err=%v", credentialsOne, err)
	}
	goalsOne, err := service.ListGoals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, goal := range goalsOne {
		if goal.Metric == domain.GoalLikes && goal.Current != 41 {
			t.Fatalf("first account Goal progress was not restored: %+v", goal)
		}
	}
	if screens := service.ListOverlayScreens(); len(screens) != 8 || screens[0].QueueLimit != 7 {
		t.Fatalf("first account Screen settings were not restored: %+v", screens)
	}
}

func TestServiceExportsAndImportsConfigurationOnly(t *testing.T) {
	directory := t.TempDir()
	service := newTestService(t, nil, func(options *Options) {
		options.DatabasePath = filepath.Join(directory, "app.db")
	})
	ctx := context.Background()
	settings := domain.DefaultSetupSettings()
	settings.MinecraftAddress = "127.0.0.9"
	if _, err := service.SaveSetupSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	presetID, err := service.store.ActiveActionPresetID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.store.SetRepeatGiftComboDelaySeconds(ctx, presetID, 0.375); err != nil {
		t.Fatal(err)
	}
	action, err := service.SaveAction(ctx, domain.Action{Name: "Exported Alert", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert}, Screen: 1, Duration: 1, Volume: 100})
	if err != nil {
		t.Fatal(err)
	}
	rule, err := service.SaveEventRule(ctx, domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow,
		AllActionIDs: []string{action.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	goals, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	likeGoal := goals[0]
	likeGoal.Title = "Imported Likes"
	likeGoal.InitialTarget = 1234
	likeGoal.Target = 1234
	likeGoal.ActionID = action.ID
	if _, err := service.store.SaveGoal(ctx, likeGoal); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.store.AdjustGoal(ctx, domain.GoalAdjustment{Metric: domain.GoalLikes, Operation: "set", Value: 321}); err != nil {
		t.Fatal(err)
	}
	goalSettings, err := service.store.GoalSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	goalSettings.ResetCustomOnConnect = false
	goalSettings.PollMode = true
	if _, err := service.store.SaveGoalSettings(ctx, goalSettings); err != nil {
		t.Fatal(err)
	}
	widgets, err := service.store.ListOverlayWidgets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	widgets[0].MaxItems = 12
	widgets[0].AccentColor = "#123456"
	if _, err := service.store.SaveOverlayWidget(ctx, widgets[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := service.store.SaveEventListBoxSettings(ctx, domain.EventListBoxSettings{
		HiddenEventIDs: []string{rule.ID}, ItemsPerRow: 7, DarkBackground: true, HideBoxes: true, HideText: true,
	}); err != nil {
		t.Fatal(err)
	}
	path, err := service.ExportSettings(ctx, filepath.Join(directory, "settings.json"), "1.5.1-test")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ToLower(string(data))
	for _, forbidden := range []string{"normalizedevent", "eventhistory", "executionhistory"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("export contains forbidden runtime data %q", forbidden)
		}
	}
	var exported domain.ConfigArchive
	if err := json.Unmarshal(data, &exported); err != nil {
		t.Fatal(err)
	}
	if exported.Setup.TikTokUsername != "" || exported.Setup.PublicOverlayURL != "" {
		t.Fatalf("export leaked account identity: %+v", exported.Setup)
	}
	if exported.FormatVersion != domain.CurrentConfigArchiveFormatVersion || exported.AppVersion != "1.5.1-test" {
		t.Fatalf("export version metadata is incorrect: %+v", exported)
	}
	if exported.RepeatGiftComboDelaySeconds != 0.375 {
		t.Fatalf("export omitted Repeat Gift Combo delay: %v", exported.RepeatGiftComboDelaySeconds)
	}
	if len(exported.Goals) != 9 || exported.Goals[0].Current != 0 || exported.Goals[0].Target != exported.Goals[0].InitialTarget {
		t.Fatalf("export must include Goal configuration without session progress: %+v", exported.Goals)
	}
	if exported.Goals[0].PresetID != "" || exported.GoalSettings.PresetID != "" {
		t.Fatalf("export leaked source preset identity: goal=%q settings=%q", exported.Goals[0].PresetID, exported.GoalSettings.PresetID)
	}
	if len(exported.OverlayWidgets) != 4 || exported.EventListBox.ItemsPerRow != 7 || !exported.EventListBox.HideBoxes || !exported.EventListBox.HideText {
		t.Fatalf("export omitted overlay configuration: widgets=%+v eventListBox=%+v", exported.OverlayWidgets, exported.EventListBox)
	}
	if err := service.DeleteEventRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteAction(ctx, action.ID); err == nil {
		t.Fatal("Goal-bound Action was deleted without clearing its binding")
	}
	boundGoal, err := service.store.Goal(ctx, domain.GoalLikes)
	if err != nil {
		t.Fatal(err)
	}
	boundGoal.ActionID = ""
	if _, err := service.store.SaveGoal(ctx, boundGoal); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteAction(ctx, action.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.store.SetRepeatGiftComboDelaySeconds(ctx, presetID, 0.75); err != nil {
		t.Fatal(err)
	}
	result, err := service.ImportSettings(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	actions, _ := service.ListActions(ctx)
	rules, _ := service.ListEventRules(ctx)
	loaded, _ := service.SetupSettings(ctx)
	if result.FormatVersion != domain.CurrentConfigArchiveFormatVersion || result.AppVersion != "1.5.1-test" || result.Actions != 1 || result.EventRules != 1 || result.Goals != 9 || result.OverlayWidgets != 4 || !result.EventListBox || len(actions) != 1 || len(rules) != 1 || loaded.MinecraftAddress != "127.0.0.9" {
		t.Fatalf("import mismatch: result=%+v actions=%d rules=%d settings=%+v", result, len(actions), len(rules), loaded)
	}
	importedGoals, _ := service.store.ListGoals(ctx)
	if importedGoals[0].Title != "Imported Likes" || importedGoals[0].Current != 0 || importedGoals[0].Target != 1234 || importedGoals[0].ActionID != actions[0].ID {
		t.Fatalf("Goal configuration or Action reference was not restored safely: %+v", importedGoals[0])
	}
	importedGoalSettings, _ := service.store.GoalSettings(ctx)
	if !importedGoalSettings.PollMode || importedGoalSettings.ResetCustomOnConnect {
		t.Fatalf("Goal settings were not restored: %+v", importedGoalSettings)
	}
	importedWidgets, _ := service.store.ListOverlayWidgets(ctx)
	if importedWidgets[0].MaxItems != 12 || importedWidgets[0].AccentColor != "#123456" {
		t.Fatalf("Overlay Gallery settings were not restored: %+v", importedWidgets[0])
	}
	importedEventList, _ := service.store.EventListBoxSettings(ctx)
	if importedEventList.ItemsPerRow != 7 || !importedEventList.DarkBackground || !importedEventList.HideBoxes || !importedEventList.HideText || len(importedEventList.HiddenEventIDs) != 1 || importedEventList.HiddenEventIDs[0] != rules[0].ID {
		t.Fatalf("Event List Box settings or Event reference was not restored: %+v", importedEventList)
	}
	importedDelay, err := service.store.RepeatGiftComboDelaySeconds(ctx)
	if err != nil || importedDelay != 0.375 {
		t.Fatalf("Repeat Gift Combo delay was not restored: delay=%v err=%v", importedDelay, err)
	}
}

func TestImportSettingsKeepsLegacyFormatOneCompatible(t *testing.T) {
	directory := t.TempDir()
	service := newTestService(t, nil, func(options *Options) {
		options.DatabasePath = filepath.Join(directory, "app.db")
	})
	ctx := context.Background()
	goalsBefore, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	goalsBefore[0].Title = "Keep destination Goal"
	if _, err := service.store.SaveGoal(ctx, goalsBefore[0]); err != nil {
		t.Fatal(err)
	}
	archive, err := service.store.ExportConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	archive.FormatVersion = domain.LegacyConfigArchiveFormatVersion
	archive.AppVersion = ""
	archive.Goals = nil
	archive.GoalSettings = domain.GoalSettings{}
	archive.OverlayWidgets = nil
	archive.EventListBox = domain.EventListBoxSettings{}
	path := filepath.Join(directory, "legacy-v1.json")
	data, err := json.Marshal(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := service.ImportSettings(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if result.FormatVersion != domain.LegacyConfigArchiveFormatVersion || result.Goals != 0 || result.EventListBox {
		t.Fatalf("unexpected legacy import result: %+v", result)
	}
	goalsAfter, err := service.store.ListGoals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if goalsAfter[0].Title != "Keep destination Goal" {
		t.Fatalf("legacy import unexpectedly replaced newer Goal settings: %+v", goalsAfter[0])
	}
}

func TestReadConfigArchiveKeepsFormatThreeEventListCompatible(t *testing.T) {
	path := filepath.Join(t.TempDir(), "format-v3.json")
	data := []byte(`{"formatVersion":3,"appVersion":"1.3.2","actions":[],"eventListBox":{"presetId":"","hiddenEventIds":[],"itemsPerRow":5,"darkBackground":false}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	archive, _, err := readConfigArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	if archive.FormatVersion != domain.RepeatGiftComboConfigArchiveFormatVersion || archive.EventListBox.HideBoxes || archive.EventListBox.HideText {
		t.Fatalf("format v3 Event List Box defaults were not preserved: %+v", archive.EventListBox)
	}
}

func TestImportSettingsAcrossAccountsPreservesTargetIdentityAndRemapsIDs(t *testing.T) {
	directory := t.TempDir()
	service := newTestService(t, nil, func(options *Options) {
		options.DatabasePath = filepath.Join(directory, "app.db")
	})
	ctx := context.Background()

	if _, err := service.store.SetAccountOwner(ctx, "owner-a"); err != nil {
		t.Fatal(err)
	}
	sourceSetup := domain.DefaultSetupSettings()
	sourceSetup.TikTokUsername = "creator_a"
	sourceSetup.MinecraftAddress = "127.0.0.9"
	sourceSetup.PublicOverlayURL = "https://source.example.com"
	if _, err := service.store.SaveSetupSettings(ctx, sourceSetup); err != nil {
		t.Fatal(err)
	}
	sourceAction, err := service.SaveAction(ctx, domain.Action{
		Name: "Portable Alert", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert},
		Screen: 1, Duration: 1, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEventRule(ctx, domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow,
		AllActionIDs: []string{sourceAction.ID},
	}); err != nil {
		t.Fatal(err)
	}
	exportPath, err := service.ExportSettings(ctx, filepath.Join(directory, "portable.json"), "1.1.5-test")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.store.SetAccountOwner(ctx, "owner-b"); err != nil {
		t.Fatal(err)
	}
	targetSetup := domain.DefaultSetupSettings()
	targetSetup.TikTokUsername = "creator_b"
	targetSetup.PublicOverlayURL = "https://target.example.com"
	if _, err := service.store.SaveSetupSettings(ctx, targetSetup); err != nil {
		t.Fatal(err)
	}
	result, err := service.ImportSettings(ctx, exportPath)
	if err != nil {
		t.Fatal(err)
	}
	if result.Actions != 1 || result.EventRules != 1 {
		t.Fatalf("unexpected import result: %+v", result)
	}

	loadedSetup, err := service.store.SetupSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if loadedSetup.TikTokUsername != "creator_b" || loadedSetup.PublicOverlayURL != "https://target.example.com" || loadedSetup.MinecraftAddress != "127.0.0.9" {
		t.Fatalf("target account identity was not preserved: %+v", loadedSetup)
	}
	loadedActions, err := service.ListActions(ctx)
	if err != nil || len(loadedActions) != 1 {
		t.Fatalf("unexpected target Actions: actions=%+v err=%v", loadedActions, err)
	}
	if loadedActions[0].ID == sourceAction.ID {
		t.Fatal("import reused the source Action ID")
	}
	loadedRules, err := service.ListEventRules(ctx)
	if err != nil || len(loadedRules) != 1 || len(loadedRules[0].AllActionIDs) != 1 || loadedRules[0].AllActionIDs[0] != loadedActions[0].ID {
		t.Fatalf("import did not remap Event Action references: rules=%+v err=%v", loadedRules, err)
	}
	if _, err := service.store.SetAccountOwner(ctx, "owner-a"); err != nil {
		t.Fatal(err)
	}
	sourceActions, err := service.ListActions(ctx)
	if err != nil || len(sourceActions) != 1 || sourceActions[0].ID != sourceAction.ID {
		t.Fatalf("source account configuration changed: actions=%+v err=%v", sourceActions, err)
	}
}

func TestImportSettingsRejectsPresetChangedAfterPreview(t *testing.T) {
	service := newTestService(t, nil, nil)
	ctx := context.Background()
	path, err := service.ExportSettings(ctx, filepath.Join(t.TempDir(), "preset-import.json"), "1.3.0-test")
	if err != nil {
		t.Fatal(err)
	}
	preview, err := service.PreviewSettingsImport(ctx, path)
	if err != nil || preview.PresetID == "" {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	second, err := service.CreateActionPreset(ctx, "Second")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SelectActionPreset(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ImportSettingsVerified(ctx, path, preview.FileSHA256, "1.3.0-test", preview.PresetID); err == nil || !strings.Contains(err.Error(), "active preset changed after preflight") {
		t.Fatalf("stale preset import was accepted: %v", err)
	}
}

func TestExportSettingsWaitsForPresetReadLock(t *testing.T) {
	service := newTestService(t, nil, nil)
	exportPath := filepath.Join(t.TempDir(), "locked-export.json")
	service.presetMu.Lock()
	type exportResult struct {
		path string
		err  error
	}
	done := make(chan exportResult, 1)
	go func() {
		path, err := service.ExportSettings(context.Background(), exportPath, "1.3.0-test")
		done <- exportResult{path: path, err: err}
	}()
	select {
	case result := <-done:
		service.presetMu.Unlock()
		t.Fatalf("export bypassed preset read lock: path=%q err=%v", result.path, result.err)
	case <-time.After(50 * time.Millisecond):
	}
	service.presetMu.Unlock()
	select {
	case result := <-done:
		if result.err != nil || result.path == "" {
			t.Fatalf("export after unlock: path=%q err=%v", result.path, result.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("export remained blocked after preset lock was released")
	}
}

func TestAccountScopeChangesWaitForPresetOperations(t *testing.T) {
	verified := make(chan struct{})
	var verifiedOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/account/access" {
			verifiedOnce.Do(func() { close(verified) })
		}
		if serveTestSupabaseAssignment(writer, request, "scope-token", "scope-user", "scope_creator") {
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()
	service := newTestService(t, nil, func(options *Options) {
		options.SupabaseURL = server.URL
		options.SupabasePublishableKey = "publishable-test-key"
		options.CloudOverlayURL = server.URL
	})

	service.presetMu.RLock()
	configureDone := make(chan error, 1)
	go func() {
		configureDone <- service.ConfigureCloudAuth(context.Background(), "scope-token", "scope-user", "scope_creator", testOverlayID)
	}()
	select {
	case <-verified:
	case <-time.After(5 * time.Second):
		service.presetMu.RUnlock()
		t.Fatal("authorization verification did not complete")
	}
	select {
	case err := <-configureDone:
		service.presetMu.RUnlock()
		t.Fatalf("account scope changed while a preset operation was active: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	service.presetMu.RUnlock()
	select {
	case err := <-configureDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("account configuration remained blocked after preset operation completed")
	}

	service.presetMu.RLock()
	clearDone := make(chan struct{}, 1)
	go func() {
		service.ClearCloudAuth(context.Background())
		clearDone <- struct{}{}
	}()
	select {
	case <-clearDone:
		service.presetMu.RUnlock()
		t.Fatal("account scope cleared while a preset operation was active")
	case <-time.After(50 * time.Millisecond):
	}
	service.presetMu.RUnlock()
	select {
	case <-clearDone:
	case <-time.After(5 * time.Second):
		t.Fatal("account clear remained blocked after preset operation completed")
	}
}

func TestEventCatalogStaysInMemory(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "catalog.db")
	service := openTestServiceAt(t, databasePath)
	service.observeCatalog(domain.NormalizedEvent{SessionID: "room-1", Trigger: domain.TriggerGiftSpecific, GiftID: 5655, GiftName: "Rose", GiftCoins: 1})
	service.observeCatalog(domain.NormalizedEvent{SessionID: "room-1", Trigger: domain.TriggerSubscriberEmote, EmoteID: "wave"})
	service.observeCatalog(domain.NormalizedEvent{SessionID: "room-1", Trigger: domain.TriggerFanSticker, EmoteID: "fan-1"})
	catalog := service.EventCatalog()
	if len(catalog.Gifts) != 1 || len(catalog.SubscriberEmotes) != 1 || len(catalog.FanStickers) != 1 {
		t.Fatalf("unexpected in-memory catalog: %+v", catalog)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openTestServiceAt(t, databasePath)
	defer reopened.Close()
	loaded := reopened.EventCatalog()
	if len(loaded.Gifts) != 0 || len(loaded.SubscriberEmotes) != 0 || len(loaded.FanStickers) != 0 {
		t.Fatalf("catalog must not persist: %+v", loaded)
	}
}

func TestRefreshEventCatalogRequiresUsernameSavedOnSetup(t *testing.T) {
	service := newTestService(t, nil, nil)

	_, err := service.RefreshEventCatalog(context.Background())
	if err == nil || !strings.Contains(err.Error(), "enter and save it on Setup") {
		t.Fatalf("expected Setup username error, got %v", err)
	}
}

func TestActionsAndEventsPersistAcrossServiceRestart(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "configuration.db")
	service := openTestServiceAt(t, databasePath)
	action, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Persistent Alert", Enabled: true, Effects: []domain.EffectType{domain.EffectAlert},
		Screen: 1, Duration: 5, Volume: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	rule, err := service.SaveEventRule(context.Background(), domain.EventRule{
		Active: true, Audience: domain.AudienceEveryone, Trigger: domain.TriggerFollow,
		AllActionIDs: []string{action.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openTestServiceAt(t, databasePath)
	defer reopened.Close()
	actions, err := reopened.ListActions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	rules, err := reopened.ListEventRules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].ID != action.ID || len(rules) != 1 || rules[0].ID != rule.ID {
		t.Fatalf("configuration did not survive restart: actions=%+v rules=%+v", actions, rules)
	}
}

func TestPictureActionCopiesFileAndPersistsAssetSettings(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "selected.gif")
	if err := os.WriteFile(source, []byte("GIF89a-persistent-picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	databasePath := filepath.Join(directory, "picture.db")
	service := openTestServiceAt(t, databasePath)
	saved, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Persistent Picture", Enabled: true, Effects: []domain.EffectType{domain.EffectPicture},
		Screen: 1, Duration: 5, Volume: 100,
		EffectSettings: map[string]interface{}{"pictureSourcePath": source, "pictureName": "selected.gif"},
	})
	if err != nil {
		service.Close()
		t.Fatal(err)
	}
	asset, _ := saved.EffectSettings["pictureAsset"].(string)
	if asset == "" {
		service.Close()
		t.Fatalf("picture asset was not stored: %+v", saved.EffectSettings)
	}
	if _, err := os.Stat(filepath.Join(directory, "media", "pictures", asset)); err != nil {
		service.Close()
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openTestServiceAt(t, databasePath)
	defer reopened.Close()
	actions, err := reopened.ListActions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].EffectSettings["pictureAsset"] != asset {
		t.Fatalf("picture settings did not persist: %+v", actions)
	}
}

func TestVideoActionCopiesFileAndPersistsAssetSettings(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "selected.mp4")
	if err := os.WriteFile(source, []byte("persistent-local-video"), 0o600); err != nil {
		t.Fatal(err)
	}
	databasePath := filepath.Join(directory, "video.db")
	service := openTestServiceAt(t, databasePath)
	saved, err := service.SaveAction(context.Background(), domain.Action{
		Name: "Persistent Video", Enabled: true, Effects: []domain.EffectType{domain.EffectVideo},
		Screen: 1, Duration: 5, Volume: 100,
		EffectSettings: map[string]interface{}{"videoSourcePath": source, "videoName": "selected.mp4"},
	})
	if err != nil {
		service.Close()
		t.Fatal(err)
	}
	asset, _ := saved.EffectSettings["videoAsset"].(string)
	if asset == "" {
		service.Close()
		t.Fatalf("video asset was not stored: %+v", saved.EffectSettings)
	}
	if _, err := os.Stat(filepath.Join(directory, "media", "videos", asset)); err != nil {
		service.Close()
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openTestServiceAt(t, databasePath)
	defer reopened.Close()
	actions, err := reopened.ListActions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].EffectSettings["videoAsset"] != asset || actions[0].EffectSettings["videoName"] != "selected.mp4" {
		t.Fatalf("video settings did not persist: %+v", actions)
	}
}
