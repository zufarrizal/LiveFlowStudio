import {useEffect, useState} from 'react';
import {createPortal} from 'react-dom';
import {GetTikTokEventCatalog, RefreshTikTokEventCatalog} from '../../wailsjs/go/main/App';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import type {ActionItem, AudienceType, EventRule, TikTokCatalogItem, TikTokEventCatalog, TriggerType} from '../types';
import {useTransientMessage} from '../hooks/useTransientMessage';
import {CatalogItemSelect} from './CatalogItemSelect';
import {Modal} from './Modal';

type Props = {rule?: EventRule; actions: ActionItem[]; onClose: () => void; onSave: (rule: EventRule) => void};

const audiences: {id: AudienceType; label: string}[] = [
  {id: 'everyone', label: 'Everyone'}, {id: 'follower', label: 'Any Follower'},
  {id: 'subscriber', label: 'Any Subscriber'}, {id: 'moderator', label: 'Any Moderator'},
  {id: 'top-gifter', label: 'Top Gifter'}, {id: 'specific-user', label: 'A specific User'},
];

const triggers: {id: TriggerType; label: string}[] = [
  {id: 'join', label: 'Join'}, {id: 'first-activity', label: 'First user activity'},
  {id: 'share', label: 'Share'}, {id: 'follow', label: 'Follow'}, {id: 'subscribe', label: 'Subscribe'},
  {id: 'likes', label: 'Sending likes (taps)'}, {id: 'chat', label: 'Chat (any comment)'},
  {id: 'command', label: 'Commenting a command'}, {id: 'gift-minimum', label: 'Sending a gift with min. coins value'},
  {id: 'gift-specific', label: 'Sending a specific gift'}, {id: 'subscriber-emote', label: 'Sending a subscriber emote'},
  {id: 'fan-sticker', label: 'Sending a fan club sticker'},
];

const blank = (): EventRule => ({
  id: `event-${crypto.randomUUID()}`, active: true, audience: 'everyone', audienceValue: '',
  trigger: 'join', condition: '', allActionIds: [], randomActionIds: [], teamLevel: 0, pointsLevel: 0,
});
const emptyCatalog = (): TikTokEventCatalog => ({username: '', roomId: '', online: false, gifts: [], subscriberEmotes: [], fanStickers: []});
const hasWailsRuntime = () => Boolean((window as typeof window & {go?: unknown}).go);
const normaliseCatalog = (catalog?: Partial<TikTokEventCatalog>): TikTokEventCatalog => ({
  username: catalog?.username || '', roomId: catalog?.roomId || '', online: Boolean(catalog?.online),
  gifts: catalog?.gifts || [], subscriberEmotes: catalog?.subscriberEmotes || [],
  fanStickers: catalog?.fanStickers || [], updatedAt: catalog?.updatedAt,
});

