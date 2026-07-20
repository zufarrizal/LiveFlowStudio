//go:build windows

package localsecrets

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"LiveFlowStudio/internal/wincredstore"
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
	credential, err := wincredstore.Load(target)
	if errors.Is(err, wincredstore.ErrNotFound) && strings.TrimSpace(ownerID) == "local" {
		credential, err = wincredstore.Load(legacyIntegrationCredentialTarget)
		if err == nil {
			if writeErr := wincredstore.Save(target, credential.Username, credential.Comment, credential.Value); writeErr != nil {
				return IntegrationCredentials{}, writeErr
			}
			_ = wincredstore.Delete(legacyIntegrationCredentialTarget)
		}
	}
	if errors.Is(err, wincredstore.ErrNotFound) {
		return IntegrationCredentials{}, ErrNotFound
	}
	if err != nil {
		return IntegrationCredentials{}, err
	}
	var value IntegrationCredentials
	if err := json.Unmarshal(credential.Value, &value); err != nil {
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
	return wincredstore.Save(
		integrationCredentialTarget(ownerID),
		"LiveFlow account "+strings.TrimSpace(ownerID),
		"LiveFlow Studio OBS, Streamer.bot, and Minecraft credentials",
		encoded,
	)
}

func (*credentialVault) Delete(ownerID string) error {
	return wincredstore.Delete(integrationCredentialTarget(ownerID))
}
