//go:build windows

package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"LiveFlowStudio/internal/releaseauth"
	"LiveFlowStudio/internal/wincredstore"
	"golang.org/x/sys/windows"
)

const (
	credentialTarget = "LiveFlowStudio/UpdateSigningKey/v1"
	privateKeyEnv    = "LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY"
	productionRepo   = "zufarrizal/LiveFlowStudio"
)

var setGitHubActionsSecret = func(encodedSeed string, stdout io.Writer) error {
	command := exec.Command("gh.exe", "secret", "set", privateKeyEnv, "--repo", productionRepo)
	command.Stdin = strings.NewReader(encodedSeed + "\n")
	command.Stdout = stdout
	command.Stderr = stdout
	return command.Run()
}

var productionKeys = releaseauth.ProductionKeys

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "update-signing-key: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("expected one of: init, status, configure-ci, sign, verify")
	}
	switch args[0] {
	case "init":
		if len(args) != 1 {
			return errors.New("usage: update-signing-key init")
		}
		return initialize(stdout)
	case "status":
		if len(args) != 1 {
			return errors.New("usage: update-signing-key status")
		}
		return status(stdout)
	case "configure-ci":
		if len(args) != 1 {
			return errors.New("usage: update-signing-key configure-ci")
		}
		return configureCI(stdout)
	case "sign":
		manifestPath, outputPath, appendMode, err := signFlags(args[1:])
		if err != nil {
			return err
		}
		return signManifest(manifestPath, outputPath, appendMode, stdout)
	case "verify":
		manifestPath, signaturePath, err := verifyFlags(args[1:])
		if err != nil {
			return err
		}
		return verifyManifest(manifestPath, signaturePath, stdout)
	default:
		return fmt.Errorf("unknown command %q; expected one of: init, status, configure-ci, sign, verify", args[0])
	}
}

func signFlags(args []string) (string, string, bool, error) {
	set := flag.NewFlagSet("sign", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	manifest := set.String("manifest", "", "path to the exact release manifest")
	output := set.String("output", "", "path for the signature envelope")
	appendMode := set.Bool("append", false, "append this key for a controlled key rotation")
	if err := set.Parse(args); err != nil || set.NArg() != 0 || strings.TrimSpace(*manifest) == "" || strings.TrimSpace(*output) == "" {
		return "", "", false, errors.New("usage: update-signing-key sign --manifest PATH --output PATH [--append]")
	}
	return *manifest, *output, *appendMode, nil
}

func verifyFlags(args []string) (string, string, error) {
	set := flag.NewFlagSet("verify", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	manifest := set.String("manifest", "", "path to the exact release manifest")
	signature := set.String("signature", "", "path to the signature envelope")
	if err := set.Parse(args); err != nil || set.NArg() != 0 || strings.TrimSpace(*manifest) == "" || strings.TrimSpace(*signature) == "" {
		return "", "", errors.New("usage: update-signing-key verify --manifest PATH --signature PATH")
	}
	return *manifest, *signature, nil
}

func initialize(stdout io.Writer) error {
	if _, err := wincredstore.Load(credentialTarget); err == nil {
		return errors.New("an update signing key already exists; refusing to overwrite it")
	} else if !errors.Is(err, wincredstore.ErrNotFound) {
		return fmt.Errorf("check Windows Credential Manager: %w", err)
	}

	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate Ed25519 key: %w", err)
	}
	defer zero(privateKey)
	seed := privateKey.Seed()
	defer zero(seed)
	if err := wincredstore.Save(
		credentialTarget,
		"LiveFlow Studio Update Signing",
		"Ed25519 seed for LiveFlow Studio release-manifest signatures",
		seed,
	); err != nil {
		return fmt.Errorf("save update signing key in Windows Credential Manager: %w", err)
	}
	fmt.Fprintln(stdout, "Update signing key initialized in Windows Credential Manager.")
	writePublicStatus(stdout, publicKey)
	return nil
}

func status(stdout io.Writer) error {
	privateKey, err := loadSigningPrivateKey()
	if err != nil {
		return err
	}
	defer zero(privateKey)
	writePublicStatus(stdout, privateKey.Public().(ed25519.PublicKey))
	return nil
}

func configureCI(stdout io.Writer) error {
	privateKey, err := loadSigningPrivateKey()
	if err != nil {
		return err
	}
	defer zero(privateKey)
	seed := privateKey.Seed()
	defer zero(seed)
	encodedSeed := base64.StdEncoding.EncodeToString(seed)
	defer func() { encodedSeed = "" }()
	if err := setGitHubActionsSecret(encodedSeed, stdout); err != nil {
		return fmt.Errorf("configure encrypted GitHub Actions update-signing secret: %w", err)
	}
	fmt.Fprintf(stdout, "Configured encrypted %s for %s without printing private material.\n", privateKeyEnv, productionRepo)
	return nil
}

func writePublicStatus(stdout io.Writer, publicKey ed25519.PublicKey) {
	fmt.Fprintf(stdout, "publicKey=%s\n", base64.StdEncoding.EncodeToString(publicKey))
	fmt.Fprintf(stdout, "keyId=%s\n", releaseauth.KeyID(publicKey))
}

func signManifest(manifestPath, outputPath string, appendMode bool, stdout io.Writer) error {
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read release manifest: %w", err)
	}
	privateKey, err := loadSigningPrivateKey()
	if err != nil {
		return err
	}
	defer zero(privateKey)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	keyID := releaseauth.KeyID(publicKey)
	var envelope []byte
	if appendMode {
		existing, readErr := os.ReadFile(outputPath)
		if readErr != nil {
			return fmt.Errorf("read existing signature envelope: %w", readErr)
		}
		if verifyErr := releaseauth.Verify(manifest, existing, productionKeys()); verifyErr != nil {
			return fmt.Errorf("verify existing production signature before rotation: %w", verifyErr)
		}
		envelope, err = releaseauth.AddSignature(manifest, existing, keyID, privateKey)
	} else {
		envelope, err = releaseauth.Sign(manifest, keyID, privateKey)
	}
	if err != nil {
		return fmt.Errorf("sign release manifest: %w", err)
	}
	if !json.Valid(envelope) {
		return errors.New("releaseauth returned an invalid JSON signature envelope")
	}
	if appendMode {
		err = writeAtomic(outputPath, envelope)
	} else {
		err = writeExclusive(outputPath, envelope)
	}
	if err != nil {
		return fmt.Errorf("write signature envelope: %w", err)
	}
	fmt.Fprintf(stdout, "Release manifest signed with keyId=%s.\n", keyID)
	return nil
}

