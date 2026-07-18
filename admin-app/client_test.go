package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestListUsersCombinesAuthAndAccountMappings(t *testing.T) {
	created := time.Date(2026, 7, 18, 10, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get("apikey") != "sb_secret_test" {
			t.Fatalf("secret key was not sent as apikey")
		}
		if request.Header.Get("Authorization") != "" {
			t.Fatalf("new secret key must not be sent as a JWT bearer token")
		}
		switch {
		case strings.HasPrefix(request.URL.Path, "/auth/v1/admin/users"):
			_ = json.NewEncoder(response).Encode(authUsersResponse{Users: []authUser{{ID: "user-1", Email: "buyer@example.com", CreatedAt: created, EmailConfirmedAt: &created}}})
		case request.URL.Path == "/rest/v1/liveflow_accounts":
			_ = json.NewEncoder(response).Encode([]accountMapping{{UserID: "user-1", TikTokUsername: "waletagensi", Active: true}})
		case request.URL.Path == "/rest/v1/allowed_tiktok_users":
			_ = json.NewEncoder(response).Encode([]allowedTikTokUser{{ID: "allowed-1", Username: "waletagensi", NormalizedUsername: "waletagensi", Enabled: true}})
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()
	client := &adminClient{projectURL: server.URL, secretKey: "sb_secret_test", httpClient: server.Client()}
	users, err := client.listUsers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].TikTokUsername != "waletagensi" || !users[0].Active || !users[0].EmailConfirmed {
		t.Fatalf("unexpected combined users: %+v", users)
	}
}

func TestCreateUserRollsBackAuthUserWhenMappingFails(t *testing.T) {
	authDeleted := false
	allowedDeleted := false
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodPost && request.URL.Path == "/auth/v1/admin/users":
			_ = json.NewEncoder(response).Encode(authUser{ID: "new-user", Email: "new@example.com", CreatedAt: time.Now()})
		case request.Method == http.MethodGet && request.URL.Path == "/rest/v1/allowed_tiktok_users":
			_ = json.NewEncoder(response).Encode([]allowedTikTokUser{})
		case request.Method == http.MethodPost && request.URL.Path == "/rest/v1/allowed_tiktok_users":
			response.WriteHeader(http.StatusCreated)
		case request.Method == http.MethodPost && request.URL.Path == "/rest/v1/liveflow_accounts":
			http.Error(response, `{"message":"duplicate username"}`, http.StatusConflict)
		case request.Method == http.MethodDelete && request.URL.Path == "/rest/v1/allowed_tiktok_users":
			allowedDeleted = true
			response.WriteHeader(http.StatusNoContent)
		case request.Method == http.MethodDelete && request.URL.Path == "/auth/v1/admin/users/new-user":
			authDeleted = true
			response.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()
	client := &adminClient{projectURL: server.URL, secretKey: "sb_secret_test", httpClient: server.Client()}
	_, err := client.createUser(context.Background(), CreateAdminUserInput{Email: "new@example.com", Password: "password123", TikTokUsername: "waletagensi"})
	if err == nil || !authDeleted || !allowedDeleted {
		t.Fatalf("expected mapping error and full rollback, got err=%v authDeleted=%v allowedDeleted=%v", err, authDeleted, allowedDeleted)
	}
}

func TestCreateUserWritesAuthAllowlistAndAccountMapping(t *testing.T) {
	writes := make(map[string]bool)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodPost && request.URL.Path == "/auth/v1/admin/users":
			writes["auth"] = true
			_ = json.NewEncoder(response).Encode(authUser{ID: "new-user", Email: "buyer@example.com", CreatedAt: time.Now()})
		case request.Method == http.MethodGet && request.URL.Path == "/rest/v1/allowed_tiktok_users":
			_ = json.NewEncoder(response).Encode([]allowedTikTokUser{})
		case request.Method == http.MethodPost && request.URL.Path == "/rest/v1/allowed_tiktok_users":
			var payload map[string]interface{}
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["username"] != "waletagensi" || payload["enabled"] != true || payload["id"] == "" {
				t.Fatalf("unexpected allowlist payload: %+v", payload)
			}
			if _, exists := payload["normalized_username"]; exists {
				t.Fatalf("generated normalized_username must not be written: %+v", payload)
			}
			writes["allowlist"] = true
			response.WriteHeader(http.StatusCreated)
		case request.Method == http.MethodPost && request.URL.Path == "/rest/v1/liveflow_accounts":
			var payload []accountMapping
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if len(payload) != 1 || payload[0].UserID != "new-user" || payload[0].TikTokUsername != "waletagensi" || !payload[0].Active {
				t.Fatalf("unexpected account mapping payload: %+v", payload)
			}
			writes["account"] = true
			response.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()
	client := &adminClient{projectURL: server.URL, secretKey: "sb_secret_test", httpClient: server.Client()}
	created, err := client.createUser(context.Background(), CreateAdminUserInput{Email: "buyer@example.com", Password: "Live@3Flow", TikTokUsername: "@WaletAgensi"})
	if err != nil {
		t.Fatal(err)
	}
	if created.TikTokUsername != "waletagensi" || !writes["auth"] || !writes["allowlist"] || !writes["account"] {
		t.Fatalf("registration did not write all stores: created=%+v writes=%+v", created, writes)
	}
}

func TestDeleteUserDisablesGeneratedAllowlistWithoutUpdatingNormalizedUsername(t *testing.T) {
	authDeleted := false
	allowlistDeleted := false
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodGet && request.URL.Path == "/rest/v1/liveflow_accounts":
			_ = json.NewEncoder(response).Encode([]accountMapping{{UserID: "user-1", TikTokUsername: "waletagensi", Active: true}})
		case request.Method == http.MethodGet && request.URL.Path == "/rest/v1/allowed_tiktok_users":
			_ = json.NewEncoder(response).Encode([]allowedTikTokUser{{ID: "allowed-1", Username: "waletagensi", NormalizedUsername: "waletagensi", Enabled: true}})
		case request.Method == http.MethodPatch && request.URL.Path == "/rest/v1/allowed_tiktok_users":
			var payload map[string]interface{}
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if _, exists := payload["normalized_username"]; exists {
				t.Fatalf("generated normalized_username must not be patched: %+v", payload)
			}
			if payload["enabled"] != false {
				t.Fatalf("allowlist was not disabled before delete: %+v", payload)
			}
			response.WriteHeader(http.StatusNoContent)
		case request.Method == http.MethodDelete && request.URL.Path == "/auth/v1/admin/users/user-1":
			authDeleted = true
			response.WriteHeader(http.StatusNoContent)
		case request.Method == http.MethodDelete && request.URL.Path == "/rest/v1/allowed_tiktok_users":
			allowlistDeleted = true
			response.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()
	client := &adminClient{projectURL: server.URL, secretKey: "sb_secret_test", httpClient: server.Client()}
	if err := client.deleteUser(context.Background(), "user-1"); err != nil {
		t.Fatal(err)
	}
	if !authDeleted || !allowlistDeleted {
		t.Fatalf("delete did not clean all stores: auth=%v allowlist=%v", authDeleted, allowlistDeleted)
	}
}

func TestNormalizeAdminUsername(t *testing.T) {
	username, err := normalizeAdminUsername(" @@Walet.Agensi ")
	if err != nil || username != "walet.agensi" {
		t.Fatalf("unexpected normalization: %q, %v", username, err)
	}
	if _, err := normalizeAdminUsername("not valid!"); err == nil {
		t.Fatal("expected invalid username error")
	}
}
