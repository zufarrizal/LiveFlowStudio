//go:build windows

package auth

import (
	"errors"

	"LiveFlowStudio/internal/wincredstore"
)

const deviceCredentialTarget = "LiveFlowStudio/DeviceIdentity"

type windowsDeviceTokenVault struct{}

func newDefaultDeviceTokenVault() DeviceTokenVault { return &windowsDeviceTokenVault{} }

func (*windowsDeviceTokenVault) Load() (string, error) {
	credential, err := wincredstore.Load(deviceCredentialTarget)
	if errors.Is(err, wincredstore.ErrNotFound) {
		return "", ErrDeviceTokenNotFound
	}
	if err != nil {
		return "", err
	}
	return string(credential.Value), nil
}

func (*windowsDeviceTokenVault) Save(value string) error {
	return wincredstore.Save(deviceCredentialTarget, "LiveFlow Studio Device", "LiveFlow Studio device identity", []byte(value))
}
