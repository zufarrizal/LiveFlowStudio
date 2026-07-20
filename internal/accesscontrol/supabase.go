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

// VerifyAuthenticatedAssignment independently validates the Supabase access
// token and its authoritative TikTok username mapping. The runtime service uses
// this check instead of trusting values supplied by the desktop UI layer.
func (s *Supabase) VerifyAuthenticatedAssignment(ctx context.Context, accessToken, userID, username string) error {
	accessToken = strings.TrimSpace(accessToken)
	userID = strings.TrimSpace(userID)
	username = NormalizeTikTokUsername(username)
	if accessToken == "" || userID == "" || username == "" {
		return errors.New("authenticated Supabase token, user ID, and TikTok username are required")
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

	var assigned *string
	if err := s.request(ctx, http.MethodPost, "/rest/v1/rpc/get_my_tiktok_username", accessToken, map[string]interface{}{}, &assigned); err != nil {
		return fmt.Errorf("verify Supabase account mapping: %w", err)
	}
	if assigned == nil || NormalizeTikTokUsername(*assigned) != username {
		return errors.New("Supabase account is inactive, expired, or assigned to another TikTok username")
	}
	return nil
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
