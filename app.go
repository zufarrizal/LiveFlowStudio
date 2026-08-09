package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/accesscontrol"
	"LiveFlowStudio/internal/auth"
	"LiveFlowStudio/internal/domain"
	backend "LiveFlowStudio/internal/runtime"
	"LiveFlowStudio/internal/shop"
	"LiveFlowStudio/internal/updater"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx     context.Context
	mu      sync.RWMutex
	backend *backend.Service
	auth    *auth.Client
	shop    *shop.Client
	updates *updater.Service
	initErr error

	importMu              sync.Mutex
	pendingImportPath     string
	pendingImportSHA      string
	pendingImportPresetID string
	importRunning         bool
	importCancel          context.CancelFunc
}

// PublicAuthState is the least-privilege authentication view exposed to the
// WebView. The immutable Supabase user ID remains backend-only.
type PublicAuthState struct {
	Authenticated  bool       `json:"authenticated"`
	Authorized     bool       `json:"authorized"`
	Email          string     `json:"email"`
	TikTokUsername string     `json:"tiktokUsername"`
	Message        string     `json:"message"`
	Expired        bool       `json:"expired"`
	ExpiresAt      *time.Time `json:"expiresAt"`
}

// PublicBackendStatus omits filesystem paths, local endpoints, session IDs,
// and internal capability/queue metadata that the production UI does not use.
type PublicBackendStatus struct {
	Ready          bool                           `json:"ready"`
	Live           bool                           `json:"live"`
	ActionsEnabled bool                           `json:"actionsEnabled"`
	Saweria        domain.SaweriaConnectionStatus `json:"saweria"`
}

func NewApp() *App { return &App{shop: shop.New(), updates: updater.New(configuredProductVersion())} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	service, err := backend.New(ctx, func(topic string, data interface{}) { wailsruntime.EventsEmit(ctx, topic, data) })
	var authClient *auth.Client
	if err == nil {
		// Production authentication is pinned to the owner-controlled Supabase
		// project. Runtime environment variables must not be able to replace the
		// licensing authority with an attacker-controlled project.
		authClient, err = auth.New(accesscontrol.DefaultProjectURL, accesscontrol.DefaultPublishableKey, nil)
		if err == nil {
			authClient.SetAuthorizationGuard(func(update auth.SessionUpdate) error {
				state := update.State
				if update.AccessToken == "" {
					return errors.New("Account is valid, but the authenticated session is incomplete.")
				}
				if configureErr := service.ConfigureCloudAuth(ctx, update.AccessToken, state.UserID, state.TikTokUsername); configureErr != nil {
					return fmt.Errorf("Account is valid, but the application could not be configured: %w", configureErr)
				}
				if cleanupErr := a.updates.CleanupAfterSuccessfulLogin(); cleanupErr != nil {
					log.Printf("LiveFlow Studio update cleanup will retry after the next successful login: %v", cleanupErr)
				}
				return nil
			})
			authClient.SetOnChange(func(update auth.SessionUpdate) {
				if !update.State.Authorized {
					service.ClearCloudAuth(ctx)
				}
				wailsruntime.EventsEmit(ctx, "auth.updated", publicAuthState(update.State))
			})
			authClient.Start(ctx)
		}
	}
	a.mu.Lock()
	a.backend = service
	a.auth = authClient
	a.initErr = err
	a.mu.Unlock()
}

func (a *App) shutdown(_ context.Context) {
	a.importMu.Lock()
	if a.importCancel != nil {
		a.importCancel()
	}
	a.pendingImportPath = ""
	a.pendingImportSHA = ""
	a.pendingImportPresetID = ""
	a.importRunning = false
	a.importCancel = nil
	a.importMu.Unlock()
	a.mu.Lock()
	service := a.backend
	authClient := a.auth
	a.backend = nil
	a.auth = nil
	a.mu.Unlock()
	if authClient != nil {
		authClient.Close()
	}
	if service != nil {
		_ = service.Close()
	}
}

