import {useEffect} from 'react';
import {Download} from 'lucide-react';
import {useTransientMessage} from '../../hooks/useTransientMessage';
import {openExternal} from '../../lib/externalLinks';
import type {ActionItem} from '../../types';

type EffectSettings = NonNullable<ActionItem['effectSettings']>;

const modifierKeys = new Set(['Control', 'Alt', 'Shift', 'Meta']);
const AUTOIT_DOWNLOAD_URL = 'https://www.autoitscript.com/site/autoit/downloads/';

function recordedKeyName(event: KeyboardEvent): string | null {
  if (/^Key[A-Z]$/.test(event.code)) return event.code.slice(3);
  if (/^Digit[0-9]$/.test(event.code)) return event.code.slice(5);
  if (/^Numpad[0-9]$/.test(event.code)) return `NUMPAD${event.code.slice(6)}`;
  if (/^F(?:[1-9]|1[0-9]|2[0-4])$/.test(event.key.toUpperCase())) return event.key.toUpperCase();
  const names: Record<string, string> = {
    Backspace: 'BACKSPACE', Tab: 'TAB', Enter: 'ENTER', NumpadEnter: 'NUMPAD_ENTER',
    Pause: 'PAUSE', CapsLock: 'CAPSLOCK', Space: 'SPACE', PageUp: 'PAGEUP', PageDown: 'PAGEDOWN',
    End: 'END', Home: 'HOME', ArrowLeft: 'LEFT', ArrowUp: 'UP', ArrowRight: 'RIGHT', ArrowDown: 'DOWN',
    PrintScreen: 'PRINTSCREEN', Insert: 'INSERT', Delete: 'DELETE', ContextMenu: 'CONTEXT_MENU',
    NumpadMultiply: 'NUMPAD_MULTIPLY', NumpadAdd: 'NUMPAD_ADD', NumpadSubtract: 'NUMPAD_SUBTRACT',
    NumpadDecimal: 'NUMPAD_DECIMAL', NumpadDivide: 'NUMPAD_DIVIDE', NumLock: 'NUMLOCK', ScrollLock: 'SCROLLLOCK',
    AudioVolumeMute: 'VOLUME_MUTE', AudioVolumeDown: 'VOLUME_DOWN', AudioVolumeUp: 'VOLUME_UP',
    MediaTrackNext: 'MEDIA_NEXT', MediaTrackPrevious: 'MEDIA_PREVIOUS', MediaStop: 'MEDIA_STOP', MediaPlayPause: 'MEDIA_PLAY_PAUSE',
    Semicolon: 'SEMICOLON', Equal: 'EQUAL', Comma: 'COMMA', Minus: 'MINUS', Period: 'PERIOD', Slash: 'SLASH',
    Backquote: 'BACKQUOTE', BracketLeft: 'BRACKETLEFT', Backslash: 'BACKSLASH', BracketRight: 'BRACKETRIGHT', Quote: 'APOSTROPHE',
  };
  return names[event.code] ?? null;
}

export function KeystrokeEffectConfig({settings, selecting, holdMs, holdInvalid, pressCount, pressCountInvalid, onSelectingChange, onSettingChange}: {
  settings: EffectSettings;
  selecting: boolean;
  holdMs: number;
  holdInvalid: boolean;
  pressCount: number;
  pressCountInvalid: boolean;
  onSelectingChange: (selecting: boolean) => void;
  onSettingChange: (key: string, value: string | number | boolean) => void;
}) {
  const [error, setError] = useTransientMessage();

  useEffect(() => {
    if (!selecting) return;
    const capture = (event: KeyboardEvent) => {
      event.preventDefault();
      event.stopPropagation();
      event.stopImmediatePropagation();
      if (event.repeat || modifierKeys.has(event.key)) return;
      if (event.key === 'Escape') {
        onSelectingChange(false);
        return;
      }
      const key = recordedKeyName(event);
      if (!key) {
        setError(`Key ${event.key || event.code} is not supported.`);
        return;
      }
      const keys: string[] = [];
      if (event.ctrlKey) keys.push('CTRL');
      if (event.altKey) keys.push('ALT');
      if (event.shiftKey) keys.push('SHIFT');
      if (event.metaKey) keys.push('WIN');
      keys.push(key);
      onSettingChange('keystroke', keys.join(' + '));
      setError('');
      onSelectingChange(false);
    };
    window.addEventListener('keydown', capture, true);
    return () => window.removeEventListener('keydown', capture, true);
  }, [onSelectingChange, onSettingChange, selecting, setError]);

  return <div className="conditional-config keystroke-config"><div className="keystroke-fields">
    <div className="keystroke-autoit-requirement" role="note">
      <div><strong>AutoIt is required for Keystroke Actions</strong><small>Download and install AutoIt before testing keystrokes or using them during a LIVE session.</small></div>
      <button onClick={() => openExternal(AUTOIT_DOWNLOAD_URL)} type="button"><Download size={15}/> Download AutoIt</button>
    </div>
    <div className="keystroke-primary-field">
      <span>Keystrokes</span>
      <div className="keystroke-control-row">
        <input readOnly={selecting} value={String(settings.keystroke ?? '')} onChange={(event) => {onSettingChange('keystroke', event.target.value); setError('');}} placeholder="CTRL + SHIFT + 1"/>
        <button aria-pressed={selecting} className="field-button" onClick={() => {setError(''); onSelectingChange(!selecting);}} type="button">{selecting ? 'Cancel Selection' : 'Select Keystroke'}</button>
      </div>
      <small className={`audio-save-hint${error ? ' error' : ''}`}>{error || (selecting ? 'Press a keyboard shortcut now. Press Esc to cancel.' : 'Enter manually or record with the button.')}</small>
    </div>
    <label>Hold duration (ms)<input min="0" max="60000" step="1" type="number" value={holdMs} onChange={(event) => onSettingChange('keystrokeHoldMs', Number(event.target.value))}/><small className={`audio-save-hint${holdInvalid ? ' error' : ''}`}>{holdInvalid ? 'Use 0–60000.' : 'Time held per press.'}</small></label>
    <label>Press count<input min="1" max="1000" step="1" type="number" value={pressCount} onChange={(event) => onSettingChange('keystrokePressCount', Number(event.target.value))}/><small className={`audio-save-hint${pressCountInvalid ? ' error' : ''}`}>{pressCountInvalid ? 'Use 1–1000.' : 'Number of repetitions.'}</small></label>
    <label className="keystroke-process-field">Required foreground app (optional)<input value={String(settings.keystrokeProcess ?? '')} onChange={(event) => onSettingChange('keystrokeProcess', event.target.value)} placeholder="Example: Minecraft.exe"/><small>When filled, the shortcut is blocked unless this application is currently active.</small></label>
  </div></div>;
}
