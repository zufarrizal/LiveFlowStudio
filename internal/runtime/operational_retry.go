package runtime

import (
	"context"
	"time"

	"LiveFlowStudio/internal/apperrors"
)

var overlayRetryDelays = []time.Duration{0, 250 * time.Millisecond, 750 * time.Millisecond}

func retryOperational(ctx context.Context, delays []time.Duration, operation func(context.Context) error) (int, error) {
	if len(delays) == 0 {
		delays = []time.Duration{0}
	}
	var lastError error
	for index, delay := range delays {
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return index, ctx.Err()
			case <-timer.C:
			}
		}
		if err := ctx.Err(); err != nil {
			return index, err
		}
		lastError = operation(ctx)
		attempts := index + 1
		if lastError == nil || !apperrors.Retryable(lastError) {
			return attempts, lastError
		}
	}
	return len(delays), lastError
}
