package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
	"LiveFlowStudio/internal/supabasehttp"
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
	OverlayID      string     `json:"overlay_id"`
	Active         bool       `json:"active"`
	Expired        bool       `json:"expired"`
	ExpiresAt      *time.Time `json:"expires_at"`
	SessionActive  bool       `json:"session_active"`
}

const defaultAccountAPIURL = "https://liveflow-overlay.liveflowstudio.workers.dev/api/account"

type Client struct {
	projectURL     string
	publishableKey string
	httpClient     *http.Client
	vault          SessionVault
	accountAPIURL  string
	authorize      func(SessionUpdate) error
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
	accountAPIURL := defaultAccountAPIURL
	if parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost" {
		accountAPIURL = projectURL + "/api/account"
	}
	return &Client{
		projectURL: projectURL, publishableKey: publishableKey, vault: vault, accountAPIURL: accountAPIURL,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		state:      domain.AuthState{Message: "Sign in with the account invited by Admin."},
	}, nil
}

func (c *Client) SetOnChange(handler func(SessionUpdate)) { c.onChange = handler }

// SetAuthorizationGuard installs the final backend authorization check that
// must succeed before an authorized state becomes observable to callers.
func (c *Client) SetAuthorizationGuard(handler func(SessionUpdate) error) { c.authorize = handler }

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
	if err := validateSession(&loggedIn); err != nil {
		return domain.AuthState{}, err
	}
	c.normalizeSession(&loggedIn)
	if err := c.saveSession(&loggedIn); err != nil {
		return domain.AuthState{}, err
	}
	c.setSession(&loggedIn)
	return c.resolveState(ctx, &loggedIn, true, false)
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
	c.setState(nil, domain.AuthState{Message: "You have been signed out."})
	if current != nil && current.AccessToken != "" {
		_ = c.request(ctx, http.MethodPost, "/auth/v1/logout?scope=local", current.AccessToken, nil, nil)
	}
	if err := c.vault.Delete(); err != nil {
		return fmt.Errorf("delete Windows credential: %w", err)
	}
	return nil
}

// UpdateTikTokUsername changes the signed-in account's current TikTok identity.
// The account service accepts the mutation only from the active Supabase session.
func (c *Client) UpdateTikTokUsername(ctx context.Context, username string) (domain.AuthState, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	current := c.currentSession()
	if current == nil || strings.TrimSpace(current.AccessToken) == "" {
		return domain.AuthState{}, errors.New("sign in before changing the TikTok username")
	}
	username = normalizeUsername(username)
	if !validTikTokUsername(username) {
		return domain.AuthState{}, errors.New("TikTok username must contain 2-24 letters, numbers, dots, or underscores")
	}
	var access accountAccess
	if err := c.accountRequest(ctx, "/username", current.AccessToken, map[string]string{"tiktokUsername": username}, &access); err != nil {
		// A network failure may happen after the server committed the mutation.
		// Re-read authoritatively; if that also fails, resolveState stores a
		// fail-closed unauthorized state and the runtime is disconnected by the
		// onChange handler instead of continuing under the stale username.
		state, _ := c.resolveState(ctx, current, false, false)
		return state, err
	}
	return c.resolveAccess(current, access), nil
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
				if isTransientSupabaseError(err) {
					return c.stateDuringTransientFailure(current, err), nil
				}
				_ = c.vault.Delete()
				return c.setState(nil, domain.AuthState{Message: "Your session expired. Please sign in again."}), nil
			}
			if err := validateSession(&refreshed); err != nil {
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
	return c.resolveState(ctx, current, false, true)
}

func (c *Client) resolveState(ctx context.Context, current *session, activate, preserveVerifiedOnTransientFailure bool) (domain.AuthState, error) {
	access, err := c.liveFlowAccess(ctx, current, activate)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "replaced by a newer session") {
			_ = c.vault.Delete()
			return c.setState(nil, domain.AuthState{Message: "This login was replaced by a newer session. Sign in again to continue."}), nil
		}
		if preserveVerifiedOnTransientFailure && isTransientSupabaseError(err) {
			return c.stateDuringTransientFailure(current, err), nil
		}
		return c.setState(current, unverifiedState(current, err)), nil
	}
	return c.resolveAccess(current, access), nil
}
func (c *Client) stateDuringTransientFailure(current *session, err error) domain.AuthState {
	cached := c.CachedState()
	if current != nil && cached.Authenticated && cached.Authorized && cached.UserID == current.User.ID {
		return cached
	}
	return c.setState(current, unverifiedState(current, err))
}

