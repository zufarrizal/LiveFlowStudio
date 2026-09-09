package accesscontrol

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"LiveFlowStudio/internal/supabasehttp"
)

const (
	DefaultProjectURL     = "https://aarxesjnparsdpzrjbpt.supabase.co"
	DefaultPublishableKey = "sb_publishable_UB0QbjR7W_uQS3dNxpy4ww_Xe7d7y_P"
)

type Supabase struct {
	projectURL     string
	publishableKey string
	accountAPIURL  string
	httpClient     *http.Client
}

const defaultAccountAPIURL = "https://liveflow-overlay.liveflowstudio.workers.dev/api/account"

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
	accountAPIURL := defaultAccountAPIURL
	if parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost" {
		accountAPIURL = projectURL + "/api/account"
	}
	return &Supabase{
		projectURL: projectURL, publishableKey: publishableKey, accountAPIURL: accountAPIURL,
		httpClient: &http.Client{Timeout: 8 * time.Second},
	}, nil
}

// VerifyAuthenticatedAssignment independently validates the Supabase access
// token, active login session, TikTok assignment, and stable Overlay ID. The
// runtime uses this check instead of trusting values supplied by the WebView.
func (s *Supabase) VerifyAuthenticatedAssignment(ctx context.Context, accessToken, userID, username, overlayID string) error {
	accessToken = strings.TrimSpace(accessToken)
	userID = strings.TrimSpace(userID)
	username = NormalizeTikTokUsername(username)
	overlayID = strings.TrimSpace(overlayID)
	if accessToken == "" || userID == "" || username == "" || !validOverlayID(overlayID) {
		return errors.New("authenticated Supabase token, user ID, TikTok username, and Overlay ID are required")
	}

	var user struct {
		ID string `json:"id"`
	}
	if err := s.request(ctx, http.MethodGet, "/auth/v1/user", accessToken, nil, &user); err != nil {
		return fmt.Errorf("verify Supabase user: %w", err)
	}
	if strings.TrimSpace(user.ID) == "" || user.ID != userID {
		return errors.New("Supabase token does not belong to the requested user")
	}

	var access struct {
		TikTokUsername string `json:"tiktok_username"`
		OverlayID      string `json:"overlay_id"`
		Active         bool   `json:"active"`
		Expired        bool   `json:"expired"`
		SessionActive  bool   `json:"session_active"`
	}
	if err := supabasehttp.DoJSON(ctx, s.httpClient, http.MethodPost, strings.TrimRight(s.accountAPIURL, "/")+"/access", map[string]interface{}{}, &access, supabasehttp.Options{
		APIKey: s.publishableKey, BearerToken: accessToken, UserAgent: "LiveFlowStudio/1.0",
		ContactName: "LiveFlow account service", MaxResponseBytes: 64 << 10,
		ErrorFields: []string{"message", "error"},
	}); err != nil {
		return fmt.Errorf("verify Supabase account mapping: %w", err)
	}
	if !access.Active || access.Expired || !access.SessionActive || NormalizeTikTokUsername(access.TikTokUsername) != username || strings.TrimSpace(access.OverlayID) != overlayID {
		return errors.New("Supabase account is inactive, expired, superseded, or assigned to another TikTok/Overlay identity")
	}
	return nil
}

func validOverlayID(value string) bool {
	if len(value) != 8 {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func (s *Supabase) request(ctx context.Context, method, path, accessToken string, payload, output interface{}) error {
	return supabasehttp.DoJSON(ctx, s.httpClient, method, s.projectURL+path, payload, output, supabasehttp.Options{
		APIKey: s.publishableKey, BearerToken: accessToken, UserAgent: "LiveFlowStudio/1.0",
		ContactName: "Supabase", MaxResponseBytes: 64 << 10, WrapReadError: true,
	})
}

func NormalizeTikTokUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(username), "@")))
}
