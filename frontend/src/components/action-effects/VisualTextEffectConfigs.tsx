import {defaultAlertColor, defaultAlertText} from '../../domain/actionEffects';
import type {ActionItem} from '../../types';

type EffectSettings = NonNullable<ActionItem['effectSettings']>;
type SettingChange = (key: string, value: string | number | boolean) => void;

type Props = {
  settings: EffectSettings;
  onSettingChange: SettingChange;
};

export function AnimationEffectConfig({settings, onSettingChange, showLibrary}: Props & {showLibrary: boolean}) {
  return <div className="conditional-config">
    <label>Animation<select value={String(settings.animation ?? '')} onChange={(event) => onSettingChange('animation', event.target.value)}><option value="">Select animation...</option><option>Confetti</option><option>Fireworks</option><option>Hearts</option></select></label>
    {showLibrary && <button className="field-button" type="button">Open Animation Library</button>}
  </div>;
}

export function YouTubeEffectConfig({settings, onSettingChange}: Props) {
  return <div className="conditional-config"><label>YouTube URL<input value={String(settings.youtube ?? '')} onChange={(event) => onSettingChange('youtube', event.target.value)} placeholder="https://www.youtube.com/watch?v=..."/></label></div>;
}

export function AlertEffectConfig({settings, onSettingChange, showGlobalSettings}: Props & {showGlobalSettings: boolean}) {
  return <div className="conditional-config">
    <label>Alert Text<input value={String(settings.alertText ?? defaultAlertText)} onChange={(event) => onSettingChange('alertText', event.target.value)}/></label>
    <label>Text Color<input type="color" value={String(settings.alertColor ?? defaultAlertColor)} onChange={(event) => onSettingChange('alertColor', event.target.value)}/></label>
    {showGlobalSettings && <button className="field-button" type="button">Global Overlay Settings</button>}
  </div>;
}

export function TTSEffectConfig({settings, onSettingChange}: Props) {
  return <div className="conditional-config stacked">
    <label>Text to read<input value={String(settings.ttsText ?? 'Welcome {username}!')} onChange={(event) => onSettingChange('ttsText', event.target.value)}/></label>
    <label>Voice<select><option>Default Voice</option><option>English Female</option><option>English Male</option></select></label>
    <label>Voice speed <output>{String(settings.ttsSpeed ?? 50)}</output><input type="range" min="0" max="100" value={Number(settings.ttsSpeed ?? 50)} onChange={(event) => onSettingChange('ttsSpeed', Number(event.target.value))}/></label>
    <label>Voice pitch <output>{String(settings.ttsPitch ?? 50)}</output><input type="range" min="0" max="100" value={Number(settings.ttsPitch ?? 50)} onChange={(event) => onSettingChange('ttsPitch', Number(event.target.value))}/></label>
    <label className="simple-check"><input type="checkbox"/> Random Voice</label>
    <button className="field-button" type="button">Test</button>
  </div>;
}

export function ChatbotEffectConfig({settings, onSettingChange}: Props) {
  return <div className="conditional-config"><label>Chatbot Message<input value={String(settings.chatbot ?? 'Welcome to my broadcast!')} onChange={(event) => onSettingChange('chatbot', event.target.value)}/></label></div>;
}
