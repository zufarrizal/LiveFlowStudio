package releaseauth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	domainSeparator  = "LiveFlowStudio/update-manifest/v1\x00"
	envelopeSchema   = 1
	algorithmEd25519 = "Ed25519"
	productionKeyID  = "2cf0e59d6d2a98451b61f576051bac8ad77564cbffa5a721b341c6ebdb974682"
	productionKeyB64 = "GORJeM1kySAjbRc60s1x/m6nvNfRRn0YZ/gK/BEofdU="
)

type signatureEnvelope struct {
	SchemaVersion int              `json:"schemaVersion"`
	Signatures    []signatureEntry `json:"signatures"`
}

type signatureEntry struct {
	KeyID     string `json:"keyId"`
	Algorithm string `json:"algorithm"`
	Signature string `json:"signature"`
}

// Sign returns a detached JSON envelope for the exact manifest bytes.
func Sign(manifest []byte, keyID string, privateKey ed25519.PrivateKey) ([]byte, error) {
	if err := ValidateJSON(manifest); err != nil {
		return nil, fmt.Errorf("release manifest JSON is not canonical-safe: %w", err)
	}
	keyID = strings.TrimSpace(keyID)
	if keyID == "" {
		return nil, errors.New("release signing key ID is required")
	}
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, errors.New("release signing private key is invalid")
	}
	publicKey, ok := privateKey.Public().(ed25519.PublicKey)
	if !ok || KeyID(publicKey) != keyID {
		return nil, errors.New("release signing key ID does not match the private key")
	}
	signature := ed25519.Sign(privateKey, payload(manifest))
	return json.MarshalIndent(signatureEnvelope{
		SchemaVersion: envelopeSchema,
		Signatures: []signatureEntry{{
			KeyID: keyID, Algorithm: algorithmEd25519,
			Signature: base64.StdEncoding.EncodeToString(signature),
		}},
	}, "", "  ")
}

// AddSignature appends a second signing key to an existing envelope. This is
// used during key rotation so old and new application versions can verify the
// same release while their embedded keyrings overlap.
func AddSignature(manifest, envelope []byte, keyID string, privateKey ed25519.PrivateKey) ([]byte, error) {
	if err := ValidateJSON(manifest); err != nil {
		return nil, fmt.Errorf("release manifest JSON is not canonical-safe: %w", err)
	}
	decoded, _, err := parseEnvelope(envelope)
	if err != nil {
		return nil, err
	}
	keyID = strings.TrimSpace(keyID)
	if keyID == "" || len(privateKey) != ed25519.PrivateKeySize {
		return nil, errors.New("release signing key is invalid")
	}
	publicKey, ok := privateKey.Public().(ed25519.PublicKey)
	if !ok || KeyID(publicKey) != keyID {
		return nil, errors.New("release signing key ID does not match the private key")
	}
	for _, entry := range decoded.Signatures {
		if entry.KeyID == keyID {
			return nil, errors.New("release signature envelope already contains this key ID")
		}
	}
	if len(decoded.Signatures) >= 16 {
		return nil, errors.New("release signature envelope cannot contain more than 16 signatures")
	}
	decoded.Signatures = append(decoded.Signatures, signatureEntry{
		KeyID: keyID, Algorithm: algorithmEd25519,
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, payload(manifest))),
	})
	return json.MarshalIndent(decoded, "", "  ")
}

// Verify authenticates the exact manifest bytes with at least one pinned key.
// Unknown keys are permitted for safe key rotation, but malformed entries are
// rejected and at least one known signature must verify.
func Verify(manifest, envelope []byte, keys map[string]ed25519.PublicKey) error {
	if len(keys) == 0 {
		return errors.New("no production release signing keys are configured")
	}
	decoded, signatures, err := parseEnvelope(envelope)
	if err != nil {
		return err
	}

	message := payload(manifest)
	knownSignature := false
	validSignature := false
	for index, entry := range decoded.Signatures {
		publicKey, ok := keys[entry.KeyID]
		if !ok {
			continue
		}
		knownSignature = true
		if len(publicKey) != ed25519.PublicKeySize || KeyID(publicKey) != entry.KeyID {
			return errors.New("configured release signing key is invalid")
		}
		if !ed25519.Verify(publicKey, message, signatures[index]) {
			return errors.New("release manifest signature verification failed for a trusted key")
		}
		validSignature = true
	}
	if !knownSignature {
		return errors.New("release signature envelope does not contain a trusted key")
	}
	if !validSignature {
		return errors.New("release manifest signature verification failed")
	}
	return nil
}