func (a *App) service() (*backend.Service, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.initErr != nil {
		return nil, a.initErr
	}
	if a.backend == nil {
		return nil, errors.New("backend is not ready")
	}
	if a.auth == nil || !a.auth.CachedState().Authorized {
		return nil, errors.New("sign in with an account enabled by Admin first")
	}
	return a.backend, nil
}

func (a *App) authClient() (*auth.Client, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.initErr != nil {
		return nil, a.initErr
	}
	if a.auth == nil {
		return nil, errors.New("Supabase Auth is not ready")
	}
	return a.auth, nil
}

func (a *App) GetAuthState() (PublicAuthState, error) {
	client, err := a.authClient()
	if err != nil {
		return PublicAuthState{}, err
	}
	state, err := client.Restore(a.ctx)
	return publicAuthState(state), err
}

func (a *App) Login(email, password string) (PublicAuthState, error) {
	client, err := a.authClient()
	if err != nil {
		return PublicAuthState{}, err
	}
	state, err := client.SignIn(a.ctx, email, password)
	return publicAuthState(state), err
}

func (a *App) Logout() error {
	client, err := a.authClient()
	if err != nil {
		return err
	}
	return client.SignOut(a.ctx)
}

func (a *App) GetShopCatalog(force bool) (domain.ShopCatalog, error) {
	if _, err := a.service(); err != nil {
		return domain.ShopCatalog{}, err
	}
	a.mu.RLock()
	client := a.shop
	a.mu.RUnlock()
	if client == nil {
		return domain.ShopCatalog{}, errors.New("shop catalog is not ready")
	}
	return client.Catalog(a.ctx, force)
}

func (a *App) CheckForUpdates() (updater.Info, error) {
	a.mu.RLock()
	updates := a.updates
	a.mu.RUnlock()
	if updates == nil {
		return updater.Info{}, errors.New("update service is not ready")
	}
	return updates.Check(a.ctx)
}

func (a *App) DownloadLatestUpdate() (updater.Info, error) {
	a.mu.RLock()
	updates := a.updates
	a.mu.RUnlock()
	if updates == nil {
		return updater.Info{}, errors.New("update service is not ready")
	}
	return updates.DownloadLatest(a.ctx)
}

func (a *App) InstallDownloadedUpdate() error {
	a.mu.RLock()
	updates := a.updates
	a.mu.RUnlock()
	if updates == nil {
		return errors.New("update service is not ready")
	}
	if err := updates.StartInstaller(); err != nil {
		return err
	}
	wailsruntime.Quit(a.ctx)
	return nil
}

func (a *App) GetBackendStatus() (PublicBackendStatus, error) {
	service, err := a.service()
	if err != nil {
		return PublicBackendStatus{}, err
	}
	status, err := service.Status(a.ctx)
	return publicBackendStatus(status), err
}

func publicAuthState(state domain.AuthState) PublicAuthState {
	return PublicAuthState{
		Authenticated: state.Authenticated, Authorized: state.Authorized, Email: state.Email,
		TikTokUsername: state.TikTokUsername, Message: state.Message, Expired: state.Expired, ExpiresAt: state.ExpiresAt,
	}
}

func publicBackendStatus(status domain.BackendStatus) PublicBackendStatus {
	return PublicBackendStatus{
		Ready: status.Ready, Live: status.Live, ActionsEnabled: status.ActionsEnabled, Saweria: status.Saweria,
	}
}
func (a *App) ConnectLive(username string) error {
	client, err := a.authClient()
	if err != nil {
		return err
	}
	state, err := client.Revalidate(a.ctx)
	if err != nil {
		return fmt.Errorf("revalidate Supabase authorization: %w", err)
	}
	assignedUsername, err := requireCurrentLiveAssignment(username, state)
	if err != nil {
		return err
	}
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.ConnectLive(assignedUsername)
}

