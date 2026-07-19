//go:build !windows

package integrations

import (
	"context"
	"errors"
)

func SimulateKeystroke(ctx context.Context, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := parseKeystroke(value); err != nil {
		return err
	}
	return errors.New("keystroke simulation is only supported on Windows")
}
