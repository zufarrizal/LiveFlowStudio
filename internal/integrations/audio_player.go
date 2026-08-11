package integrations

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

const maxConcurrentAudioPlaybacks = 32

type audioPlaybackRunner func(context.Context, string, int, func(error))

// AudioPlayer owns background audio playback independently from the desktop
// WebView. This keeps Action audio responsive while the main window is hidden
// or minimized.
type AudioPlayer struct {
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
	slots  chan struct{}
	run    audioPlaybackRunner
}

func NewAudioPlayer(parent context.Context) *AudioPlayer {
	return newAudioPlayer(parent, runLocalAudioPlayback)
}

func newAudioPlayer(parent context.Context, runner audioPlaybackRunner) *AudioPlayer {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	return &AudioPlayer{ctx: ctx, cancel: cancel, slots: make(chan struct{}, maxConcurrentAudioPlaybacks), run: runner}
}

// Play returns after the operating-system player confirms that playback has
// started. The player remains owned by AudioPlayer until the media ends or its
// context is cancelled.
func (p *AudioPlayer) Play(requestCtx context.Context, path string, volume int) error {
	if requestCtx == nil {
		requestCtx = context.Background()
	}
	playbackCtx, cancel := context.WithCancel(p.ctx)
	stopRequestCancel := context.AfterFunc(requestCtx, cancel)
	started := make(chan error, 1)
	select {
	case p.slots <- struct{}{}:
	case <-requestCtx.Done():
		stopRequestCancel()
		cancel()
		return requestCtx.Err()
	case <-p.ctx.Done():
		stopRequestCancel()
		cancel()
		return p.ctx.Err()
	}

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		<-p.slots
		stopRequestCancel()
		cancel()
		return errors.New("audio player is closed")
	}
	p.wg.Add(1)
	p.mu.Unlock()

	go func() {
		defer p.wg.Done()
		defer func() { <-p.slots }()
		defer stopRequestCancel()
		defer cancel()
		var signalOnce sync.Once
		signalStart := func(err error) {
			signalOnce.Do(func() { started <- err })
		}
		p.run(playbackCtx, path, volume, signalStart)
		signalStart(errors.New("audio player stopped before confirming playback"))
	}()

	select {
	case err := <-started:
		return err
	case <-requestCtx.Done():
		return requestCtx.Err()
	case <-p.ctx.Done():
		return p.ctx.Err()
	}
}

func (p *AudioPlayer) Close(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		p.cancel()
	}
	p.mu.Unlock()

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("close audio player: %w", ctx.Err())
	}
}