func requireCurrentLiveAssignment(requestedUsername string, state domain.AuthState) (string, error) {
	assignedUsername := accesscontrol.NormalizeTikTokUsername(state.TikTokUsername)
	requestedUsername = accesscontrol.NormalizeTikTokUsername(requestedUsername)
	if !state.Authenticated {
		return "", errors.New("your Supabase session is no longer valid; sign in again")
	}
	if !state.Authorized || assignedUsername == "" {
		if strings.TrimSpace(state.Message) != "" {
			return "", errors.New(state.Message)
		}
		return "", errors.New("this account is no longer enabled by Admin")
	}
	if requestedUsername != assignedUsername {
		return "", fmt.Errorf("Admin changed your TikTok username assignment to @%s; the app has been updated and the LIVE watcher will restart automatically", assignedUsername)
	}
	return assignedUsername, nil
}
func (a *App) DisconnectLive() error {
	service, err := a.service()
	if err != nil {
		return err
	}
	service.DisconnectLive()
	return nil
}

func (a *App) ListActions() ([]domain.Action, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ListActions(a.ctx)
}
func (a *App) GetKeystrokeSafetyStatus() (domain.KeystrokeSafetyStatus, error) {
	service, err := a.service()
	if err != nil {
		return domain.KeystrokeSafetyStatus{}, err
	}
	return service.KeystrokeSafetyStatus(), nil
}
func (a *App) SetKeystrokesStopped(stopped bool) (domain.KeystrokeSafetyStatus, error) {
	service, err := a.service()
	if err != nil {
		return domain.KeystrokeSafetyStatus{}, err
	}
	return service.SetKeystrokesStopped(stopped), nil
}
func (a *App) ListActionPresets() ([]domain.ActionPreset, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ListActionPresets(a.ctx)
}
func (a *App) CreateActionPreset(name string) (domain.ActionPreset, error) {
	service, err := a.service()
	if err != nil {
		return domain.ActionPreset{}, err
	}
	return service.CreateActionPreset(a.ctx, name)
}
func (a *App) RenameActionPreset(id, name string) (domain.ActionPreset, error) {
	service, err := a.service()
	if err != nil {
		return domain.ActionPreset{}, err
	}
	return service.RenameActionPreset(a.ctx, id, name)
}
func (a *App) SelectActionPreset(id string) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.SelectActionPreset(a.ctx, id)
}
func (a *App) DeleteActionPreset(id string) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.DeleteActionPreset(a.ctx, id)
}
func (a *App) SaveAction(action domain.Action) (domain.Action, error) {
	service, err := a.service()
	if err != nil {
		return action, err
	}
	return service.SaveAction(a.ctx, action)
}
func (a *App) SelectPictureFile() (string, error) {
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Select Picture or GIF",
		Filters: []wailsruntime.FileFilter{{
			DisplayName: "Pictures and GIFs",
			Pattern:     "*.png;*.jpg;*.jpeg;*.gif;*.webp",
		}},
	})
}
func (a *App) SelectVideoFile() (string, error) {
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Select Video File",
		Filters: []wailsruntime.FileFilter{{
			DisplayName: "Overlay Videos",
			Pattern:     "*.mp4;*.webm;*.ogv;*.m4v",
		}},
	})
}
func (a *App) SearchSoundLibrary(query string) ([]domain.SoundLibraryItem, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.SearchSoundLibrary(a.ctx, query)
}
func (a *App) LoadSoundPreview(audioURL string) (string, error) {
	service, err := a.service()
	if err != nil {
		return "", err
	}
	return service.LoadSoundPreview(a.ctx, audioURL)
}
func (a *App) DeleteAction(id string) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.DeleteAction(a.ctx, id)
}
func (a *App) ExecuteAction(id string) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.ExecuteAction(a.ctx, id)
}
func (a *App) SetActionsEnabled(enabled bool) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.SetActionsEnabled(a.ctx, enabled)
}

