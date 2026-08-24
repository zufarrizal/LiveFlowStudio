import {useEffect, useMemo, useState} from 'react';
import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {faFaceSmile, faGift} from '@fortawesome/free-solid-svg-icons';
import type {IconDefinition} from '@fortawesome/fontawesome-svg-core';
import {ChevronLeft, ChevronRight, Download, LoaderCircle, Save, Search, X} from 'lucide-react';
import {GetEventListBoxSettings, ResolveEventListBoxImages, SaveEventListBoxPNG, SaveEventListBoxSettings} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';
import {triggerIcons, triggerLabels} from '../domain/eventDefinitions';
import {formatSaweriaAmount, formatSaweriaVisualAmount, isSaweriaTrigger, parseSaweriaRule, saweriaSourceLabel} from '../domain/saweriaRule';
import {createEventListBoxPNG, type EventListBoxExportItem} from '../lib/eventListBoxExport';
import {hasWailsRuntime} from '../lib/wailsRuntime';
import {publicErrorMessage} from '../lib/publicErrors';
import type {ActionItem, EventListBoxSettings, EventRule, TikTokCatalogItem, TikTokEventCatalog} from '../types';

type Props = {
  presetId: string;
  events: EventRule[];
  actions: ActionItem[];
  catalog: TikTokEventCatalog;
  loading: boolean;
  notify: (title: string, detail: string) => void;
};

type DisplayItem = EventListBoxExportItem & {
  event: EventRule;
  subtitle: string;
  coinValue: number;
  catalogItem?: TikTokCatalogItem;
};

const defaultSettings = (presetId: string): EventListBoxSettings => ({
  presetId,
  hiddenEventIds: [],
  itemsPerRow: 5,
  darkBackground: false,
  hideBoxes: false,
  hideText: false,
});

const normalizedSettings = (settings: EventListBoxSettings) => JSON.stringify({
  hiddenEventIds: [...settings.hiddenEventIds].sort(),
  itemsPerRow: settings.itemsPerRow,
  darkBackground: settings.darkBackground,
  hideBoxes: settings.hideBoxes,
  hideText: settings.hideText,
});

const fallbackIcon = (event: EventRule): IconDefinition => {
  if (event.trigger === 'gift-specific' || event.trigger === 'gift-minimum') return faGift;
  if (event.trigger === 'subscriber-emote' || event.trigger === 'fan-sticker') return faFaceSmile;
  return triggerIcons[event.trigger] || faGift;
};

const catalogItemForEvent = (event: EventRule, catalog: TikTokEventCatalog) => {
  const source = event.trigger === 'gift-specific' ? catalog.gifts
    : event.trigger === 'subscriber-emote' ? catalog.subscriberEmotes
      : event.trigger === 'fan-sticker' ? catalog.fanStickers : [];
  const condition = event.condition.trim().toLocaleLowerCase();
  return source.find((item) => item.id === event.condition || item.name.trim().toLocaleLowerCase() === condition);
};

const eventSubtitle = (event: EventRule, catalogItem?: TikTokCatalogItem) => {
  if (isSaweriaTrigger(event.trigger)) {
    const rule = parseSaweriaRule(event.trigger, event.condition);
    return `${saweriaSourceLabel(rule.sources)} · ${formatSaweriaAmount(rule.mode, rule.minimum, rule.maximum)}${event.active ? '' : ' · Disabled'}`;
  }
  const condition = catalogItem?.name || event.condition;
  return `${triggerLabels[event.trigger]}${condition ? ` · ${condition}` : ''}${event.active ? '' : ' · Disabled'}`;
};

const eventCoinValue = (event: EventRule, catalogItem?: TikTokCatalogItem) => {
  if (event.trigger === 'gift-specific') return catalogItem?.coins ?? Number.MAX_SAFE_INTEGER;
  if (event.trigger === 'gift-minimum') {
    const minimumCoins = Number.parseInt(event.condition, 10);
    return Number.isFinite(minimumCoins) ? Math.max(0, minimumCoins) : Number.MAX_SAFE_INTEGER;
  }
  if (isSaweriaTrigger(event.trigger)) {
    const minimum = Number.parseInt(parseSaweriaRule(event.trigger, event.condition).minimum, 10);
    return Number.isFinite(minimum) ? Math.max(0, minimum) : Number.MAX_SAFE_INTEGER;
  }
  return 0;
};

