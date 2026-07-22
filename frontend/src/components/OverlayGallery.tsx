import {useEffect, useState, type CSSProperties} from 'react';
import {LoaderCircle} from 'lucide-react';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import {ListOverlayWidgetStates, ListOverlayWidgets, SaveOverlayWidget, TestOverlayWidget} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';
import {useAsyncAction} from '../hooks/useAsyncAction';
import {copyToClipboard} from '../lib/clipboard';
import type {OverlayWidgetEntry, OverlayWidgetKind, OverlayWidgetSettings, OverlayWidgetState} from '../types';
import {Modal} from './Modal';
import {OverlayCardHeading, OverlayColorField, OverlayModalFooter, OverlayURLControls} from './OverlayControls';

type WidgetSettings = OverlayWidgetSettings;

type WidgetDefinition = {
  kind: OverlayWidgetKind;
  title: string;
  description: string;
  note: string;
};

const widgets: WidgetDefinition[] = [
  {kind: 'gift-feed', title: 'Gift Feed', description: 'Keeps recent gifts on screen with the sender, item, quantity, and coin value.', note: 'A narrow Browser Source produces a tighter sender-and-gift layout.'},
  {kind: 'chat', title: 'Chat', description: 'Streams recent viewer comments into a clean browser-source panel.', note: 'Start near 400 pixels wide, then resize the source to match your scene.'},
  {kind: 'top-gifter', title: 'Top Gifter', description: 'Builds a room leaderboard from the coins contributed by each viewer.', note: 'A fresh LIVE room begins with a fresh ranking.'},
  {kind: 'top-liker', title: 'Top Liker', description: 'Highlights the viewers contributing the most Likes in the active room.', note: 'Each viewer’s Like activity is combined for the current room only.'},
];

const defaultSettings = (kind: OverlayWidgetKind): WidgetSettings => ({kind, active: true, textColor: '#ffffff', backgroundColor: 'rgba(15, 18, 24, 0.82)', accentColor: '#e33b6b', maxItems: 8, url: ''});
const defaultSettingsMap = () => Object.fromEntries(widgets.map((widget) => [widget.kind, defaultSettings(widget.kind)])) as Record<OverlayWidgetKind, WidgetSettings>;
const defaultStateMap = () => Object.fromEntries(widgets.map((widget) => [widget.kind, {kind: widget.kind, active: true, entries: []}])) as unknown as Record<OverlayWidgetKind, OverlayWidgetState>;

function widgetURL(goalURL: string, kind: OverlayWidgetKind): string {
  if (!goalURL) return '';
  try {
    const parsed = new URL(goalURL);
    const parts = parsed.pathname.split('/').filter(Boolean);
    if (parts.length < 3) return '';
    parsed.pathname = `/${encodeURIComponent(parts[0])}/widget/${kind}`;
    parsed.search = '';
    parsed.hash = '';
    return parsed.toString();
  } catch {
    return '';
  }
}

