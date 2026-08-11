//go:build windows

package integrations

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"
)

func TestAudioPlayerWindowsSmoke(t *testing.T) {
	path := os.Getenv("LIVEFLOW_TEST_AUDIO_PATH")
	if path == "" {
		t.Skip("set LIVEFLOW_TEST_AUDIO_PATH to run the native Windows audio smoke test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	player := NewAudioPlayer(ctx)
	defer func() {
		cancel()
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer closeCancel()
		if err := player.Close(closeCtx); err != nil {
			t.Errorf("close audio player: %v", err)
		}
	}()
	if err := player.Play(ctx, path, 0); err != nil {
		t.Fatal(err)
	}
}

func TestAudioPlayerWindowsBurstSmoke(t *testing.T) {
	path := os.Getenv("LIVEFLOW_TEST_AUDIO_PATH")
	if path == "" {
		t.Skip("set LIVEFLOW_TEST_AUDIO_PATH to run the native Windows audio burst smoke test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	player := NewAudioPlayer(ctx)
	defer func() {
		cancel()
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer closeCancel()
		if err := player.Close(closeCtx); err != nil {
			t.Errorf("close audio player: %v", err)
		}
	}()

	const playbacks = 10
	errorsFound := make(chan error, playbacks)
	var workers sync.WaitGroup
	workers.Add(playbacks)
	for range playbacks {
		go func() {
			defer workers.Done()
			if err := player.Play(ctx, path, 0); err != nil {
				errorsFound <- err
			}
		}()
	}
	workers.Wait()
	close(errorsFound)
	for err := range errorsFound {
		t.Errorf("concurrent playback failed: %v", err)
	}
}