const likeThresholdLabel = (event: EventRule) => {
  if (event.trigger !== 'likes') return undefined;
  const threshold = Number.parseInt(event.condition, 10);
  return Number.isFinite(threshold) && threshold > 0 ? String(threshold) : event.condition.trim();
};

const prepareExportItems = async (items: EventListBoxExportItem[]) => {
  if (!hasWailsRuntime()) return items;
  const imageURLs = [...new Set(items.flatMap((item) => item.imageUrl ? [item.imageUrl] : []))];
  const embeddedImages = imageURLs.length ? await ResolveEventListBoxImages(imageURLs) : {};
  return items.map((item) => ({...item, imageUrl: item.imageUrl ? embeddedImages[item.imageUrl] : undefined}));
};

export function EventListBox({presetId, events, actions, catalog, loading, notify}: Props) {
  const [settings, setSettings] = useState<EventListBoxSettings>(() => defaultSettings(presetId));
  const [savedSettings, setSavedSettings] = useState<EventListBoxSettings>(() => defaultSettings(presetId));
  const [loadingSettings, setLoadingSettings] = useState(false);
  const [saving, setSaving] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [previewDataURL, setPreviewDataURL] = useState('');
  const [previewError, setPreviewError] = useState('');
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(0);
  const actionNames = useMemo(() => new Map(actions.map((action) => [action.id, action.name])), [actions]);
  const items = useMemo<DisplayItem[]>(() => events.map((event) => {
    const names = [...event.allActionIds, ...event.randomActionIds]
      .map((id) => actionNames.get(id))
      .filter((name): name is string => Boolean(name));
    const title = names.length ? names.join(' + ') : triggerLabels[event.trigger];
    const catalogItem = catalogItemForEvent(event, catalog);
    const saweriaRule = isSaweriaTrigger(event.trigger) ? parseSaweriaRule(event.trigger, event.condition) : undefined;
    return {
      id: event.id,
      event,
      title,
      subtitle: eventSubtitle(event, catalogItem),
      coinValue: eventCoinValue(event, catalogItem),
      catalogItem,
      imageUrl: catalogItem?.imageUrl,
      icon: fallbackIcon(event),
      iconColor: event.trigger === 'likes' ? '#ef3340' : undefined,
      iconText: likeThresholdLabel(event),
      visualText: saweriaRule ? {prefix: 'Rp', value: formatSaweriaVisualAmount(saweriaRule.mode, saweriaRule.minimum, saweriaRule.maximum)} : undefined,
    };
  }).sort((left, right) => left.coinValue - right.coinValue
    || left.title.localeCompare(right.title, undefined, {numeric: true, sensitivity: 'base'})), [events, actionNames, catalog]);

  useEffect(() => {
    let cancelled = false;
    const defaults = defaultSettings(presetId);
    setSearch('');
    setPage(0);
    if (!presetId || !hasWailsRuntime()) {
      setSettings(defaults);
      setSavedSettings(defaults);
      return;
    }
    setLoadingSettings(true);
    void GetEventListBoxSettings().then((stored) => {
      if (cancelled) return;
      const loaded: EventListBoxSettings = {
        presetId: stored.presetId,
        hiddenEventIds: stored.hiddenEventIds || [],
        itemsPerRow: stored.itemsPerRow || 5,
        darkBackground: Boolean(stored.darkBackground),
        hideBoxes: Boolean(stored.hideBoxes),
        hideText: Boolean(stored.hideText),
        updatedAt: stored.updatedAt,
      };
      setSettings(loaded);
      setSavedSettings(loaded);
    }).catch((error) => {
      if (!cancelled) notify('Event List Box could not be loaded', publicErrorMessage(error));
    }).finally(() => {
      if (!cancelled) setLoadingSettings(false);
    });
    return () => {cancelled = true;};
  }, [presetId, notify]);

  const hidden = useMemo(() => new Set(settings.hiddenEventIds), [settings.hiddenEventIds]);
  const visibleItems = useMemo(() => items.filter((item) => !hidden.has(item.id)), [items, hidden]);
  const filteredItems = useMemo(() => {
    const query = search.trim().toLocaleLowerCase();
    if (!query) return items;
    return items.filter((item) => `${item.title} ${item.subtitle}`.toLocaleLowerCase().includes(query));
  }, [items, search]);
  const pageSize = settings.itemsPerRow * 4;
  const pageCount = Math.max(1, Math.ceil(visibleItems.length / pageSize));
  const safePage = Math.min(page, pageCount - 1);
  const pageItems = useMemo(() => visibleItems.slice(safePage * pageSize, (safePage + 1) * pageSize), [visibleItems, safePage, pageSize]);
  const dirty = normalizedSettings(settings) !== normalizedSettings(savedSettings);

  useEffect(() => {
    if (page > pageCount - 1) setPage(Math.max(0, pageCount - 1));
  }, [page, pageCount]);

  useEffect(() => {
    let cancelled = false;
    setPreviewDataURL('');
    setPreviewError('');
    if (!pageItems.length) {
      setPreviewing(false);
      return () => { cancelled = true; };
    }
    setPreviewing(true);
    const timer = window.setTimeout(() => {
      void prepareExportItems(pageItems)
        .then((exportItems) => createEventListBoxPNG({
          items: exportItems,
          columns: settings.itemsPerRow,
          darkBackground: settings.darkBackground,
          hideBoxes: settings.hideBoxes,
          hideText: settings.hideText,
        }))
        .then((dataURL) => {
          if (!cancelled) setPreviewDataURL(dataURL);
        })
        .catch((error) => {
          if (!cancelled) setPreviewError(publicErrorMessage(error, 'The Event List Box preview could not be generated.'));
        })
        .finally(() => {
          if (!cancelled) setPreviewing(false);
        });
    }, 80);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [pageItems, settings.itemsPerRow, settings.darkBackground, settings.hideBoxes, settings.hideText]);

  const setVisible = (id: string, visible: boolean) => {
    setSettings((current) => ({
      ...current,
      hiddenEventIds: visible
        ? current.hiddenEventIds.filter((eventId) => eventId !== id)
        : current.hiddenEventIds.includes(id) ? current.hiddenEventIds : [...current.hiddenEventIds, id],
    }));
  };

  const setAllVisible = (visible: boolean) => {
    setSettings((current) => ({...current, hiddenEventIds: visible ? [] : items.map((item) => item.id)}));
    setPage(0);
  };

  const save = async () => {
    if (!dirty || saving) return;
    setSaving(true);
    try {
      if (!hasWailsRuntime()) {
        setSavedSettings(settings);
        notify('Event List Box settings saved', 'Browser preview keeps these settings until the page is refreshed.');
        return;
      }
      const stored = await SaveEventListBoxSettings(new domain.EventListBoxSettings(settings));
      const next: EventListBoxSettings = {
        presetId: stored.presetId,
        hiddenEventIds: stored.hiddenEventIds || [],
        itemsPerRow: stored.itemsPerRow,
        darkBackground: stored.darkBackground,
        hideBoxes: stored.hideBoxes,
        hideText: stored.hideText,
        updatedAt: stored.updatedAt,
      };
      setSettings(next);
      setSavedSettings(next);
      notify('Event List Box settings saved', 'Visibility and layout were saved locally for this preset.');
    } catch (error) {
      notify('Event List Box settings were not saved', error instanceof Error ? error.message : String(error));
    } finally {
      setSaving(false);
    }
  };

  const download = async () => {
    if (!previewDataURL || previewing || exporting) return;
    setExporting(true);
    try {
      if (hasWailsRuntime()) {
        const path = await SaveEventListBoxPNG(previewDataURL);
        if (path) notify('Event List Box downloaded', path);
      } else {
        const link = document.createElement('a');
        link.href = previewDataURL;
        link.download = `liveflow-event-list-box-page-${String(safePage + 1).padStart(2, '0')}.png`;
        link.click();
        notify('Event List Box downloaded', `Page ${safePage + 1} was exported as a 1920 × 1080 PNG.`);
      }
    } catch (error) {
      notify('Event List Box could not be downloaded', error instanceof Error ? error.message : String(error));
    } finally {
      setExporting(false);
    }
  };

  return <section className="reference-section event-list-box-section">
    <div className="reference-section-title event-list-box-heading">
      <div><h2>Event List Box</h2><p>Create a clean 1920 × 1080 reference image from the Event rules in the active preset.</p></div>
      <button className="save-settings-button" disabled={!dirty || saving || loading || loadingSettings || !presetId} onClick={() => void save()} type="button">{saving ? <LoaderCircle className="spin" size={16}/> : <Save size={16}/>}Save settings</button>
    </div>
    <div className="event-list-box-layout">
      <div className="event-list-box-selector">
        <div className="event-list-box-selector-title"><div><strong>Visible Events</strong><span>Choose what appears in the image.</span></div><b>{visibleItems.length} / {items.length}</b></div>
        <label className="event-list-box-search"><Search size={16}/><input aria-label="Search Event List Box items" placeholder="Search Events or Actions..." value={search} onChange={(event) => setSearch(event.target.value)}/>{search && <button aria-label="Clear Event List Box search" onClick={() => setSearch('')} type="button"><X size={14}/></button>}</label>
        <div className="event-list-box-selection-actions"><button onClick={() => setAllVisible(true)} type="button">Show all</button><button onClick={() => setAllVisible(false)} type="button">Hide all</button></div>
        <div className="event-list-box-choices">
          {filteredItems.map((item) => <label className={`event-list-box-choice${hidden.has(item.id) ? ' hidden' : ''}`} key={item.id}>
            <span className="event-list-box-choice-visual">{item.catalogItem?.imageUrl ? <img alt="" src={item.catalogItem.imageUrl}/> : item.visualText ? <span className="event-list-box-choice-amount"><small>{item.visualText.prefix}</small><strong>{item.visualText.value}</strong></span> : <FontAwesomeIcon fixedWidth icon={item.icon} style={item.iconColor ? {color: item.iconColor} : undefined}/>}</span>
            <span className="event-list-box-choice-copy"><strong>{item.title}</strong><small>{item.subtitle}</small></span>
            <input checked={!hidden.has(item.id)} onChange={(event) => setVisible(item.id, event.target.checked)} type="checkbox"/>
            <span className="event-list-box-switch"/>
          </label>)}
          {!filteredItems.length && <div className="event-list-box-empty">{items.length ? 'No Events match this search.' : 'Create an Event rule above to start the list.'}</div>}
        </div>
      </div>
      <div className="event-list-box-preview-panel">
        <div className="event-list-box-toolbar">
          <div><strong>PNG Preview</strong><span>Four rows per page · saved only on this computer</span></div>
          <label><span>Columns</span><select value={settings.itemsPerRow} onChange={(event) => {setSettings((current) => ({...current, itemsPerRow: Number(event.target.value)})); setPage(0);}}>{[4, 5, 6, 7, 8].map((value) => <option key={value} value={value}>{value}</option>)}</select></label>
          <label className="event-list-box-option"><input checked={settings.darkBackground} onChange={(event) => setSettings((current) => ({...current, darkBackground: event.target.checked}))} type="checkbox"/>Dark background</label>
          <label className="event-list-box-option"><input checked={settings.hideBoxes} onChange={(event) => setSettings((current) => ({...current, hideBoxes: event.target.checked}))} type="checkbox"/>Hide boxes</label>
          <label className="event-list-box-option"><input checked={settings.hideText} onChange={(event) => setSettings((current) => ({...current, hideText: event.target.checked}))} type="checkbox"/>Hide text</label>
          <button className="event-list-box-download" disabled={!previewDataURL || previewing || exporting || loadingSettings} onClick={() => void download()} type="button">{exporting || previewing ? <LoaderCircle className="spin" size={16}/> : <Download size={16}/>}Download PNG</button>
        </div>
        <div className="event-list-box-stage-frame"><div className={`event-list-box-stage${settings.darkBackground ? ' dark' : ''}`}>
          {previewDataURL && (
            <img alt={`Event List Box page ${safePage + 1} export preview`} className="event-list-box-preview-image" src={previewDataURL}/>
          )}
          {previewing && <div className="event-list-box-preview-status"><LoaderCircle className="spin" size={22}/><span>Rendering final PNG...</span></div>}
          {previewError && !previewing && <div className="event-list-box-preview-status error"><strong>Preview could not be rendered</strong><span>{previewError}</span></div>}
          {!pageItems.length && <div className="event-list-box-stage-empty"><strong>No visible Events</strong><span>Enable an Event from the list to include it.</span></div>}
        </div></div>
        <div className="event-list-box-pagination"><button disabled={safePage === 0} onClick={() => setPage((current) => Math.max(0, current - 1))} type="button"><ChevronLeft size={15}/>Previous</button><span><strong>Page {safePage + 1} / {pageCount}</strong><small>{pageItems.length ? `Events ${safePage * pageSize + 1}–${safePage * pageSize + pageItems.length} of ${visibleItems.length}` : '0 events'}</small></span><button disabled={safePage >= pageCount - 1} onClick={() => setPage((current) => Math.min(pageCount - 1, current + 1))} type="button">Next<ChevronRight size={15}/></button></div>
      </div>
    </div>
  </section>;
}
