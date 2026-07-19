//go:build windows

package integrations

import (
	"context"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestSimulateKeystrokeWindowsSmoke(t *testing.T) {
	if os.Getenv("LIVEFLOW_TEST_SENDINPUT") != "1" {
		t.Skip("set LIVEFLOW_TEST_SENDINPUT=1 to run the real Windows SendInput smoke test")
	}
	// F24 is intentionally used because it is accepted by Windows but is rarely
	// assigned to an application command.
	started := time.Now()
	if err := SimulateKeystroke(context.Background(), "F24", 25*time.Millisecond, 2); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed < 45*time.Millisecond || elapsed > time.Second {
		t.Fatalf("SendInput hold elapsed=%s, want two presses of approximately 25ms", elapsed)
	}
}

func TestInputRecordMatchesWindowsLayout(t *testing.T) {
	want := uintptr(28)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		want = 40
	}
	if actual := unsafe.Sizeof(inputRecord{}); actual != want {
		t.Fatalf("inputRecord size=%d, want Windows INPUT size %d", actual, want)
	}
}

func TestBuildKeyboardInputsPressesAndReleasesInOrder(t *testing.T) {
	chord, err := parseKeystroke("CTRL + SHIFT + A")
	if err != nil {
		t.Fatal(err)
	}
	inputs := buildKeyboardInputs(chord)
	if len(inputs) != 6 {
		t.Fatalf("input count=%d, want 6", len(inputs))
	}
	wantKeys := []uint16{0x11, 0x10, 0x41, 0x41, 0x10, 0x11}
	wantReleased := []bool{false, false, false, true, true, true}
	for index, input := range inputs {
		if input.keyboard.virtualKey != wantKeys[index] {
			t.Fatalf("input[%d] key=%#x, want %#x", index, input.keyboard.virtualKey, wantKeys[index])
		}
		released := input.keyboard.flags&keyeventfKeyUp != 0
		if released != wantReleased[index] {
			t.Fatalf("input[%d] released=%t, want %t", index, released, wantReleased[index])
		}
	}
}
