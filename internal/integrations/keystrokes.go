package integrations

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	DefaultKeystrokeHoldMS  int64 = 50
	MaxKeystrokeHoldMS      int64 = 60_000
	DefaultKeystrokeRepeats int64 = 1
	MaxKeystrokeRepeats     int64 = 1_000
)

type keystrokeKey struct {
	name       string
	virtualKey uint16
	extended   bool
	modifier   bool
}

type keystrokeChord struct {
	modifiers []keystrokeKey
	key       keystrokeKey
}

var keystrokeAliases = map[string]string{
	"CONTROL": "CTRL", "CTL": "CTRL",
	"WINDOWS": "WIN", "CMD": "WIN", "META": "WIN", "SUPER": "WIN",
	"ESCAPE": "ESC", "RETURN": "ENTER", "DEL": "DELETE", "INS": "INSERT",
	"PGUP": "PAGEUP", "PGDN": "PAGEDOWN", "ARROWUP": "UP", "ARROWDOWN": "DOWN",
	"ARROWLEFT": "LEFT", "ARROWRIGHT": "RIGHT", "BKSP": "BACKSPACE",
	"SPACEBAR": "SPACE", "EQUALS": "EQUAL",
	"QUOTE": "APOSTROPHE", "BACKTICK": "BACKQUOTE", "GRAVE": "BACKQUOTE",
	"NUMPADADD": "NUMPAD_ADD", "NUMPADSUBTRACT": "NUMPAD_SUBTRACT",
	"NUMPADMULTIPLY": "NUMPAD_MULTIPLY", "NUMPADDIVIDE": "NUMPAD_DIVIDE",
	"NUMPADDECIMAL": "NUMPAD_DECIMAL", "NUMPADENTER": "NUMPAD_ENTER",
	"MEDIAPLAYPAUSE": "MEDIA_PLAY_PAUSE", "MEDIASTOP": "MEDIA_STOP",
	"MEDIANEXTTRACK": "MEDIA_NEXT", "MEDIAPREVIOUSTRACK": "MEDIA_PREVIOUS",
	"AUDIOVOLUMEUP": "VOLUME_UP", "AUDIOVOLUMEDOWN": "VOLUME_DOWN",
	"AUDIOVOLUMEMUTE": "VOLUME_MUTE",
}

