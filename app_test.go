package main

import (
	"encoding/json"
	"strings"
	"testing"

	"LiveFlowStudio/internal/domain"
)

func TestPublicAuthStateOmitsSupabaseUserID(t *testing.T) {
	public := publicAuthState(domain.AuthState{
		Authenticated: true,
		Authorized:    true,
		UserID:        "supabase-user-secret",
		Email:         "buyer@example.com",
	})
	payload, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(payload)
	if strings.Contains(encoded, "supabase-user-secret") || strings.Contains(encoded, "userId") {
		t.Fatalf("public auth state exposed the internal user ID: %s", encoded)
	}
}

func TestPublicBackendStatusOmitsSensitiveRuntimeMetadata(t *testing.T) {
	public := publicBackendStatus(domain.BackendStatus{
		Ready:           true,
		DatabasePath:    `C:\Users\secret\liveflow.db`,
		OverlayAddress:  "http://127.0.0.1:49152/secret",
		Live:            true,
		LiveUsername:    "private_streamer",
		SessionID:       "session-secret",
		ActionsEnabled:  true,
		Capabilities:    domain.CapabilitySet{},
		IngestQueueSize: 42,
		Saweria:         domain.SaweriaConnectionStatus{Configured: true},
	})
	payload, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(payload)
	for _, forbidden := range []string{
		"databasePath", "overlayAddress", "liveUsername", "sessionId", "capabilities", "ingestQueueSize",
		"liveflow.db", "49152", "private_streamer", "session-secret",
	} {
		if strings.Contains(encoded, forbidden) {
			t.Fatalf("public backend status exposed %q: %s", forbidden, encoded)
		}
	}
	for _, required := range []string{"ready", "live", "actionsEnabled", "saweria"} {
		if !strings.Contains(encoded, required) {
			t.Fatalf("public backend status omitted required field %q: %s", required, encoded)
		}
	}
}

func TestRequireCurrentLiveAssignmentRejectsStaleUsername(t *testing.T) {
	_, err := requireCurrentLiveAssignment("old_username", domain.AuthState{
		Authenticated:  true,
		Authorized:     true,
		TikTokUsername: "new_username",
	})
	if err == nil || !strings.Contains(err.Error(), "@new_username") {
		t.Fatalf("stale username was not rejected with the current assignment: %v", err)
	}
}

func TestRequireCurrentLiveAssignmentAcceptsNormalizedCurrentUsername(t *testing.T) {
	username, err := requireCurrentLiveAssignment(" @@Current_User ", domain.AuthState{
		Authenticated:  true,
		Authorized:     true,
		TikTokUsername: "current_user",
	})
	if err != nil || username != "current_user" {
		t.Fatalf("current username was rejected: username=%q err=%v", username, err)
	}
}

func TestRequireCurrentLiveAssignmentRejectsRevokedAccount(t *testing.T) {
	_, err := requireCurrentLiveAssignment("old_username", domain.AuthState{
		Authenticated: true,
		Message:       "This account does not have an active TikTok username assigned by Admin.",
	})
	if err == nil || !strings.Contains(err.Error(), "does not have") {
		t.Fatalf("revoked account was not rejected: %v", err)
	}
}
