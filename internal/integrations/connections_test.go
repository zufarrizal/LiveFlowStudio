package integrations

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"LiveFlowStudio/internal/apperrors"
	"github.com/gorilla/websocket"
)

func TestOBSHandshake(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		_ = connection.WriteJSON(map[string]interface{}{"op": 0, "d": map[string]interface{}{"rpcVersion": 1}})
		var identify struct {
			Op int `json:"op"`
		}
		if connection.ReadJSON(&identify) == nil && identify.Op == 1 {
			_ = connection.WriteJSON(map[string]interface{}{"op": 2, "d": map[string]interface{}{"negotiatedRpcVersion": 1}})
		}
	}))
	defer server.Close()
	host, port := serverAddress(t, server.URL)
	result := TestOBS(context.Background(), host, port, "")
	if !result.Success {
		t.Fatalf("OBS test failed: %+v", result)
	}
}

func TestStreamerbotAndMinecraftHandshake(t *testing.T) {
	wsServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
		if err == nil {
			connection.Close()
		}
	}))
	defer wsServer.Close()
	host, port := serverAddress(t, wsServer.URL)
	if result := TestStreamerbot(context.Background(), host, port, "/"); !result.Success {
		t.Fatalf("Streamer.bot test failed: %+v", result)
	}

	minecraftServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/server" {
			http.NotFound(writer, request)
			return
		}
		if request.Header.Get("key") != "secret" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"name":"Paper","version":"26.1.2-test","bukkitVersion":"test"}`))
	}))
	defer minecraftServer.Close()
	minecraftHost, minecraftPort := serverAddress(t, minecraftServer.URL)
	if result := TestMinecraft(context.Background(), minecraftHost, minecraftPort, "secret"); !result.Success || !strings.Contains(result.Message, "Paper") {
		t.Fatalf("Minecraft test failed: %+v", result)
	}
	if result := TestMinecraft(context.Background(), minecraftHost, minecraftPort, "wrong"); result.Success || !strings.Contains(result.Message, "authentication failed") {
		t.Fatalf("Minecraft authentication failure was not reported: %+v", result)
	}
}

func TestMinecraftLocalServerIntegration(t *testing.T) {
	key := os.Getenv("LIVEFLOW_MINECRAFT_TEST_KEY")
	if key == "" {
		t.Skip("set LIVEFLOW_MINECRAFT_TEST_KEY to test a local ServerTap instance")
	}
	result := TestMinecraft(context.Background(), "127.0.0.1", 4567, key)
	if !result.Success {
		t.Fatalf("local ServerTap connection failed: %+v", result)
	}
	t.Logf("%s (%d ms)", result.Message, result.LatencyMS)
}

func TestExecuteMinecraftCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/server/exec" || request.Method != http.MethodPost {
			http.NotFound(writer, request)
			return
		}
		if request.Header.Get("key") != "secret" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		if err := request.ParseForm(); err != nil {
			t.Error(err)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		if command := request.Form.Get("command"); command != "say Gift received" {
			t.Errorf("unexpected command %q", command)
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = writer.Write([]byte("command accepted"))
	}))
	defer server.Close()
	host, port := serverAddress(t, server.URL)
	output, err := ExecuteMinecraftCommand(context.Background(), host, port, "secret", "/say Gift received")
	if err != nil || output != "command accepted" {
		t.Fatalf("Minecraft command failed: output=%q err=%v", output, err)
	}
}

func TestExecuteMinecraftCommandClassifiesServerFailureAsTemporary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, "temporarily unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	host, port := serverAddress(t, server.URL)
	_, err := ExecuteMinecraftCommand(context.Background(), host, port, "secret", "say hello")
	if err == nil || apperrors.KindOf(err) != apperrors.Temporary {
		t.Fatalf("error=%v, kind=%q", err, apperrors.KindOf(err))
	}
}

func TestConnectionsRejectNonLoopback(t *testing.T) {
	result := TestMinecraft(context.Background(), "8.8.8.8", 53, "")
	if result.Success {
		t.Fatal("expected non-loopback address to be rejected")
	}
}

func serverAddress(t *testing.T, rawURL string) (string, int) {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	host, portText, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	return host, port
}