export function EventEditorModal({rule, actions, onClose, onSave}: Props) {
  const [form, setForm] = useState<EventRule>(() => rule ? {...rule, allActionIds: [...rule.allActionIds], randomActionIds: [...rule.randomActionIds]} : blank());
  const [dirty, setDirty] = useState(false);
  const [confirmClose, setConfirmClose] = useState(false);
  const [catalog, setCatalog] = useState<TikTokEventCatalog>(emptyCatalog);
  const [catalogLoading, setCatalogLoading] = useState(hasWailsRuntime());
  const [catalogError, setCatalogError] = useTransientMessage();
  const update = <K extends keyof EventRule>(key: K, value: EventRule[K]) => {setDirty(true); setForm((old) => ({...old, [key]: value}));};
  const requestClose = () => dirty ? setConfirmClose(true) : onClose();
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

  const loadCatalog = async (refresh = false) => {
    if (!hasWailsRuntime()) {
      setCatalogError('Open the desktop app and connect a TikTok LIVE account to load this list.');
      setCatalogLoading(false);
      return;
    }
    setCatalogLoading(true);
    setCatalogError('');
    try {
      setCatalog(normaliseCatalog(await (refresh ? RefreshTikTokEventCatalog() : GetTikTokEventCatalog())));
    } catch (error) {
      setCatalogError(error instanceof Error ? error.message : String(error));
    } finally {
      setCatalogLoading(false);
    }
  };

  useEffect(() => {
    void loadCatalog(false);
    if (!hasWailsRuntime()) return;
    return EventsOn('tiktok.catalog', (loaded: TikTokEventCatalog) => {
      setCatalog(normaliseCatalog(loaded));
      setCatalogLoading(false);
      setCatalogError('');
    });
  }, []);

  const catalogSelect = (label: string, placeholder: string, items: TikTokCatalogItem[], emptyMessage: string) => {
    return <label className="event-condition catalog-condition"><span>{label}</span><div className="catalog-select-row"><CatalogItemSelect ariaLabel={`Select ${label.toLowerCase()}`} value={form.condition} items={items} placeholder={catalogLoading ? 'Loading from TikTok...' : placeholder} disabled={catalogLoading} onChange={(value) => update('condition', value)}/><button type="button" onClick={() => void loadCatalog(true)} disabled={catalogLoading}>Refresh</button></div>{catalogError ? <small className="catalog-message error">{catalogError}</small> : !catalogLoading && items.length === 0 ? <small className="catalog-message">{emptyMessage}</small> : <small className="catalog-message">Loaded {items.length} item(s) for @{catalog.username} from room {catalog.roomId || 'generic'} ({catalog.online ? 'LIVE' : 'offline catalog'}).</small>}</label>;
  };

  const condition = () => {
    if (form.trigger === 'likes') return <label className="event-condition"><span>Number of likes</span><input type="number" min="1" value={form.condition || '15'} onChange={(e) => update('condition', e.target.value)}/></label>;
    if (form.trigger === 'command') return <div className="condition-stack"><label className="event-condition"><span>Command</span><input value={form.condition || '!command'} onChange={(e) => update('condition', e.target.value)}/></label><label className="event-condition"><span>Required TikTok team member level</span><input type="number" min="0" value={form.teamLevel ?? 0} onChange={(e) => update('teamLevel', Number(e.target.value))}/></label><label className="event-condition"><span>Required points system level</span><input type="number" min="0" value={form.pointsLevel ?? 0} onChange={(e) => update('pointsLevel', Number(e.target.value))}/></label></div>;
    if (form.trigger === 'gift-minimum') return <label className="event-condition"><span>Minimum coins value</span><input type="number" min="1" value={form.condition || '1'} onChange={(e) => update('condition', e.target.value)}/></label>;
    if (form.trigger === 'gift-specific') return catalogSelect('Gift', 'Select gift...', catalog.gifts, 'No gift catalog is available. Enter and save a valid username on Setup, then refresh.');
    if (form.trigger === 'subscriber-emote') return catalogSelect('Subscriber emote', 'Select subscriber emote...', catalog.subscriberEmotes, 'No subscriber emote has been observed in this LIVE session yet.');
    if (form.trigger === 'fan-sticker') return catalogSelect('Fan club sticker', 'Select fan club sticker...', catalog.fanStickers, 'No fan club sticker has been observed in this LIVE session yet.');
    return null;
  };

  const catalogTrigger = form.trigger === 'gift-specific' || form.trigger === 'subscriber-emote' || form.trigger === 'fan-sticker';
  const footer = <><button className="modal-button muted" onClick={requestClose} type="button">Cancel</button><button className="modal-button save" disabled={catalogTrigger && !form.condition} onClick={() => onSave(form)} type="button">Save</button></>;

  return (
    <>
      <Modal title={rule ? 'Edit Event' : 'New Event'} onClose={requestClose} footer={footer} className="reference-modal event-reference-modal">
        <div className="reference-form event-form">
          <div className="event-question">
            <div>Who is able to trigger the event?</div>
            <div className="radio-list">{audiences.map((audience) => <label key={audience.id}><input type="radio" name="audience" checked={form.audience === audience.id} onChange={() => update('audience', audience.id)}/><span>{audience.label}</span></label>)}</div>
          </div>
          {form.audience === 'specific-user' && <label className="event-condition indented"><span>Username</span><input value={form.audienceValue} onChange={(e) => update('audienceValue', e.target.value)} placeholder="Enter Username"/></label>}

          <div className="event-question">
            <div>By what will the event be triggered?</div>
            <div className="radio-list">{triggers.map((trigger) => <label key={trigger.id}><input type="radio" name="trigger" checked={form.trigger === trigger.id} onChange={() => {update('trigger', trigger.id); update('condition', '');}}/><span>{trigger.label}</span></label>)}</div>
          </div>
          {condition()}

          <div className="event-question assignment-question">
            <div>Which action(s) should be executed?</div>
            <div className="assignment-selects">
              <div className="assignment-group"><span>Trigger all of these actions</span><div aria-label="Trigger all of these actions" className="assignment-options" role="group">{actions.map((action) => <label className="assignment-option" key={action.id}><input type="checkbox" checked={form.allActionIds.includes(action.id)} onChange={() => toggleActionAssignment('allActionIds', action.id)}/><span>{action.name}</span></label>)}{!actions.length && <small>No Actions defined</small>}</div></div>
              <div className="assignment-group"><span>Trigger one of these actions (random)</span><div aria-label="Trigger one of these actions randomly" className="assignment-options" role="group">{actions.map((action) => <label className="assignment-option" key={action.id}><input type="checkbox" checked={form.randomActionIds.includes(action.id)} onChange={() => toggleActionAssignment('randomActionIds', action.id)}/><span>{action.name}</span></label>)}{!actions.length && <small>No Actions defined</small>}</div></div>
            </div>
          </div>
          <label className="event-active"><input type="checkbox" checked={form.active} onChange={(e) => update('active', e.target.checked)}/> Event active</label>
        </div>
      </Modal>
      {confirmClose && createPortal(<div className="confirm-backdrop"><div className="confirm-box" role="alertdialog" aria-label="Unsaved changes"><h3>Unsaved changes</h3><p>Discard your changes?</p><div><button onClick={() => setConfirmClose(false)} type="button">No</button><button onClick={onClose} type="button">Yes</button></div></div></div>, document.body)}
    </>
  );
}
