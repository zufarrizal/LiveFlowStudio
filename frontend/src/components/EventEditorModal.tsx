import {useMemo, useState} from 'react';
import {createPortal} from 'react-dom';
import {audienceDefinitions, triggerDefinitions} from '../domain/eventDefinitions';
import type {TikTokCatalogController} from '../hooks/useTikTokCatalog';
import type {ActionItem, EventRule, TikTokCatalogItem} from '../types';
import {CatalogItemSelect} from './CatalogItemSelect';
import {Modal} from './Modal';

type Props = {rule?: EventRule; actions: ActionItem[]; catalogState: TikTokCatalogController; onClose: () => void; onSave: (rule: EventRule) => void};

const blank = (): EventRule => ({
  id: `event-${crypto.randomUUID()}`, active: true, audience: 'everyone', audienceValue: '',
  trigger: 'join', condition: '', allActionIds: [], randomActionIds: [], teamLevel: 0,
});

type SaweriaAmountMode = 'any' | 'minimum' | 'exact' | 'range';
const parseSaweriaCondition = (condition: string): {mode: SaweriaAmountMode; minimum: string; maximum: string} => {
  const [rawMode, minimum = '10000', maximum = '25000'] = condition.split(':');
  const mode = (['any', 'minimum', 'exact', 'range'].includes(rawMode) ? rawMode : 'minimum') as SaweriaAmountMode;
  return {mode, minimum, maximum};
};

