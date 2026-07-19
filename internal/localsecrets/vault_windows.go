//go:build windows

package localsecrets

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/danieljoos/wincred"
)

const legacyIntegrationCredentialTarget = "LiveFlowStudio/IntegrationCredentials"

type credentialVault struct{}

func NewDefaultVault() Vault { return &credentialVault{} }

func integrationCredentialTarget(ownerID string) string {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		ownerID = "local"
	}
	return legacyIntegrationCredentialTarget + "/" + base64.RawURLEncoding.EncodeToString([]byte(ownerID))
}

func (*credentialVault) Load(ownerID string) (IntegrationCredentials, error) {
	target := integrationCredentialTarget(ownerID)
	credential, err := wincred.GetGenericCredential(target)
	if errors.Is(err, wincred.ErrElementNotFound) && strings.TrimSpace(ownerID) == "local" {
		credential, err = wincred.GetGenericCredential(legacyIntegrationCredentialTarget)
		if err == nil {
			credential.TargetName = target
			if writeErr := credential.Write(); writeErr != nil {
				return IntegrationCredentials{}, writeErr
			}
			if legacy, legacyErr := wincred.GetGenericCredential(legacyIntegrationCredentialTarget); legacyErr == nil {
				_ = legacy.Delete()
			}
		}
	}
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

func (*credentialVault) Save(ownerID string, value IntegrationCredentials) error {
	if value.Empty() {
		return (&credentialVault{}).Delete(ownerID)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	credential := wincred.NewGenericCredential(integrationCredentialTarget(ownerID))
	credential.UserName = "LiveFlow account " + strings.TrimSpace(ownerID)
	credential.CredentialBlob = encoded
	credential.Persist = wincred.PersistLocalMachine
	credential.Comment = "LiveFlow Studio OBS, Streamer.bot, and Minecraft credentials"
	return credential.Write()
}

func (*credentialVault) Delete(ownerID string) error {
	credential, err := wincred.GetGenericCredential(integrationCredentialTarget(ownerID))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return credential.Delete()
}
