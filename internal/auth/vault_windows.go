//go:build windows

package auth

import (
	"errors"

	"github.com/danieljoos/wincred"
)

const credentialTarget = "LiveFlowStudio/SupabaseSession"

type credentialVault struct{}

func NewDefaultVault() SessionVault { return &credentialVault{} }

func (*credentialVault) Load() ([]byte, error) {
	credential, err := wincred.GetGenericCredential(credentialTarget)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), credential.CredentialBlob...), nil
}

func (*credentialVault) Save(value []byte) error {
	credential := wincred.NewGenericCredential(credentialTarget)
	credential.UserName = "Supabase Auth"
	credential.CredentialBlob = append([]byte(nil), value...)
	credential.Persist = wincred.PersistLocalMachine
	credential.Comment = "LiveFlow Studio Supabase refresh session"
	return credential.Write()
}

func (*credentialVault) Delete() error {
	credential, err := wincred.GetGenericCredential(credentialTarget)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return credential.Delete()
}
