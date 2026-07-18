//go:build !windows

package main

import "sync"

type memoryConfigVault struct {
	mu    sync.Mutex
	value *adminCredential
}

func newConfigVault() configVault { return &memoryConfigVault{} }

func (v *memoryConfigVault) Load() (adminCredential, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.value == nil {
		return adminCredential{}, errConfigNotFound
	}
	return *v.value, nil
}

func (v *memoryConfigVault) Save(value adminCredential) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.value = &value
	return nil
}

func (v *memoryConfigVault) Delete() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.value = nil
	return nil
}
