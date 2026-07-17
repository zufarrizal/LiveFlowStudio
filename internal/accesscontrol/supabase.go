package accesscontrol

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultProjectURL     = "https://aarxesjnparsdpzrjbpt.supabase.co"
	DefaultPublishableKey = "sb_publishable_UB0QbjR7W_uQS3dNxpy4ww_Xe7d7y_P"
)

type Supabase struct {
	projectURL     string
	publishableKey string
	httpClient     *http.Client
}

func NewSupabase(projectURL, publishableKey string) (*Supabase, error) {
	projectURL = strings.TrimRight(strings.TrimSpace(projectURL), "/")
	publishableKey = strings.TrimSpace(publishableKey)
	parsed, err := url.Parse(projectURL)
	isLocalHTTP := parsed != nil && parsed.Scheme == "http" && (parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost")
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && !isLocalHTTP) {
		return nil, errors.New("Supabase project URL must be a valid HTTPS URL")
	}
	if publishableKey == "" {
		return nil, errors.New("Supabase publishable key is required")
	}
	return &Supabase{
		projectURL: projectURL, publishableKey: publishableKey,
		httpClient: &http.Client{Timeout: 8 * time.Second},
	}, nil
}

func (s *Supabase) IsTikTokUsernameAllowed(ctx context.Context, username string) (bool, error) {
	payload, err := json.Marshal(map[string]string{"input_username": NormalizeTikTokUsername(username)})
	if err != nil {
		return false, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.projectURL+"/rest/v1/rpc/is_tiktok_username_allowed", bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	request.Header.Set("apikey", s.publishableKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "LiveFlowStudio/1.0")

	response, err := s.httpClient.Do(request)
	if err != nil {
		return false, fmt.Errorf("contact Supabase: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return false, fmt.Errorf("read Supabase response: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return false, fmt.Errorf("Supabase returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	var allowed bool
	if err := json.Unmarshal(body, &allowed); err != nil {
		return false, fmt.Errorf("decode Supabase access response: %w", err)
	}
	return allowed, nil
}

func NormalizeTikTokUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(username), "@")))
}
