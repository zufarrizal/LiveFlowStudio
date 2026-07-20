import type {ReactNode} from 'react';
import {Clipboard, LoaderCircle, Play, Save, Settings2} from 'lucide-react';

export function OverlayCardHeading({title, active, saving, saveDisabled, className = '', children, onActiveChange, onSave}: {
  title: string;
  active: boolean;
  saving: boolean;
  saveDisabled: boolean;
  className?: string;
  children?: ReactNode;
  onActiveChange: (active: boolean) => void;
  onSave: () => void;
}) {
  return <div className={`overlay-widget-heading ${className}`.trim()}>
    <h2>{title}</h2>
    <label className="goal-active-toggle"><input type="checkbox" checked={active} onChange={(event) => onActiveChange(event.target.checked)}/><span>{active ? 'Active' : 'Non-active'}</span></label>
    {children}
    <button className="goal-save-button" disabled={saveDisabled || saving} onClick={onSave} type="button">{saving ? <LoaderCircle className="spin" size={15}/> : <Save size={15}/>} Save</button>
  </div>;
}

export function OverlayURLControls({className, url, active, testing, showTestingSpinner = false, inputLabel, onCopy, onTest, onCustomize}: {
  className: string;
  url: string;
  active: boolean;
  testing: boolean;
  showTestingSpinner?: boolean;
  inputLabel?: string;
  onCopy: () => void;
  onTest: () => void;
  onCustomize: () => void;
}) {
  return <div className={className}>
    <input aria-label={inputLabel} readOnly value={url}/>
    <button disabled={!url} onClick={onCopy} type="button"><Clipboard size={15}/> Copy URL</button>
    <button disabled={!active || !url || testing} onClick={onTest} type="button">{showTestingSpinner && testing ? <LoaderCircle className="spin" size={15}/> : <Play size={15}/>} Test</button>
    <button onClick={onCustomize} type="button"><Settings2 size={15}/> Customize</button>
  </div>;
}

export function OverlayColorField({label, value, pickerFallback, spanClassName, onChange}: {
  label: string;
  value: string;
  pickerFallback?: string;
  spanClassName?: string;
  onChange: (value: string) => void;
}) {
  const pickerValue = pickerFallback && !/^#[0-9a-f]{6}$/i.test(value) ? pickerFallback : value;
  return <label>{label}<span className={spanClassName}><input type="color" value={pickerValue} onChange={(event) => onChange(event.target.value)}/><input value={value} onChange={(event) => onChange(event.target.value)}/></span></label>;
}

export function OverlayModalFooter({dirty, saving, saveLabel, savingLabel = 'Saving...', onCancel, onSave}: {
  dirty: boolean;
  saving: boolean;
  saveLabel: string;
  savingLabel?: string;
  onCancel: () => void;
  onSave: () => void;
}) {
  return <>
    <button className="modal-button muted" disabled={saving} onClick={onCancel} type="button">Cancel</button>
    <button className="modal-button save" disabled={!dirty || saving} onClick={onSave} type="button">{saving ? savingLabel : saveLabel}</button>
  </>;
}
