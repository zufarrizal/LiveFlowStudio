//go:build !windows

package integrations

import (
	"context"
	"errors"
	"time"
)

func SimulateKeystroke(ctx context.Context, value string, hold time.Duration, repeats int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if hold < 0 || hold > time.Duration(MaxKeystrokeHoldMS)*time.Millisecond {
		return errors.New("invalid keystroke hold duration")
	}
	if repeats < 1 || repeats > int(MaxKeystrokeRepeats) {
		return errors.New("invalid keystroke press count")
	}
	if _, err := parseKeystroke(value); err != nil {
		return err
	}
	return errors.New("keystroke simulation is only supported on Windows")
}
