package main

import (
	"strings"
	"testing"

	"LiveFlowStudio/internal/domain"
)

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
