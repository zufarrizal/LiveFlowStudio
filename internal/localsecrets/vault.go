package localsecrets

import (
	"errors"
	"sync"
)

var ErrNotFound = errors.New("integration credentials not found")

type IntegrationCredentials struct {
	OBSPassword         string `json:"obsPassword,omitempty"`
	StreamerbotPassword string `json:"streamerbotPassword,omitempty"`
	MinecraftKey        string `json:"minecraftKey,omitempty"`
	SaweriaStreamKey    string `json:"saweriaStreamKey,omitempty"`
}

func (c IntegrationCredentials) Empty() bool {
	return c.OBSPassword == "" && c.StreamerbotPassword == "" && c.MinecraftKey == "" && c.SaweriaStreamKey == ""
}

type Vault interface {
	Load(ownerID string) (IntegrationCredentials, error)
	Save(ownerID string, credentials IntegrationCredentials) error
	Delete(ownerID string) error
}

type MemoryVault struct {
	mu     sync.Mutex
	values map[string]IntegrationCredentials
}

func NewMemoryVault() *MemoryVault {
	return &MemoryVault{values: make(map[string]IntegrationCredentials)}
}

func (v *MemoryVault) Load(ownerID string) (IntegrationCredentials, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	value, exists := v.values[ownerID]
	if !exists {
		return IntegrationCredentials{}, ErrNotFound
	}
	return value, nil
}

func (v *MemoryVault) Save(ownerID string, value IntegrationCredentials) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if value.Empty() {
		delete(v.values, ownerID)
		return nil
	}
	v.values[ownerID] = value
	return nil
}

func (v *MemoryVault) Delete(ownerID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.values, ownerID)
	return nil
}
