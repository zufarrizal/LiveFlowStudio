//go:build windows

package auth

import (
	"errors"

	"LiveFlowStudio/internal/wincredstore"
)

const credentialTarget = "LiveFlowStudio/SupabaseSession"

type credentialVault struct{}

func NewDefaultVault() SessionVault { return &credentialVault{} }

func (*credentialVault) Load() ([]byte, error) {
	credential, err := wincredstore.Load(credentialTarget)
	if errors.Is(err, wincredstore.ErrNotFound) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	return credential.Value, nil
}

func (*credentialVault) Save(value []byte) error {
	return wincredstore.Save(credentialTarget, "Supabase Auth", "LiveFlow Studio Supabase refresh session", value)
}

func (*credentialVault) Delete() error {
	return wincredstore.Delete(credentialTarget)
}
