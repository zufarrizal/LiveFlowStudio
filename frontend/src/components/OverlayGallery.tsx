import {useEffect, useMemo, useState, type CSSProperties} from 'react';
import {Clipboard, LoaderCircle, Play, Save, Settings2} from 'lucide-react';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import {ListOverlayWidgetStates, ListOverlayWidgets, SaveOverlayWidget, TestOverlayWidget} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';
import type {OverlayWidgetEntry, OverlayWidgetKind, OverlayWidgetSettings, OverlayWidgetState} from '../types';
import {Modal} from './Modal';

type WidgetSettings = OverlayWidgetSettings;

type WidgetDefinition = {
  kind: OverlayWidgetKind;
  title: string;
  description: string;
  note: string;
};

const widgets: WidgetDefinition[] = [
  {kind: 'gift-feed', title: 'Gift Feed', description: 'Lists the latest gifts received during the current TikTok LIVE session.', note: 'Reduce the Browser Source width to bring the username and gift image closer together.'},
  {kind: 'chat', title: 'Chat', description: 'Displays chat messages from your TikTok LIVE stream.', note: 'A Browser Source width of around 400 pixels works well for a compact chat panel.'},
  {kind: 'top-gifter', title: 'Top Gifter', description: 'Ranks viewers by the number of coins they have spent in the current stream.', note: 'The ranking resets automatically when a new LIVE session starts.'},
  {kind: 'top-liker', title: 'Top Liker', description: 'Ranks viewers by the number of Likes they have sent in the current stream.', note: 'Like totals are accumulated per viewer for the active LIVE session.'},
];

const defaultSettings = (kind: OverlayWidgetKind): WidgetSettings => ({kind, active: true, font: 'Arial', fontSize: 22, textColor: '#ffffff', backgroundColor: 'rgba(15, 18, 24, 0.82)', accentColor: '#e33b6b', maxItems: 8, url: ''});
const defaultSettingsMap = () => Object.fromEntries(widgets.map((widget) => [widget.kind, defaultSettings(widget.kind)])) as Record<OverlayWidgetKind, WidgetSettings>;
const defaultStateMap = () => Object.fromEntries(widgets.map((widget) => [widget.kind, {kind: widget.kind, active: true, entries: []}])) as unknown as Record<OverlayWidgetKind, OverlayWidgetState>;

function widgetURL(goalURL: string, kind: OverlayWidgetKind, settings: WidgetSettings): string {
  if (!goalURL) return '';
  try {
    const parsed = new URL(goalURL);
    const parts = parsed.pathname.split('/').filter(Boolean);
    if (parts.length < 3) return '';
    parsed.pathname = `/${encodeURIComponent(parts[0])}/widget/${kind}`;
    parsed.search = '';
    parsed.hash = '';
    parsed.searchParams.set('font', settings.font);
    parsed.searchParams.set('fontSize', String(settings.fontSize));
    parsed.searchParams.set('textColor', settings.textColor);
    parsed.searchParams.set('background', settings.backgroundColor);
    parsed.searchParams.set('accent', settings.accentColor);
    parsed.searchParams.set('maxItems', String(settings.maxItems));
    return parsed.toString();
  } catch {
    return '';
  }
}