var namedKeystrokeKeys = map[string]keystrokeKey{
	"CTRL":             {name: "CTRL", virtualKey: 0x11, modifier: true},
	"ALT":              {name: "ALT", virtualKey: 0x12, modifier: true},
	"SHIFT":            {name: "SHIFT", virtualKey: 0x10, modifier: true},
	"WIN":              {name: "WIN", virtualKey: 0x5B, modifier: true, extended: true},
	"BACKSPACE":        {name: "BACKSPACE", virtualKey: 0x08},
	"TAB":              {name: "TAB", virtualKey: 0x09},
	"ENTER":            {name: "ENTER", virtualKey: 0x0D},
	"NUMPAD_ENTER":     {name: "NUMPAD_ENTER", virtualKey: 0x0D, extended: true},
	"PAUSE":            {name: "PAUSE", virtualKey: 0x13},
	"CAPSLOCK":         {name: "CAPSLOCK", virtualKey: 0x14},
	"ESC":              {name: "ESC", virtualKey: 0x1B},
	"SPACE":            {name: "SPACE", virtualKey: 0x20},
	"PAGEUP":           {name: "PAGEUP", virtualKey: 0x21, extended: true},
	"PAGEDOWN":         {name: "PAGEDOWN", virtualKey: 0x22, extended: true},
	"END":              {name: "END", virtualKey: 0x23, extended: true},
	"HOME":             {name: "HOME", virtualKey: 0x24, extended: true},
	"LEFT":             {name: "LEFT", virtualKey: 0x25, extended: true},
	"UP":               {name: "UP", virtualKey: 0x26, extended: true},
	"RIGHT":            {name: "RIGHT", virtualKey: 0x27, extended: true},
	"DOWN":             {name: "DOWN", virtualKey: 0x28, extended: true},
	"PRINTSCREEN":      {name: "PRINTSCREEN", virtualKey: 0x2C, extended: true},
	"INSERT":           {name: "INSERT", virtualKey: 0x2D, extended: true},
	"DELETE":           {name: "DELETE", virtualKey: 0x2E, extended: true},
	"CONTEXT_MENU":     {name: "CONTEXT_MENU", virtualKey: 0x5D, extended: true},
	"NUMPAD_MULTIPLY":  {name: "NUMPAD_MULTIPLY", virtualKey: 0x6A},
	"NUMPAD_ADD":       {name: "NUMPAD_ADD", virtualKey: 0x6B},
	"NUMPAD_SUBTRACT":  {name: "NUMPAD_SUBTRACT", virtualKey: 0x6D},
	"NUMPAD_DECIMAL":   {name: "NUMPAD_DECIMAL", virtualKey: 0x6E},
	"NUMPAD_DIVIDE":    {name: "NUMPAD_DIVIDE", virtualKey: 0x6F, extended: true},
	"NUMLOCK":          {name: "NUMLOCK", virtualKey: 0x90, extended: true},
	"SCROLLLOCK":       {name: "SCROLLLOCK", virtualKey: 0x91},
	"VOLUME_MUTE":      {name: "VOLUME_MUTE", virtualKey: 0xAD, extended: true},
	"VOLUME_DOWN":      {name: "VOLUME_DOWN", virtualKey: 0xAE, extended: true},
	"VOLUME_UP":        {name: "VOLUME_UP", virtualKey: 0xAF, extended: true},
	"MEDIA_NEXT":       {name: "MEDIA_NEXT", virtualKey: 0xB0, extended: true},
	"MEDIA_PREVIOUS":   {name: "MEDIA_PREVIOUS", virtualKey: 0xB1, extended: true},
	"MEDIA_STOP":       {name: "MEDIA_STOP", virtualKey: 0xB2, extended: true},
	"MEDIA_PLAY_PAUSE": {name: "MEDIA_PLAY_PAUSE", virtualKey: 0xB3, extended: true},
	"SEMICOLON":        {name: "SEMICOLON", virtualKey: 0xBA},
	"EQUAL":            {name: "EQUAL", virtualKey: 0xBB},
	"COMMA":            {name: "COMMA", virtualKey: 0xBC},
	"MINUS":            {name: "MINUS", virtualKey: 0xBD},
	"PERIOD":           {name: "PERIOD", virtualKey: 0xBE},
	"SLASH":            {name: "SLASH", virtualKey: 0xBF},
	"BACKQUOTE":        {name: "BACKQUOTE", virtualKey: 0xC0},
	"BRACKETLEFT":      {name: "BRACKETLEFT", virtualKey: 0xDB},
	"BACKSLASH":        {name: "BACKSLASH", virtualKey: 0xDC},
	"BRACKETRIGHT":     {name: "BRACKETRIGHT", virtualKey: 0xDD},
	"APOSTROPHE":       {name: "APOSTROPHE", virtualKey: 0xDE},
}

// NormalizeKeystroke validates a Windows keyboard chord and returns the stable
// representation stored with an Action, for example "CTRL + SHIFT + 1".
func NormalizeKeystroke(value string) (string, error) {
	chord, err := parseKeystroke(value)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(chord.modifiers)+1)
	for _, modifier := range chord.modifiers {
		parts = append(parts, modifier.name)
	}
	parts = append(parts, chord.key.name)
	return strings.Join(parts, " + "), nil
}

func KeystrokeHoldDuration(milliseconds int64) (time.Duration, error) {
	if milliseconds < 0 || milliseconds > MaxKeystrokeHoldMS {
		return 0, fmt.Errorf("keystroke hold duration must be between 0 and %d ms", MaxKeystrokeHoldMS)
	}
	return time.Duration(milliseconds) * time.Millisecond, nil
}

