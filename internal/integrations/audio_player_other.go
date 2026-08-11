//go:build !windows

package integrations

import (
	"context"
	"errors"
)

func runLocalAudioPlayback(_ context.Context, _ string, _ int, signalStart func(error)) {
	signalStart(errors.New("local audio playback is only supported on Windows"))
}
