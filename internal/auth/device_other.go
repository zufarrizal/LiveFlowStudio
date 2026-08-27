//go:build !windows

package auth

func newDefaultDeviceTokenVault() DeviceTokenVault { return newMemoryDeviceTokenVault() }
