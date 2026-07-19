package integrations

import (
	"testing"
	"time"
)

func TestNormalizeKeystroke(t *testing.T) {
	tests := map[string]string{
		"ctrl+shift+1":                "CTRL + SHIFT + 1",
		"Shift + Control + a":         "CTRL + SHIFT + A",
		"alt + f12":                   "ALT + F12",
		"windows + arrowleft":         "WIN + LEFT",
		"AudioVolumeUp":               "VOLUME_UP",
		"control + alt + numpadenter": "CTRL + ALT + NUMPAD_ENTER",
	}
	for input, expected := range tests {
		t.Run(input, func(t *testing.T) {
			actual, err := NormalizeKeystroke(input)
			if err != nil {
				t.Fatal(err)
			}
			if actual != expected {
				t.Fatalf("NormalizeKeystroke(%q)=%q, want %q", input, actual, expected)
			}
		})
	}
}

func TestNormalizeKeystrokeRejectsInvalidChords(t *testing.T) {
	for _, input := range []string{"", "CTRL", "CTRL + A + B", "CTRL + CTRL + A", "CTRL++A", "CTRL + UNKNOWN"} {
		t.Run(input, func(t *testing.T) {
			if _, err := NormalizeKeystroke(input); err == nil {
				t.Fatalf("NormalizeKeystroke(%q) unexpectedly succeeded", input)
			}
		})
	}
}

func TestKeystrokeHoldDuration(t *testing.T) {
	duration, err := KeystrokeHoldDuration(275)
	if err != nil {
		t.Fatal(err)
	}
	if duration != 275*time.Millisecond {
		t.Fatalf("duration=%s, want 275ms", duration)
	}
	for _, milliseconds := range []int64{-1, MaxKeystrokeHoldMS + 1} {
		if _, err := KeystrokeHoldDuration(milliseconds); err == nil {
			t.Fatalf("duration %dms unexpectedly accepted", milliseconds)
		}
	}
}

func TestKeystrokeRepeatCount(t *testing.T) {
	repeats, err := KeystrokeRepeatCount(25)
	if err != nil {
		t.Fatal(err)
	}
	if repeats != 25 {
		t.Fatalf("repeats=%d, want 25", repeats)
	}
	for _, value := range []int64{0, -1, MaxKeystrokeRepeats + 1} {
		if _, err := KeystrokeRepeatCount(value); err == nil {
			t.Fatalf("press count %d unexpectedly accepted", value)
		}
	}
}
