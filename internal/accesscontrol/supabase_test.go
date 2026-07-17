package accesscontrol

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSupabaseChecksUsernameThroughRPC(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v1/rpc/is_tiktok_username_allowed" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("apikey") != "publishable-test-key" {
			t.Fatalf("missing publishable key header")
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["input_username"] != "waletagensi" {
			t.Fatalf("username was not normalized: %+v", payload)
		}
		_, _ = w.Write([]byte("true"))
	}))
	defer server.Close()

	client, err := NewSupabase(server.URL, "publishable-test-key")
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := client.IsTikTokUsernameAllowed(context.Background(), "  @WaletAgensi ")
	if err != nil || !allowed {
		t.Fatalf("allowed=%v err=%v", allowed, err)
	}
}