export function OverlayGallery({goalURL, onNotify}: {goalURL: string; onNotify: (title: string, detail: string) => void}) {
  const [settings, setSettings] = useState(defaultSettingsMap);
  const [savedSettings, setSavedSettings] = useState(defaultSettingsMap);
  const [widgetStates, setWidgetStates] = useState(defaultStateMap);
  const [customizing, setCustomizing] = useState<OverlayWidgetKind | null>(null);
  const {busy: saving, run: runSaving} = useAsyncAction<string>('');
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
    }).catch((error) => !cancelled && onNotify('Overlay Gallery could not be loaded', error instanceof Error ? error.message : String(error))).finally(() => !cancelled && setLoading(false));
    const cancel = EventsOn('widgets.settings', (incoming: WidgetSettings) => {
      setSettings((current) => ({...current, [incoming.kind]: incoming}));
      setSavedSettings((current) => ({...current, [incoming.kind]: incoming}));
    });
    const cancelUpdates = EventsOn('widgets.updated', (incoming: OverlayWidgetState) => {
      setWidgetStates((current) => ({...current, [incoming.kind]: {...incoming, entries: incoming.entries || []}}));
    });
    return () => {cancelled = true; cancel(); cancelUpdates();};
  }, [onNotify]);

  const saveSettings = async (kind: OverlayWidgetKind, value: WidgetSettings) => {
    await runSaving(kind, async () => {
      try {
        const saved = await SaveOverlayWidget(new domain.OverlayWidgetSettings(value)) as WidgetSettings;
        setSettings((current) => ({...current, [kind]: saved}));
        setSavedSettings((current) => ({...current, [kind]: saved}));
        setCustomizing(null);
        onNotify('Overlay widget saved', `${widgets.find((widget) => widget.kind === kind)?.title ?? 'Widget'} settings were saved to SQLite and Cloudflare.`);
      } catch (error) {
        onNotify('Overlay widget was not saved', error instanceof Error ? error.message : String(error));
      }
    });
  };

  const copyURL = async (widget: WidgetDefinition) => {
    const url = widgetURL(goalURL || settings[widget.kind].url, widget.kind);
    if (!url) return;
    await copyToClipboard(url);
    onNotify('Overlay URL copied', widget.title);
  };

  const test = async (widget: WidgetDefinition) => {
    await runSaving(`test-${widget.kind}`, async () => {
      try {
        await TestOverlayWidget(widget.kind);
        onNotify('Overlay test sent', `${widget.title} test was sent through Cloudflare.`);
      } catch (error) {
        onNotify('Overlay test failed', error instanceof Error ? error.message : String(error));
      }
    });
  };

  return <>
    <section className="overlay-gallery-intro">
      <h1>Overlay Gallery</h1>
      <p>Give each stream element its own permanent LiveFlow URL, ready for an OBS Browser Source or TikTok LIVE Studio Link Source.</p>
      <p>The preview and public widget share the same short-lived room snapshot; neither one stores a history of viewer activity.</p>
    </section>
    {loading && <div className="goals-loading"><LoaderCircle className="spin" size={18}/> Loading Overlay Gallery...</div>}
    {!loading && !goalURL && !settings.chat.url && <div className="goals-warning">An authorized TikTok assignment is required before LiveFlow Studio can create Widget URLs.</div>}
    <div className="overlay-widget-grid">
      {widgets.map((widget) => {
        const current = settings[widget.kind];
        const url = widgetURL(goalURL || current.url, widget.kind);
        const dirty = JSON.stringify(current) !== JSON.stringify(savedSettings[widget.kind]);
        return <section className="overlay-widget-card" id={`widget-${widget.kind}`} key={widget.kind}>
          <div className="overlay-widget-copy"><OverlayCardHeading title={widget.title} active={current.active} saving={saving === widget.kind} saveDisabled={!dirty} onActiveChange={(active) => setSettings((old) => ({...old, [widget.kind]: {...old[widget.kind], active}}))} onSave={() => void saveSettings(widget.kind, current)}/><p>{widget.description}</p><small>{widget.note}</small></div>
          <OverlayURLControls className="overlay-widget-controls" url={url} active={current.active} testing={saving === `test-${widget.kind}`} showTestingSpinner inputLabel={`${widget.title} URL`} onCopy={() => void copyURL(widget)} onTest={() => void test(widget)} onCustomize={() => setCustomizing(widget.kind)}/>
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
  if (kind === 'chat') return 'New room comments will appear here.';
  if (kind === 'gift-feed') return 'The next received gift will start this feed.';
  if (kind === 'top-gifter') return 'The ranking begins when a viewer sends a gift.';
  return 'The ranking begins when viewer Likes arrive.';
}

function RealtimeWidgetPreview({kind, settings, state}: {kind: OverlayWidgetKind; settings: WidgetSettings; state: OverlayWidgetState}) {
  const style = {'--gallery-text': settings.textColor, '--gallery-background': settings.backgroundColor, '--gallery-accent': settings.accentColor} as CSSProperties;
  const entries = (state?.entries || []).slice(0, settings.maxItems);
  return <div className={`overlay-widget-preview preview-${kind}`} style={style}>
    {!settings.active && <div className="overlay-widget-empty">This widget is currently turned off.</div>}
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

function WidgetCustomizeModal({kind, settings, state, saving, onClose, onSave}: {kind: OverlayWidgetKind; settings: WidgetSettings; state: OverlayWidgetState; saving: boolean; onClose: () => void; onSave: (value: WidgetSettings) => Promise<void>}) {
  const [value, setValue] = useState({...settings});
  const definition = widgets.find((widget) => widget.kind === kind)!;
  const patch = <K extends keyof WidgetSettings>(key: K, next: WidgetSettings[K]) => setValue((current) => ({...current, [key]: next}));
  const dirty = JSON.stringify(value) !== JSON.stringify(settings);
  return <Modal className="widget-customize-modal" title={`${definition.title} Display Design`} onClose={onClose} footer={<OverlayModalFooter dirty={dirty} saving={saving} saveLabel="Save settings" onCancel={onClose} onSave={() => void onSave(value)}/>}>
    <div className="widget-customize-form">
      <OverlayColorField label="Text color" value={value.textColor} onChange={(next) => patch('textColor', next)}/>
      <OverlayColorField label="Accent color" value={value.accentColor} onChange={(next) => patch('accentColor', next)}/>
      <label>Background<input value={value.backgroundColor} onChange={(event) => patch('backgroundColor', event.target.value)} placeholder="rgba(15, 18, 24, 0.82)"/></label>
      <label>Maximum items<input type="number" min="1" max="20" value={value.maxItems} onChange={(event) => patch('maxItems', Math.min(20, Math.max(1, Number(event.target.value))))}/></label>
    </div>
    <RealtimeWidgetPreview kind={kind} settings={value} state={state}/>
  </Modal>;
}
