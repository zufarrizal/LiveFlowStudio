package runtime

import (
	"context"
	"sync"
)

type recordedAudioPlayback struct {
	Path   string
	Volume int
}

type recordingAudioPlayer struct {
	requests chan recordedAudioPlayback
	err      error
	mu       sync.Mutex
	closed   bool
}

func newRecordingAudioPlayer() *recordingAudioPlayer {
	return &recordingAudioPlayer{requests: make(chan recordedAudioPlayback, 8)}
}

func (p *recordingAudioPlayer) Play(ctx context.Context, path string, volume int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return context.Canceled
	}
	if p.err != nil {
		return p.err
	}
	p.requests <- recordedAudioPlayback{Path: path, Volume: volume}
	return nil
}

func (p *recordingAudioPlayer) Close(context.Context) error {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	return nil
}
