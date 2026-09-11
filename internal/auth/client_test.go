package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"LiveFlowStudio/internal/domain"
)

type deleteFailVault struct {
	SessionVault
}

func (deleteFailVault) Delete() error { return errors.New("credential store is unavailable") }

func TestClientOfflineSignInDoesNotExposeProjectURL(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	client, err := New(server.URL, "publishable-test", NewMemoryVault())
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient = server.Client()
	server.Close()

	_, err = client.SignIn(context.Background(), "buyer@example.com", "password")
	if err == nil {
		t.Fatal("expected offline sign-in error")
	}
	if strings.Contains(err.Error(), server.URL) || strings.Contains(err.Error(), "/auth/v1/token") || !strings.Contains(err.Error(), "internet connection") {
		t.Fatalf("offline sign-in error was not safe: %v", err)
	}
}

func TestClientSignsInResolvesUsernameAndRestoresSession(t *testing.T) {
	activateCalled := false
	accessCalled := false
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
		case "/api/account/access", "/api/account/activate":
			if request.URL.Path == "/api/account/activate" {
				activateCalled = true
			} else {
				accessCalled = true
			}
			if request.Header.Get("Authorization") != "Bearer access-1" {
				http.Error(writer, "wrong access token", http.StatusUnauthorized)
				return
			}
			_, _ = writer.Write([]byte(`{"tiktok_username":"waletagensi","overlay_id":"48372615","active":true,"expired":false,"expires_at":null,"session_active":true}`))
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
	if !state.Authenticated || !state.Authorized || state.TikTokUsername != "waletagensi" || state.OverlayID != "48372615" || state.Email != "buyer@example.com" || !activateCalled {
		t.Fatalf("unexpected activated auth state: %+v activateCalled=%v", state, activateCalled)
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
	if err != nil || !restoredState.Authorized || restoredState.UserID != "user-1" || restoredState.OverlayID != "48372615" || !accessCalled {
		t.Fatalf("session was not restored through access validation: state=%+v accessCalled=%v err=%v", restoredState, accessCalled, err)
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
		case "/api/account/access", "/api/account/activate":
			_, _ = writer.Write([]byte(`{"tiktok_username":"streamer_name","overlay_id":"48372615","active":true,"expired":false,"expires_at":null,"session_active":true}`))
		case "/auth/v1/logout":
			if request.URL.Query().Get("scope") != "local" {
				http.Error(writer, "wrong logout scope", http.StatusBadRequest)
				return
			}
			logoutCalled = true
			writer.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	vault := NewMemoryVault()
	expired := session{
		AccessToken: "access-old", RefreshToken: "refresh-old", ExpiresAt: time.Now().Add(-time.Minute).Unix(), // secret-scan: allow-test-fixture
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

func TestClientSignOutClearsRuntimeStateWhenVaultDeleteFails(t *testing.T) {
	vault := deleteFailVault{SessionVault: NewMemoryVault()}
	client, err := New("https://example.invalid", "publishable-test", vault)
	if err != nil {
		t.Fatal(err)
	}
	client.setState(&session{User: authUser{ID: "user-logout", Email: "buyer@example.com"}}, domain.AuthState{
		Authenticated: true,
		Authorized:    true,
		UserID:        "user-logout",
	})
	var emitted SessionUpdate
	client.SetOnChange(func(update SessionUpdate) { emitted = update })

	err = client.SignOut(context.Background())
	if err == nil || !strings.Contains(err.Error(), "delete Windows credential") {
		t.Fatalf("expected credential deletion error, got %v", err)
	}
	if state := client.CachedState(); state.Authenticated || state.Authorized || state.UserID != "" {
		t.Fatalf("logout failure left cached authorization active: %+v", state)
	}
	if client.currentSession() != nil {
		t.Fatal("logout failure left the runtime session active")
	}
	if emitted.State.Authenticated || emitted.State.Authorized || emitted.AccessToken != "" {
		t.Fatalf("logout failure emitted an active session: %+v", emitted)
	}
}

func TestClientRejectsIncompleteRefreshSession(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/auth/v1/token" {
			http.NotFound(writer, request)
			return
		}
		_ = json.NewEncoder(writer).Encode(map[string]interface{}{
			"access_token": "access-new",
			"expires_in":   3600,
			"user":         map[string]interface{}{"id": "user-refresh", "email": "buyer@example.com"},
		})
	}))
	defer server.Close()

	vault := NewMemoryVault()
	encoded, _ := json.Marshal(session{
		AccessToken: "access-old", RefreshToken: "refresh-old", ExpiresAt: time.Now().Add(-time.Minute).Unix(), // secret-scan: allow-test-fixture
		User: authUser{ID: "user-refresh", Email: "buyer@example.com"},
	})
	_ = vault.Save(encoded)
	client, err := New(server.URL, "publishable-test", vault)
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient = server.Client()

	state, err := client.Restore(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Authenticated || state.Authorized || client.currentSession() != nil {
		t.Fatalf("incomplete refresh response remained active: %+v", state)
	}
	if _, err := vault.Load(); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("invalid refreshed credential was not deleted: %v", err)
	}
}

