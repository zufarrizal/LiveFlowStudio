package main

import (
	"context"
	"errors"
	"sync"
)

const defaultSupabaseURL = "https://aarxesjnparsdpzrjbpt.supabase.co"

type App struct {
	ctx    context.Context
	vault  configVault
	mu     sync.RWMutex
	client *adminClient
}

func NewApp() *App { return &App{vault: newConfigVault()} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	stored, err := a.vault.Load()
	if err != nil {
		return
	}
	client, err := newAdminClient(stored.ProjectURL, stored.SecretKey)
	if err != nil {
		return
	}
	a.mu.Lock()
	a.client = client
	a.mu.Unlock()
}

func (a *App) GetConfig() AdminConfigState {
	a.mu.RLock()
	configured := a.client != nil
	projectURL := defaultSupabaseURL
	if configured {
		projectURL = a.client.projectURL
	}
	a.mu.RUnlock()
	return AdminConfigState{ProjectURL: projectURL, Configured: configured}
}

func (a *App) SaveConfig(projectURL, secretKey string) error {
	client, err := newAdminClient(projectURL, secretKey)
	if err != nil {
		return err
	}
	if _, err := client.listUsers(a.ctx); err != nil {
		return errors.New("Supabase credentials could not be verified: " + err.Error())
	}
	value := adminCredential{ProjectURL: client.projectURL, SecretKey: client.secretKey}
	if err := a.vault.Save(value); err != nil {
		return errors.New("save secret in Windows Credential Manager: " + err.Error())
	}
	a.mu.Lock()
	a.client = client
	a.mu.Unlock()
	return nil
}

func (a *App) ClearConfig() error {
	if err := a.vault.Delete(); err != nil {
		return err
	}
	a.mu.Lock()
	a.client = nil
	a.mu.Unlock()
	return nil
}

func (a *App) configuredClient() (*adminClient, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.client == nil {
		return nil, errors.New("configure the Supabase secret key first")
	}
	return a.client, nil
}

func (a *App) ListUsers() ([]AdminUser, error) {
	client, err := a.configuredClient()
	if err != nil {
		return nil, err
	}
	return client.listUsers(a.ctx)
}

func (a *App) CreateUser(input CreateAdminUserInput) (AdminUser, error) {
	client, err := a.configuredClient()
	if err != nil {
		return AdminUser{}, err
	}
	return client.createUser(a.ctx, input)
}

func (a *App) UpdateUser(input UpdateAdminUserInput) error {
	client, err := a.configuredClient()
	if err != nil {
		return err
	}
	return client.updateUser(a.ctx, input)
}

func (a *App) ResetUserPassword(userID, password string) error {
	client, err := a.configuredClient()
	if err != nil {
		return err
	}
	return client.resetPassword(a.ctx, userID, password)
}

func (a *App) ResetUserDevice(userID string) error {
	client, err := a.configuredClient()
	if err != nil {
		return err
	}
	return client.resetDevice(a.ctx, userID)
}

func (a *App) DeleteUser(userID string) error {
	client, err := a.configuredClient()
	if err != nil {
		return err
	}
	return client.deleteUser(a.ctx, userID)
}