func KeystrokeRepeatCount(repeats int64) (int, error) {
	if repeats < 1 || repeats > MaxKeystrokeRepeats {
		return 0, fmt.Errorf("keystroke press count must be between 1 and %d", MaxKeystrokeRepeats)
	}
	return int(repeats), nil
}

func NormalizeProcessName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if filepath.Base(value) != value {
		return "", errors.New("foreground process must be a file name, not a path")
	}
	for _, character := range value {
		if unicode.IsLetter(character) || unicode.IsDigit(character) || character == '.' || character == '-' || character == '_' || character == ' ' {
			continue
		}
		return "", fmt.Errorf("foreground process contains unsupported character %q", character)
	}
	if !strings.HasSuffix(strings.ToLower(value), ".exe") {
		value += ".exe"
	}
	return strings.ToLower(value), nil
}

func ForegroundProcessMatches(expected string) (string, bool, error) {
	expected, err := NormalizeProcessName(expected)
	if err != nil {
		return "", false, err
	}
	if expected == "" {
		return "", true, nil
	}
	actual, err := foregroundProcessName()
	if err != nil {
		return "", false, err
	}
	return actual, strings.EqualFold(actual, expected), nil
}

func parseKeystroke(value string) (keystrokeChord, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return keystrokeChord{}, errors.New("keystroke is empty")
	}
	tokens := strings.Split(value, "+")
	seen := make(map[string]struct{}, len(tokens))
	modifiers := make(map[string]keystrokeKey, 4)
	var mainKey keystrokeKey
	for _, raw := range tokens {
		token := strings.ToUpper(strings.TrimSpace(raw))
		if alias, ok := keystrokeAliases[token]; ok {
			token = alias
		}
		if token == "" {
			return keystrokeChord{}, errors.New("keystroke contains an empty key")
		}
		key, ok := lookupKeystrokeKey(token)
		if !ok {
			return keystrokeChord{}, fmt.Errorf("unsupported keystroke key %q", strings.TrimSpace(raw))
		}
		if _, duplicate := seen[key.name]; duplicate {
			return keystrokeChord{}, fmt.Errorf("keystroke key %s is duplicated", key.name)
		}
		seen[key.name] = struct{}{}
		if key.modifier {
			modifiers[key.name] = key
			continue
		}
		if mainKey.name != "" {
			return keystrokeChord{}, errors.New("a keystroke must contain exactly one non-modifier key")
		}
		mainKey = key
	}
	if mainKey.name == "" {
		return keystrokeChord{}, errors.New("a keystroke requires a non-modifier key")
	}
	ordered := make([]keystrokeKey, 0, len(modifiers))
	for _, name := range []string{"CTRL", "ALT", "SHIFT", "WIN"} {
		if modifier, ok := modifiers[name]; ok {
			ordered = append(ordered, modifier)
		}
	}
	return keystrokeChord{modifiers: ordered, key: mainKey}, nil
}

func lookupKeystrokeKey(token string) (keystrokeKey, bool) {
	if key, ok := namedKeystrokeKeys[token]; ok {
		return key, true
	}
	if len(token) == 1 && token[0] >= 'A' && token[0] <= 'Z' {
		return keystrokeKey{name: token, virtualKey: uint16(token[0])}, true
	}
	if len(token) == 1 && token[0] >= '0' && token[0] <= '9' {
		return keystrokeKey{name: token, virtualKey: uint16(token[0])}, true
	}
	if strings.HasPrefix(token, "F") {
		number, err := strconv.Atoi(strings.TrimPrefix(token, "F"))
		if err == nil && number >= 1 && number <= 24 {
			return keystrokeKey{name: token, virtualKey: uint16(0x70 + number - 1)}, true
		}
	}
	if strings.HasPrefix(token, "NUMPAD") && len(token) == len("NUMPAD")+1 {
		number := token[len(token)-1]
		if number >= '0' && number <= '9' {
			return keystrokeKey{name: token, virtualKey: uint16(0x60 + number - '0')}, true
		}
	}
	return keystrokeKey{}, false
}
