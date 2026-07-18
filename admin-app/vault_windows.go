//go:build windows

package main

import (
	"encoding/json"
	"errors"

	"github.com/danieljoos/wincred"
)

const adminCredentialTarget = "LiveFlowAdmin/SupabaseSecret"

type windowsConfigVault struct{}

func newConfigVault() configVault { return &windowsConfigVault{} }

func (*windowsConfigVault) Load() (adminCredential, error) {
	stored, err := wincred.GetGenericCredential(adminCredentialTarget)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return adminCredential{}, errConfigNotFound
	}
	if err != nil {
		return adminCredential{}, err
	}
	var value adminCredential
	if err := json.Unmarshal(stored.CredentialBlob, &value); err != nil {
		return adminCredential{}, err
	}
	return value, nil
}

func (*windowsConfigVault) Save(value adminCredential) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	stored := wincred.NewGenericCredential(adminCredentialTarget)
	stored.UserName = "LiveFlow Admin"
	stored.CredentialBlob = encoded
	stored.Persist = wincred.PersistLocalMachine
	stored.Comment = "LiveFlow Admin Supabase secret"
	return stored.Write()
}

func (*windowsConfigVault) Delete() error {
	stored, err := wincred.GetGenericCredential(adminCredentialTarget)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return stored.Delete()
}
