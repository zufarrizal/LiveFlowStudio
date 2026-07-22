package integrations

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"LiveFlowStudio/internal/apperrors"
	"LiveFlowStudio/internal/domain"
	"github.com/gorilla/websocket"
)

const connectionTimeout = 4 * time.Second

func TestOBS(ctx context.Context, address string, port int, password string) domain.ConnectionTestResult {
	started := time.Now()
	result := domain.ConnectionTestResult{Service: "OBS"}
	host, err := loopbackHost(address, port)
	if err != nil {
		return failed(result, started, err)
	}
	connection, _, err := dialWebSocket(ctx, "ws://"+host+"/")
	if err != nil {
		return failed(result, started, fmt.Errorf("OBS WebSocket: %w", err))
	}
	defer connection.Close()
	deadline := time.Now().Add(connectionTimeout)
	_ = connection.SetReadDeadline(deadline)
	_ = connection.SetWriteDeadline(deadline)
	var hello struct {
		Op int `json:"op"`
		D  struct {
			RPCVersion     int `json:"rpcVersion"`
			Authentication *struct {
				Challenge string `json:"challenge"`
				Salt      string `json:"salt"`
			} `json:"authentication"`
		} `json:"d"`
	}
	if err := connection.ReadJSON(&hello); err != nil {
		return failed(result, started, fmt.Errorf("read OBS hello: %w", err))
	}
	if hello.Op != 0 {
		return failed(result, started, fmt.Errorf("unexpected OBS hello opcode %d", hello.Op))
	}
	identify := map[string]interface{}{"rpcVersion": 1}
	if hello.D.Authentication != nil {
		if password == "" {
			return failed(result, started, errors.New("OBS requires a WebSocket password"))
		}
		identify["authentication"] = obsAuthentication(password, hello.D.Authentication.Salt, hello.D.Authentication.Challenge)
	}
	if err := connection.WriteJSON(map[string]interface{}{"op": 1, "d": identify}); err != nil {
		return failed(result, started, fmt.Errorf("identify OBS client: %w", err))
	}
	for attempts := 0; attempts < 3; attempts++ {
		var response struct {
			Op int `json:"op"`
		}
		if err := connection.ReadJSON(&response); err != nil {
			return failed(result, started, fmt.Errorf("OBS authentication: %w", err))
		}
		if response.Op == 2 {
			result.Success = true
			result.Message = "OBS WebSocket connection established"
			result.LatencyMS = time.Since(started).Milliseconds()
			return result
		}
	}
	return failed(result, started, errors.New("OBS did not acknowledge the connection"))
}

func TestStreamerbot(ctx context.Context, address string, port int, endpoint string) domain.ConnectionTestResult {
	started := time.Now()
	result := domain.ConnectionTestResult{Service: "Streamer.bot"}
	host, err := loopbackHost(address, port)
	if err != nil {
		return failed(result, started, err)
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		endpoint = "/"
	}
	if !strings.HasPrefix(endpoint, "/") {
		return failed(result, started, errors.New("Streamer.bot endpoint must start with /"))
	}
	connection, _, err := dialWebSocket(ctx, "ws://"+host+endpoint)
	if err != nil {
		return failed(result, started, fmt.Errorf("Streamer.bot WebSocket: %w", err))
	}
	connection.Close()
	result.Success = true
	result.Message = "Streamer.bot WebSocket connection established"
	result.LatencyMS = time.Since(started).Milliseconds()
	return result
}

