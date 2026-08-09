//go:build windows

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"LiveFlowStudio/internal/releaseauth"
)

func TestDecodePrivateKeyAcceptsSeedAndCanonicalPrivateKey(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for index := range seed {
		seed[index] = byte(index + 1)
	}
	want := ed25519.NewKeyFromSeed(seed)
	for _, encoded := range []string{
		base64.StdEncoding.EncodeToString(seed),
		base64.RawStdEncoding.EncodeToString(want),
	} {
		got, err := decodePrivateKey(encoded)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatal("decoded private key did not match the expected key")
		}
		zero(got)
	}
}

func TestPrivateKeyFromBytesRejectsMalformedValues(t *testing.T) {
	if _, err := privateKeyFromBytes(make([]byte, ed25519.SeedSize-1)); err == nil {
		t.Fatal("short seed was accepted")
	}
	malformed := make([]byte, ed25519.PrivateKeySize)
	malformed[len(malformed)-1] = 1
	if _, err := privateKeyFromBytes(malformed); err == nil {
		t.Fatal("non-canonical private key was accepted")
	}
}

func TestSignManifestUsesEnvironmentSeedWithoutPrintingPrivateKey(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for index := range seed {
		seed[index] = byte(index + 10)
	}
	t.Setenv(privateKeyEnv, base64.StdEncoding.EncodeToString(seed))
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	directory := t.TempDir()
	manifestPath := filepath.Join(directory, "release-manifest.json")
	signaturePath := filepath.Join(directory, "release-manifest-signatures.json")
	manifest := []byte(`{"schemaVersion":1}`)
	if err := os.WriteFile(manifestPath, manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := signManifest(manifestPath, signaturePath, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	envelope, err := os.ReadFile(signaturePath)
	if err != nil {
		t.Fatal(err)
	}
	keyID := releaseauth.KeyID(publicKey)
	if err := releaseauth.Verify(manifest, envelope, map[string]ed25519.PublicKey{keyID: publicKey}); err != nil {
		t.Fatal(err)
	}
	if err := signManifest(manifestPath, signaturePath, false, io.Discard); err == nil {
		t.Fatal("signature output was overwritten")
	}
}

func TestStatusPrintsOnlyPublicKeyAndKeyID(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for index := range seed {
		seed[index] = byte(index + 20)
	}
	t.Setenv(privateKeyEnv, base64.StdEncoding.EncodeToString(seed))
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	var output bytes.Buffer
	if err := status(&output); err != nil {
		t.Fatal(err)
	}
	want := "publicKey=" + base64.StdEncoding.EncodeToString(publicKey) + "\n" +
		"keyId=" + releaseauth.KeyID(publicKey) + "\n"
	if output.String() != want {
		t.Fatalf("unexpected status output: %q", output.String())
	}
	if strings.Contains(output.String(), base64.StdEncoding.EncodeToString(seed)) {
		t.Fatal("status exposed the private seed")
	}
}

func TestSignAppendProducesDualSignatureRotationEnvelope(t *testing.T) {
	oldSeed := bytes.Repeat([]byte{1}, ed25519.SeedSize)
	newSeed := bytes.Repeat([]byte{2}, ed25519.SeedSize)
	oldPrivate := ed25519.NewKeyFromSeed(oldSeed)
	oldPublic := oldPrivate.Public().(ed25519.PublicKey)
	newPrivate := ed25519.NewKeyFromSeed(newSeed)
	newPublic := newPrivate.Public().(ed25519.PublicKey)
	originalProductionKeys := productionKeys
	productionKeys = func() map[string]ed25519.PublicKey {
		return map[string]ed25519.PublicKey{releaseauth.KeyID(oldPublic): oldPublic}
	}
	t.Cleanup(func() { productionKeys = originalProductionKeys })

	directory := t.TempDir()
	manifestPath := filepath.Join(directory, "release-manifest.json")
	signaturePath := filepath.Join(directory, "release-manifest-signatures.json")
	manifest := []byte(`{"schemaVersion":1}`)
	if err := os.WriteFile(manifestPath, manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(privateKeyEnv, base64.StdEncoding.EncodeToString(oldSeed))
	if err := signManifest(manifestPath, signaturePath, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	t.Setenv(privateKeyEnv, base64.StdEncoding.EncodeToString(newSeed))
	if err := signManifest(manifestPath, signaturePath, true, io.Discard); err != nil {
		t.Fatal(err)
	}
	envelope, err := os.ReadFile(signaturePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, keys := range []map[string]ed25519.PublicKey{
		{releaseauth.KeyID(oldPublic): oldPublic},
		{releaseauth.KeyID(newPublic): newPublic},
	} {
		if err := releaseauth.Verify(manifest, envelope, keys); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConfigureCISendsSeedWithoutPrintingIt(t *testing.T) {
	seed := bytes.Repeat([]byte{7}, ed25519.SeedSize)
	encodedSeed := base64.StdEncoding.EncodeToString(seed)
	t.Setenv(privateKeyEnv, encodedSeed)
	originalSetter := setGitHubActionsSecret
	var captured string
	setGitHubActionsSecret = func(value string, _ io.Writer) error {
		captured = value
		return nil
	}
	t.Cleanup(func() { setGitHubActionsSecret = originalSetter })
	var output bytes.Buffer
	if err := configureCI(&output); err != nil {
		t.Fatal(err)
	}
	if captured != encodedSeed {
		t.Fatal("configure-ci did not pass the expected seed to the secret setter")
	}
	if strings.Contains(output.String(), encodedSeed) {
		t.Fatal("configure-ci printed private material")
	}
}
