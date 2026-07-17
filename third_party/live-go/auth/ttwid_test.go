package auth

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchTTWIDRegistersTikTokWebDevice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"aid":1988`) || !strings.Contains(string(body), `"service":"www.tiktok.com"`) {
			t.Fatalf("unexpected registration body: %s", body)
		}
		http.SetCookie(w, &http.Cookie{Name: "ttwid", Value: "test-device-cookie", Path: "/"})
		_, _ = w.Write([]byte(`{"status_code":0}`))
	}))
	defer server.Close()

	value, err := fetchTTWID(server.Client(), server.URL, "test-agent")
	if err != nil {
		t.Fatal(err)
	}
	if value != "test-device-cookie" {
		t.Fatalf("ttwid = %q, want test-device-cookie", value)
	}
}

func TestFetchTTWIDRejectsMissingCookie(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status_code":1001}`))
	}))
	defer server.Close()

	_, err := fetchTTWID(server.Client(), server.URL, "test-agent")
	if err == nil || !strings.Contains(err.Error(), "returned no cookie") {
		t.Fatalf("expected missing-cookie error, got %v", err)
	}
}
