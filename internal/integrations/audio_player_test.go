package integrations

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAudioPlayerBoundsConcurrentPlaybackAndClosesWorkers(t *testing.T) {
	entered := make(chan struct{}, maxConcurrentAudioPlaybacks+1)
	exited := make(chan struct{}, maxConcurrentAudioPlaybacks)
	player := newAudioPlayer(context.Background(), func(ctx context.Context, _ string, _ int, signalStart func(error)) {
		entered <- struct{}{}
		signalStart(nil)
		<-ctx.Done()
		exited <- struct{}{}
	})

	for index := 0; index < maxConcurrentAudioPlaybacks; index++ {
		if err := player.Play(context.Background(), "test.mp3", 100); err != nil {
			t.Fatalf("start playback %d: %v", index, err)
		}
	}
	for index := 0; index < maxConcurrentAudioPlaybacks; index++ {
		<-entered
	}

	waitCtx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if err := player.Play(waitCtx, "overflow.mp3", 100); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("overflow playback error=%v, want context deadline", err)
	}
	select {
	case <-entered:
		t.Fatal("overflow playback bypassed the concurrency bound")
	default:
	}

	if err := player.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < maxConcurrentAudioPlaybacks; index++ {
		<-exited
	}
	if err := player.Play(context.Background(), "closed.mp3", 100); err == nil {
		t.Fatal("closed audio player accepted another playback")
	}
}

func TestAudioPlayerCloseHonorsDeadlineWhenPlaybackProviderStalls(t *testing.T) {
	release := make(chan struct{})
	player := newAudioPlayer(context.Background(), func(_ context.Context, _ string, _ int, signalStart func(error)) {
		signalStart(nil)
		<-release
	})
	if err := player.Play(context.Background(), "test.m4a", 100); err != nil {
		t.Fatal(err)
	}

	closeCtx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if err := player.Close(closeCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("close error=%v, want context deadline", err)
	}

	close(release)
	if err := player.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}