func TestClientAuthorizationGuardFailureIsCachedAndEmittedFailClosed(t *testing.T) {
	client, err := New("https://example.invalid", "publishable-test", NewMemoryVault())
	if err != nil {
		t.Fatal(err)
	}
	client.SetAuthorizationGuard(func(update SessionUpdate) error {
		if update.AccessToken != "access" || update.State.UserID != "user-config" {
			t.Fatalf("guard received the wrong session update: %+v", update)
		}
		return errors.New("backend configuration failed")
	})
	var emitted SessionUpdate
	client.SetOnChange(func(update SessionUpdate) { emitted = update })

	state := client.setState(&session{AccessToken: "access", User: authUser{ID: "user-config"}}, domain.AuthState{
		Authenticated: true,
		Authorized:    true,
		UserID:        "user-config",
	})
	if state.Authorized || !strings.Contains(state.Message, "backend configuration failed") {
		t.Fatalf("guard failure was returned as authorized: %+v", state)
	}
	if cached := client.CachedState(); cached.Authorized || cached.Message != state.Message {
		t.Fatalf("guard failure was not stored atomically: %+v", cached)
	}
	if emitted.State.Authorized || emitted.State.Message != state.Message {
		t.Fatalf("guard failure emitted an authorized state: %+v", emitted)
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
		case "/api/account/access":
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
		case "/api/account/access", "/api/account/activate":
			if enabled {
				_, _ = writer.Write([]byte(`{"tiktok_username":"waletagensi","overlay_id":"48372615","active":true,"expired":false,"expires_at":null,"session_active":true}`))
			} else {
				_, _ = writer.Write([]byte(`{"tiktok_username":"waletagensi","overlay_id":"48372615","active":false,"expired":false,"expires_at":null,"session_active":true}`))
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
		case "/api/account/access", "/api/account/activate":
			_ = json.NewEncoder(writer).Encode(accountAccess{TikTokUsername: assignedUsername, OverlayID: "48372615", Active: true, SessionActive: true})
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

func TestClientRevalidateKeepsVerifiedSessionDuringTemporarySupabaseFailure(t *testing.T) {
	available := true
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/auth/v1/token":
			_ = json.NewEncoder(writer).Encode(map[string]interface{}{
				"access_token": "access", "refresh_token": "refresh", "expires_in": 3600,
				"user": map[string]interface{}{"id": "user-grace", "email": "grace@example.com"},
			})
		case "/api/account/access", "/api/account/activate":
			if !available {
				http.Error(writer, "temporary outage", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(writer).Encode(accountAccess{TikTokUsername: "waletagensi", OverlayID: "48372615", Active: true, SessionActive: true})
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
	if err != nil || !state.Authenticated || !state.Authorized || state.TikTokUsername != "waletagensi" {
		t.Fatalf("temporary outage revoked the verified session: state=%+v err=%v", state, err)
	}
	if cached := client.CachedState(); !cached.Authorized {
		t.Fatalf("temporary outage revoked cached authorization: %+v", cached)
	}
	if _, err := client.vault.Load(); err != nil {
		t.Fatalf("temporary outage deleted the saved session: %v", err)
	}
}
func TestClientExpiredTokenKeepsVerifiedSessionDuringNetworkFailure(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/auth/v1/token" {
			http.Error(writer, "temporary outage", http.StatusServiceUnavailable)
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()

	vault := NewMemoryVault()
	current := &session{
		AccessToken: "expired-access", RefreshToken: "valid-refresh", // secret-scan: allow-test-fixture
		ExpiresAt: time.Now().Add(-time.Minute).Unix(),
		User:      authUser{ID: "user-network", Email: "network@example.com"},
	}
	encoded, _ := json.Marshal(current)
	if err := vault.Save(encoded); err != nil {
		t.Fatal(err)
	}
	client, _ := New(server.URL, "publishable-test", vault)
	client.httpClient = server.Client()
	client.setSession(current)
	client.state = domain.AuthState{
		Authenticated: true, Authorized: true, UserID: current.User.ID,
		Email: current.User.Email, TikTokUsername: "waletagensi", OverlayID: "48372615",
	}

	state, err := client.RefreshIfNeeded(context.Background())
	if err != nil || !state.Authenticated || !state.Authorized {
		t.Fatalf("network failure revoked an otherwise verified session: state=%+v err=%v", state, err)
	}
	if client.currentSession() == nil {
		t.Fatal("network failure cleared the runtime session")
	}
	if _, err := vault.Load(); err != nil {
		t.Fatalf("network failure deleted the refresh credential: %v", err)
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
		case "/api/account/access", "/api/account/activate":
			_ = json.NewEncoder(writer).Encode(accountAccess{TikTokUsername: "trialstreamer", OverlayID: "48372615", Active: true, Expired: true, ExpiresAt: &expiredAt, SessionActive: true})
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

func TestClientUpdatesTikTokUsernameWithoutChangingOverlayID(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/account/username" {
			http.NotFound(writer, request)
			return
		}
		if request.Header.Get("Authorization") != "Bearer access" || request.Header.Get("X-LiveFlow-Device") != "" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		var payload map[string]string
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || payload["tiktokUsername"] != "new.creator" {
			http.Error(writer, "invalid username", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(writer).Encode(accountAccess{TikTokUsername: "new.creator", OverlayID: "48372615", Active: true, SessionActive: true})
	}))
	defer server.Close()

	client, err := New(server.URL, "publishable-test", NewMemoryVault())
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient = server.Client()
	client.setSession(&session{AccessToken: "access", RefreshToken: "refresh", User: authUser{ID: "user-1", Email: "buyer@example.com"}})

	state, err := client.UpdateTikTokUsername(context.Background(), " @@New.Creator ")
	if err != nil {
		t.Fatal(err)
	}
	if !state.Authorized || state.TikTokUsername != "new.creator" || state.OverlayID != "48372615" {
		t.Fatalf("username update changed overlay identity or authorization: %+v", state)
	}
}

func TestClientRevalidatesAfterAmbiguousUsernameUpdateFailure(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/account/username":
			http.Error(writer, "response lost after commit", http.StatusServiceUnavailable)
		case "/api/account/access":
			_ = json.NewEncoder(writer).Encode(accountAccess{TikTokUsername: "new.creator", OverlayID: "48372615", Active: true, SessionActive: true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, "publishable-test", NewMemoryVault())
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient = server.Client()
	current := &session{AccessToken: "access", RefreshToken: "refresh", User: authUser{ID: "user-1", Email: "buyer@example.com"}}
	client.setSession(current)
	client.state = domain.AuthState{Authenticated: true, Authorized: true, UserID: "user-1", TikTokUsername: "old.creator", OverlayID: "48372615"}

	state, err := client.UpdateTikTokUsername(context.Background(), "new.creator")
	if err == nil {
		t.Fatal("expected the ambiguous mutation response error to be returned")
	}
	if !state.Authorized || state.TikTokUsername != "new.creator" || client.CachedState().TikTokUsername != "new.creator" {
		t.Fatalf("authoritative revalidation did not replace stale username: state=%+v cached=%+v", state, client.CachedState())
	}
}

func TestClientFailsClosedWhenUsernameUpdateAndRevalidationBothFail(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/account/username" || request.URL.Path == "/api/account/access" {
			http.Error(writer, "account service unavailable", http.StatusServiceUnavailable)
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()

	client, err := New(server.URL, "publishable-test", NewMemoryVault())
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient = server.Client()
	client.setSession(&session{AccessToken: "access", RefreshToken: "refresh", User: authUser{ID: "user-1", Email: "buyer@example.com"}})
	client.state = domain.AuthState{Authenticated: true, Authorized: true, UserID: "user-1", TikTokUsername: "old.creator", OverlayID: "48372615"}

	state, err := client.UpdateTikTokUsername(context.Background(), "new.creator")
	if err == nil {
		t.Fatal("expected username update failure")
	}
	if !state.Authenticated || state.Authorized || state.TikTokUsername != "" || client.CachedState().Authorized {
		t.Fatalf("ambiguous failure did not revoke stale runtime authorization: state=%+v cached=%+v", state, client.CachedState())
	}
}

func TestClientClearsSupersededSession(t *testing.T) {
	vault := NewMemoryVault()
	current := session{
		AccessToken: "old-access", RefreshToken: "old-refresh", ExpiresAt: time.Now().Add(time.Hour).Unix(), // secret-scan: allow-test-fixture
		User: authUser{ID: "user-1", Email: "buyer@example.com"},
	}
	encoded, _ := json.Marshal(current)
	if err := vault.Save(encoded); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/account/access" {
			http.Error(writer, `{"error":"session_replaced","message":"This login was replaced by a newer session."}`, http.StatusConflict)
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()

	client, err := New(server.URL, "publishable-test", vault)
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient = server.Client()
	state, err := client.Restore(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Authenticated || state.Authorized || client.currentSession() != nil || !strings.Contains(state.Message, "replaced by a newer session") {
		t.Fatalf("superseded session remained usable: %+v", state)
	}
	if _, err := vault.Load(); err != ErrSessionNotFound {
		t.Fatalf("superseded refresh token was not deleted: %v", err)
	}
}
