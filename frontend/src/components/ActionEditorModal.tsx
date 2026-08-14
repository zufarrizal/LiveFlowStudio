import {useCallback, useEffect, useRef, useState, type ReactNode} from 'react';
import {actionEffectDefinitions, initializeActionEffectSettings, normalizeActionEffectSettings, validateActionEffectSettings} from '../domain/actionEffects';
import {activeActionEffects, usesOverlayScreen} from '../types';
import type {ActionItem, EffectType} from '../types';
import {ActionEffectConfig} from './action-effects/ActionEffectConfig';
import {Modal} from './Modal';
import {SoundLibraryModal} from './SoundLibraryModal';
import {productionActionEffects, productionUI} from '../productionFeatures';

type Props = {action?: ActionItem; onClose: () => void; onSave: (action: ActionItem) => void | Promise<void>};

const effects = actionEffectDefinitions.filter((effect) => productionActionEffects.has(effect.id));

const blank = (): ActionItem => ({
  id: `action-${crypto.randomUUID()}`, name: '', description: '', enabled: true, effects: [],
  disabledEffects: [],
  screen: 1, duration: 10, volume: 100,
  globalCooldown: 0, userCooldown: 0, fade: true, repeatGiftCombo: true, repeatGiftComboDelay: false,
  skipOnNext: false, effectSettings: {},
});

function EffectConfigReveal({active, children}: {active: boolean; children: ReactNode}) {
  const lastContent = useRef(children);
  const [mounted, setMounted] = useState(active);
  const [open, setOpen] = useState(active);
  if (active) lastContent.current = children;

  useEffect(() => {
    if (active) {
      setMounted(true);
      const frame = requestAnimationFrame(() => setOpen(true));
      return () => cancelAnimationFrame(frame);
    }
    setOpen(false);
    const timer = window.setTimeout(() => setMounted(false), 260);
    return () => window.clearTimeout(timer);
  }, [active]);

  return <div className={`effect-config-reveal${open ? ' open' : ''}`}><div>{mounted ? lastContent.current : null}</div></div>;
}