func TestMinecraft(ctx context.Context, address string, port int, password string) domain.ConnectionTestResult {
	started := time.Now()
	result := domain.ConnectionTestResult{Service: "Minecraft"}
	host, err := loopbackHost(address, port)
	if err != nil {
		return failed(result, started, err)
	}
	requestCtx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, "http://"+host+"/v1/server", nil)
	if err != nil {
		return failed(result, started, fmt.Errorf("build ServerTap request: %w", err))
	}
	if key := strings.TrimSpace(password); key != "" {
		request.Header.Set("key", key)
	}
	client := &http.Client{
		Timeout: connectionTimeout,
		Transport: &http.Transport{
			Proxy:       nil,
			DialContext: (&net.Dialer{Timeout: connectionTimeout}).DialContext,
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return failed(result, started, fmt.Errorf("ServerTap request: %w", err))
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return failed(result, started, errors.New("ServerTap authentication failed: enter the key from plugins/ServerTap/config.yml"))
	}
	if response.StatusCode == http.StatusNotFound {
		return failed(result, started, errors.New("ServerTap API was not found on this port (/v1/server returned 404)"))
	}
	if response.StatusCode != http.StatusOK {
		return failed(result, started, fmt.Errorf("ServerTap returned HTTP %d", response.StatusCode))
	}
	var server struct {
		Name          string `json:"name"`
		Version       string `json:"version"`
		BukkitVersion string `json:"bukkitVersion"`
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	if err := decoder.Decode(&server); err != nil {
		return failed(result, started, fmt.Errorf("invalid ServerTap response: %w", err))
	}
	if strings.TrimSpace(server.Name) == "" || strings.TrimSpace(server.Version) == "" {
		return failed(result, started, errors.New("the port responded, but it is not a valid ServerTap server response"))
	}
	result.Success = true
	result.Message = fmt.Sprintf("Connected to %s %s via ServerTap", server.Name, server.Version)
	result.LatencyMS = time.Since(started).Milliseconds()
	return result
}

// ExecuteMinecraftCommand sends a console command to the loopback ServerTap
// instance. The authentication key is used only for this request and is never
// persisted by this package.
func ExecuteMinecraftCommand(ctx context.Context, address string, port int, key, command string) (string, error) {
	host, err := loopbackHost(address, port)
	if err != nil {
		return "", apperrors.Wrap(apperrors.Configuration, "Minecraft connection", err)
	}
	command = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(command), "/"))
	if command == "" {
		return "", apperrors.Wrap(apperrors.Configuration, "Minecraft command", errors.New("command is required"))
	}
	requestCtx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()
	form := url.Values{"command": []string{command}, "time": []string{"0"}}
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, "http://"+host+"/v1/server/exec", strings.NewReader(form.Encode()))
	if err != nil {
		return "", apperrors.Wrap(apperrors.Configuration, "build ServerTap command request", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if key = strings.TrimSpace(key); key != "" {
		request.Header.Set("key", key)
	}
	client := &http.Client{Timeout: connectionTimeout, Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: connectionTimeout}).DialContext}}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("ServerTap command request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return "", apperrors.Wrap(apperrors.Configuration, "ServerTap authentication", errors.New("test the Minecraft connection with the correct key first"))
	}
	if response.StatusCode == http.StatusNotFound {
		return "", apperrors.Wrap(apperrors.Configuration, "ServerTap endpoint", errors.New("/v1/server/exec returned HTTP 404"))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read ServerTap command response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		err := fmt.Errorf("ServerTap command returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
		if response.StatusCode == http.StatusRequestTimeout || response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
			return "", apperrors.Wrap(apperrors.Temporary, "Minecraft command", err)
		}
		return "", apperrors.Wrap(apperrors.Permanent, "Minecraft command", err)
	}
	return strings.TrimSpace(string(body)), nil
}

func loopbackHost(address string, port int) (string, error) {
	address = strings.TrimSpace(address)
	if port < 1 || port > 65535 {
		return "", errors.New("port must be between 1 and 65535")
	}
	if address == "" {
		return "", errors.New("address is required")
	}
	lookupCtx, cancel := context.WithTimeout(context.Background(), connectionTimeout)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupIPAddr(lookupCtx, address)
	if err != nil {
		return "", fmt.Errorf("resolve address: %w", err)
	}
	if len(addresses) == 0 {
		return "", errors.New("address did not resolve")
	}
	for _, resolved := range addresses {
		if !resolved.IP.IsLoopback() {
			return "", errors.New("integration connections are restricted to this computer (127.0.0.1 or localhost)")
		}
	}
	return net.JoinHostPort(address, strconv.Itoa(port)), nil
}

func dialWebSocket(ctx context.Context, rawURL string) (*websocket.Conn, *http.Response, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, nil, err
	}
	dialer := websocket.Dialer{HandshakeTimeout: connectionTimeout, Proxy: nil}
	return dialer.DialContext(ctx, parsed.String(), nil)
}

func obsAuthentication(password, salt, challenge string) string {
	secretHash := sha256.Sum256([]byte(password + salt))
	secret := base64.StdEncoding.EncodeToString(secretHash[:])
	authHash := sha256.Sum256([]byte(secret + challenge))
	return base64.StdEncoding.EncodeToString(authHash[:])
}

func failed(result domain.ConnectionTestResult, started time.Time, err error) domain.ConnectionTestResult {
	result.Success = false
	result.Message = err.Error()
	result.LatencyMS = time.Since(started).Milliseconds()
	return result
}

func DecodeOBSMessage(data []byte) (int, error) {
	var message struct {
		Op int `json:"op"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		return 0, err
	}
	return message.Op, nil
}