func verifyManifest(manifestPath, signaturePath string, stdout io.Writer) error {
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read release manifest: %w", err)
	}
	envelope, err := os.ReadFile(signaturePath)
	if err != nil {
		return fmt.Errorf("read signature envelope: %w", err)
	}
	if err := releaseauth.Verify(manifest, envelope, productionKeys()); err != nil {
		return fmt.Errorf("verify release manifest signature: %w", err)
	}
	fmt.Fprintln(stdout, "Release manifest signature is valid for the production keyring.")
	return nil
}

func loadSigningPrivateKey() (ed25519.PrivateKey, error) {
	if encoded := strings.TrimSpace(os.Getenv(privateKeyEnv)); encoded != "" {
		privateKey, err := decodePrivateKey(encoded)
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", privateKeyEnv, err)
		}
		return privateKey, nil
	}
	return loadCredentialPrivateKey()
}

func loadCredentialPrivateKey() (ed25519.PrivateKey, error) {
	credential, err := wincredstore.Load(credentialTarget)
	if errors.Is(err, wincredstore.ErrNotFound) {
		return nil, errors.New("update signing key is not configured; run init or set LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY")
	}
	if err != nil {
		return nil, fmt.Errorf("load update signing key from Windows Credential Manager: %w", err)
	}
	defer zero(credential.Value)
	privateKey, err := privateKeyFromBytes(credential.Value)
	if err != nil {
		return nil, fmt.Errorf("stored update signing key is invalid: %w", err)
	}
	return privateKey, nil
}

func decodePrivateKey(encoded string) (ed25519.PrivateKey, error) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var decoded []byte
	var err error
	for _, encoding := range encodings {
		decoded, err = encoding.DecodeString(encoded)
		if err == nil {
			privateKey, keyErr := privateKeyFromBytes(decoded)
			zero(decoded)
			return privateKey, keyErr
		}
	}
	return nil, errors.New("value must be base64 containing a 32-byte Ed25519 seed or 64-byte private key")
}

func privateKeyFromBytes(value []byte) (ed25519.PrivateKey, error) {
	switch len(value) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(value), nil
	case ed25519.PrivateKeySize:
		canonical := ed25519.NewKeyFromSeed(value[:ed25519.SeedSize])
		if subtle.ConstantTimeCompare(canonical, value) != 1 {
			zero(canonical)
			return nil, errors.New("64-byte Ed25519 private key is not canonical")
		}
		return canonical, nil
	default:
		return nil, fmt.Errorf("expected %d-byte seed or %d-byte private key", ed25519.SeedSize, ed25519.PrivateKeySize)
	}
}

func writeExclusive(path string, data []byte) error {
	resolved, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(resolved, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(resolved)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(resolved)
		return err
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	resolved, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	temporary := resolved + ".tmp"
	_ = os.Remove(temporary)
	defer os.Remove(temporary)
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(temporary)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(resolved)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func zero(value []byte) {
	for index := range value {
		value[index] = 0
	}
}
