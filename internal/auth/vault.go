package auth

import (
	"errors"
	"sync"
)

var ErrSessionNotFound = errors.New("Supabase session was not found")

type SessionVault interface {
	Load() ([]byte, error)
	Save([]byte) error
	Delete() error
}

type memoryVault struct {
	mu    sync.Mutex
	value []byte
}

func NewMemoryVault() SessionVault { return &memoryVault{} }

func (v *memoryVault) Load() ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.value) == 0 {
		return nil, ErrSessionNotFound
	}
	return append([]byte(nil), v.value...), nil
}

func (v *memoryVault) Save(value []byte) error {
	v.mu.Lock()
	v.value = append(v.value[:0], value...)
	v.mu.Unlock()
	return nil
}

func (v *memoryVault) Delete() error {
	v.mu.Lock()
	v.value = nil
	v.mu.Unlock()
	return nil
}