export function EventEditorModal({rule, actions, catalogState, onClose, onSave}: Props) {
  const [form, setForm] = useState<EventRule>(() => rule ? {...rule, allActionIds: [...rule.allActionIds], randomActionIds: [...rule.randomActionIds]} : blank());
  const [dirty, setDirty] = useState(false);
  const [confirmClose, setConfirmClose] = useState(false);
  const sortedActions = useMemo(() => [...actions].sort((left, right) => left.name.localeCompare(right.name, undefined, {numeric: true, sensitivity: 'base'})), [actions]);
  const {catalog, loading: catalogLoading, error: catalogError, refresh: refreshCatalog} = catalogState;
  const update = <K extends keyof EventRule>(key: K, value: EventRule[K]) => {setDirty(true); setForm((old) => ({...old, [key]: value}));};
  const requestClose = () => dirty ? setConfirmClose(true) : onClose();
  const isSaweriaTrigger = form.trigger === 'saweria-donation' || form.trigger === 'saweria-mediashare';
  const availableAudiences = isSaweriaTrigger ? audienceDefinitions.filter(({id}) => id === 'everyone' || id === 'specific-user') : audienceDefinitions;
  const toggleActionAssignment = (target: 'allActionIds' | 'randomActionIds', id: string) => {
    const other = target === 'allActionIds' ? 'randomActionIds' : 'allActionIds';
    setDirty(true);
    setForm((current) => {
      const alreadySelected = current[target].includes(id);
      return {
        ...current,
        [target]: alreadySelected ? current[target].filter((value) => value !== id) : [...current[target], id],
        [other]: alreadySelected ? current[other] : current[other].filter((value) => value !== id),
      };
    });
  };

  const catalogSelect = (label: string, placeholder: string, items: TikTokCatalogItem[], emptyMessage: string) => {
    return <label className="event-condition catalog-condition"><span>{label}</span><div className="catalog-select-row"><CatalogItemSelect ariaLabel={`Select ${label.toLowerCase()}`} value={form.condition} items={items} placeholder={catalogLoading ? 'Loading from TikTok...' : placeholder} disabled={catalogLoading} onChange={(value) => update('condition', value)}/><button type="button" onClick={() => void refreshCatalog()} disabled={catalogLoading}>Refresh</button></div>{catalogError ? <small className="catalog-message error">{catalogError}</small> : !catalogLoading && items.length === 0 ? <small className="catalog-message">{emptyMessage}</small> : <small className="catalog-message">Loaded {items.length} item(s) for @{catalog.username} from room {catalog.roomId || 'generic'} ({catalog.online ? 'LIVE' : 'offline catalog'}).</small>}</label>;
  };

  const condition = () => {
    if (form.trigger === 'likes') return <label className="event-condition"><span>Likes required</span><input type="number" min="1" value={form.condition || '15'} onChange={(e) => update('condition', e.target.value)}/></label>;
    if (form.trigger === 'command') return <div className="condition-stack"><label className="event-condition"><span>Chat command</span><input value={form.condition || '!command'} onChange={(e) => update('condition', e.target.value)}/></label><label className="event-condition"><span>Minimum fan-club level</span><input type="number" min="0" value={form.teamLevel ?? 0} onChange={(e) => update('teamLevel', Number(e.target.value))}/></label></div>;
    if (form.trigger === 'gift-minimum') return <label className="event-condition"><span>Required coin value</span><input type="number" min="1" value={form.condition || '1'} onChange={(e) => update('condition', e.target.value)}/></label>;
    if (form.trigger === 'gift-specific') return catalogSelect('Gift selection', 'Pick a gift...', catalog.gifts, 'The gift list is empty. Confirm the assigned TikTok account in Setup, then refresh the catalog.');
    if (form.trigger === 'subscriber-emote') return catalogSelect('Subscriber emote', 'Pick an emote...', catalog.subscriberEmotes, 'No subscriber emote has arrived in the current LIVE room.');
    if (form.trigger === 'fan-sticker') return catalogSelect('Fan-club sticker', 'Pick a sticker...', catalog.fanStickers, 'No fan-club sticker has arrived in the current LIVE room.');
    if (isSaweriaTrigger) {
      const amount = parseSaweriaCondition(form.condition);
      const setAmount = (mode: SaweriaAmountMode, minimum = amount.minimum, maximum = amount.maximum) => update('condition', mode === 'any' ? 'any' : mode === 'range' ? `range:${minimum}:${maximum}` : `${mode}:${minimum}`);
      return <div className="condition-stack saweria-condition-stack">
        <label className="event-condition"><span>Amount rule</span><select value={amount.mode} onChange={(event) => setAmount(event.target.value as SaweriaAmountMode)}><option value="any">Any amount</option><option value="minimum">Minimum amount</option><option value="exact">Exact amount</option><option value="range">Amount range</option></select></label>
        {amount.mode !== 'any' && <label className="event-condition"><span>{amount.mode === 'range' ? 'Minimum amount (IDR)' : 'Amount (IDR)'}</span><input type="number" min="0" step="1000" value={amount.minimum} onChange={(event) => setAmount(amount.mode, event.target.value, amount.maximum)}/></label>}
        {amount.mode === 'range' && <label className="event-condition"><span>Maximum amount (IDR)</span><input type="number" min="0" step="1000" value={amount.maximum} onChange={(event) => setAmount(amount.mode, amount.minimum, event.target.value)}/></label>}
        <small className="saweria-condition-note">MediaShare rules take priority. A Donation rule is used as the fallback when no matching MediaShare rule exists.</small>
      </div>;
    }
    return null;
  };

  const catalogTrigger = form.trigger === 'gift-specific' || form.trigger === 'subscriber-emote' || form.trigger === 'fan-sticker';
  const saweriaAmount = isSaweriaTrigger ? parseSaweriaCondition(form.condition) : null;
  const invalidSaweriaAmount = Boolean(saweriaAmount && saweriaAmount.mode !== 'any' && (Number(saweriaAmount.minimum) < 0 || !saweriaAmount.minimum || (saweriaAmount.mode === 'range' && (!saweriaAmount.maximum || Number(saweriaAmount.maximum) < Number(saweriaAmount.minimum)))));
  const footer = <><button className="modal-button muted" onClick={requestClose} type="button">Cancel</button><button className="modal-button save" disabled={(catalogTrigger && !form.condition) || invalidSaweriaAmount} onClick={() => onSave(form)} type="button">Save</button></>;

  return (
    <>
      <Modal title={rule ? 'Edit Event' : 'New Event'} onClose={requestClose} footer={footer} className="reference-modal event-reference-modal">
        <div className="reference-form event-form">
          <div className="event-question">
            <div>Eligible viewer group</div>
            <div className="radio-list">{availableAudiences.map((audience) => <label key={audience.id}><input type="radio" name="audience" checked={form.audience === audience.id} onChange={() => update('audience', audience.id)}/><span>{audience.label}</span></label>)}</div>
          </div>
          {form.audience === 'specific-user' && <label className="event-condition indented"><span>{isSaweriaTrigger ? 'Donator name' : 'TikTok username'}</span><input value={form.audienceValue} onChange={(e) => update('audienceValue', e.target.value)} placeholder={isSaweriaTrigger ? 'Enter a donator name' : 'Enter an @username'}/></label>}

          <div className="event-question">
            <div>Incoming activity to match</div>
            <div className="radio-list">{triggerDefinitions.map((trigger) => <label key={trigger.id}><input type="radio" name="trigger" checked={form.trigger === trigger.id} onChange={() => {const nextSaweria = trigger.id === 'saweria-donation' || trigger.id === 'saweria-mediashare'; update('trigger', trigger.id); update('condition', nextSaweria ? 'minimum:10000' : ''); if (nextSaweria && form.audience !== 'everyone' && form.audience !== 'specific-user') update('audience', 'everyone');}}/><span>{trigger.editorLabel}</span></label>)}</div>
          </div>
          {condition()}

          <div className="event-question assignment-question">
            <div>Actions to launch</div>
            <div className="assignment-selects">
              <div className="assignment-group"><span>Run every selected Action</span><div aria-label="Run every selected Action" className="assignment-options" role="group">{sortedActions.map((action) => <label className="assignment-option" key={action.id}><input type="checkbox" checked={form.allActionIds.includes(action.id)} onChange={() => toggleActionAssignment('allActionIds', action.id)}/><span>{action.name}</span></label>)}{!actions.length && <small>Create an Action before assigning one here.</small>}</div></div>
              <div className="assignment-group"><span>Run one selected Action at random</span><div aria-label="Run one selected Action at random" className="assignment-options" role="group">{sortedActions.map((action) => <label className="assignment-option" key={action.id}><input type="checkbox" checked={form.randomActionIds.includes(action.id)} onChange={() => toggleActionAssignment('randomActionIds', action.id)}/><span>{action.name}</span></label>)}{!actions.length && <small>Create an Action before assigning one here.</small>}</div></div>
            </div>
          </div>
          <label className="event-active"><input type="checkbox" checked={form.active} onChange={(e) => update('active', e.target.checked)}/> Event active</label>
        </div>
      </Modal>
      {confirmClose && createPortal(<div className="confirm-backdrop"><div className="confirm-box" role="alertdialog" aria-label="Unsaved changes"><h3>Unsaved changes</h3><p>Discard your changes?</p><div><button onClick={() => setConfirmClose(false)} type="button">No</button><button onClick={onClose} type="button">Yes</button></div></div></div>, document.body)}
    </>
  );
}
