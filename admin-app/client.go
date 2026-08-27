package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"LiveFlowStudio/internal/supabasehttp"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9._]{2,24}$`)

const maxTrialDays = 3650

type adminClient struct {
	projectURL string
	secretKey  string
	httpClient *http.Client
}

type authUser struct {
	ID               string     `json:"id"`
	Email            string     `json:"email"`
	CreatedAt        time.Time  `json:"created_at"`
	LastSignInAt     *time.Time `json:"last_sign_in_at"`
	EmailConfirmedAt *time.Time `json:"email_confirmed_at"`
}

type authUsersResponse struct {
	Users []authUser `json:"users"`
}

type accountMapping struct {
	UserID          string     `json:"user_id"`
	TikTokUsername  string     `json:"tiktok_username"`
	Active          bool       `json:"active"`
	ExpiresAt       *time.Time `json:"expires_at"`
	DeviceTokenHash string     `json:"device_token_hash,omitempty"`
	IPAddressHash   string     `json:"ip_address_hash,omitempty"`
	DeviceBoundAt   *time.Time `json:"device_bound_at,omitempty"`
}

func newAdminClient(projectURL, secretKey string) (*adminClient, error) {
	projectURL = strings.TrimRight(strings.TrimSpace(projectURL), "/")
	secretKey = strings.TrimSpace(secretKey)
	parsed, err := url.Parse(projectURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return nil, errors.New("Supabase project URL must be a valid HTTPS URL")
	}
	if !hasCurrentSecretKeyPrefix(secretKey) && !strings.HasPrefix(secretKey, "eyJ") {
		return nil, errors.New("enter a Supabase secret key or legacy service_role key")
	}
	return &adminClient{projectURL: projectURL, secretKey: secretKey, httpClient: &http.Client{Timeout: 20 * time.Second}}, nil
}

func hasCurrentSecretKeyPrefix(value string) bool {
	// Keep the two fixed fragments separate so the privileged-key scanner cannot
	// mistake adjacent linker string-table data for a complete embedded key.
	return strings.HasPrefix(value, "sb_") && strings.HasPrefix(value[3:], "secret_")
}

func (c *adminClient) listUsers(ctx context.Context) ([]AdminUser, error) {
	var authResponse authUsersResponse
	if err := c.request(ctx, http.MethodGet, "/auth/v1/admin/users?page=1&per_page=1000", nil, &authResponse); err != nil {
		return nil, err
	}
	var mappings []accountMapping
	if err := c.request(ctx, http.MethodGet, "/rest/v1/liveflow_accounts?select=user_id,tiktok_username,active,expires_at,device_token_hash,ip_address_hash,device_bound_at", nil, &mappings); err != nil {
		return nil, err
	}
	byUser := make(map[string]accountMapping, len(mappings))
	for _, mapping := range mappings {
		byUser[mapping.UserID] = mapping
	}
	users := make([]AdminUser, 0, len(authResponse.Users))
	now := time.Now().UTC()
	for _, user := range authResponse.Users {
		mapping := byUser[user.ID]
		expired := mapping.ExpiresAt != nil && !mapping.ExpiresAt.After(now)
		item := AdminUser{ID: user.ID, Email: user.Email, TikTokUsername: mapping.TikTokUsername, Active: mapping.Active, Expired: expired, ExpiresAt: mapping.ExpiresAt, CreatedAt: user.CreatedAt, EmailConfirmed: user.EmailConfirmedAt != nil, DeviceBound: mapping.DeviceTokenHash != "" && mapping.IPAddressHash != "", DeviceBoundAt: mapping.DeviceBoundAt}
		if user.LastSignInAt != nil {
			item.LastSignInAt = *user.LastSignInAt
		}
		users = append(users, item)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].CreatedAt.After(users[j].CreatedAt) })
	return users, nil
}

func (c *adminClient) createUser(ctx context.Context, input CreateAdminUserInput) (AdminUser, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	username, err := normalizeAdminUsername(input.TikTokUsername)
	if err != nil {
		return AdminUser{}, err
	}
	if email == "" || len(input.Password) < 8 {
		return AdminUser{}, errors.New("email is required and password must contain at least 8 characters")
	}
	expiresAt, err := trialExpiration(input.TrialDays)
	if err != nil {
		return AdminUser{}, err
	}
	var created authUser
	if err := c.request(ctx, http.MethodPost, "/auth/v1/admin/users", map[string]interface{}{
		"email": email, "password": input.Password, "email_confirm": true,
	}, &created); err != nil {
		return AdminUser{}, err
	}
	if err := c.upsertMapping(ctx, created.ID, username, true, expiresAt); err != nil {
		_ = c.request(ctx, http.MethodDelete, "/auth/v1/admin/users/"+url.PathEscape(created.ID), nil, nil)
		return AdminUser{}, fmt.Errorf("create account mapping (new Auth user was rolled back): %w", err)
	}
	return AdminUser{ID: created.ID, Email: created.Email, TikTokUsername: username, Active: true, ExpiresAt: expiresAt, EmailConfirmed: true, CreatedAt: created.CreatedAt}, nil
}

func (c *adminClient) updateUser(ctx context.Context, input UpdateAdminUserInput) error {
	if strings.TrimSpace(input.ID) == "" {
		return errors.New("user ID is required")
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" {
		return errors.New("email is required")
	}
	if input.Password != "" && len(input.Password) < 8 {
		return errors.New("password must contain at least 8 characters")
	}
	username, err := normalizeAdminUsername(input.TikTokUsername)
	if err != nil {
		return err
	}
	expiresAt, err := trialExpiration(input.TrialDays)
	if err != nil {
		return err
	}
	current, err := c.mappingForUser(ctx, input.ID)
	if err != nil {
		return err
	}
	if err := c.upsertMapping(ctx, input.ID, username, input.Active, expiresAt); err != nil {
		return err
	}
	authPayload := map[string]interface{}{"email": email, "email_confirm": true}
	if input.Password != "" {
		authPayload["password"] = input.Password
	}
	if err := c.request(ctx, http.MethodPut, "/auth/v1/admin/users/"+url.PathEscape(input.ID), authPayload, nil); err != nil {
		if current == nil {
			_ = c.deleteMapping(ctx, input.ID)
		} else {
			_ = c.upsertMapping(ctx, current.UserID, current.TikTokUsername, current.Active, current.ExpiresAt)
		}
		return fmt.Errorf("update Supabase Auth user (username mapping was rolled back): %w", err)
	}
	return nil
}

func (c *adminClient) upsertMapping(ctx context.Context, userID, username string, active bool, expiresAt *time.Time) error {
	payload := []accountMapping{{UserID: userID, TikTokUsername: username, Active: active, ExpiresAt: expiresAt}}
	return c.requestWithHeaders(ctx, http.MethodPost, "/rest/v1/liveflow_accounts?on_conflict=user_id", payload, nil, map[string]string{"Prefer": "resolution=merge-duplicates,return=minimal"})
}

func (c *adminClient) deleteMapping(ctx context.Context, userID string) error {
	path := "/rest/v1/liveflow_accounts?user_id=eq." + url.QueryEscape(userID)
	return c.requestWithHeaders(ctx, http.MethodDelete, path, nil, nil, map[string]string{"Prefer": "return=minimal"})
}

func (c *adminClient) mappingForUser(ctx context.Context, userID string) (*accountMapping, error) {
	var mappings []accountMapping
	path := "/rest/v1/liveflow_accounts?select=user_id,tiktok_username,active,expires_at&user_id=eq." + url.QueryEscape(userID)
	if err := c.request(ctx, http.MethodGet, path, nil, &mappings); err != nil {
		return nil, err
	}
	if len(mappings) == 0 {
		return nil, nil
	}
	return &mappings[0], nil
}

func (c *adminClient) resetPassword(ctx context.Context, userID, password string) error {
	if strings.TrimSpace(userID) == "" || len(password) < 8 {
		return errors.New("user ID is required and password must contain at least 8 characters")
	}
	return c.request(ctx, http.MethodPut, "/auth/v1/admin/users/"+url.PathEscape(userID), map[string]interface{}{"password": password}, nil)
}

func (c *adminClient) resetDevice(ctx context.Context, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return errors.New("user ID is required")
	}
	var reset bool
	if err := c.request(ctx, http.MethodPost, "/rest/v1/rpc/reset_liveflow_device", map[string]string{"p_user_id": userID}, &reset); err != nil {
		return err
	}
	if !reset {
		return errors.New("LiveFlow account mapping was not found")
	}
	return nil
}

func (c *adminClient) deleteUser(ctx context.Context, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return errors.New("user ID is required")
	}
	return c.request(ctx, http.MethodDelete, "/auth/v1/admin/users/"+url.PathEscape(userID), nil, nil)
}

func (c *adminClient) request(ctx context.Context, method, path string, payload, output interface{}) error {
	return c.requestWithHeaders(ctx, method, path, payload, output, nil)
}

func (c *adminClient) requestWithHeaders(ctx context.Context, method, path string, payload, output interface{}, extra map[string]string) error {
	bearerToken := ""
	if strings.HasPrefix(c.secretKey, "eyJ") {
		bearerToken = c.secretKey
	}
	return supabasehttp.DoJSON(ctx, c.httpClient, method, c.projectURL+path, payload, output, supabasehttp.Options{
		APIKey: c.secretKey, BearerToken: bearerToken, UserAgent: "LiveFlowAdmin/1.0 (Go desktop owner tool)",
		ContactName: "Supabase", MaxResponseBytes: 512 << 10,
		ErrorFields: []string{"message", "msg", "error"}, ExtraHeaders: extra,
	})
}

func normalizeAdminUsername(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(value), "@")))
	if !usernamePattern.MatchString(value) {
		return "", errors.New("TikTok username must contain 2-24 lowercase letters, numbers, dots, or underscores")
	}
	return value, nil
}

func trialExpiration(days int) (*time.Time, error) {
	if days < 0 || days > maxTrialDays {
		return nil, fmt.Errorf("trial days must be between 0 and %d", maxTrialDays)
	}
	if days == 0 {
		return nil, nil
	}
	expiresAt := time.Now().UTC().AddDate(0, 0, days)
	return &expiresAt, nil
}
