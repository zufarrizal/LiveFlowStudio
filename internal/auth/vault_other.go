//go:build !windows

package auth

func NewDefaultVault() SessionVault { return NewMemoryVault() }
