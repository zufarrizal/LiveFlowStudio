package auth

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
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
)

type authUser struct {
	ID          string                 `json:"id"`
	Email       string                 `json:"email"`
	AppMetadata map[string]interface{} `json:"app_metadata"`
}

type session struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresIn    int64     `json:"expires_in"`
	ExpiresAt    int64     `json:"expires_at"`
	User         authUser  `json:"user"`
	SavedAt      time.Time `json:"saved_at"`
}

type SessionUpdate struct {
	State       domain.AuthState
	AccessToken string
}

type accountAccess struct {
	TikTokUsername string     `json:"tiktok_username"`
	Active         bool       `json:"active"`
	Expired        bool       `json:"expired"`
	ExpiresAt      *time.Time `json:"expires_at"`
}

type Client struct {
	projectURL     string
	publishableKey string
	httpClient     *http.Client
	vault          SessionVault
	onChange       func(SessionUpdate)

	opMu    sync.Mutex
	mu      sync.RWMutex
	session *session
	state   domain.AuthState
	cancel  context.CancelFunc
}

func New(projectURL, publishableKey string, vault SessionVault) (*Client, error) {
	projectURL = strings.TrimRight(strings.TrimSpace(projectURL), "/")
	publishableKey = strings.TrimSpace(publishableKey)
	parsed, err := url.Parse(projectURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return nil, errors.New("Supabase Auth URL must be a valid HTTPS URL")
	}
	if publishableKey == "" {
		return nil, errors.New("Supabase publishable key is required for Auth")
	}
	if vault == nil {
		vault = NewDefaultVault()
	}
	return &Client{
		projectURL: projectURL, publishableKey: publishableKey, vault: vault,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		state:      domain.AuthState{Message: "Sign in with the account invited by Admin."},
	}, nil
}

func (c *Client) SetOnChange(handler func(SessionUpdate)) { c.onChange = handler }

func (c *Client) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	c.cancel = cancel
	go func() {
		refreshTicker := time.NewTicker(time.Minute)
		revalidationTicker := time.NewTicker(5 * time.Minute)
		defer refreshTicker.Stop()
		defer revalidationTicker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-refreshTicker.C:
				refreshCtx, refreshCancel := context.WithTimeout(ctx, 20*time.Second)
				_, _ = c.RefreshIfNeeded(refreshCtx)
				refreshCancel()
			case <-revalidationTicker.C:
				validationCtx, validationCancel := context.WithTimeout(ctx, 20*time.Second)
				_, _ = c.Revalidate(validationCtx)
				validationCancel()
			}
		}
	}()
}

func (c *Client) Close() {
	if c.cancel != nil {
		c.cancel()
	}
}

func (c *Client) CachedState() domain.AuthState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}

func (c *Client) Restore(ctx context.Context) (domain.AuthState, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	if c.currentSession() == nil {
		encoded, err := c.vault.Load()
		if errors.Is(err, ErrSessionNotFound) {
			return c.setState(nil, domain.AuthState{Message: "Sign in with the account invited by Admin."}), nil
		}
		if err != nil {
			return domain.AuthState{}, fmt.Errorf("load Windows credential: %w", err)
		}
		var restored session
		if err := json.Unmarshal(encoded, &restored); err != nil || restored.RefreshToken == "" {
			_ = c.vault.Delete()
			return c.setState(nil, domain.AuthState{Message: "Saved login was invalid. Please sign in again."}), nil
		}
		c.setSession(&restored)
	}
	return c.refreshAndResolve(ctx, false)
}

func (c *Client) SignIn(ctx context.Context, email, password string) (domain.AuthState, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || strings.TrimSpace(password) == "" {
		return domain.AuthState{}, errors.New("email and password are required")
	}
	var loggedIn session
	if err := c.request(ctx, http.MethodPost, "/auth/v1/token?grant_type=password", "", map[string]string{
		"email": email, "password": password,
	}, &loggedIn); err != nil {
		return domain.AuthState{}, err
	}
	if loggedIn.AccessToken == "" || loggedIn.RefreshToken == "" || loggedIn.User.ID == "" {
		return domain.AuthState{}, errors.New("Supabase returned an incomplete login session")
	}
	c.normalizeSession(&loggedIn)
	if err := c.saveSession(&loggedIn); err != nil {
		return domain.AuthState{}, err
	}
	c.setSession(&loggedIn)
	return c.resolveState(ctx, &loggedIn)
}

func (c *Client) RefreshIfNeeded(ctx context.Context) (domain.AuthState, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	if c.currentSession() == nil {
		return c.state, nil
	}
	return c.refreshAndResolve(ctx, true)
}

// Revalidate checks the authoritative Supabase account mapping even while the
// current access token is still valid. This promptly applies Admin disable,
// expiry, deletion, and username reassignment changes.
func (c *Client) Revalidate(ctx context.Context) (domain.AuthState, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	if c.currentSession() == nil {
		return c.CachedState(), nil
	}
	return c.refreshAndResolve(ctx, false)
}

