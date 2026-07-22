package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"LiveFlowStudio/internal/apperrors"
)

func TestRetryOperationalRetriesTemporaryFailure(t *testing.T) {
	calls := 0
	attempts, err := retryOperational(context.Background(), []time.Duration{0, 0, 0}, func(context.Context) error {
		calls++
		if calls < 3 {
			return apperrors.Wrap(apperrors.Temporary, "test", errors.New("offline"))
		}
		return nil
	})
	if err != nil || attempts != 3 || calls != 3 {
		t.Fatalf("attempts=%d calls=%d error=%v", attempts, calls, err)
	}
}

func TestRetryOperationalDoesNotRetryConfigurationFailure(t *testing.T) {
	calls := 0
	attempts, err := retryOperational(context.Background(), []time.Duration{0, 0, 0}, func(context.Context) error {
		calls++
		return apperrors.Wrap(apperrors.Configuration, "test", errors.New("invalid token"))
	})
	if err == nil || attempts != 1 || calls != 1 {
		t.Fatalf("attempts=%d calls=%d error=%v", attempts, calls, err)
	}
}