func (a *App) ListEventRules() ([]domain.EventRule, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ListEventRules(a.ctx)
}

func (a *App) GetEventListBoxSettings() (domain.EventListBoxSettings, error) {
	service, err := a.service()
	if err != nil {
		return domain.EventListBoxSettings{}, err
	}
	return service.EventListBoxSettings(a.ctx)
}

func (a *App) SaveEventListBoxSettings(settings domain.EventListBoxSettings) (domain.EventListBoxSettings, error) {
	service, err := a.service()
	if err != nil {
		return settings, err
	}
	return service.SaveEventListBoxSettings(a.ctx, settings)
}

func (a *App) ResolveEventListBoxImages(sources []string) (map[string]string, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ResolveEventListBoxImages(a.ctx, sources)
}

func (a *App) SaveEventListBoxPNG(dataURL string) (string, error) {
	const prefix = "data:image/png;base64,"
	const maximumPNGBytes = 24 << 20
	if !strings.HasPrefix(dataURL, prefix) {
		return "", errors.New("Event List Box export must be a PNG image")
	}
	encoded := strings.TrimSpace(strings.TrimPrefix(dataURL, prefix))
	if len(encoded) > maximumPNGBytes*4/3+4 {
		return "", errors.New("Event List Box PNG is too large")
	}
	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode Event List Box PNG: %w", err)
	}
	if len(payload) == 0 || len(payload) > maximumPNGBytes {
		return "", errors.New("Event List Box PNG has an invalid size")
	}
	configuration, err := png.DecodeConfig(bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("validate Event List Box PNG: %w", err)
	}
	if configuration.Width != 1920 || configuration.Height != 1080 {
		return "", fmt.Errorf("Event List Box PNG must be 1920x1080, got %dx%d", configuration.Width, configuration.Height)
	}
	path, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           "Save Event List Box",
		DefaultFilename: "liveflow-event-list-box.png",
		Filters:         []wailsruntime.FileFilter{{DisplayName: "PNG image", Pattern: "*.png"}},
	})
	if err != nil || path == "" {
		return path, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		path += ".png"
	}
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		return "", fmt.Errorf("save Event List Box PNG: %w", err)
	}
	return path, nil
}

func (a *App) GetTikTokEventCatalog() (domain.TikTokEventCatalog, error) {
	service, err := a.service()
	if err != nil {
		return domain.TikTokEventCatalog{}, err
	}
	return service.EventCatalog(), nil
}
func (a *App) RefreshTikTokEventCatalog() (domain.TikTokEventCatalog, error) {
	service, err := a.service()
	if err != nil {
		return domain.TikTokEventCatalog{}, err
	}
	return service.RefreshEventCatalog(a.ctx)
}
func (a *App) SaveEventRule(rule domain.EventRule) (domain.EventRule, error) {
	service, err := a.service()
	if err != nil {
		return rule, err
	}
	return service.SaveEventRule(a.ctx, rule)
}
func (a *App) DeleteEventRule(id string) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.DeleteEventRule(a.ctx, id)
}

func (a *App) ListTimers() ([]domain.TimerRule, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ListTimers(a.ctx)
}
func (a *App) SaveTimer(timer domain.TimerRule) (domain.TimerRule, error) {
	service, err := a.service()
	if err != nil {
		return timer, err
	}
	return service.SaveTimer(a.ctx, timer)
}
func (a *App) DeleteTimer(id string) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.DeleteTimer(a.ctx, id)
}

func (a *App) ListOverlayScreens() ([]domain.OverlayScreen, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ListOverlayScreens(), nil
}
func (a *App) SetOverlayQueueLimit(screen, limit int) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.SetOverlayQueueLimit(a.ctx, screen, limit)
}

func (a *App) ListGoals() ([]domain.GoalOverlay, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ListGoals(a.ctx)
}

