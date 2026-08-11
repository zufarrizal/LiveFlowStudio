//go:build windows

package integrations

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/effects"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/speaker"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
	"golang.org/x/sys/windows"
)

const (
	windowsMediaStopped        = 1
	windowsMediaPlaying        = 3
	windowsMediaEnded          = 8
	windowsMediaStartTimeout   = 5 * time.Second
	windowsMessageRemove       = 0x0001
	windowsMessagePollInterval = 10 * time.Millisecond
	beepOutputSampleRate       = beep.SampleRate(48000)
)

var (
	user32DLL            = windows.NewLazySystemDLL("user32.dll")
	peekMessageProcedure = user32DLL.NewProc("PeekMessageW")
	translateMessageProc = user32DLL.NewProc("TranslateMessage")
	dispatchMessageProc  = user32DLL.NewProc("DispatchMessageW")
	beepSpeakerMu        sync.Mutex
	beepSpeakerReady     bool
)

type windowsPoint struct {
	X int32
	Y int32
}

type windowsMessage struct {
	Window  uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Point   windowsPoint
}

func runLocalAudioPlayback(ctx context.Context, path string, volume int, signalStart func(error)) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".wav", ".ogg", ".oga":
		runBeepAudioPlayback(ctx, path, volume, signalStart)
	case ".m4a":
		runWindowsMediaAudioPlayback(ctx, path, volume, signalStart)
	default:
		signalStart(fmt.Errorf("unsupported local audio format %q", filepath.Ext(path)))
	}
}

func runBeepAudioPlayback(ctx context.Context, path string, volume int, signalStart func(error)) {
	if err := initializeBeepSpeaker(); err != nil {
		signalStart(fmt.Errorf("initialize native audio output: %w", err))
		return
	}

	file, err := os.Open(path)
	if err != nil {
		signalStart(fmt.Errorf("open local audio file: %w", err))
		return
	}
	stream, format, err := decodeBeepAudio(file, filepath.Ext(path))
	if err != nil {
		_ = file.Close()
		signalStart(fmt.Errorf("decode local audio: %w", err))
		return
	}
	defer stream.Close()

	if volume < 0 {
		volume = 0
	} else if volume > 100 {
		volume = 100
	}
	resampled := beep.Resample(3, format.SampleRate, beepOutputSampleRate, stream)
	volumeControl := &effects.Volume{Streamer: resampled, Base: 2}
	if volume == 0 {
		volumeControl.Silent = true
	} else {
		volumeControl.Volume = math.Log2(float64(volume) / 100)
	}

	finished := make(chan struct{})
	control := &beep.Ctrl{Streamer: beep.Seq(
		beep.Callback(func() { signalStart(nil) }),
		volumeControl,
		beep.Callback(func() { close(finished) }),
	)}
	speaker.Play(control)

	select {
	case <-ctx.Done():
		speaker.Lock()
		control.Streamer = nil
		speaker.Unlock()
	case <-finished:
	}
}

func initializeBeepSpeaker() error {
	beepSpeakerMu.Lock()
	defer beepSpeakerMu.Unlock()
	if beepSpeakerReady {
		return nil
	}
	if err := speaker.Init(beepOutputSampleRate, beepOutputSampleRate.N(100*time.Millisecond)); err != nil {
		return err
	}
	beepSpeakerReady = true
	return nil
}

func decodeBeepAudio(file *os.File, extension string) (beep.StreamSeekCloser, beep.Format, error) {
	switch strings.ToLower(extension) {
	case ".mp3":
		return mp3.Decode(file)
	case ".wav":
		return wav.Decode(file)
	case ".ogg", ".oga":
		return vorbis.Decode(file)
	default:
		return nil, beep.Format{}, fmt.Errorf("unsupported decoder for %q", extension)
	}
}

