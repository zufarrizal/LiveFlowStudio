import {useCallback, useState} from 'react';
import {actionEffectDefinitions} from '../domain/actionEffects';
import {usesOverlayScreen} from '../types';
import type {ActionItem, EffectType} from '../types';
import {AudioEffectConfig, LocalMediaEffectConfig} from './action-effects/MediaEffectConfigs';
import {KeystrokeEffectConfig} from './action-effects/KeystrokeEffectConfig';
import {Modal} from './Modal';
import {SoundLibraryModal} from './SoundLibraryModal';
import {productionActionEffects, productionUI} from '../productionFeatures';

type Props = {action?: ActionItem; onClose: () => void; onSave: (action: ActionItem) => void | Promise<void>};

const defaultAlertText = 'Thanks for {giftname}!';
const defaultAlertColor = '#dfdfdf';
const minecraftVariables = [
  {token: '{username}', description: 'TikTok username without @'},
  {token: '{nickname}', description: 'TikTok display name'},
  {token: '{comment}', description: 'Chat comment text'},
  {token: '{giftname}', description: 'Name of the received gift'},
  {token: '{giftcount}', description: 'Gift quantity or combo count'},
];

const effects = actionEffectDefinitions.filter((effect) => productionActionEffects.has(effect.id));

const blank = (): ActionItem => ({
  id: `action-${crypto.randomUUID()}`, name: '', description: '', enabled: true, effects: [],
  screen: 1, duration: 10, pointsAdd: 0, pointsRemove: 0, volume: 100,
  globalCooldown: 0, userCooldown: 0, fade: true, repeatGiftCombo: false,
  skipOnNext: false, effectSettings: {},
});

