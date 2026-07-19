//go:build windows

package localsecrets

import (
	"encoding/json"
	"errors"

	"github.com/danieljoos/wincred"
)

const integrationCredentialTarget = "LiveFlowStudio/IntegrationCredentials"

type credentialVault struct{}

func NewDefaultVault() Vault { return &credentialVault{} }

func (*credentialVault) Load() (IntegrationCredentials, error) {
	credential, err := wincred.GetGenericCredential(integrationCredentialTarget)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return IntegrationCredentials{}, ErrNotFound
	}
	if err != nil {
		return IntegrationCredentials{}, err
	}
	var value IntegrationCredentials
	if err := json.Unmarshal(credential.CredentialBlob, &value); err != nil {
		return IntegrationCredentials{}, err
	}
	return value, nil
}

func (*credentialVault) Save(value IntegrationCredentials) error {
	if value.Empty() {
		return (&credentialVault{}).Delete()
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	credential := wincred.NewGenericCredential(integrationCredentialTarget)
	credential.UserName = "Local integrations"
	credential.CredentialBlob = encoded
	credential.Persist = wincred.PersistLocalMachine
	credential.Comment = "LiveFlow Studio OBS, Streamer.bot, and Minecraft credentials"
	return credential.Write()
}

func (*credentialVault) Delete() error {
	credential, err := wincred.GetGenericCredential(integrationCredentialTarget)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return credential.Delete()
}
