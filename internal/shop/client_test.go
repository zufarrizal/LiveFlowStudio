package shop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCatalogLoadsAndCachesValidatedProducts(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		if request.URL.Path != "/api/store/catalog" || request.Header.Get("Accept") != "application/json" {
			t.Fatalf("unexpected request: %s Accept=%q", request.URL.Path, request.Header.Get("Accept"))
		}
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = response.Write([]byte(`{"products":[{"id":3,"slug":"liveflow-studio","name":" LiveFlow Studio ","description":" Product copy ","price":500000,"badge":" App ","deliveryMode":"manual","inStock":true}],"botUsername":"@ZalDigitalBot","paymentsReady":true}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	first, err := client.Catalog(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := client.Catalog(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 || len(first.Products) != 1 || first.Products[0].Name != "LiveFlow Studio" || first.BotUsername != "ZalDigitalBot" || second.Products[0].ID != 3 {
		t.Fatalf("catalog was not normalized and cached: requests=%d first=%+v second=%+v", requests.Load(), first, second)
	}
}

func TestCatalogForceRefreshUsesStaleCacheOnTemporaryFailure(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) > 1 {
			http.Error(response, "unavailable", http.StatusServiceUnavailable)
			return
		}
		response.Header().Set("Content-Type", "application/json")
		_, _ = response.Write([]byte(`{"products":[],"botUsername":"ZalDigitalBot","paymentsReady":true}`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	client.now = func() time.Time { return time.Unix(1_000, 0) }
	if _, err := client.Catalog(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	stale, err := client.Catalog(context.Background(), true)
	if err != nil || stale.BotUsername != "ZalDigitalBot" || requests.Load() != 2 {
		t.Fatalf("stale cache was not returned after refresh failure: catalog=%+v requests=%d err=%v", stale, requests.Load(), err)
	}
}

func TestCatalogRejectsInvalidContracts(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "bot", body: `{"products":[],"botUsername":"https://example.com","paymentsReady":true}`, want: "Telegram bot"},
		{name: "duplicate", body: `{"products":[{"id":1,"slug":"one","name":"One","description":"","price":1,"badge":"","deliveryMode":"manual","inStock":true},{"id":1,"slug":"two","name":"Two","description":"","price":2,"badge":"","deliveryMode":"automatic","inStock":true}],"botUsername":"ZalDigitalBot","paymentsReady":true}`, want: "duplicate"},
		{name: "unknown field", body: `{"products":[],"botUsername":"ZalDigitalBot","paymentsReady":true,"purchaseUrl":"https://example.com"}`, want: "invalid JSON"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
				response.Header().Set("Content-Type", "application/json")
				_, _ = response.Write([]byte(test.body))
			}))
			defer server.Close()
			client, err := NewClient(server.URL, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.Catalog(context.Background(), false)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected error containing %q, got %v", test.want, err)
			}
		})
	}
}

func TestNewClientRejectsUntrustedPlainHTTP(t *testing.T) {
	if _, err := NewClient("http://example.com", nil); err == nil {
		t.Fatal("plain HTTP shop origin was accepted")
	}
}

func TestCatalogRejectsOversizedResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		_, _ = response.Write([]byte(strings.Repeat(" ", maxBodySize+1)))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Catalog(context.Background(), false)
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized catalog response was accepted: %v", err)
	}
}
