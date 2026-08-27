package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"sync"
)

var ErrDeviceTokenNotFound = errors.New("device identity was not found")

type DeviceTokenVault interface {
	Load() (string, error)
	Save(string) error
}

type memoryDeviceTokenVault struct {
	mu    sync.Mutex
	value string
}

func newMemoryDeviceTokenVault() DeviceTokenVault { return &memoryDeviceTokenVault{} }

func (v *memoryDeviceTokenVault) Load() (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.value == "" {
		return "", ErrDeviceTokenNotFound
	}
	return v.value, nil
}

func (v *memoryDeviceTokenVault) Save(value string) error {
	v.mu.Lock()
	v.value = value
	v.mu.Unlock()
	return nil
}

func loadOrCreateDeviceToken(vault DeviceTokenVault) (string, error) {
	value, err := vault.Load()
	if err == nil && validDeviceToken(value) {
		return value, nil
	}
	if err != nil && !errors.Is(err, ErrDeviceTokenNotFound) {
		return "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	value = base64.RawURLEncoding.EncodeToString(raw)
	if err := vault.Save(value); err != nil {
		return "", err
	}
	return value, nil
}

func validDeviceToken(value string) bool {
	if len(value) != 43 {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(decoded) == 32
}