func (c *Client) resolveAccess(current *session, access accountAccess) domain.AuthState {
	if access.Active && !access.Expired && !access.SessionActive {
		_ = c.vault.Delete()
		return c.setState(nil, domain.AuthState{Message: "This login was replaced by a newer session. Sign in again to continue."})
	}
	state := domain.AuthState{
		Authenticated: true, UserID: current.User.ID, Email: current.User.Email,
		TikTokUsername: normalizeUsername(access.TikTokUsername), OverlayID: strings.TrimSpace(access.OverlayID),
		Expired: access.Expired, ExpiresAt: access.ExpiresAt,
	}
	state.Authorized = access.Active && !access.Expired && access.SessionActive && validOverlayID(state.OverlayID) && state.TikTokUsername != ""
	if state.Authorized {
		if state.ExpiresAt != nil {
			state.Message = "Trial account enabled by Admin."
		} else {
			state.Message = "Account enabled by Admin."
		}
	} else if state.Expired {
		state.Message = "Your LiveFlow Studio account access period has expired."
	} else if !access.Active {
		state.Message = "This account is not active."
	} else if !access.SessionActive {
		state.Message = "This login was replaced by a newer session."
	} else if !validOverlayID(state.OverlayID) {
		state.Message = "This account does not have a valid Overlay ID."
	} else {
		state.Message = "This account does not have an active TikTok username."
	}
	return c.setState(current, state)
}

func isTransientSupabaseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var httpErr *supabasehttp.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == http.StatusTooManyRequests || httpErr.StatusCode >= http.StatusInternalServerError
	}
	var contactErr *supabasehttp.ContactError
	return errors.As(err, &contactErr)
}

func (c *Client) liveFlowAccess(ctx context.Context, current *session, activate bool) (accountAccess, error) {
	var access accountAccess
	path := "/access"
	if activate {
		path = "/activate"
	}
	err := c.accountRequest(ctx, path, current.AccessToken, map[string]interface{}{}, &access)
	if err != nil {
		return accountAccess{}, err
	}
	return access, nil
}

func (c *Client) accountRequest(ctx context.Context, path, accessToken string, payload, output interface{}) error {
	return supabasehttp.DoJSON(ctx, c.httpClient, http.MethodPost, strings.TrimRight(c.accountAPIURL, "/")+path, payload, output, supabasehttp.Options{
		APIKey: c.publishableKey, BearerToken: accessToken, UserAgent: "LiveFlowStudio/1.0",
		ContactName: "LiveFlow account service", MaxResponseBytes: 64 << 10,
		ErrorFields: []string{"message", "error"},
	})
}

func (c *Client) request(ctx context.Context, method, path, accessToken string, payload, output interface{}) error {
	return supabasehttp.DoJSON(ctx, c.httpClient, method, c.projectURL+path, payload, output, supabasehttp.Options{
		APIKey: c.publishableKey, BearerToken: accessToken, UserAgent: "LiveFlowStudio/1.0",
		ContactName: "Supabase Auth", MaxResponseBytes: 256 << 10,
		ErrorFields: []string{"msg", "error_description", "error"},
	})
}

func (c *Client) normalizeSession(value *session) {
	if value.ExpiresAt == 0 {
		value.ExpiresAt = time.Now().Add(time.Duration(value.ExpiresIn) * time.Second).Unix()
	}
	value.SavedAt = time.Now().UTC()
}

func validateSession(value *session) error {
	if value == nil || value.AccessToken == "" || value.RefreshToken == "" || value.User.ID == "" {
		return errors.New("Supabase returned an incomplete authentication session")
	}
	return nil
}

func unverifiedState(current *session, err error) domain.AuthState {
	state := domain.AuthState{Message: "Signed in, but account access could not be verified."}
	if current != nil {
		state.Authenticated = true
		state.UserID = current.User.ID
		state.Email = current.User.Email
	}
	if err != nil {
		state.Message += " " + err.Error()
	}
	return state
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
	update := SessionUpdate{State: state}
	if value != nil {
		update.AccessToken = value.AccessToken
	}
	if state.Authorized && c.authorize != nil {
		// Store a fail-closed intermediate state while the backend performs
		// its independent token and account-session verification.
		pending := state
		pending.Authorized = false
		c.mu.Lock()
		c.session = value
		c.state = pending
		c.mu.Unlock()
		if err := c.authorize(update); err != nil {
			state.Authorized = false
			state.Message = err.Error()
		}
		update.State = state
	}
	c.mu.Lock()
	c.session = value
	c.state = state
	c.mu.Unlock()
	if c.onChange != nil {
		c.onChange(update)
	}
	return state
}

func normalizeUsername(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(value), "@")))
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

func validTikTokUsername(value string) bool {
	if len(value) < 2 || len(value) > 24 {
		return false
	}
	for _, character := range value {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '.' && character != '_' {
			return false
		}
	}
	return true
}
