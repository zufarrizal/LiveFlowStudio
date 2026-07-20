//go:build windows

package main

import (
	"encoding/json"
	"errors"

	"LiveFlowStudio/internal/wincredstore"
)

const adminCredentialTarget = "LiveFlowAdmin/SupabaseSecret"

type windowsConfigVault struct{}

func newConfigVault() configVault { return &windowsConfigVault{} }

func (*windowsConfigVault) Load() (adminCredential, error) {
	stored, err := wincredstore.Load(adminCredentialTarget)
	if errors.Is(err, wincredstore.ErrNotFound) {
		return adminCredential{}, errConfigNotFound
	}
	if err != nil {
		return adminCredential{}, err
	}
	var value adminCredential
	if err := json.Unmarshal(stored.Value, &value); err != nil {
		return adminCredential{}, err
	}
	return value, nil
}

func (*windowsConfigVault) Save(value adminCredential) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return wincredstore.Save(adminCredentialTarget, "LiveFlow Admin", "LiveFlow Admin Supabase secret", encoded)
}

func (*windowsConfigVault) Delete() error {
	return wincredstore.Delete(adminCredentialTarget)
}