export function OverlayGallery({goalURL, onNotice}: {goalURL: string; onNotice: (message: string) => void}) {
  const [settings, setSettings] = useState(defaultSettingsMap);
  const [savedSettings, setSavedSettings] = useState(defaultSettingsMap);
  const [widgetStates, setWidgetStates] = useState(defaultStateMap);
  const [customizing, setCustomizing] = useState<OverlayWidgetKind | null>(null);
  const [saving, setSaving] = useState('');
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    void Promise.all([ListOverlayWidgets(), ListOverlayWidgetStates()]).then(([loaded, liveStates]) => {
      if (cancelled) return;
      const next = defaultSettingsMap();
      (loaded as WidgetSettings[]).forEach((widget) => {next[widget.kind] = widget;});
      setSettings(next);
      setSavedSettings(next);
      const nextStates = defaultStateMap();
      (liveStates as OverlayWidgetState[]).forEach((state) => {nextStates[state.kind] = {...state, entries: state.entries || []};});
      setWidgetStates(nextStates);
    }).catch((error) => !cancelled && onNotice(error instanceof Error ? error.message : String(error))).finally(() => !cancelled && setLoading(false));
    const cancel = EventsOn('widgets.settings', (incoming: WidgetSettings) => {
      setSettings((current) => ({...current, [incoming.kind]: incoming}));
      setSavedSettings((current) => ({...current, [incoming.kind]: incoming}));
    });
    const cancelUpdates = EventsOn('widgets.updated', (incoming: OverlayWidgetState) => {
      setWidgetStates((current) => ({...current, [incoming.kind]: {...incoming, entries: incoming.entries || []}}));
    });
    return () => {cancelled = true; cancel(); cancelUpdates();};
  }, [onNotice]);

  const saveSettings = async (kind: OverlayWidgetKind, value: WidgetSettings) => {
    setSaving(kind);
    try {
      const saved = await SaveOverlayWidget(new domain.OverlayWidgetSettings(value)) as WidgetSettings;
      setSettings((current) => ({...current, [kind]: saved}));
      setSavedSettings((current) => ({...current, [kind]: saved}));
      setCustomizing(null);
      onNotice(`${widgets.find((widget) => widget.kind === kind)?.title ?? 'Widget'} settings saved to SQLite and Cloudflare.`);
    } catch (error) {
      onNotice(error instanceof Error ? error.message : String(error));
    } finally {
      setSaving('');
    }
  };

  const copyURL = async (widget: WidgetDefinition) => {
    const url = widgetURL(goalURL || settings[widget.kind].url, widget.kind, settings[widget.kind]);
    if (!url) return;
    try {await navigator.clipboard.writeText(url);} catch {/* Clipboard can be unavailable in web preview. */}
    onNotice(`${widget.title} URL copied.`);
  };

  const test = async (widget: WidgetDefinition) => {
    setSaving(`test-${widget.kind}`);
    try {
      await TestOverlayWidget(widget.kind);
      onNotice(`${widget.title} test sent through Cloudflare.`);
    } catch (error) {
      onNotice(error instanceof Error ? error.message : String(error));
    } finally {
      setSaving('');
    }
  };

  return <>
    <section className="overlay-gallery-intro">
      <h1>Overlay Gallery</h1>
      <p>Copy an individual widget URL into an OBS Browser Source or TikTok LIVE Studio Link Source.</p>
      <p>The local cards mirror real LIVE data from memory, while each public widget receives the same transient updates through Cloudflare.</p>
    </section>
    {loading && <div className="goals-loading"><LoaderCircle className="spin" size={18}/> Loading Overlay Gallery...</div>}
    {!loading && !goalURL && !settings.chat.url && <div className="goals-warning">Save an allowed TikTok username on Setup to generate public widget URLs.</div>}
    <div className="overlay-widget-grid">
      {widgets.map((widget) => {
        const current = settings[widget.kind];
        const url = widgetURL(goalURL || current.url, widget.kind, current);
        const dirty = JSON.stringify(current) !== JSON.stringify(savedSettings[widget.kind]);
        return <section className="overlay-widget-card" id={`widget-${widget.kind}`} key={widget.kind}>
          <div className="overlay-widget-copy"><div className="overlay-widget-heading"><h2>{widget.title}</h2><label className="goal-active-toggle"><input type="checkbox" checked={current.active} onChange={(event) => setSettings((old) => ({...old, [widget.kind]: {...old[widget.kind], active: event.target.checked}}))}/><span>{current.active ? 'Active' : 'Non-active'}</span></label><button className="goal-save-button" disabled={!dirty || saving === widget.kind} onClick={() => void saveSettings(widget.kind, current)} type="button">{saving === widget.kind ? <LoaderCircle className="spin" size={15}/> : <Save size={15}/>} Save</button></div><p>{widget.description}</p><small>{widget.note}</small></div>
          <div className="overlay-widget-controls">
            <input aria-label={`${widget.title} URL`} readOnly value={url}/>
            <button disabled={!url} onClick={() => void copyURL(widget)} type="button"><Clipboard size={15}/> Copy URL</button>
            <button disabled={!current.active || !url || saving === `test-${widget.kind}`} onClick={() => void test(widget)} type="button">{saving === `test-${widget.kind}` ? <LoaderCircle className="spin" size={15}/> : <Play size={15}/>} Test</button>
            <button onClick={() => setCustomizing(widget.kind)} type="button"><Settings2 size={15}/> Customize</button>
          </div>
          <RealtimeWidgetPreview kind={widget.kind} settings={current} state={widgetStates[widget.kind]}/>
        </section>;
      })}
    </div>
    {customizing && <WidgetCustomizeModal kind={customizing} settings={settings[customizing]} state={widgetStates[customizing]} saving={saving === customizing} onClose={() => setCustomizing(null)} onSave={(value) => saveSettings(customizing, value)}/>}
  </>;
}

