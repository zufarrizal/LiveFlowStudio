package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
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
	UserID         string     `json:"user_id"`
	TikTokUsername string     `json:"tiktok_username"`
	Active         bool       `json:"active"`
	ExpiresAt      *time.Time `json:"expires_at"`
}

type allowedTikTokUser struct {
	ID                 string     `json:"id"`
	Username           string     `json:"username"`
	NormalizedUsername string     `json:"normalized_username"`
	Enabled            bool       `json:"enabled"`
	ExpiresAt          *time.Time `json:"expires_at"`
	Notes              *string    `json:"notes"`
	CreatedAt          time.Time  `json:"created_at"`
}

func newAdminClient(projectURL, secretKey string) (*adminClient, error) {
	projectURL = strings.TrimRight(strings.TrimSpace(projectURL), "/")
	secretKey = strings.TrimSpace(secretKey)
	parsed, err := url.Parse(projectURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return nil, errors.New("Supabase project URL must be a valid HTTPS URL")
	}
	if !strings.HasPrefix(secretKey, "sb_secret_") && !strings.HasPrefix(secretKey, "eyJ") {
		return nil, errors.New("enter a Supabase secret key or legacy service_role key")
	}
	return &adminClient{projectURL: projectURL, secretKey: secretKey, httpClient: &http.Client{Timeout: 20 * time.Second}}, nil
}

