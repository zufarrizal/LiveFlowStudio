//go:build !windows

package localsecrets

func NewDefaultVault() Vault { return NewMemoryVault() }
