package apperrors

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestKindOfPreservesClassificationThroughWrapping(t *testing.T) {
	err := fmt.Errorf("send overlay: %w", Wrap(Temporary, "Cloudflare", errors.New("connection lost")))
	if got := KindOf(err); got != Temporary {
		t.Fatalf("kind=%q, want %q", got, Temporary)
	}
	if !Retryable(err) {
		t.Fatal("temporary error was not retryable")
	}
}

func TestCancellationIsNeverRetryable(t *testing.T) {
	err := Wrap(Temporary, "Cloudflare", context.Canceled)
	if got := KindOf(err); got != Cancelled {
		t.Fatalf("kind=%q, want %q", got, Cancelled)
	}
	if Retryable(err) {
		t.Fatal("cancelled operation was retryable")
	}
}

func TestDescribeLabelsUnclassifiedErrors(t *testing.T) {
	if got := Describe(errors.New("invalid value")); got != "Permanent error: invalid value" {
		t.Fatalf("description=%q", got)
	}
}