export function ActionEditorModal({action, onClose, onSave}: Props) {
  const [form, setForm] = useState<ActionItem>(() => action ? {...action, effects: [...action.effects], disabledEffects: [...(action.disabledEffects || [])], effectSettings: {...action.effectSettings}} : blank());
  const [soundLibraryOpen, setSoundLibraryOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [selectingKeystroke, setSelectingKeystroke] = useState(false);
  const settings = form.effectSettings ?? {};
  const keystrokeHoldMs = Number(settings.keystrokeHoldMs ?? 50);
  const keystrokePressCount = Number(settings.keystrokePressCount ?? 1);
  const validationErrors = validateActionEffectSettings(form.effects, settings);
  const keystrokeHoldInvalid = validationErrors.includes('keystroke-hold-invalid');
  const keystrokePressCountInvalid = validationErrors.includes('keystroke-press-count-invalid');
  const update = <K extends keyof ActionItem>(key: K, value: ActionItem[K]) => setForm((old) => ({...old, [key]: value}));
  const patchSettings = useCallback((patch: NonNullable<ActionItem['effectSettings']>) => setForm((old) => ({...old, effectSettings: {...(old.effectSettings ?? {}), ...patch}})), []);
  const setSetting = useCallback((key: string, value: string | number | boolean) => patchSettings({[key]: value}), [patchSettings]);
  const toggle = (id: EffectType) => {
    if (id === 'keystroke' && form.effects.includes(id)) {
      setSelectingKeystroke(false);
    }
    setForm((old) => {
      const selected = old.effects.includes(id);
      const effectSettings = selected ? {...(old.effectSettings ?? {})} : initializeActionEffectSettings(id, old.effectSettings ?? {});
      return {
        ...old,
        effects: selected ? old.effects.filter((effect) => effect !== id) : [...old.effects, id],
        disabledEffects: (old.disabledEffects || []).filter((effect) => effect !== id),
        effectSettings,
      };
    });
  };
  const usesOverlay = usesOverlayScreen(activeActionEffects(form));
  const save = async () => {
    setSaving(true);
    try {
      const effectSettings = normalizeActionEffectSettings(form.effects, settings);
      await onSave({...form, name: form.name.trim(), disabledEffects: (form.disabledEffects || []).filter((effect) => form.effects.includes(effect)), effectSettings});
    } finally {
      setSaving(false);
    }
  };
  const footer = <><button className="modal-button muted" disabled={saving} onClick={onClose} type="button">Cancel</button><button className="modal-button save" disabled={saving || selectingKeystroke || !form.name.trim() || !form.effects.length || validationErrors.length > 0} onClick={() => void save()} type="button">{saving ? 'Saving media...' : 'Save'}</button></>;

  return (
    <Modal title={action ? 'Edit Action' : 'New Action'} onClose={onClose} footer={footer} className="reference-modal">
      <div className="reference-form">
        <label className="question-field"><span>Action name</span><input autoFocus value={form.name} onChange={(e) => update('name', e.target.value)} placeholder="Example: Subscriber celebration"/></label>
        <div className="form-question">Choose one or more effects for LiveFlow Studio to run</div>
        <div className="effect-list">
          {effects.map((effect) => {
            const selected = form.effects.includes(effect.id);
            const runtimeDisabled = selected && (form.disabledEffects || []).includes(effect.id);
            return <div className={`effect-option${selected ? ' selected' : ''}${runtimeDisabled ? ' runtime-disabled' : ''}`} key={effect.id}><label><input type="checkbox" checked={selected} onChange={() => toggle(effect.id)}/><span>{effect.label}{runtimeDisabled && <small>Temporarily disabled in the Actions table</small>}</span></label><EffectConfigReveal active={selected}><ActionEffectConfig effect={effect.id} settings={settings} onPatch={patchSettings} onSettingChange={setSetting} onOpenSoundLibrary={() => setSoundLibraryOpen(true)} selectingKeystroke={selectingKeystroke} keystrokeHoldMs={keystrokeHoldMs} keystrokeHoldInvalid={keystrokeHoldInvalid} keystrokePressCount={keystrokePressCount} keystrokePressCountInvalid={keystrokePressCountInvalid} onSelectingKeystrokeChange={setSelectingKeystroke}/></EffectConfigReveal></div>;
          })}
        </div>

        <div className="settings-title">Action runtime</div>
        <div className="settings-form">
          <label><span>Visual duration</span><span className="input-suffix"><input type="number" min="1" value={form.duration} onChange={(e) => update('duration', Number(e.target.value))}/><em>sec.</em></span></label>
          <label><span>Media volume</span><span className="range-row"><input type="range" min="0" max="100" value={form.volume} onChange={(e) => update('volume', Number(e.target.value))}/><output>{form.volume}</output></span></label>
          <div className="action-route-transition" key={usesOverlay ? 'overlay' : 'local'}>{usesOverlay ? <label><span>Visual output screen</span><select value={form.screen} onChange={(e) => update('screen', Number(e.target.value))}>{Array.from({length: 8}, (_, index) => <option key={index} value={index + 1}>Screen {index + 1}</option>)}</select></label> : <div className="local-action-note">Every selected effect runs on this computer, so this Action does not use an Overlay Screen.</div>}</div>
          <label><span>Global Cooldown</span><span className="input-suffix"><input type="number" min="0" value={form.globalCooldown} onChange={(e) => update('globalCooldown', Number(e.target.value))}/><em>seconds</em></span></label>
          <label><span>User Cooldown</span><span className="input-suffix"><input type="number" min="0" value={form.userCooldown} onChange={(e) => update('userCooldown', Number(e.target.value))}/><em>seconds</em></span></label>
          {productionUI.actionFade && <label className="plain-setting"><span>Enable Fade-In/Out</span><input type="checkbox" checked={form.fade} onChange={(e) => update('fade', e.target.checked)}/></label>}
          <label className="plain-setting"><span>Repeat by Gift Combo</span><input type="checkbox" checked={form.repeatGiftCombo} onChange={(e) => update('repeatGiftCombo', e.target.checked)}/></label>
          <label className="plain-setting combo-delay-setting"><span>Add 0.5 delay</span><input type="checkbox" checked={form.repeatGiftComboDelay} disabled={!form.repeatGiftCombo} onChange={(e) => update('repeatGiftComboDelay', e.target.checked)}/></label>
          {productionUI.actionSkipOnNext && <label className="plain-setting"><span>Skip on next action</span><input type="checkbox" checked={form.skipOnNext} onChange={(e) => update('skipOnNext', e.target.checked)}/></label>}
          <label><span>Internal note</span><textarea value={form.description} onChange={(e) => update('description', e.target.value)} placeholder="Add a short note for this Action (optional)"/></label>
        </div>
      </div>
      {soundLibraryOpen && <SoundLibraryModal selectedURL={String(settings.audioSourceURL ?? '')} onClose={() => setSoundLibraryOpen(false)} onSelect={(sound) => {
        patchSettings({audioName: sound.name, audioSourceURL: sound.audioUrl, audioPageURL: sound.pageUrl, audioAsset: ''});
        setSoundLibraryOpen(false);
      }}/>} 
    </Modal>
  );
}
