package releaseauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
)

func TestSignAndVerify(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyID := KeyID(publicKey)
	manifest := []byte(`{"schemaVersion":1}`)
	envelope, err := Sign(manifest, keyID, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(manifest, envelope, map[string]ed25519.PublicKey{keyID: publicKey}); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRejectsMissingTamperedUnknownAndMalformedSignatures(t *testing.T) {
	publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	otherPublicKey, _, _ := ed25519.GenerateKey(rand.Reader)
	keyID := KeyID(publicKey)
	manifest := []byte(`{"value":"manifest"}`)
	envelope, err := Sign(manifest, keyID, privateKey)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		manifest []byte
		envelope []byte
		keys     map[string]ed25519.PublicKey
	}{
		{name: "missing", manifest: manifest, envelope: []byte(`{"schemaVersion":1,"signatures":[]}`), keys: map[string]ed25519.PublicKey{keyID: publicKey}},
		{name: "tampered manifest", manifest: []byte(`{"value":"changed"}`), envelope: envelope, keys: map[string]ed25519.PublicKey{keyID: publicKey}},
		{name: "unknown key", manifest: manifest, envelope: envelope, keys: map[string]ed25519.PublicKey{KeyID(otherPublicKey): otherPublicKey}},
		{name: "malformed base64", manifest: manifest, envelope: []byte(`{"schemaVersion":1,"signatures":[{"keyId":"` + keyID + `","algorithm":"Ed25519","signature":"***"}]}`), keys: map[string]ed25519.PublicKey{keyID: publicKey}},
		{name: "unknown field", manifest: manifest, envelope: []byte(`{"schemaVersion":1,"signatures":[],"extra":true}`), keys: map[string]ed25519.PublicKey{keyID: publicKey}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := Verify(test.manifest, test.envelope, test.keys); err == nil {
				t.Fatal("expected signature verification failure")
			}
		})
	}
}

func TestVerifyAcceptsKnownSignatureAlongsideUnknownRotationKey(t *testing.T) {
	publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	keyID := KeyID(publicKey)
	manifest := []byte(`{"value":"manifest"}`)
	envelope, _ := Sign(manifest, keyID, privateKey)
	var decoded signatureEnvelope
	if err := json.Unmarshal(envelope, &decoded); err != nil {
		t.Fatal(err)
	}
	decoded.Signatures = append([]signatureEntry{{
		KeyID: strings.Repeat("0", 64), Algorithm: algorithmEd25519,
		Signature: decoded.Signatures[0].Signature,
	}}, decoded.Signatures...)
	envelope, _ = json.Marshal(decoded)
	if err := Verify(manifest, envelope, map[string]ed25519.PublicKey{keyID: publicKey}); err != nil {
		t.Fatal(err)
	}
}

func TestAddSignatureSupportsKeyRotation(t *testing.T) {
	oldPublic, oldPrivate, _ := ed25519.GenerateKey(rand.Reader)
	newPublic, newPrivate, _ := ed25519.GenerateKey(rand.Reader)
	manifest := []byte(`{"value":"rotation"}`)
	envelope, err := Sign(manifest, KeyID(oldPublic), oldPrivate)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err = AddSignature(manifest, envelope, KeyID(newPublic), newPrivate)
	if err != nil {
		t.Fatal(err)
	}
	for name, keys := range map[string]map[string]ed25519.PublicKey{
		"old client": {KeyID(oldPublic): oldPublic},
		"new client": {KeyID(newPublic): newPublic},
		"overlap":    {KeyID(oldPublic): oldPublic, KeyID(newPublic): newPublic},
	} {
		t.Run(name, func(t *testing.T) {
			if err := Verify(manifest, envelope, keys); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := AddSignature(manifest, envelope, KeyID(newPublic), newPrivate); err == nil {
		t.Fatal("duplicate rotation key was accepted")
	}
}

func TestVerifyRejectsDuplicateKeyIDEvenAfterValidSignature(t *testing.T) {
	publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
	manifest := []byte(`{"value":"manifest"}`)
	envelope, _ := Sign(manifest, KeyID(publicKey), privateKey)
	var decoded signatureEnvelope
	if err := json.Unmarshal(envelope, &decoded); err != nil {
		t.Fatal(err)
	}
	decoded.Signatures = append(decoded.Signatures, decoded.Signatures[0])
	envelope, _ = json.Marshal(decoded)
	if err := Verify(manifest, envelope, map[string]ed25519.PublicKey{KeyID(publicKey): publicKey}); err == nil {
		t.Fatal("duplicate key ID was accepted")
	}
}

func TestVerifyRejectsInvalidKnownRotationSignature(t *testing.T) {
	oldPublic, oldPrivate, _ := ed25519.GenerateKey(rand.Reader)
	newPublic, newPrivate, _ := ed25519.GenerateKey(rand.Reader)
	manifest := []byte(`{"value":"rotation"}`)
	envelope, _ := Sign(manifest, KeyID(oldPublic), oldPrivate)
	envelope, _ = AddSignature(manifest, envelope, KeyID(newPublic), newPrivate)
	var decoded signatureEnvelope
	if err := json.Unmarshal(envelope, &decoded); err != nil {
		t.Fatal(err)
	}
	decoded.Signatures[1].Signature = decoded.Signatures[0].Signature
	envelope, _ = json.Marshal(decoded)
	keys := map[string]ed25519.PublicKey{KeyID(oldPublic): oldPublic, KeyID(newPublic): newPublic}
	if err := Verify(manifest, envelope, keys); err == nil {
		t.Fatal("invalid signature for a trusted rotation key was accepted")
	}
}

func TestProductionKeysUseDerivedKeyIDsAndReturnCopies(t *testing.T) {
	first := ProductionKeys()
	if len(first) != 1 {
		t.Fatalf("production keyring has %d keys, want 1", len(first))
	}
	for keyID, publicKey := range first {
		if keyID != productionKeyID || KeyID(publicKey) != keyID {
			t.Fatalf("production key ID mismatch: map=%q derived=%q", keyID, KeyID(publicKey))
		}
		publicKey[0] ^= 0xff
	}
	second := ProductionKeys()
	if KeyID(second[productionKeyID]) != productionKeyID {
		t.Fatal("mutating a returned key changed the embedded production keyring")
	}
}

func TestValidateJSONRejectsDuplicateKeysAndTrailingValues(t *testing.T) {
	for _, value := range [][]byte{
		[]byte(`{"version":"1.2.0","version":"9.9.9"}`),
		[]byte(`{"version":"1.2.0"} {}`),
	} {
		if err := ValidateJSON(value); err == nil {
			t.Fatalf("unsafe JSON was accepted: %s", value)
		}
	}
	if err := ValidateJSON([]byte(`{"outer":{"version":"1.2.0"},"assets":[{"name":"app.exe"}]}`)); err != nil {
		t.Fatalf("valid nested JSON was rejected: %v", err)
	}
}
