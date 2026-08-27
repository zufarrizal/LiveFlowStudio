package auth

import "testing"

func TestDeviceTokenIsStableAndValid(t *testing.T) {
	vault := newMemoryDeviceTokenVault()
	first, err := loadOrCreateDeviceToken(vault)
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadOrCreateDeviceToken(vault)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || !validDeviceToken(first) {
		t.Fatalf("device token was not stable and valid: first=%q second=%q", first, second)
	}
}