func runWindowsMediaAudioPlayback(ctx context.Context, path string, volume int, signalStart func(error)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		signalStart(fmt.Errorf("initialize Windows audio: %w", err))
		return
	}
	defer ole.CoUninitialize()

	unknown, err := oleutil.CreateObject("WMPlayer.OCX")
	if err != nil {
		signalStart(fmt.Errorf("create Windows audio player for M4A (install the Media Feature Pack on Windows N): %w", err))
		return
	}
	defer unknown.Release()

	player, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		signalStart(fmt.Errorf("open Windows audio controls: %w", err))
		return
	}
	defer player.Release()

	settings, err := audioDispatchProperty(player, "settings")
	if err != nil {
		signalStart(fmt.Errorf("open Windows audio settings: %w", err))
		return
	}
	defer settings.Release()
	controls, err := audioDispatchProperty(player, "controls")
	if err != nil {
		signalStart(fmt.Errorf("open Windows playback controls: %w", err))
		return
	}
	defer controls.Release()

	if volume < 0 {
		volume = 0
	} else if volume > 100 {
		volume = 100
	}
	if err := putAudioProperty(settings, "volume", volume); err != nil {
		signalStart(fmt.Errorf("set Windows audio volume: %w", err))
		return
	}
	if err := putAudioProperty(settings, "autoStart", false); err != nil {
		signalStart(fmt.Errorf("configure Windows audio startup: %w", err))
		return
	}
	if err := putAudioProperty(player, "URL", path); err != nil {
		signalStart(fmt.Errorf("open local audio file: %w", err))
		return
	}
	if err := callAudioMethod(controls, "play"); err != nil {
		signalStart(fmt.Errorf("start Windows audio playback: %w", err))
		return
	}

	deadline := time.Now().Add(windowsMediaStartTimeout)
	started := false
	for {
		pumpWindowsAudioMessages()
		state, stateErr := windowsMediaPlayState(player)
		if stateErr != nil {
			if !started {
				signalStart(fmt.Errorf("read Windows audio state: %w", stateErr))
			}
			return
		}
		if !started && (state == windowsMediaPlaying || state == windowsMediaEnded) {
			started = true
			signalStart(nil)
		}
		if started && (state == windowsMediaStopped || state == windowsMediaEnded) {
			return
		}
		if !started && time.Now().After(deadline) {
			signalStart(fmt.Errorf("Windows audio did not start within %s (state %d)", windowsMediaStartTimeout, state))
			return
		}

		select {
		case <-ctx.Done():
			_ = callAudioMethod(controls, "stop")
			if !started {
				signalStart(ctx.Err())
			}
			return
		case <-time.After(windowsMessagePollInterval):
		}
	}
}

func audioDispatchProperty(source *ole.IDispatch, name string) (*ole.IDispatch, error) {
	value, err := oleutil.GetProperty(source, name)
	if err != nil {
		return nil, err
	}
	dispatch := value.ToIDispatch()
	if dispatch == nil {
		_ = value.Clear()
		return nil, fmt.Errorf("property %s is unavailable", name)
	}
	dispatch.AddRef()
	_ = value.Clear()
	return dispatch, nil
}

func putAudioProperty(target *ole.IDispatch, name string, value interface{}) error {
	result, err := oleutil.PutProperty(target, name, value)
	if result != nil {
		_ = result.Clear()
	}
	return err
}

func callAudioMethod(target *ole.IDispatch, name string) error {
	result, err := oleutil.CallMethod(target, name)
	if result != nil {
		_ = result.Clear()
	}
	return err
}

func windowsMediaPlayState(player *ole.IDispatch) (int, error) {
	value, err := oleutil.GetProperty(player, "playState")
	if err != nil {
		return 0, err
	}
	defer value.Clear()
	return int(value.Val), nil
}

func pumpWindowsAudioMessages() {
	var message windowsMessage
	for {
		available, _, _ := peekMessageProcedure.Call(
			uintptr(unsafe.Pointer(&message)),
			0,
			0,
			0,
			windowsMessageRemove,
		)
		if available == 0 {
			return
		}
		translateMessageProc.Call(uintptr(unsafe.Pointer(&message)))
		dispatchMessageProc.Call(uintptr(unsafe.Pointer(&message)))
	}
}
