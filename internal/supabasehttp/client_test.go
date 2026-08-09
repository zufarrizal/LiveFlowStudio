package supabasehttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

func TestDoJSONAppliesCallerPolicyAndDecodesResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("apikey") != "publishable" || request.Header.Get("Authorization") != "Bearer access-token" {
			t.Fatalf("missing Supabase credentials: %+v", request.Header)
		}
		if request.Header.Get("User-Agent") != "LiveFlowStudio/test" || request.Header.Get("Prefer") != "return=minimal" {
			t.Fatalf("missing caller headers: %+v", request.Header)
		}
		if request.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("JSON content type was not set")
		}
		var payload map[string]string
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || payload["name"] != "LiveFlow" {
			t.Fatalf("unexpected request payload: payload=%+v err=%v", payload, err)
		}
		_ = json.NewEncoder(writer).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	var output map[string]string
	err := DoJSON(context.Background(), server.Client(), http.MethodPost, server.URL, map[string]string{"name": "LiveFlow"}, &output, Options{
		APIKey: "publishable", BearerToken: "access-token", UserAgent: "LiveFlowStudio/test", // secret-scan: allow-test-fixture
		ExtraHeaders: map[string]string{"Prefer": "return=minimal"},
	})
	if err != nil || output["status"] != "ok" {
		t.Fatalf("unexpected response: output=%+v err=%v", output, err)
	}
}

func TestDoJSONUsesConfiguredProblemFieldOrder(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusUnauthorized)
		_, _ = writer.Write([]byte(`{"message":"admin detail","msg":"auth detail","error":"fallback"}`))
	}))
	defer server.Close()

	err := DoJSON(context.Background(), server.Client(), http.MethodGet, server.URL, nil, nil, Options{ErrorFields: []string{"msg", "error"}})
	if err == nil || !strings.Contains(err.Error(), "HTTP 401: auth detail") {
		t.Fatalf("unexpected structured error: %v", err)
	}
}

func TestDoJSONPreservesRawProblemWhenNoFieldsAreConfigured(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusConflict)
		_, _ = writer.Write([]byte(" assignment mismatch "))
	}))
	defer server.Close()

	err := DoJSON(context.Background(), server.Client(), http.MethodGet, server.URL, nil, nil, Options{})
	if err == nil || !strings.Contains(err.Error(), "HTTP 409: assignment mismatch") {
		t.Fatalf("unexpected raw error: %v", err)
	}
}

func TestDoJSONTransportErrorDoesNotExposeEndpoint(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network offline")
	})}
	err := DoJSON(context.Background(), client, http.MethodPost, "https://private-project.example/auth/v1/token?grant_type=password", nil, nil, Options{ContactName: "Supabase Auth"})
	if err == nil {
		t.Fatal("expected transport error")
	}
	for _, leaked := range []string{"https://", "private-project", "/auth/v1/token", "grant_type"} {
		if strings.Contains(err.Error(), leaked) {
			t.Fatalf("transport error exposed %q: %v", leaked, err)
		}
	}
	var contactErr *ContactError
	if !errors.As(err, &contactErr) || !strings.Contains(err.Error(), "internet connection") {
		t.Fatalf("transport error lost its safe classification: %T %v", err, err)
	}
}

func TestDoJSONRedactsSensitiveHTTPErrorDetail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = writer.Write([]byte(`{"error":"callback https://private.example/path?access_token=secret-token Bearer eyJabc.def.ghi"}`))
	}))
	defer server.Close()

	err := DoJSON(context.Background(), server.Client(), http.MethodGet, server.URL, nil, nil, Options{ErrorFields: []string{"error"}})
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	for _, leaked := range []string{"private.example", "secret-token", "eyJabc.def.ghi"} {
		if strings.Contains(err.Error(), leaked) {
			t.Fatalf("HTTP error exposed %q: %v", leaked, err)
		}
	}
}