func (a *App) GetGoalPresetSnapshot() (domain.GoalPresetSnapshot, error) {
	service, err := a.service()
	if err != nil {
		return domain.GoalPresetSnapshot{}, err
	}
	return service.GoalPresetSnapshot(a.ctx)
}

func (a *App) ListOverlayWidgets() ([]domain.OverlayWidgetSettings, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ListOverlayWidgets(a.ctx)
}

func (a *App) ListOverlayWidgetStates() ([]domain.OverlayWidgetState, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ListOverlayWidgetStates(), nil
}

func (a *App) SaveOverlayWidget(widget domain.OverlayWidgetSettings) (domain.OverlayWidgetSettings, error) {
	service, err := a.service()
	if err != nil {
		return widget, err
	}
	return service.SaveOverlayWidget(a.ctx, widget)
}

func (a *App) TestOverlayWidget(kind domain.OverlayWidgetKind) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.TestOverlayWidget(a.ctx, kind)
}

func (a *App) SaveGoal(goal domain.GoalOverlay) (domain.GoalOverlay, error) {
	service, err := a.service()
	if err != nil {
		return goal, err
	}
	return service.SaveGoal(a.ctx, goal)
}

func (a *App) GetGoalSettings() (domain.GoalSettings, error) {
	service, err := a.service()
	if err != nil {
		return domain.GoalSettings{}, err
	}
	return service.GoalSettings(a.ctx)
}

func (a *App) SaveGoalSettings(settings domain.GoalSettings) (domain.GoalSettings, error) {
	service, err := a.service()
	if err != nil {
		return settings, err
	}
	return service.SaveGoalSettings(a.ctx, settings)
}

func (a *App) AdjustGoal(presetID, metric, operation string, value int64) (domain.GoalOverlay, error) {
	service, err := a.service()
	if err != nil {
		return domain.GoalOverlay{}, err
	}
	return service.AdjustGoal(a.ctx, domain.GoalAdjustment{PresetID: presetID, Metric: domain.GoalMetric(metric), Operation: operation, Value: value})
}

func (a *App) ResetAllGoals(presetID string) ([]domain.GoalOverlay, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.ResetAllGoals(a.ctx, presetID)
}

func (a *App) TestGoal(presetID, metric string) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.TestGoal(a.ctx, presetID, domain.GoalMetric(metric))
}

func (a *App) SimulateEvent(trigger, condition string) error {
	service, err := a.service()
	if err != nil {
		return err
	}
	return service.Simulate(domain.TriggerType(trigger), condition)
}
func (a *App) ListMonitorItems() ([]domain.MonitorItem, error) {
	service, err := a.service()
	if err != nil {
		return nil, err
	}
	return service.MonitorItems(), nil
}
func (a *App) ClearMonitor() error {
	service, err := a.service()
	if err != nil {
		return err
	}
	service.ClearMonitor()
	return nil
}

func (a *App) GetSetupSettings() (domain.SetupSettings, error) {
	service, err := a.service()
	if err != nil {
		return domain.SetupSettings{}, err
	}
	return service.SetupSettings(a.ctx)
}

func (a *App) SaveSetupSettings(settings domain.SetupSettings) (domain.SetupSettings, error) {
	service, err := a.service()
	if err != nil {
		return settings, err
	}
	return service.SaveSetupSettings(a.ctx, settings)
}

func (a *App) CheckTikTokUsernameAccess(username string) (domain.TikTokUsernameAccessResult, error) {
	service, err := a.service()
	if err != nil {
		return domain.TikTokUsernameAccessResult{}, err
	}
	return service.CheckTikTokUsernameAccess(a.ctx, username)
}

func (a *App) GetTikTokProfile(username string) (domain.TikTokProfile, error) {
	service, err := a.service()
	if err != nil {
		return domain.TikTokProfile{}, err
	}
	return service.TikTokProfile(a.ctx, username)
}