function initials(entry: OverlayWidgetEntry): string {
  return (entry.nickname || entry.username || '?').split(/\s+/).slice(0, 2).map((part) => part[0] || '').join('').toUpperCase();
}

function ProfileAvatar({entry}: {entry: OverlayWidgetEntry}) {
  return <span className="preview-avatar">{initials(entry)}{entry.avatarUrl && <img alt="" src={entry.avatarUrl} onError={(event) => event.currentTarget.remove()}/>}</span>;
}

function emptyWidgetMessage(kind: OverlayWidgetKind): string {
  if (kind === 'chat') return 'Waiting for real chat messages...';
  if (kind === 'gift-feed') return 'Waiting for real gifts...';
  if (kind === 'top-gifter') return 'Waiting for real gifters...';
  return 'Waiting for real likes...';
}

function RealtimeWidgetPreview({kind, settings, state}: {kind: OverlayWidgetKind; settings: WidgetSettings; state: OverlayWidgetState}) {
  const style = {'--gallery-font': settings.font, '--gallery-font-size': `${Math.max(12, settings.fontSize * .55)}px`, '--gallery-text': settings.textColor, '--gallery-background': settings.backgroundColor, '--gallery-accent': settings.accentColor} as CSSProperties;
  const entries = (state?.entries || []).slice(0, settings.maxItems);
  return <div className={`overlay-widget-preview preview-${kind}`} style={style}>
    {!settings.active && <div className="overlay-widget-empty">Widget is non-active.</div>}
    {settings.active && entries.length === 0 && <div className="overlay-widget-empty">{emptyWidgetMessage(kind)}</div>}
    {settings.active && entries.map((entry, index) => <div className="overlay-widget-preview-row" key={`${entry.id}-${index}`}>
      {(kind === 'top-gifter' || kind === 'top-liker') && <b className="preview-rank">{index + 1}</b>}
      <ProfileAvatar entry={entry}/>
      <span className="preview-person"><strong>{entry.nickname || entry.username}</strong><small>@{entry.username}</small></span>
      {kind === 'chat' && <span className="preview-message">{entry.text}</span>}
      {kind === 'gift-feed' && <><span className="preview-message"><strong>{entry.giftName || 'Gift'}</strong><small>x{Math.max(1, entry.giftCount)} · {Math.max(0, entry.giftCoins).toLocaleString()} coins</small></span><span className="preview-gift">🎁{entry.giftImageUrl && <img alt="" src={entry.giftImageUrl} onError={(event) => event.currentTarget.remove()}/>}</span></>}
      {kind === 'top-gifter' && <span className="preview-value">{Math.max(0, entry.value).toLocaleString()}<small>coins</small></span>}
      {kind === 'top-liker' && <span className="preview-value">{Math.max(0, entry.value).toLocaleString()}<small>likes</small></span>}
    </div>)}
  </div>;
}