func (c *adminClient) listUsers(ctx context.Context) ([]AdminUser, error) {
	var authResponse authUsersResponse
	if err := c.request(ctx, http.MethodGet, "/auth/v1/admin/users?page=1&per_page=1000", nil, &authResponse); err != nil {
		return nil, err
	}
	var mappings []accountMapping
	if err := c.request(ctx, http.MethodGet, "/rest/v1/liveflow_accounts?select=user_id,tiktok_username,active,expires_at", nil, &mappings); err != nil {
		return nil, err
	}
	var allowedUsers []allowedTikTokUser
	if err := c.request(ctx, http.MethodGet, "/rest/v1/allowed_tiktok_users?select=id,username,normalized_username,enabled,expires_at,notes,created_at", nil, &allowedUsers); err != nil {
		return nil, err
	}
	byUser := make(map[string]accountMapping, len(mappings))
	for _, mapping := range mappings {
		byUser[mapping.UserID] = mapping
	}
	allowedByUsername := make(map[string]allowedTikTokUser, len(allowedUsers))
	for _, allowed := range allowedUsers {
		allowedByUsername[allowed.NormalizedUsername] = allowed
	}
	users := make([]AdminUser, 0, len(authResponse.Users))
	now := time.Now().UTC()
	for _, user := range authResponse.Users {
		mapping := byUser[user.ID]
		allowed, allowedExists := allowedByUsername[mapping.TikTokUsername]
		expired := mapping.ExpiresAt != nil && !mapping.ExpiresAt.After(now)
		item := AdminUser{ID: user.ID, Email: user.Email, TikTokUsername: mapping.TikTokUsername, Active: mapping.Active && allowedExists && allowed.Enabled, Expired: expired, ExpiresAt: mapping.ExpiresAt, CreatedAt: user.CreatedAt, EmailConfirmed: user.EmailConfirmedAt != nil}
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
	previousAllowed, err := c.ensureAllowedUser(ctx, username, true)
	if err != nil {
		_ = c.request(ctx, http.MethodDelete, "/auth/v1/admin/users/"+url.PathEscape(created.ID), nil, nil)
		return AdminUser{}, fmt.Errorf("create allowed TikTok user (new Auth user was rolled back): %w", err)
	}
	if err := c.upsertMapping(ctx, created.ID, username, true, expiresAt); err != nil {
		_ = c.restoreAllowedUser(ctx, username, previousAllowed)
		_ = c.request(ctx, http.MethodDelete, "/auth/v1/admin/users/"+url.PathEscape(created.ID), nil, nil)
		return AdminUser{}, fmt.Errorf("create account mapping (Auth user and allowlist were rolled back): %w", err)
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
	previousAllowed, err := c.ensureAllowedUser(ctx, username, input.Active)
	if err != nil {
		return err
	}
	if err := c.upsertMapping(ctx, input.ID, username, input.Active, expiresAt); err != nil {
		_ = c.restoreAllowedUser(ctx, username, previousAllowed)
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
		_ = c.restoreAllowedUser(ctx, username, previousAllowed)
		return fmt.Errorf("update Supabase Auth user (username mapping was rolled back): %w", err)
	}
	if current != nil && current.TikTokUsername != "" && current.TikTokUsername != username {
		if err := c.deleteAllowedUser(ctx, current.TikTokUsername); err != nil {
			return fmt.Errorf("new username was saved but old allowlist entry could not be removed: %w", err)
		}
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

func (c *adminClient) allowedUser(ctx context.Context, username string) (*allowedTikTokUser, error) {
	var users []allowedTikTokUser
	path := "/rest/v1/allowed_tiktok_users?select=id,username,normalized_username,enabled,expires_at,notes,created_at&normalized_username=eq." + url.QueryEscape(username)
	if err := c.request(ctx, http.MethodGet, path, nil, &users); err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, nil
	}
	return &users[0], nil
}

func (c *adminClient) ensureAllowedUser(ctx context.Context, username string, enabled bool) (*allowedTikTokUser, error) {
	previous, err := c.allowedUser(ctx, username)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		payload := map[string]interface{}{"username": username, "enabled": enabled}
		path := "/rest/v1/allowed_tiktok_users?id=eq." + url.QueryEscape(previous.ID)
		if err := c.requestWithHeaders(ctx, http.MethodPatch, path, payload, nil, map[string]string{"Prefer": "return=minimal"}); err != nil {
			return nil, err
		}
		return previous, nil
	}
	notes := "Registered by LiveFlow Admin"
	payload := map[string]interface{}{
		"id": uuid.NewString(), "username": username, "enabled": enabled,
		"expires_at": nil, "notes": notes,
	}
	if err := c.requestWithHeaders(ctx, http.MethodPost, "/rest/v1/allowed_tiktok_users", payload, nil, map[string]string{"Prefer": "return=minimal"}); err != nil {
		return nil, err
	}
	return nil, nil
}

func (c *adminClient) restoreAllowedUser(ctx context.Context, username string, previous *allowedTikTokUser) error {
	if previous == nil {
		return c.deleteAllowedUser(ctx, username)
	}
	payload := map[string]interface{}{
		"username": previous.Username, "enabled": previous.Enabled,
		"expires_at": previous.ExpiresAt, "notes": previous.Notes,
	}
	path := "/rest/v1/allowed_tiktok_users?id=eq." + url.QueryEscape(previous.ID)
	return c.requestWithHeaders(ctx, http.MethodPatch, path, payload, nil, map[string]string{"Prefer": "return=minimal"})
}

func (c *adminClient) deleteAllowedUser(ctx context.Context, username string) error {
	path := "/rest/v1/allowed_tiktok_users?normalized_username=eq." + url.QueryEscape(username)
	return c.requestWithHeaders(ctx, http.MethodDelete, path, nil, nil, map[string]string{"Prefer": "return=minimal"})
}

func (c *adminClient) resetPassword(ctx context.Context, userID, password string) error {
	if strings.TrimSpace(userID) == "" || len(password) < 8 {
		return errors.New("user ID is required and password must contain at least 8 characters")
	}
	return c.request(ctx, http.MethodPut, "/auth/v1/admin/users/"+url.PathEscape(userID), map[string]interface{}{"password": password}, nil)
}

func (c *adminClient) deleteUser(ctx context.Context, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return errors.New("user ID is required")
	}
	mapping, err := c.mappingForUser(ctx, userID)
	if err != nil {
		return err
	}
	var previousAllowed *allowedTikTokUser
	if mapping != nil && mapping.TikTokUsername != "" {
		previousAllowed, err = c.ensureAllowedUser(ctx, mapping.TikTokUsername, false)
		if err != nil {
			return fmt.Errorf("disable allowlist before deleting user: %w", err)
		}
	}
	if err := c.request(ctx, http.MethodDelete, "/auth/v1/admin/users/"+url.PathEscape(userID), nil, nil); err != nil {
		if mapping != nil && mapping.TikTokUsername != "" {
			_ = c.restoreAllowedUser(ctx, mapping.TikTokUsername, previousAllowed)
		}
		return err
	}
	if mapping != nil && mapping.TikTokUsername != "" {
		if err := c.deleteAllowedUser(ctx, mapping.TikTokUsername); err != nil {
			return fmt.Errorf("Auth user was deleted; disabled allowlist cleanup must be retried: %w", err)
		}
	}
	return nil
}

func (c *adminClient) request(ctx context.Context, method, path string, payload, output interface{}) error {
	return c.requestWithHeaders(ctx, method, path, payload, output, nil)
}

func (c *adminClient) requestWithHeaders(ctx context.Context, method, path string, payload, output interface{}, extra map[string]string) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.projectURL+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("apikey", c.secretKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "LiveFlowAdmin/1.0 (Go desktop owner tool)")
	if strings.HasPrefix(c.secretKey, "eyJ") {
		request.Header.Set("Authorization", "Bearer "+c.secretKey)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for key, value := range extra {
		request.Header.Set(key, value)
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("contact Supabase: %w", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 512<<10))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var problem struct {
			Message string `json:"message"`
			Msg     string `json:"msg"`
			Error   string `json:"error"`
		}
		_ = json.Unmarshal(responseBody, &problem)
		detail := firstAdminError(problem.Message, problem.Msg, problem.Error, string(responseBody))
		return fmt.Errorf("Supabase returned HTTP %d: %s", response.StatusCode, detail)
	}
	if output != nil && len(bytes.TrimSpace(responseBody)) > 0 {
		if err := json.Unmarshal(responseBody, output); err != nil {
			return fmt.Errorf("decode Supabase response: %w", err)
		}
	}
	return nil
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

func firstAdminError(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return "unknown error"
}
