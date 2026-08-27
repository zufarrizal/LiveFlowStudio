package accesscontrol

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSupabaseVerifiesAuthenticatedUserAndAssignment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != "publishable-test-key" || r.Header.Get("Authorization") != "Bearer access-token" {
			t.Fatalf("missing authenticated Supabase headers")
		}
		switch r.URL.Path {
		case "/auth/v1/user":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "user-1"})
		case "/api/account/access":
			if r.Method != http.MethodPost {
				t.Fatalf("unexpected RPC method %s", r.Method)
			}
			_, _ = w.Write([]byte(`{"tiktok_username":"waletagensi","active":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewSupabase(server.URL, "publishable-test-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.VerifyAuthenticatedAssignment(context.Background(), "access-token", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "user-1", "  @WaletAgensi "); err != nil {
		t.Fatal(err)
	}
}

func TestSupabaseRejectsMismatchedAuthenticatedAssignment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/v1/user":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "user-1"})
		case "/api/account/access":
			_, _ = w.Write([]byte(`{"tiktok_username":"different-user","active":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewSupabase(server.URL, "publishable-test-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.VerifyAuthenticatedAssignment(context.Background(), "access-token", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "user-1", "waletagensi"); err == nil {
		t.Fatal("expected mismatched assignment to be rejected")
	}
}

func TestSupabaseRejectsExpiredAuthenticatedAssignment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/v1/user":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "user-1"})
		case "/api/account/access":
			_, _ = w.Write([]byte(`{"tiktok_username":"waletagensi","active":true,"expired":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewSupabase(server.URL, "publishable-test-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.VerifyAuthenticatedAssignment(context.Background(), "access-token", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "user-1", "waletagensi"); err == nil {
		t.Fatal("expected expired assignment to be rejected")
	}
}

func TestSupabaseRejectsTokenOwnedByAnotherUser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/v1/user" {
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "actual-user"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	client, err := NewSupabase(server.URL, "publishable-test-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.VerifyAuthenticatedAssignment(context.Background(), "access-token", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "forged-user", "waletagensi"); err == nil {
		t.Fatal("expected token and user ID mismatch to be rejected")
	}
}