export function ActionEditorModal({action, onClose, onSave}: Props) {
  const [form, setForm] = useState<ActionItem>(() => action ? {...action, effects: [...action.effects], effectSettings: {...action.effectSettings}} : blank());
  const [soundLibraryOpen, setSoundLibraryOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [selectingKeystroke, setSelectingKeystroke] = useState(false);
  const settings = form.effectSettings ?? {};
  const keystrokeHoldMs = Number(settings.keystrokeHoldMs ?? 50);
  const keystrokeHoldInvalid = form.effects.includes('keystroke') && (!Number.isInteger(keystrokeHoldMs) || keystrokeHoldMs < 0 || keystrokeHoldMs > 60000);
  const keystrokePressCount = Number(settings.keystrokePressCount ?? 1);
  const keystrokePressCountInvalid = form.effects.includes('keystroke') && (!Number.isInteger(keystrokePressCount) || keystrokePressCount < 1 || keystrokePressCount > 1000);
  const update = <K extends keyof ActionItem>(key: K, value: ActionItem[K]) => setForm((old) => ({...old, [key]: value}));
  const patchSettings = useCallback((patch: NonNullable<ActionItem['effectSettings']>) => setForm((old) => ({...old, effectSettings: {...(old.effectSettings ?? {}), ...patch}})), []);
  const setSetting = useCallback((key: string, value: string | number | boolean) => patchSettings({[key]: value}), [patchSettings]);
  const toggle = (id: EffectType) => {
    if (id === 'keystroke' && form.effects.includes(id)) {
      setSelectingKeystroke(false);
    }
    setForm((old) => {
      const selected = old.effects.includes(id);
      const effectSettings = {...(old.effectSettings ?? {})};
      if (!selected && id === 'alert') {
        if (effectSettings.alertText == null) effectSettings.alertText = defaultAlertText;
        if (effectSettings.alertColor == null) effectSettings.alertColor = defaultAlertColor;
      }
      return {...old, effects: selected ? old.effects.filter((effect) => effect !== id) : [...old.effects, id], effectSettings};
    });
  };
  const config = (id: EffectType) => {
    if (!form.effects.includes(id)) return null;
    switch (id) {
      case 'animation': return <div className="conditional-config"><label>Animation<select value={String(settings.animation ?? '')} onChange={(e) => setSetting('animation', e.target.value)}><option value="">Select animation...</option><option>Confetti</option><option>Fireworks</option><option>Hearts</option></select></label>{productionUI.animationLibrary && <button className="field-button" type="button">Open Animation Library</button>}</div>;
      case 'picture': return <LocalMediaEffectConfig kind="picture" settings={settings} onPatch={patchSettings}/>;
      case 'audio': return <AudioEffectConfig settings={settings} onOpenLibrary={() => setSoundLibraryOpen(true)}/>;
      case 'video': return <LocalMediaEffectConfig kind="video" settings={settings} onPatch={patchSettings}/>;
      case 'youtube': return <div className="conditional-config"><label>YouTube URL<input value={String(settings.youtube ?? '')} onChange={(e) => setSetting('youtube', e.target.value)} placeholder="https://www.youtube.com/watch?v=..."/></label></div>;
      case 'alert': return <div className="conditional-config"><label>Alert Text<input value={String(settings.alertText ?? defaultAlertText)} onChange={(e) => setSetting('alertText', e.target.value)}/></label><label>Text Color<input type="color" value={String(settings.alertColor ?? defaultAlertColor)} onChange={(e) => setSetting('alertColor', e.target.value)}/></label>{productionUI.globalOverlaySettings && <button className="field-button" type="button">Global Overlay Settings</button>}</div>;
      case 'tts': return <div className="conditional-config stacked"><label>Text to read<input value={String(settings.ttsText ?? 'Welcome {username}!')} onChange={(e) => setSetting('ttsText', e.target.value)}/></label><label>Voice<select><option>Default Voice</option><option>English Female</option><option>English Male</option></select></label><label>Voice speed <output>{String(settings.ttsSpeed ?? 50)}</output><input type="range" min="0" max="100" value={Number(settings.ttsSpeed ?? 50)} onChange={(e) => setSetting('ttsSpeed', Number(e.target.value))}/></label><label>Voice pitch <output>{String(settings.ttsPitch ?? 50)}</output><input type="range" min="0" max="100" value={Number(settings.ttsPitch ?? 50)} onChange={(e) => setSetting('ttsPitch', Number(e.target.value))}/></label><label className="simple-check"><input type="checkbox"/> Random Voice</label><button className="field-button" type="button">Test</button></div>;
      case 'chatbot': return <div className="conditional-config"><label>Chatbot Message<input value={String(settings.chatbot ?? 'Welcome to my broadcast!')} onChange={(e) => setSetting('chatbot', e.target.value)}/></label></div>;
      case 'obs-scene': return <div className="conditional-config"><label>OBS Scene<select><option>Select...</option><option>Main Scene</option><option>BRB Scene</option></select></label><button className="field-button" type="button">OBS Settings</button></div>;
      case 'obs-source': return <div className="conditional-config"><label>OBS Source<select><option>Select...</option><option>Webcam</option><option>Gift Overlay</option></select></label></div>;
      case 'webhook': return <div className="conditional-config"><label>WebHook URL<input value={String(settings.webhook ?? '')} onChange={(e) => setSetting('webhook', e.target.value)} placeholder="https://..."/></label></div>;
      case 'minecraft': return <div className="conditional-config stacked"><label>Minecraft Command<textarea value={String(settings.minecraft ?? '')} onChange={(e) => setSetting('minecraft', e.target.value)} placeholder="say Welcome {username}"/></label><div className="minecraft-variable-help"><strong>Available event variables</strong><div className="minecraft-variable-list">{minecraftVariables.map((variable) => <div key={variable.token}><code>{variable.token}</code><span>{variable.description}</span></div>)}</div><small>Viewer values are validated before execution. For safety, {'{comment}'} is only accepted in say, me, msg, tell, or w commands.</small></div></div>;
      case 'keystroke': return <KeystrokeEffectConfig settings={settings} selecting={selectingKeystroke} holdMs={keystrokeHoldMs} holdInvalid={keystrokeHoldInvalid} pressCount={keystrokePressCount} pressCountInvalid={keystrokePressCountInvalid} onSelectingChange={setSelectingKeystroke} onSettingChange={setSetting}/>;
      case 'third-party': return <div className="conditional-config"><label>Category<select><option>Select...</option><option>Lighting</option><option>Streaming</option></select></label><label>Action<select><option>Select...</option></select></label><button className="field-button" type="button">Test</button></div>;
      case 'goal': return <div className="conditional-config"><label>Goal<select value={String(settings.goalMetric ?? 'custom1')} onChange={(e) => setSetting('goalMetric', e.target.value)}><option value="custom1">Custom Goal 1</option><option value="custom2">Custom Goal 2</option><option value="custom3">Custom Goal 3</option></select></label><label>Operation<select value={String(settings.goalOperation ?? 'add')} onChange={(e) => setSetting('goalOperation', e.target.value)}><option value="add">Increase Progress by</option><option value="subtract">Decrease Progress by</option><option value="set">Set Progress to</option><option value="reset">Reset Progress</option></select></label><label>Value<input type="number" min="0" value={Number(settings.goalValue ?? 1)} onChange={(e) => setSetting('goalValue', Number(e.target.value))}/></label></div>;
      case 'voicemod': return <div className="conditional-config"><label>Voice<select><option>Select...</option></select></label><label>Duration (sec.)<input type="number" defaultValue="10"/></label><button className="field-button" type="button">Test</button></div>;
      case 'streamerbot': return <div className="conditional-config"><label>Streamer.bot Action<select><option>Select...</option></select></label></div>;
      case 'timer-control': return <div className="conditional-config"><label>Timer<select><option>Select...</option><option>Timer 1</option></select></label><label>Command<select><option>Start</option><option>Pause</option><option>Reset</option><option>Add time</option></select></label><label>Seconds<input type="number" defaultValue="0"/></label></div>;
    }
  };

  const audioMissing = form.effects.includes('audio') && !settings.audioSourceURL && !settings.audioAsset;
  const pictureMissing = form.effects.includes('picture') && !settings.pictureSourcePath && !settings.pictureAsset;
  const videoMissing = form.effects.includes('video') && !settings.videoSourcePath && !settings.videoAsset;
  const alertMissing = form.effects.includes('alert') && !String(settings.alertText ?? defaultAlertText).trim();
  const keystrokeMissing = form.effects.includes('keystroke') && !String(settings.keystroke ?? '').trim();
  const usesOverlay = usesOverlayScreen(form.effects);
  const save = async () => {
    setSaving(true);
    try {
      const effectSettings = {...settings};
      if (form.effects.includes('alert')) {
        effectSettings.alertText = String(effectSettings.alertText ?? defaultAlertText).trim();
        effectSettings.alertColor = String(effectSettings.alertColor ?? defaultAlertColor);
      }
      await onSave({...form, name: form.name.trim(), effectSettings});
    } finally {
      setSaving(false);
    }
  };
  const footer = <><button className="modal-button muted" disabled={saving} onClick={onClose} type="button">Cancel</button><button className="modal-button save" disabled={saving || selectingKeystroke || !form.name.trim() || !form.effects.length || audioMissing || pictureMissing || videoMissing || alertMissing || keystrokeMissing || keystrokeHoldInvalid || keystrokePressCountInvalid} onClick={() => void save()} type="button">{saving ? 'Saving media...' : 'Save'}</button></>;

  return (
    <Modal title={action ? 'Edit Action' : 'New Action'} onClose={onClose} footer={footer} className="reference-modal">
      <div className="reference-form">
        <label className="question-field"><span>What is the name of the action?</span><input autoFocus value={form.name} onChange={(e) => update('name', e.target.value)} placeholder="e.g. Subscription Animation"/></label>
        <div className="form-question">What should happen? (multiple options selectable)</div>
        <div className="effect-list">
          {effects.map((effect) => <div className="effect-option" key={effect.id}><label><input type="checkbox" checked={form.effects.includes(effect.id)} onChange={() => toggle(effect.id)}/><span>{effect.label}</span></label>{config(effect.id)}</div>)}
        </div>

        <div className="settings-title">General Action Settings</div>
        <div className="settings-form">
          <label><span>Display duration</span><span className="input-suffix"><input type="number" min="1" value={form.duration} onChange={(e) => update('duration', Number(e.target.value))}/><em>sec.</em></span></label>
          <label className="checkbox-setting"><span>Add points</span><span><input type="checkbox" checked={form.pointsAdd > 0} onChange={(e) => update('pointsAdd', e.target.checked ? 1 : 0)}/><input type="number" min="0" value={form.pointsAdd} onChange={(e) => update('pointsAdd', Number(e.target.value))}/></span></label>
          <label className="checkbox-setting"><span>Remove points</span><span><input type="checkbox" checked={form.pointsRemove > 0} onChange={(e) => update('pointsRemove', e.target.checked ? 1 : 0)}/><input type="number" min="0" value={form.pointsRemove} onChange={(e) => update('pointsRemove', Number(e.target.value))}/></span></label>
          <label><span>Media sound volume</span><span className="range-row"><input type="range" min="0" max="100" value={form.volume} onChange={(e) => update('volume', Number(e.target.value))}/><output>{form.volume}</output></span></label>
          {usesOverlay ? <label><span>Overlay Screen</span><select value={form.screen} onChange={(e) => update('screen', Number(e.target.value))}>{Array.from({length: 8}, (_, index) => <option key={index} value={index + 1}>Screen {index + 1}</option>)}</select></label> : <div className="local-action-note">This Action runs on the local PC and is not sent to an Overlay Screen.</div>}
          <label><span>Global Cooldown</span><span className="input-suffix"><input type="number" min="0" value={form.globalCooldown} onChange={(e) => update('globalCooldown', Number(e.target.value))}/><em>seconds</em></span></label>
          <label><span>User Cooldown</span><span className="input-suffix"><input type="number" min="0" value={form.userCooldown} onChange={(e) => update('userCooldown', Number(e.target.value))}/><em>seconds</em></span></label>
          {productionUI.actionFade && <label className="plain-setting"><span>Enable Fade-In/Out</span><input type="checkbox" checked={form.fade} onChange={(e) => update('fade', e.target.checked)}/></label>}
          <label className="plain-setting"><span>Repeat with gift combos</span><input type="checkbox" checked={form.repeatGiftCombo} onChange={(e) => update('repeatGiftCombo', e.target.checked)}/></label>
          {productionUI.actionSkipOnNext && <label className="plain-setting"><span>Skip on next action</span><input type="checkbox" checked={form.skipOnNext} onChange={(e) => update('skipOnNext', e.target.checked)}/></label>}
          <label><span>Description</span><textarea value={form.description} onChange={(e) => update('description', e.target.value)} placeholder="Optional description"/></label>
        </div>
      </div>
      {soundLibraryOpen && <SoundLibraryModal selectedURL={String(settings.audioSourceURL ?? '')} onClose={() => setSoundLibraryOpen(false)} onSelect={(sound) => {
        patchSettings({audioName: sound.name, audioSourceURL: sound.audioUrl, audioPageURL: sound.pageUrl, audioAsset: ''});
        setSoundLibraryOpen(false);
      }}/>} 
    </Modal>
  );
}
