//go:build windows

package integrations

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

const (
	inputKeyboard     = 1
	keyeventfExtended = 0x0001
	keyeventfKeyUp    = 0x0002
)

type keyboardInput struct {
	virtualKey uint16
	scanCode   uint16
	flags      uint32
	time       uint32
	extraInfo  uintptr
}

// inputRecord uses Go's native alignment. The padding makes its union the same
// size as Win32 MOUSEINPUT: 40 bytes on 64-bit and 28 bytes on 32-bit Windows.
type inputRecord struct {
	inputType uint32
	keyboard  keyboardInput
	padding   [8]byte
}

var sendInputProcedure = syscall.NewLazyDLL("user32.dll").NewProc("SendInput")

// SimulateKeystroke sends one keyboard chord to the currently focused Windows
// application, holds it for the requested duration, then releases the keys in
// reverse order so modifiers cannot stick.
func SimulateKeystroke(ctx context.Context, value string, hold time.Duration, repeats int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if hold < 0 || hold > time.Duration(MaxKeystrokeHoldMS)*time.Millisecond {
		return fmt.Errorf("invalid keystroke hold duration %s", hold)
	}
	if repeats < 1 || repeats > int(MaxKeystrokeRepeats) {
		return fmt.Errorf("invalid keystroke press count %d", repeats)
	}
	chord, err := parseKeystroke(value)
	if err != nil {
		return err
	}
	for press := 0; press < repeats; press++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := simulateKeystrokeOnce(ctx, chord, hold); err != nil {
			return fmt.Errorf("keystroke press %d of %d: %w", press+1, repeats, err)
		}
	}
	return nil
}

func simulateKeystrokeOnce(ctx context.Context, chord keystrokeChord, hold time.Duration) error {
	downInputs := buildKeyboardDownInputs(chord)
	upInputs := buildKeyboardUpInputs(chord)
	if err := sendKeyboardInputs(downInputs); err != nil {
		return errors.Join(err, sendKeyboardInputs(upInputs))
	}
	var holdErr error
	if hold > 0 {
		timer := time.NewTimer(hold)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			holdErr = ctx.Err()
		}
	}
	return errors.Join(holdErr, sendKeyboardInputs(upInputs))
}

func sendKeyboardInputs(inputs []inputRecord) error {
	sent, _, callErr := sendInputProcedure.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if sent != uintptr(len(inputs)) {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("SendInput sent %d of %d keyboard events: %w", sent, len(inputs), callErr)
		}
		return fmt.Errorf("SendInput sent %d of %d keyboard events; Windows may be blocking input to an elevated application", sent, len(inputs))
	}
	return nil
}

func buildKeyboardInputs(chord keystrokeChord) []inputRecord {
	inputs := buildKeyboardDownInputs(chord)
	return append(inputs, buildKeyboardUpInputs(chord)...)
}

func buildKeyboardDownInputs(chord keystrokeChord) []inputRecord {
	inputs := make([]inputRecord, 0, len(chord.modifiers)+1)
	for _, modifier := range chord.modifiers {
		inputs = append(inputs, keyboardEvent(modifier, false))
	}
	return append(inputs, keyboardEvent(chord.key, false))
}

func buildKeyboardUpInputs(chord keystrokeChord) []inputRecord {
	inputs := make([]inputRecord, 0, len(chord.modifiers)+1)
	inputs = append(inputs, keyboardEvent(chord.key, true))
	for index := len(chord.modifiers) - 1; index >= 0; index-- {
		inputs = append(inputs, keyboardEvent(chord.modifiers[index], true))
	}
	return inputs
}

func keyboardEvent(key keystrokeKey, released bool) inputRecord {
	var flags uint32
	if key.extended {
		flags |= keyeventfExtended
	}
	if released {
		flags |= keyeventfKeyUp
	}
	return inputRecord{inputType: inputKeyboard, keyboard: keyboardInput{virtualKey: key.virtualKey, flags: flags}}
}
