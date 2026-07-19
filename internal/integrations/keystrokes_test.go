package integrations

import "testing"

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