func (a *App) TestOBSConnection(address string, port int, password string) (domain.ConnectionTestResult, error) {
	service, err := a.service()
	if err != nil {
		return domain.ConnectionTestResult{}, err
	}
	return service.TestOBSConnection(a.ctx, address, port, password), nil
}

func (a *App) TestStreamerbotConnection(address string, port int, endpoint string) (domain.ConnectionTestResult, error) {
	service, err := a.service()
	if err != nil {
		return domain.ConnectionTestResult{}, err
	}
	return service.TestStreamerbotConnection(a.ctx, address, port, endpoint), nil
}

func (a *App) TestMinecraftConnection(address string, port int, password string) (domain.ConnectionTestResult, error) {
	service, err := a.service()
	if err != nil {
		return domain.ConnectionTestResult{}, err
	}
	return service.TestMinecraftConnection(a.ctx, address, port, password), nil
}

func (a *App) ExportSettings() (string, error) {
	service, err := a.service()
	if err != nil {
		return "", err
	}
	path, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           "Export LiveFlow Settings",
		DefaultFilename: fmt.Sprintf("liveflow-settings-v%s.json", configuredProductVersion()),
		Filters:         []wailsruntime.FileFilter{{DisplayName: "JSON configuration", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return path, err
	}
	return service.ExportSettings(a.ctx, path, configuredProductVersion())
}

func (a *App) PrepareSettingsImport() (domain.ImportPreview, error) {
	service, err := a.service()
	if err != nil {
		return domain.ImportPreview{}, err
	}
	a.importMu.Lock()
	if a.importRunning {
		a.importMu.Unlock()
		return domain.ImportPreview{}, errors.New("a configuration import is already running")
	}
	a.pendingImportPath = ""
	a.pendingImportSHA = ""
	a.pendingImportPresetID = ""
	a.importMu.Unlock()
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:   "Import LiveFlow Settings",
		Filters: []wailsruntime.FileFilter{{DisplayName: "JSON configuration", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return domain.ImportPreview{Path: path}, err
	}
	preview, err := service.PreviewSettingsImport(a.ctx, path)
	if err != nil {
		return preview, err
	}
	a.importMu.Lock()
	a.pendingImportPath = path
	a.pendingImportSHA = preview.FileSHA256
	a.pendingImportPresetID = preview.PresetID
	a.importMu.Unlock()
	return preview, nil
}

func (a *App) ConfirmSettingsImport() (domain.ImportResult, error) {
	service, err := a.service()
	if err != nil {
		return domain.ImportResult{}, err
	}
	a.importMu.Lock()
	if a.importRunning {
		a.importMu.Unlock()
		return domain.ImportResult{}, errors.New("a configuration import is already running")
	}
	path := a.pendingImportPath
	fingerprint := a.pendingImportSHA
	presetID := a.pendingImportPresetID
	if path == "" || fingerprint == "" || presetID == "" {
		a.importMu.Unlock()
		return domain.ImportResult{}, errors.New("choose and review a configuration file before importing")
	}
	importContext, cancel := context.WithCancel(a.ctx)
	a.importRunning = true
	a.importCancel = cancel
	a.importMu.Unlock()
	defer func() {
		cancel()
		a.importMu.Lock()
		a.pendingImportPath = ""
		a.pendingImportSHA = ""
		a.pendingImportPresetID = ""
		a.importRunning = false
		a.importCancel = nil
		a.importMu.Unlock()
	}()
	return service.ImportSettingsVerified(importContext, path, fingerprint, configuredProductVersion(), presetID)
}

func (a *App) CancelSettingsImport() {
	a.importMu.Lock()
	defer a.importMu.Unlock()
	if a.importCancel != nil {
		a.importCancel()
	}
	if !a.importRunning {
		a.pendingImportPath = ""
		a.pendingImportSHA = ""
		a.pendingImportPresetID = ""
	}
}