func (c *Client) SignOut(ctx context.Context) error {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	current := c.currentSession()
	if current != nil && current.AccessToken != "" {
		_ = c.request(ctx, http.MethodPost, "/auth/v1/logout", current.AccessToken, nil, nil)
	}
	if err := c.vault.Delete(); err != nil {
		return fmt.Errorf("delete Windows credential: %w", err)
	}
	c.setState(nil, domain.AuthState{Message: "You have been signed out."})
	return nil
}

func (c *Client) refreshAndResolve(ctx context.Context, onlyIfNeeded bool) (domain.AuthState, error) {
	current := c.currentSession()
	if current == nil {
		return c.CachedState(), nil
	}
	cached := c.CachedState()
	if cached.ExpiresAt != nil && !cached.ExpiresAt.After(time.Now().UTC()) && !cached.Expired {
		cached.Authorized = false
		cached.Expired = true
		cached.Message = "Your LiveFlow Studio account access period has expired."
		return c.setState(current, cached), nil
	}
	needsRefresh := current.ExpiresAt <= time.Now().Add(5*time.Minute).Unix()
	if onlyIfNeeded && !needsRefresh {
		return c.CachedState(), nil
	}
	if needsRefresh || !onlyIfNeeded {
		if needsRefresh {
			var refreshed session
			if err := c.request(ctx, http.MethodPost, "/auth/v1/token?grant_type=refresh_token", "", map[string]string{
				"refresh_token": current.RefreshToken,
			}, &refreshed); err != nil {
				_ = c.vault.Delete()
				return c.setState(nil, domain.AuthState{Message: "Your session expired. Please sign in again."}), nil
			}
			c.normalizeSession(&refreshed)
			if err := c.saveSession(&refreshed); err != nil {
				return domain.AuthState{}, err
			}
			current = &refreshed
			c.setSession(current)
		}
	}
	return c.resolveState(ctx, current)
}

func (c *Client) resolveState(ctx context.Context, current *session) (domain.AuthState, error) {
	access, err := c.liveFlowAccess(ctx, current)
	state := domain.AuthState{
		Authenticated: true, UserID: current.User.ID, Email: current.User.Email,
		TikTokUsername: normalizeUsername(access.TikTokUsername), Expired: access.Expired, ExpiresAt: access.ExpiresAt,
	}
	if err != nil {
		state.Message = "Signed in, but account access could not be verified: " + err.Error()
		return c.setState(current, state), nil
	}
	state.Authorized = access.Active && !access.Expired && state.TikTokUsername != ""
	if state.Authorized {
		if state.ExpiresAt != nil {
			state.Message = "Trial account enabled by Admin."
		} else {
			state.Message = "Account enabled by Admin."
		}
	} else if state.Expired {
		state.Message = "Your LiveFlow Studio account access period has expired."
	} else {
		state.Message = "This account does not have an active TikTok username assigned by Admin."
	}
	return c.setState(current, state), nil
}

func (c *Client) liveFlowAccess(ctx context.Context, current *session) (accountAccess, error) {
	var access *accountAccess
	err := c.request(ctx, http.MethodPost, "/rest/v1/rpc/get_my_liveflow_access", current.AccessToken, map[string]interface{}{}, &access)
	if err != nil {
		return accountAccess{}, err
	}
	if access == nil {
		return accountAccess{}, nil
	}
	return *access, nil
}

func (c *Client) request(ctx context.Context, method, path, accessToken string, payload, output interface{}) error {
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
	request.Header.Set("apikey", c.publishableKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "LiveFlowStudio/1.0")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("contact Supabase Auth: %w", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 256<<10))
	if err != nil {
		return err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		var problem struct {
			Message          string `json:"msg"`
			ErrorDescription string `json:"error_description"`
			Error            string `json:"error"`
		}
		_ = json.Unmarshal(responseBody, &problem)
		detail := firstNonEmpty(problem.Message, problem.ErrorDescription, problem.Error, strings.TrimSpace(string(responseBody)))
		return fmt.Errorf("Supabase returned HTTP %d: %s", response.StatusCode, detail)
	}
	if output != nil && len(bytes.TrimSpace(responseBody)) > 0 {
		if err := json.Unmarshal(responseBody, output); err != nil {
			return fmt.Errorf("decode Supabase response: %w", err)
		}
	}
	return nil
}

func (c *Client) normalizeSession(value *session) {
	if value.ExpiresAt == 0 {
		value.ExpiresAt = time.Now().Add(time.Duration(value.ExpiresIn) * time.Second).Unix()
	}
	value.SavedAt = time.Now().UTC()
}

func (c *Client) saveSession(value *session) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := c.vault.Save(encoded); err != nil {
		return fmt.Errorf("save session in Windows Credential Manager: %w", err)
	}
	return nil
}

func (c *Client) currentSession() *session {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.session == nil {
		return nil
	}
	copy := *c.session
	return &copy
}

func (c *Client) setSession(value *session) {
	c.mu.Lock()
	c.session = value
	c.mu.Unlock()
}

func (c *Client) setState(value *session, state domain.AuthState) domain.AuthState {
	c.mu.Lock()
	c.session = value
	c.state = state
	c.mu.Unlock()
	if c.onChange != nil {
		update := SessionUpdate{State: state}
		if value != nil {
			update.AccessToken = value.AccessToken
		}
		c.onChange(update)
	}
	return state
}

func normalizeUsername(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(value), "@")))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return "unknown error"
}
