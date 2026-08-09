package redact

import (
	"strings"
	"testing"
)

func TestSensitiveRemovesURLsAndCredentials(t *testing.T) {
	input := `Post "https://private.example.test/auth?access_token=top-secret": Bearer eyJabc.def.ghi api_key=sb_secret_example streamKey=customer-key`
	got := Sensitive(input)
	for _, secret := range []string{"private.example.test", "top-secret", "eyJabc.def.ghi", "sb_secret_example", "customer-key"} {
		if strings.Contains(got, secret) {
			t.Fatalf("redacted message still contains %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "Post") || !strings.Contains(got, "[redacted URL]") {
		t.Fatalf("redacted message lost useful context: %s", got)
	}
}

func TestSensitivePreservesOrdinaryValidationMessage(t *testing.T) {
	const input = "password must contain at least 8 characters"
	if got := Sensitive(input); got != input {
		t.Fatalf("ordinary message changed: %q", got)
	}
}

func TestSensitiveRemovesHeadersAndQuotedCredentials(t *testing.T) {
	input := "Authorization: Basic dXNlcjpwYXNz\nCookie: session=customer-cookie\nSet-Cookie: refresh=customer-refresh; Secure\nsession_token='token with spaces' publisher-token=publisher-secret"
	got := Sensitive(input)
	for _, secret := range []string{"dXNlcjpwYXNz", "customer-cookie", "customer-refresh", "token with spaces", "publisher-secret"} {
		if strings.Contains(got, secret) {
			t.Fatalf("redacted message still contains %q: %s", secret, got)
		}
	}
}

func TestDiagnosticRemovesPrivateFilesystemPaths(t *testing.T) {
	for _, input := range []string{
		`open C:\Users\Customer\AppData\Local\LiveFlowStudio\app.db: access denied`,
		`open \\fileserver\private\customer.db: access denied`,
		`open /home/customer/.config/liveflow/app.db: permission denied`,
	} {
		got := Diagnostic(input)
		if strings.Contains(got, "Customer") || strings.Contains(got, "fileserver") || strings.Contains(got, "/home/customer") {
			t.Fatalf("diagnostic still contains a private path: %s", got)
		}
		if !strings.Contains(got, "[redacted path]") {
			t.Fatalf("diagnostic did not mark the removed path: %s", got)
		}
	}
}

func TestSensitivePreservesIntentionalFilesystemPath(t *testing.T) {
	const input = `Export saved to C:\Users\Customer\Documents\LiveFlow.json`
	if got := Sensitive(input); got != input {
		t.Fatalf("successful operation path changed: %q", got)
	}
}
