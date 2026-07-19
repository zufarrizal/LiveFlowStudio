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
}

func (c IntegrationCredentials) Empty() bool {
	return c.OBSPassword == "" && c.StreamerbotPassword == "" && c.MinecraftKey == ""
}

type Vault interface {
	Load() (IntegrationCredentials, error)
	Save(IntegrationCredentials) error
	Delete() error
}

type MemoryVault struct {
	mu    sync.Mutex
	value IntegrationCredentials
	saved bool
}

func NewMemoryVault() *MemoryVault { return &MemoryVault{} }

func (v *MemoryVault) Load() (IntegrationCredentials, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.saved {
		return IntegrationCredentials{}, ErrNotFound
	}
	return v.value, nil
}

func (v *MemoryVault) Save(value IntegrationCredentials) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.value = value
	v.saved = true
	return nil
}

func (v *MemoryVault) Delete() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.value = IntegrationCredentials{}
	v.saved = false
	return nil
}