func parseEnvelope(envelope []byte) (signatureEnvelope, [][]byte, error) {
	var decoded signatureEnvelope
	if err := ValidateJSON(envelope); err != nil {
		return decoded, nil, fmt.Errorf("invalid release signature envelope: %w", err)
	}
	if err := decodeStrict(envelope, &decoded); err != nil {
		return decoded, nil, fmt.Errorf("invalid release signature envelope: %w", err)
	}
	if decoded.SchemaVersion != envelopeSchema {
		return decoded, nil, errors.New("release signature envelope schema is not supported")
	}
	if len(decoded.Signatures) == 0 || len(decoded.Signatures) > 16 {
		return decoded, nil, errors.New("release signature envelope must contain between 1 and 16 signatures")
	}
	seen := make(map[string]struct{}, len(decoded.Signatures))
	signatures := make([][]byte, len(decoded.Signatures))
	for index, entry := range decoded.Signatures {
		entry.KeyID = strings.TrimSpace(entry.KeyID)
		if entry.KeyID == "" || entry.Algorithm != algorithmEd25519 || strings.TrimSpace(entry.Signature) == "" {
			return decoded, nil, errors.New("release signature envelope contains a malformed signature")
		}
		if _, exists := seen[entry.KeyID]; exists {
			return decoded, nil, errors.New("release signature envelope contains a duplicate key ID")
		}
		seen[entry.KeyID] = struct{}{}
		decoded.Signatures[index].KeyID = entry.KeyID
		signature, err := base64.StdEncoding.Strict().DecodeString(entry.Signature)
		if err != nil || len(signature) != ed25519.SignatureSize {
			return decoded, nil, errors.New("release signature envelope contains an invalid Ed25519 signature")
		}
		signatures[index] = signature
	}
	return decoded, signatures, nil
}

// ValidateJSON rejects malformed JSON, trailing values, and duplicate object
// keys so security metadata has one deterministic interpretation.
func ValidateJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := validateJSONValue(decoder); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("unexpected data after JSON value")
		}
		return err
	}
	return nil
}

func validateJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		keys := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("JSON object key is not a string")
			}
			if _, exists := keys[key]; exists {
				return fmt.Errorf("duplicate JSON object key %q", key)
			}
			keys[key] = struct{}{}
			if err := validateJSONValue(decoder); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim('}') {
			return errors.New("JSON object is not terminated")
		}
	case '[':
		for decoder.More() {
			if err := validateJSONValue(decoder); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim(']') {
			return errors.New("JSON array is not terminated")
		}
	default:
		return errors.New("unexpected JSON delimiter")
	}
	return nil
}

// ProductionKeys returns a copy of the embedded public keyring. Private
// signing material remains outside the repository in Windows Credential
// Manager or the reviewed release workflow secret.
func ProductionKeys() map[string]ed25519.PublicKey {
	decoded, err := base64.StdEncoding.Strict().DecodeString(productionKeyB64)
	if err != nil || len(decoded) != ed25519.PublicKeySize {
		panic("invalid embedded production release key")
	}
	publicKey := ed25519.PublicKey(decoded)
	if KeyID(publicKey) != productionKeyID {
		panic("embedded production release key ID mismatch")
	}
	return map[string]ed25519.PublicKey{productionKeyID: append(ed25519.PublicKey(nil), publicKey...)}
}

// KeyID derives the stable lowercase identifier used by signature envelopes.
func KeyID(publicKey ed25519.PublicKey) string {
	if len(publicKey) != ed25519.PublicKeySize {
		return ""
	}
	digest := sha256.Sum256(publicKey)
	return hex.EncodeToString(digest[:])
}

func payload(manifest []byte) []byte {
	message := make([]byte, 0, len(domainSeparator)+len(manifest))
	message = append(message, domainSeparator...)
	return append(message, manifest...)
}

func decodeStrict(data []byte, target interface{}) error {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("unexpected data after JSON object")
		}
		return err
	}
	return nil
}
