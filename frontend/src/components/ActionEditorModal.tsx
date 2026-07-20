import {useCallback, useState} from 'react';
import {actionEffectDefinitions, defaultAlertColor, defaultAlertText} from '../domain/actionEffects';
import {usesOverlayScreen} from '../types';
import type {ActionItem, EffectType} from '../types';
import {AudioEffectConfig, LocalMediaEffectConfig} from './action-effects/MediaEffectConfigs';
import {KeystrokeEffectConfig} from './action-effects/KeystrokeEffectConfig';
import {GoalEffectConfig, MinecraftEffectConfig, WebhookEffectConfig} from './action-effects/CommandEffectConfigs';
import {AlertEffectConfig, AnimationEffectConfig, ChatbotEffectConfig, TTSEffectConfig, YouTubeEffectConfig} from './action-effects/VisualTextEffectConfigs';
import {Modal} from './Modal';
import {SoundLibraryModal} from './SoundLibraryModal';
import {productionActionEffects, productionUI} from '../productionFeatures';

type Props = {action?: ActionItem; onClose: () => void; onSave: (action: ActionItem) => void | Promise<void>};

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
      case 'animation': return <AnimationEffectConfig settings={settings} onSettingChange={setSetting} showLibrary={productionUI.animationLibrary}/>;
      case 'picture': return <LocalMediaEffectConfig kind="picture" settings={settings} onPatch={patchSettings}/>;
      case 'audio': return <AudioEffectConfig settings={settings} onOpenLibrary={() => setSoundLibraryOpen(true)}/>;
      case 'video': return <LocalMediaEffectConfig kind="video" settings={settings} onPatch={patchSettings}/>;
      case 'youtube': return <YouTubeEffectConfig settings={settings} onSettingChange={setSetting}/>;
      case 'alert': return <AlertEffectConfig settings={settings} onSettingChange={setSetting} showGlobalSettings={productionUI.globalOverlaySettings}/>;
      case 'tts': return <TTSEffectConfig settings={settings} onSettingChange={setSetting}/>;
      case 'chatbot': return <ChatbotEffectConfig settings={settings} onSettingChange={setSetting}/>;
      case 'obs-scene': return <div className="conditional-config"><label>OBS Scene<select><option>Select...</option><option>Main Scene</option><option>BRB Scene</option></select></label><button className="field-button" type="button">OBS Settings</button></div>;
      case 'obs-source': return <div className="conditional-config"><label>OBS Source<select><option>Select...</option><option>Webcam</option><option>Gift Overlay</option></select></label></div>;
      case 'webhook': return <WebhookEffectConfig settings={settings} onSettingChange={setSetting}/>;
      case 'minecraft': return <MinecraftEffectConfig settings={settings} onSettingChange={setSetting}/>;
      case 'keystroke': return <KeystrokeEffectConfig settings={settings} selecting={selectingKeystroke} holdMs={keystrokeHoldMs} holdInvalid={keystrokeHoldInvalid} pressCount={keystrokePressCount} pressCountInvalid={keystrokePressCountInvalid} onSelectingChange={setSelectingKeystroke} onSettingChange={setSetting}/>;
      case 'third-party': return <div className="conditional-config"><label>Category<select><option>Select...</option><option>Lighting</option><option>Streaming</option></select></label><label>Action<select><option>Select...</option></select></label><button className="field-button" type="button">Test</button></div>;
      case 'goal': return <GoalEffectConfig settings={settings} onSettingChange={setSetting}/>;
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
