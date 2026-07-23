package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientSignsInResolvesUsernameAndRestoresSession(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("apikey") != "publishable-test" {
			http.Error(writer, "missing API key", http.StatusUnauthorized)
			return
		}
		switch request.URL.Path {
		case "/auth/v1/token":
			if request.URL.Query().Get("grant_type") != "password" {
				http.Error(writer, "wrong grant", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{
				"access_token": "access-1", "refresh_token": "refresh-1", "expires_in": 3600,
				"user": map[string]interface{}{"id": "user-1", "email": "buyer@example.com", "app_metadata": map[string]interface{}{}},
			})
		case "/rest/v1/rpc/get_my_liveflow_access":
			if request.Header.Get("Authorization") != "Bearer access-1" {
				http.Error(writer, "wrong access token", http.StatusUnauthorized)
				return
			}
			_, _ = writer.Write([]byte(`{"tiktok_username":"waletagensi","active":true,"expired":false,"expires_at":null}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	vault := NewMemoryVault()
	client, err := New(server.URL, "publishable-test", vault)
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient = server.Client()
	state, err := client.SignIn(context.Background(), "BUYER@example.com", "password")
	if err != nil {
		t.Fatal(err)
	}
	if !state.Authenticated || !state.Authorized || state.TikTokUsername != "waletagensi" || state.Email != "buyer@example.com" {
		t.Fatalf("unexpected auth state: %+v", state)
	}
	if _, err := vault.Load(); err != nil {
		t.Fatalf("session was not persisted: %v", err)
	}

	restored, err := New(server.URL, "publishable-test", vault)
	if err != nil {
		t.Fatal(err)
	}
	restored.httpClient = server.Client()
	restoredState, err := restored.Restore(context.Background())
	if err != nil || !restoredState.Authorized || restoredState.UserID != "user-1" {
		t.Fatalf("session was not restored: state=%+v err=%v", restoredState, err)
	}
}

func TestClientRefreshesExpiredSessionAndSignsOut(t *testing.T) {
	logoutCalled := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/auth/v1/token":
			if request.URL.Query().Get("grant_type") != "refresh_token" {
				http.Error(writer, "wrong grant", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{
				"access_token": "access-new", "refresh_token": "refresh-new", "expires_in": 3600,
				"user": map[string]interface{}{"id": "user-2", "email": "user@example.com", "app_metadata": map[string]interface{}{}},
			})
		case "/rest/v1/rpc/get_my_liveflow_access":
			_, _ = writer.Write([]byte(`{"tiktok_username":"streamer_name","active":true,"expired":false,"expires_at":null}`))
		case "/auth/v1/logout":
			logoutCalled = true
			writer.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	vault := NewMemoryVault()
	expired := session{
		AccessToken: "access-old", RefreshToken: "refresh-old", ExpiresAt: time.Now().Add(-time.Minute).Unix(),
		User: authUser{ID: "user-2", Email: "user@example.com"},
	}
	encoded, _ := json.Marshal(expired)
	_ = vault.Save(encoded)
	client, err := New(server.URL, "publishable-test", vault)
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient = server.Client()
	state, err := client.Restore(context.Background())
	if err != nil || !state.Authorized || state.TikTokUsername != "streamer_name" {
		t.Fatalf("expired session was not refreshed: state=%+v err=%v", state, err)
	}
	if err := client.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !logoutCalled {
		t.Fatal("Supabase logout endpoint was not called")
	}
	if _, err := vault.Load(); err != ErrSessionNotFound {
		t.Fatalf("credential was not deleted: %v", err)
	}
}

func TestClientKeepsAuthenticatedStateWhenAdminMappingIsMissing(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/auth/v1/token":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{
				"access_token": "access", "refresh_token": "refresh", "expires_in": 3600,
				"user": map[string]interface{}{"id": "user-3", "email": "pending@example.com", "app_metadata": map[string]interface{}{}},
			})
		case "/rest/v1/rpc/get_my_liveflow_access":
			_, _ = writer.Write([]byte(`null`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	client, _ := New(server.URL, "publishable-test", NewMemoryVault())
	client.httpClient = server.Client()
	state, err := client.SignIn(context.Background(), "pending@example.com", "password")
	if err != nil {
		t.Fatal(err)
	}
	if !state.Authenticated || state.Authorized || state.TikTokUsername != "" {
		t.Fatalf("unexpected pending state: %+v", state)
	}
}

func TestClientRevalidateRevokesDisabledAccount(t *testing.T) {
	enabled := true
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/auth/v1/token":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{
				"access_token": "access", "refresh_token": "refresh", "expires_in": 3600,
				"user": map[string]interface{}{"id": "user-4", "email": "active@example.com", "app_metadata": map[string]interface{}{"tiktok_username": "stale_fallback"}},
			})
		case "/rest/v1/rpc/get_my_liveflow_access":
			if enabled {
				_, _ = writer.Write([]byte(`{"tiktok_username":"waletagensi","active":true,"expired":false,"expires_at":null}`))
			} else {
				_, _ = writer.Write([]byte(`{"tiktok_username":"waletagensi","active":false,"expired":false,"expires_at":null}`))
			}
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	client, _ := New(server.URL, "publishable-test", NewMemoryVault())
	client.httpClient = server.Client()
	state, err := client.SignIn(context.Background(), "active@example.com", "password")
	if err != nil || !state.Authorized {
		t.Fatalf("initial authorization failed: state=%+v err=%v", state, err)
	}
	enabled = false
	state, err = client.Revalidate(context.Background())
	if err != nil || !state.Authenticated || state.Authorized || state.TikTokUsername != "waletagensi" {
		t.Fatalf("disabled account stayed authorized: state=%+v err=%v", state, err)
	}
}

func TestClientRevalidateAppliesAdminUsernameReassignment(t *testing.T) {
	assignedUsername := "old_username"
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/auth/v1/token":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{
				"access_token": "access", "refresh_token": "refresh", "expires_in": 3600,
				"user": map[string]interface{}{"id": "user-5", "email": "reassigned@example.com", "app_metadata": map[string]interface{}{}},
			})
		case "/rest/v1/rpc/get_my_liveflow_access":
			_ = json.NewEncoder(writer).Encode(accountAccess{TikTokUsername: assignedUsername, Active: true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, _ := New(server.URL, "publishable-test", NewMemoryVault())
	client.httpClient = server.Client()
	state, err := client.SignIn(context.Background(), "reassigned@example.com", "password")
	if err != nil || state.TikTokUsername != "old_username" {
		t.Fatalf("initial assignment failed: state=%+v err=%v", state, err)
	}

	assignedUsername = "new_username"
	state, err = client.Revalidate(context.Background())
	if err != nil || !state.Authorized || state.TikTokUsername != "new_username" {
		t.Fatalf("Admin reassignment was not applied immediately: state=%+v err=%v", state, err)
	}
}

func TestClientKeepsLastVerifiedAuthorizationDuringTemporarySupabaseFailure(t *testing.T) {
	available := true
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/auth/v1/token":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{
				"access_token": "access", "refresh_token": "refresh", "expires_in": 3600,
				"user": map[string]interface{}{"id": "user-grace", "email": "grace@example.com"},
			})
		case "/rest/v1/rpc/get_my_liveflow_access":
			if !available {
				http.Error(writer, "temporary outage", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(writer).Encode(accountAccess{TikTokUsername: "waletagensi", Active: true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, _ := New(server.URL, "publishable-test", NewMemoryVault())
	client.httpClient = server.Client()
	state, err := client.SignIn(context.Background(), "grace@example.com", "password")
	if err != nil || !state.Authorized {
		t.Fatalf("initial authorization failed: state=%+v err=%v", state, err)
	}
	available = false
	state, err = client.Revalidate(context.Background())
	if err != nil || !state.Authorized || state.TikTokUsername != "waletagensi" {
		t.Fatalf("temporary outage revoked a verified account: state=%+v err=%v", state, err)
	}
}

func TestClientReportsExpiredTrialAtLogin(t *testing.T) {
	expiredAt := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/auth/v1/token":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{
				"access_token": "access", "refresh_token": "refresh", "expires_in": 3600,
				"user": map[string]interface{}{"id": "trial-user", "email": "trial@example.com", "app_metadata": map[string]interface{}{}},
			})
		case "/rest/v1/rpc/get_my_liveflow_access":
			_ = json.NewEncoder(writer).Encode(accountAccess{TikTokUsername: "trialstreamer", Active: true, Expired: true, ExpiresAt: &expiredAt})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, _ := New(server.URL, "publishable-test", NewMemoryVault())
	client.httpClient = server.Client()
	state, err := client.SignIn(context.Background(), "trial@example.com", "password")
	if err != nil {
		t.Fatal(err)
	}
	if !state.Authenticated || state.Authorized || !state.Expired || state.ExpiresAt == nil || !state.ExpiresAt.Equal(expiredAt) {
		t.Fatalf("expired trial was not reported correctly: %+v", state)
	}
}