function WidgetPreview({kind, settings}: {kind: OverlayWidgetKind; settings: WidgetSettings}) {
  const style = {'--gallery-font': settings.font, '--gallery-font-size': `${Math.max(12, settings.fontSize * .55)}px`, '--gallery-text': settings.textColor, '--gallery-background': settings.backgroundColor, '--gallery-accent': settings.accentColor} as CSSProperties;
  const people = useMemo(() => [{name: 'Naya', user: '@naya_live'}, {name: 'Bintang', user: '@bintang88'}, {name: 'Raka', user: '@raka_play'}], []);
  return <div className={`overlay-widget-preview preview-${kind}`} style={style}>
    {people.slice(0, Math.min(3, settings.maxItems)).map((person, index) => <div className="overlay-widget-preview-row" key={person.user}>
      {kind === 'top-gifter' || kind === 'top-liker' ? <b className="preview-rank">{index + 1}</b> : <span className="preview-avatar">{person.name[0]}</span>}
      <span className="preview-person"><strong>{person.name}</strong><small>{person.user}</small></span>
      {kind === 'chat' && <span className="preview-message">{['Stream-nya keren!', 'Halo semuanya 👋', 'Semangat live!'][index]}</span>}
      {kind === 'gift-feed' && <><span className="preview-message"><strong>{['Rose', 'Finger Heart', 'Galaxy'][index]}</strong><small>×{index + 1} · {[1, 5, 1000][index]} coins</small></span><span className="preview-gift">🎁</span></>}
      {kind === 'top-gifter' && <span className="preview-value">{[1200, 850, 430][index].toLocaleString()}<small>coins</small></span>}
      {kind === 'top-liker' && <span className="preview-value">{[4200, 3100, 1800][index].toLocaleString()}<small>likes</small></span>}
    </div>)}
  </div>;
}

function WidgetCustomizeModal({kind, settings, state, saving, onClose, onSave}: {kind: OverlayWidgetKind; settings: WidgetSettings; state: OverlayWidgetState; saving: boolean; onClose: () => void; onSave: (value: WidgetSettings) => Promise<void>}) {
  const [value, setValue] = useState({...settings});
  const definition = widgets.find((widget) => widget.kind === kind)!;
  const patch = <K extends keyof WidgetSettings>(key: K, next: WidgetSettings[K]) => setValue((current) => ({...current, [key]: next}));
  return <Modal className="widget-customize-modal" title={`${definition.title} Overlay Settings`} onClose={onClose} footer={<><button className="modal-button muted" disabled={saving} onClick={onClose} type="button">Cancel</button><button className="modal-button save" disabled={saving} onClick={() => void onSave(value)} type="button">{saving ? 'Saving...' : 'Save settings'}</button></>}>
    <div className="widget-customize-form">
      <label>Font<input value={value.font} onChange={(event) => patch('font', event.target.value)} placeholder="Arial"/></label>
      <label>Font size<input type="number" min="12" max="64" value={value.fontSize} onChange={(event) => patch('fontSize', Math.min(64, Math.max(12, Number(event.target.value))))}/></label>
      <label>Text color<span><input type="color" value={value.textColor} onChange={(event) => patch('textColor', event.target.value)}/><input value={value.textColor} onChange={(event) => patch('textColor', event.target.value)}/></span></label>
      <label>Accent color<span><input type="color" value={value.accentColor} onChange={(event) => patch('accentColor', event.target.value)}/><input value={value.accentColor} onChange={(event) => patch('accentColor', event.target.value)}/></span></label>
      <label>Background<input value={value.backgroundColor} onChange={(event) => patch('backgroundColor', event.target.value)} placeholder="rgba(15, 18, 24, 0.82)"/></label>
      <label>Maximum items<input type="number" min="1" max="20" value={value.maxItems} onChange={(event) => patch('maxItems', Math.min(20, Math.max(1, Number(event.target.value))))}/></label>
    </div>
    <RealtimeWidgetPreview kind={kind} settings={value} state={state}/>
  </Modal>;
}
