import {useCallback, useEffect, useMemo, useReducer, useRef, useState} from 'react';
import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {faClone, faFaceSmile, faGift, faImage, faMoneyBillWave, faPen, faPhotoFilm, faPlay, faTrashCan, faUsers, faVideo, faVolumeHigh, faWandMagicSparkles} from '@fortawesome/free-solid-svg-icons';
import {faYoutube} from '@fortawesome/free-brands-svg-icons';
import type {IconDefinition} from '@fortawesome/fontawesome-svg-core';
import {AlertTriangle, Check, ChevronDown, Clipboard, LoaderCircle, Pencil, Plus, RefreshCw, Search, ShieldAlert, Trash2, X} from 'lucide-react';
import './App.css';
import {ActionEditorModal} from './components/ActionEditorModal';
import {AppShell} from './components/AppShell';
import {CatalogIcon, CatalogItemSelect} from './components/CatalogItemSelect';
import {EventEditorModal} from './components/EventEditorModal';
import {EventListBox} from './components/EventListBox';
import {GoalsPage} from './components/GoalsPage';
import {LoginPage} from './components/LoginPage';
import {Modal} from './components/Modal';
import {ToastStack} from './components/ToastStack';
import {UpdateModal} from './components/UpdateModal';
import {audienceLabels, triggerIcons, triggerLabels} from './domain/eventDefinitions';
import {formatSaweriaAmount, isSaweriaTrigger, matchesSaweriaEventRule, parseSaweriaRule, saweriaSourceLabel, suggestedSaweriaTestAmount, type SaweriaSource} from './domain/saweriaRule';
import {actionExecutionReducer, initialActionExecutionState, type ActionExecutionView} from './domain/actionExecution';
import {actionEffectLabel} from './domain/actionEffects';
import {useCountdown} from './hooks/useCountdown';
import {useTikTokCatalog, type TikTokCatalogController} from './hooks/useTikTokCatalog';
import {useToasts} from './hooks/useToasts';
import {copyToClipboard} from './lib/clipboard';
import {publicErrorMessage, redactDiagnosticText} from './lib/publicErrors';
import {hasWailsRuntime} from './lib/wailsRuntime';
import {SetupPage} from './pages/SetupPage';
import {StartPage} from './pages/StartPage';
import {SupportPage} from './pages/SupportPage';
import {initialScreens} from './mockData';
import type {ActionEffectExecutionItem, ActionExecutionItem, ActionExecutionRecord, ActionExecutionStatus, ActionItem, ActionPreset, AudienceType, AuthState, EffectType, EventRule, OverlayScreen, SetupSettings, TikTokAuditEvent, TikTokEventCatalog, TriggerType, UpdateInfo} from './types';
import {activeActionEffects, usesOverlayScreen} from './types';
import {
  ChangeTikTokUsername, CheckForUpdates, ConnectLive, CreateActionPreset, DeleteAction, DeleteActionPreset, DeleteEventRule, DownloadLatestUpdate, GetAuthState, GetBackendStatus, GetKeystrokeSafetyStatus, GetSetupSettings,
  ExecuteActionRepeated, GetTikTokProfile, InstallDownloadedUpdate, ListActionExecutions, ListActionPresets, ListActions, ListEventRules, ListOverlayScreens, Login, Logout, RenameActionPreset, SaveAction, SaveEventRule,
  SelectActionPreset, SetActionsEnabled, SetKeystrokesStopped, SetOverlayQueueLimit, SetRepeatGiftComboDelaySeconds, SimulateEvent, SimulateGiftCombo,
} from '../wailsjs/go/main/App';
import {domain} from '../wailsjs/go/models';
import {EventsOn} from '../wailsjs/runtime/runtime';

const MANUAL_TEST_DELAY_SECONDS = 5;
const MANUAL_TEST_MAX_COUNT = 100;
const DEFAULT_REPEAT_COMBO_DELAY_SECONDS = 0.125;
const MAX_REPEAT_COMBO_DELAY_SECONDS = 60;

const normalizedTestCount = (value: number): number => Math.max(1, Math.min(MANUAL_TEST_MAX_COUNT, Math.trunc(value) || 1));

const fromBackendAction = (action: domain.Action): ActionItem => ({
  id: action.id, name: action.name, description: action.description, enabled: action.enabled,
  effects: (action.effects || []) as EffectType[], screen: action.screen, duration: action.duration,
  disabledEffects: (action.disabledEffects || []) as EffectType[],
  volume: action.volume,
  globalCooldown: action.globalCooldown, userCooldown: action.userCooldown, fade: action.fade,
  repeatGiftCombo: action.repeatGiftCombo, skipOnNext: action.skipOnNext,
  effectSettings: action.effectSettings || {}, createdAt: action.createdAt, updatedAt: action.updatedAt,
});

const fromBackendPreset = (preset: domain.ActionPreset): ActionPreset => ({
  id: preset.id, name: preset.name, active: preset.active, actionsEnabled: preset.actionsEnabled,
  repeatGiftComboDelaySeconds: preset.repeatGiftComboDelaySeconds ?? DEFAULT_REPEAT_COMBO_DELAY_SECONDS,
  actionCount: preset.actionCount, eventCount: preset.eventCount, createdAt: preset.createdAt, updatedAt: preset.updatedAt,
});

const fromBackendEvent = (event: domain.EventRule): EventRule => ({
  id: event.id, active: event.active, audience: event.audience as AudienceType,
  audienceValue: event.audienceValue, trigger: event.trigger as TriggerType,
  condition: event.condition, allActionIds: event.allActionIds || [], randomActionIds: event.randomActionIds || [],
  teamLevel: event.teamLevel, priority: event.priority,
  createdAt: event.createdAt, updatedAt: event.updatedAt,
});

const fromBackendScreen = (screen: domain.OverlayScreen): OverlayScreen => ({
  id: screen.id,
  queueLimit: screen.queueLimit,
  status: screen.status as OverlayScreen['status'],
  queueDepth: screen.queueDepth,
  url: screen.url,
});

const screenStatusLabel = (screen: OverlayScreen): string => {
  if (screen.status === 'offline') return 'Offline';
  if (screen.status === 'waiting') return 'Waiting for Screen';
  if (screen.status === 'playing') return screen.queueDepth > 0 ? `Playing · ${screen.queueDepth} queued` : 'Playing';
  if (screen.status === 'queued') return `Queued (${screen.queueDepth})`;
  return 'Ready';
};

const auditTriggerLabels: Record<TikTokAuditEvent['trigger'], string> = {
  ...triggerLabels,
  'viewer-count': 'Viewer count',
};

const auditTriggerIcons: Partial<Record<TikTokAuditEvent['trigger'], IconDefinition>> = {
  ...triggerIcons,
  'gift-minimum': faGift,
  'gift-specific': faGift,
  'subscriber-emote': faFaceSmile,
  'fan-sticker': faFaceSmile,
  'viewer-count': faUsers,
  'saweria-donation': faMoneyBillWave,
  'saweria-mediashare': faPhotoFilm,
};

const queueLimitsByScreen = (screens: OverlayScreen[]) => Object.fromEntries(screens.map((screen) => [screen.id, screen.queueLimit])) as Record<number, number>;
type ShellProfile = {username: string; nickname: string; avatarUrl: string};
type LiveSupervisorStatus = {state: string; detail: string};

const auditEventDetail = (event: TikTokAuditEvent): string => {
  switch (event.trigger) {
    case 'gift-specific':
    case 'gift-minimum': {
      const gift = event.giftName || (event.giftId ? `Gift ${event.giftId}` : 'Gift');
      const count = Math.max(0, event.giftCount || 0);
      const diamonds = Math.max(0, event.giftCoins || 0);
      return `${gift} · +${count} gift · ${diamonds.toLocaleString()} total combo diamonds${event.giftFinal ? ' · combo final' : ''}`;
    }
    case 'chat':
    case 'command': return event.comment || 'Empty comment';
    case 'likes': return `${Math.max(0, event.likeCount || 0).toLocaleString()} likes`;
    case 'viewer-count': return `${Math.max(0, event.viewerCount || 0).toLocaleString()} viewers`;
    case 'subscriber-emote': return event.emoteId ? `Subscriber emote ${event.emoteId}` : 'Subscriber emote received';
    case 'fan-sticker': return event.emoteId ? `Fan club sticker ${event.emoteId}` : 'Fan club sticker received';
    case 'saweria-donation': return `${event.saweriaCurrency || 'IDR'} ${Math.max(0, event.saweriaAmount || 0).toLocaleString('id-ID')} · ${event.comment || 'No message'}`;
    case 'saweria-mediashare': return `${event.saweriaCurrency || 'IDR'} ${Math.max(0, event.saweriaAmount || 0).toLocaleString('id-ID')} · ${event.mediaType || 'media'}${event.mediaTitle ? ` · ${event.mediaTitle}` : ''}`;
    case 'join': return 'Entered the LIVE';
    case 'follow': return 'Started following';
    case 'share': return 'Shared the LIVE';
    case 'subscribe': return 'Subscription received';
    default: return 'Live activity received';
  }
};

const auditEventTime = (value: string): string => {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? '--:--:--' : date.toLocaleTimeString('id-ID', {hour12: false});
};

const executionStatusLabels: Record<ActionExecutionStatus, string> = {
  queued: 'Queued',
  running: 'Running',
  success: 'Success',
  failed: 'Failed',
  cancelled: 'Cancelled',
};

const duplicateActionName = (name: string, actions: ActionItem[]): string => {
  const usedNames = new Set(actions.map((action) => action.name.trim().toLocaleLowerCase()));
  for (let copyNumber = 1; copyNumber < 10000; copyNumber += 1) {
    const suffix = copyNumber === 1 ? ' (Copy)' : ` (Copy ${copyNumber})`;
    const candidate = `${name.trim().slice(0, Math.max(1, 100 - suffix.length)).trimEnd()}${suffix}`;
    if (!usedNames.has(candidate.toLocaleLowerCase())) return candidate;
  }
  return `${name.trim().slice(0, 89).trimEnd()} (Duplicate)`;
};

function InlineEffectToggle({action, busy, effect, icon, onToggle}: {
  action: ActionItem;
  busy: boolean;
  effect: EffectType;
  icon: IconDefinition;
  onToggle: (action: ActionItem, effect: EffectType) => void;
}) {
  if (!action.effects.includes(effect)) return <span className="inline-effect-empty">—</span>;
  const inactive = (action.disabledEffects || []).includes(effect);
  const lastActive = !inactive && activeActionEffects(action).length === 1;
  const label = actionEffectLabel(effect);
  return <button
    aria-label={`${inactive ? 'Enable' : 'Disable'} ${label} in ${action.name}`}
    aria-pressed={!inactive}
    className={`inline-effect-toggle${inactive ? ' inactive' : ''}`}
    disabled={busy || lastActive}
    onClick={() => onToggle(action, effect)}
    title={lastActive ? 'At least one effect must remain enabled' : `${inactive ? 'Enable' : 'Disable'} ${label}`}
    type="button"
  ><FontAwesomeIcon icon={icon}/></button>;
}

function ActionsEventsPage({auditEvents, executionItems, notify, tiktokCatalog}: {auditEvents: TikTokAuditEvent[]; executionItems: ActionExecutionView[]; notify: (title: string, detail: string) => void; tiktokCatalog: TikTokCatalogController}) {
  const [enabled, setEnabled] = useState(true);
  const [presets, setPresets] = useState<ActionPreset[]>([]);
  const [presetBusy, setPresetBusy] = useState(false);
  const [repeatComboDelayDraft, setRepeatComboDelayDraft] = useState(String(DEFAULT_REPEAT_COMBO_DELAY_SECONDS));
  const [presetEditor, setPresetEditor] = useState<{mode: 'create' | 'rename'; name: string} | null>(null);
  const [presetToDelete, setPresetToDelete] = useState<ActionPreset | null>(null);
  const [presetDropdownOpen, setPresetDropdownOpen] = useState(false);
  const presetDropdownRef = useRef<HTMLDivElement>(null);
  const [actions, setActions] = useState<ActionItem[]>([]);
  const [events, setEvents] = useState<EventRule[]>([]);
  const [screens, setScreens] = useState<OverlayScreen[]>(initialScreens);
  const [savedQueueLimits, setSavedQueueLimits] = useState<Record<number, number>>(() => queueLimitsByScreen(initialScreens));
  const [savingOverlaySettings, setSavingOverlaySettings] = useState(false);
  const [loadingConfiguration, setLoadingConfiguration] = useState(hasWailsRuntime());
  const [actionSearch, setActionSearch] = useState('');
  const [eventSearch, setEventSearch] = useState('');
  const [actionEditor, setActionEditor] = useState<ActionItem | 'new' | null>(null);
  const [duplicatingAction, setDuplicatingAction] = useState('');
  const [playingAction, setPlayingAction] = useState('');
  const [actionTestCount, setActionTestCount] = useState(1);
  const actionCountdown = useCountdown();
  const [savingActionRows, setSavingActionRows] = useState<Set<string>>(() => new Set());
  const savingActionRowsRef = useRef<Set<string>>(new Set());
  const [durationDrafts, setDurationDrafts] = useState<Record<string, string>>({});
  const durationDraftsRef = useRef<Record<string, string>>({});
  const [eventEditor, setEventEditor] = useState<EventRule | 'new' | null>(null);
  const [gift, setGift] = useState('');
  const [giftTestCount, setGiftTestCount] = useState(1);
  const [saweriaAmount, setSaweriaAmount] = useState(10000);
  const {catalog: simulatorCatalog, loading: catalogLoading, error: catalogError, refresh: refreshSimulatorCatalog} = tiktokCatalog;
  const [simulating, setSimulating] = useState('');
  const simulationCountdown = useCountdown();
  const [keystrokeSafety, setKeystrokeSafety] = useState({stopped: false, active: 0, maxPressesPerMinute: 120});
  const overlaySettingsDirty = screens.some((screen) => savedQueueLimits[screen.id] !== screen.queueLimit);
  const activePreset = presets.find((preset) => preset.active);

  useEffect(() => {
    setRepeatComboDelayDraft(String(activePreset?.repeatGiftComboDelaySeconds ?? DEFAULT_REPEAT_COMBO_DELAY_SECONDS));
  }, [activePreset?.id, activePreset?.repeatGiftComboDelaySeconds]);

  useEffect(() => {
    if (!presetDropdownOpen) return;
    const closeDropdown = (event: MouseEvent) => {
      if (!presetDropdownRef.current?.contains(event.target as Node)) setPresetDropdownOpen(false);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setPresetDropdownOpen(false);
    };
    document.addEventListener('mousedown', closeDropdown);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      document.removeEventListener('mousedown', closeDropdown);
      document.removeEventListener('keydown', closeOnEscape);
    };
  }, [presetDropdownOpen]);

  const giftCatalogByCondition = useMemo(() => {
    const indexed = new Map<string, TikTokEventCatalog['gifts'][number]>();
    simulatorCatalog.gifts.forEach((item) => {
      indexed.set(item.id, item);
      if (item.name) indexed.set(item.name.trim().toLowerCase(), item);
    });
    return indexed;
  }, [simulatorCatalog.gifts]);
  const giftForCondition = (condition: string) => giftCatalogByCondition.get(condition) || giftCatalogByCondition.get(condition.trim().toLowerCase());
  const filteredActions = useMemo(() => actions
    .filter((action) => `${action.name} ${action.description}`.toLowerCase().includes(actionSearch.toLowerCase()))
    .sort((left, right) => left.name.localeCompare(right.name, undefined, {numeric: true, sensitivity: 'base'})), [actions, actionSearch]);
  const eventCoinValue = (event: EventRule): number => {
    if (event.trigger === 'gift-minimum') {
      const minimum = Number.parseInt(event.condition, 10);
      return Number.isFinite(minimum) ? Math.max(0, minimum) : Number.MAX_SAFE_INTEGER;
    }
    if (event.trigger === 'gift-specific') return giftForCondition(event.condition)?.coins ?? Number.MAX_SAFE_INTEGER;
    if (isSaweriaTrigger(event.trigger)) {
      const amount = Number.parseInt(parseSaweriaRule(event.trigger, event.condition).minimum || '0', 10);
      return Number.isFinite(amount) ? Math.max(0, amount) : Number.MAX_SAFE_INTEGER;
    }
    return 0;
  };
  const filteredEvents = useMemo(() => events.filter((event) => {
    const giftName = event.trigger === 'gift-specific' ? giftCatalogByCondition.get(event.condition)?.name || giftCatalogByCondition.get(event.condition.trim().toLowerCase())?.name || '' : '';
    return `${audienceLabels[event.audience]} ${triggerLabels[event.trigger]} ${event.condition} ${giftName}`.toLowerCase().includes(eventSearch.toLowerCase());
  }).sort((left, right) => eventCoinValue(left) - eventCoinValue(right)
    || triggerLabels[left.trigger].localeCompare(triggerLabels[right.trigger], undefined, {sensitivity: 'base'})
    || left.condition.localeCompare(right.condition, undefined, {numeric: true, sensitivity: 'base'})), [events, eventSearch, giftCatalogByCondition]);
  const simulatorGifts = useMemo(() => [...simulatorCatalog.gifts].sort((left, right) => left.coins - right.coins || left.name.localeCompare(right.name) || left.id.localeCompare(right.id)), [simulatorCatalog.gifts]);
  const sawariaMatchCounts = useMemo(() => ({
    alert: events.filter((event) => matchesSaweriaEventRule(event, 'alert', saweriaAmount)).length,
    mediashare: events.filter((event) => matchesSaweriaEventRule(event, 'mediashare', saweriaAmount)).length,
  }), [events, saweriaAmount]);
  const actionName = (id: string) => actions.find((action) => action.id === id)?.name ?? 'Unknown Action';
  const eventActionSummary = (event: EventRule) => [
    ...event.allActionIds.map(actionName),
    ...event.randomActionIds.map((id) => `${actionName(id)} (random)`),
  ].join(', ');
  const eventTrigger = (event: EventRule) => {
    if (event.trigger === 'gift-specific') {
      const selectedGift = giftForCondition(event.condition);
      return <span className="event-trigger-content event-gift-trigger"><CatalogIcon item={selectedGift}/><span>{selectedGift?.name || (catalogLoading ? 'Loading gift...' : event.condition || 'Unknown gift')}</span></span>;
    }
    const icon = triggerIcons[event.trigger];
    const parsedSaweria = isSaweriaTrigger(event.trigger) ? parseSaweriaRule(event.trigger, event.condition) : null;
    const label = parsedSaweria ? saweriaSourceLabel(parsedSaweria.sources) : triggerLabels[event.trigger];
    const conditionLabel = parsedSaweria ? formatSaweriaAmount(parsedSaweria.mode, parsedSaweria.minimum, parsedSaweria.maximum) : event.condition;
    if (!icon) return <>{label}{conditionLabel ? `: ${conditionLabel}` : ''}</>;
    return <span className="event-trigger-content"><span className={`event-trigger-fa event-trigger-fa-${event.trigger}`}><FontAwesomeIcon fixedWidth icon={icon}/></span><span>{label}{conditionLabel ? `: ${conditionLabel}` : ''}</span></span>;
  };

  useEffect(() => {
    if (!hasWailsRuntime()) {
      setLoadingConfiguration(false);
      return;
    }
    let cancelled = false;
    const loadConfiguration = async () => {
      try {
        const [storedPresets, storedActions, storedEvents, storedScreens, status, safety] = await Promise.all([ListActionPresets(), ListActions(), ListEventRules(), ListOverlayScreens(), GetBackendStatus(), GetKeystrokeSafetyStatus()]);
        if (!cancelled) {
          setPresets(storedPresets.map(fromBackendPreset));
          setActions(storedActions.map(fromBackendAction));
          const loadedEvents = storedEvents.map(fromBackendEvent);
          setEvents(loadedEvents);
          setSaweriaAmount(suggestedSaweriaTestAmount(loadedEvents));
          const loadedScreens = storedScreens.map(fromBackendScreen);
          setScreens(loadedScreens);
          setSavedQueueLimits(queueLimitsByScreen(loadedScreens));
          setEnabled(status.actionsEnabled);
          setKeystrokeSafety({stopped: safety.stopped, active: safety.active, maxPressesPerMinute: safety.maxPressesPerMinute});
        }
      } catch (error) {
        if (!cancelled) notify('Configuration load failed', error instanceof Error ? error.message : String(error));
      } finally {
        if (!cancelled) setLoadingConfiguration(false);
      }
    };
    void loadConfiguration();
    const cancelOverlayListener = EventsOn('overlay.status', (screen: domain.OverlayScreen) => {
      if (cancelled) return;
      const next = fromBackendScreen(screen);
      setScreens((current) => current.map((item) => item.id === next.id ? {...next, queueLimit: item.queueLimit} : item));
    });
    const cancelKeystrokeListener = EventsOn('keystroke.safety', (status: domain.KeystrokeSafetyStatus) => {
      if (!cancelled) setKeystrokeSafety({stopped: status.stopped, active: status.active, maxPressesPerMinute: status.maxPressesPerMinute});
    });
    return () => {cancelled = true; cancelOverlayListener(); cancelKeystrokeListener();};
  }, [notify]);

  const upsertAction = (action: ActionItem) => setActions((old) => old.some((item) => item.id === action.id) ? old.map((item) => item.id === action.id ? action : item) : [...old, action]);
  const upsertEvent = (event: EventRule) => setEvents((old) => old.some((item) => item.id === event.id) ? old.map((item) => item.id === event.id ? event : item) : [...old, event]);
  const refreshPresetSummary = async () => {
    if (!hasWailsRuntime()) return;
    setPresets((await ListActionPresets()).map(fromBackendPreset));
  };
  const reloadActivePreset = async () => {
    const [storedPresets, storedActions, storedEvents, status] = await Promise.all([ListActionPresets(), ListActions(), ListEventRules(), GetBackendStatus()]);
    setPresets(storedPresets.map(fromBackendPreset));
    setActions(storedActions.map(fromBackendAction));
    durationDraftsRef.current = {};
    setDurationDrafts({});
    const loadedEvents = storedEvents.map(fromBackendEvent);
    setEvents(loadedEvents);
    setSaweriaAmount(suggestedSaweriaTestAmount(loadedEvents));
    setEnabled(status.actionsEnabled);
    setActionEditor(null);
    setEventEditor(null);
  };

  const selectPreset = async (id: string) => {
    setPresetDropdownOpen(false);
    if (!hasWailsRuntime() || id === activePreset?.id) return;
    setPresetBusy(true);
    try {
      await SelectActionPreset(id);
      await reloadActivePreset();
      notify('Preset activated', presets.find((preset) => preset.id === id)?.name || 'Actions and Events reloaded');
    } catch (error) {
      notify('Preset could not be activated', error instanceof Error ? error.message : String(error));
    } finally {
      setPresetBusy(false);
    }
  };

  const savePreset = async () => {
    if (!presetEditor || !presetEditor.name.trim() || !hasWailsRuntime()) return;
    setPresetBusy(true);
    try {
      if (presetEditor.mode === 'create') {
        const created = await CreateActionPreset(presetEditor.name.trim());
        await SelectActionPreset(created.id);
        await reloadActivePreset();
        notify('Preset created', created.name);
      } else if (activePreset) {
        const renamed = await RenameActionPreset(activePreset.id, presetEditor.name.trim());
        await refreshPresetSummary();
        notify('Preset renamed', renamed.name);
      }
      setPresetEditor(null);
    } catch (error) {
      notify('Preset was not saved', error instanceof Error ? error.message : String(error));
    } finally {
      setPresetBusy(false);
    }
  };

  const deletePreset = (preset: ActionPreset) => {
    if (presets.length <= 1 || !hasWailsRuntime()) return;
    setPresetDropdownOpen(false);
    setPresetToDelete(preset);
  };

  const confirmDeletePreset = async () => {
    if (!presetToDelete || presets.length <= 1 || !hasWailsRuntime()) return;
    const preset = presetToDelete;
    setPresetBusy(true);
    try {
      await DeleteActionPreset(preset.id);
      await reloadActivePreset();
      setPresetToDelete(null);
      notify('Preset deleted', preset.name);
    } catch (error) {
      notify('Preset was not deleted', error instanceof Error ? error.message : String(error));
    } finally {
      setPresetBusy(false);
    }
  };

  const saveAction = async (action: ActionItem) => {
    try {
      const saved = hasWailsRuntime() ? fromBackendAction(await SaveAction(new domain.Action(action))) : action;
      upsertAction(saved);
      await refreshPresetSummary();
      setActionEditor(null);
      notify('Action saved', saved.name);
    } catch (error) {
      notify('Action was not saved', error instanceof Error ? error.message : String(error));
    }
  };

  const setActionRowSaving = (id: string, saving: boolean) => setSavingActionRows((current) => {
    const next = new Set(current);
    if (saving) next.add(id); else next.delete(id);
    savingActionRowsRef.current = next;
    return next;
  });

  const setActionDurationDraft = (id: string, value?: string) => {
    const next = {...durationDraftsRef.current};
    if (value === undefined) delete next[id]; else next[id] = value;
    durationDraftsRef.current = next;
    setDurationDrafts(next);
  };

  const updateActionInline = async (action: ActionItem, patch: Partial<ActionItem>) => {
    if (savingActionRowsRef.current.has(action.id)) return false;
    const changed = {...action, ...patch};
    if (!Number.isInteger(changed.duration) || changed.duration < 1) {
      notify('Action was not updated', 'Duration must be a whole number greater than zero.');
      return false;
    }
    if (activeActionEffects(changed).length === 0) {
      notify('At least one effect is required', 'Disable the entire Action if you do not want any of its effects to run.');
      return false;
    }
    setActionRowSaving(action.id, true);
    upsertAction(changed);
    try {
      const saved = hasWailsRuntime() ? fromBackendAction(await SaveAction(new domain.Action(changed))) : changed;
      upsertAction(saved);
      return true;
    } catch (error) {
      upsertAction(action);
      notify('Action was not updated', error instanceof Error ? error.message : String(error));
      return false;
    } finally {
      setActionRowSaving(action.id, false);
    }
  };

  const commitActionDuration = async (action: ActionItem) => {
    const draft = durationDraftsRef.current[action.id];
    if (draft === undefined) return;
    const duration = Number(draft);
    if (!Number.isInteger(duration) || duration < 1) {
      setActionDurationDraft(action.id, String(action.duration));
      notify('Action was not updated', 'Duration must be a whole number greater than zero.');
      return;
    }
    if (duration === action.duration) {
      setActionDurationDraft(action.id);
      return;
    }
    const saved = await updateActionInline(action, {duration});
    setActionDurationDraft(action.id, saved ? undefined : String(action.duration));
  };

  const toggleActionEffect = async (action: ActionItem, effect: EffectType) => {
    const disabled = new Set(action.disabledEffects || []);
    if (disabled.has(effect)) disabled.delete(effect); else disabled.add(effect);
    await updateActionInline(action, {disabledEffects: action.effects.filter((item) => disabled.has(item))});
  };
  const saveEvent = async (event: EventRule) => {
    try {
      const saved = hasWailsRuntime() ? fromBackendEvent(await SaveEventRule(new domain.EventRule(event))) : event;
      upsertEvent(saved);
      await refreshPresetSummary();
      setEventEditor(null);
      notify('Event saved', `${triggerLabels[saved.trigger]} rule is ready`);
    } catch (error) {
      notify('Event was not saved', error instanceof Error ? error.message : String(error));
    }
  };
  const toggleActionsEnabled = async (value: boolean) => {
    try {
      if (hasWailsRuntime()) await SetActionsEnabled(value);
      setEnabled(value);
      notify(value ? 'Actions enabled' : 'Actions disabled', 'The global setting was saved');
    } catch (error) {
      notify('Global state was not saved', error instanceof Error ? error.message : String(error));
    }
  };
  const commitRepeatComboDelay = async () => {
    if (!activePreset || presetBusy) return;
    const seconds = Number(repeatComboDelayDraft);
    if (!Number.isFinite(seconds) || seconds < 0 || seconds > MAX_REPEAT_COMBO_DELAY_SECONDS) {
      setRepeatComboDelayDraft(String(activePreset.repeatGiftComboDelaySeconds));
      notify('Delay setting was not saved', `Repeat delay must be between 0 and ${MAX_REPEAT_COMBO_DELAY_SECONDS} seconds.`);
      return;
    }
    if (seconds === activePreset.repeatGiftComboDelaySeconds) return;
    setPresetBusy(true);
    try {
      if (hasWailsRuntime()) await SetRepeatGiftComboDelaySeconds(activePreset.id, seconds);
      setPresets((current) => current.map((preset) => preset.id === activePreset.id ? {...preset, repeatGiftComboDelaySeconds: seconds} : preset));
      setRepeatComboDelayDraft(String(seconds));
      notify('Repeat delay saved', `${seconds} seconds between repeated Gift Combo Actions.`);
    } catch (error) {
      setRepeatComboDelayDraft(String(activePreset.repeatGiftComboDelaySeconds));
      notify('Delay setting was not saved', error instanceof Error ? error.message : String(error));
    } finally {
      setPresetBusy(false);
    }
  };
  const toggleKeystrokeEmergencyStop = async () => {
    try {
      const stopped = !keystrokeSafety.stopped;
      const status = hasWailsRuntime() ? await SetKeystrokesStopped(stopped) : {...keystrokeSafety, stopped};
      setKeystrokeSafety({stopped: status.stopped, active: status.active, maxPressesPerMinute: status.maxPressesPerMinute});
      notify(status.stopped ? 'Keystrokes stopped' : 'Keystrokes resumed', status.stopped ? 'Active and queued keystroke Actions are blocked.' : `Safety limit: ${status.maxPressesPerMinute} presses per minute.`);
    } catch (error) {
      notify('Keystroke safety was not changed', error instanceof Error ? error.message : String(error));
    }
  };
  const toggleAction = async (action: ActionItem, value: boolean) => {
    await updateActionInline(action, {enabled: value});
  };
  const toggleEvent = async (event: EventRule, value: boolean) => {
    try {
      const changed = {...event, active: value};
      const saved = hasWailsRuntime() ? fromBackendEvent(await SaveEventRule(new domain.EventRule(changed))) : changed;
      upsertEvent(saved);
    } catch (error) {
      notify('Event was not updated', error instanceof Error ? error.message : String(error));
    }
  };
  const deleteAction = async (action: ActionItem) => {
    try {
      if (hasWailsRuntime()) await DeleteAction(action.id);
      setActions((old) => old.filter((item) => item.id !== action.id));
      await refreshPresetSummary();
      notify('Action deleted', action.name);
    } catch (error) {
      notify('Action was not deleted', error instanceof Error ? error.message : String(error));
    }
  };
  const duplicateAction = async (action: ActionItem) => {
    if (duplicatingAction) return;
    setDuplicatingAction(action.id);
    try {
      const duplicate: ActionItem = {
        ...action,
        id: crypto.randomUUID(),
        name: duplicateActionName(action.name, actions),
        effectSettings: action.effectSettings ? {...action.effectSettings} : undefined,
        disabledEffects: [...(action.disabledEffects || [])],
        createdAt: undefined,
        updatedAt: undefined,
      };
      const saved = hasWailsRuntime() ? fromBackendAction(await SaveAction(new domain.Action(duplicate))) : duplicate;
      upsertAction(saved);
      await refreshPresetSummary();
      notify('Action duplicated', saved.name);
    } catch (error) {
      notify('Action was not duplicated', error instanceof Error ? error.message : String(error));
    } finally {
      setDuplicatingAction('');
    }
  };
  const playAction = async (action: ActionItem) => {
    if (playingAction || !hasWailsRuntime()) return;
    setPlayingAction(action.id);
    actionCountdown.start(MANUAL_TEST_DELAY_SECONDS);
    notify('Action test scheduled', `${action.name} x${actionTestCount} starts in ${MANUAL_TEST_DELAY_SECONDS} seconds. Focus the target application now.`);
    try {
      await ExecuteActionRepeated(action.id, actionTestCount);
      notify(`${actionTestCount} Action test${actionTestCount === 1 ? '' : 's'} queued`, action.name);
    } catch (error) {
      notify('Action execution failed', error instanceof Error ? error.message : String(error));
    } finally {
      actionCountdown.stop();
      setPlayingAction('');
    }
  };
  const deleteEvent = async (event: EventRule) => {
    try {
      if (hasWailsRuntime()) await DeleteEventRule(event.id);
      setEvents((old) => old.filter((item) => item.id !== event.id));
      await refreshPresetSummary();
      notify('Event deleted', triggerLabels[event.trigger]);
    } catch (error) {
      notify('Event was not deleted', error instanceof Error ? error.message : String(error));
    }
  };
  const updateQueue = (id: number, value: number) => setScreens((old) => old.map((screen) => screen.id === id ? {...screen, queueLimit: Math.max(0, Math.min(1000, value || 0))} : screen));
  const saveOverlaySettings = async () => {
    const changed = screens.filter((screen) => savedQueueLimits[screen.id] !== screen.queueLimit);
    if (!changed.length) return;
    setSavingOverlaySettings(true);
    try {
      if (hasWailsRuntime()) {
        for (const screen of changed) await SetOverlayQueueLimit(screen.id, screen.queueLimit);
      }
      setSavedQueueLimits(queueLimitsByScreen(screens));
      notify('Overlay settings saved', `${changed.length} screen queue setting(s) updated`);
    } catch (error) {
      notify('Overlay settings were not saved', error instanceof Error ? error.message : String(error));
    } finally {
      setSavingOverlaySettings(false);
    }
  };
  const overlayUrl = (screen: OverlayScreen) => screen.url || 'Local overlay is starting...';
  const copyUrl = async (screen: OverlayScreen) => {await copyToClipboard(overlayUrl(screen)); notify(`Screen ${screen.id} URL copied`, 'Paste it into OBS or LIVE Studio');};
  const simulate = async (trigger: TriggerType, condition: string, label: string) => {
    const simulationKey = `${trigger}:${condition}`;
    const delayed = trigger === 'gift-specific';
    setSimulating(simulationKey);
    if (delayed) {
      simulationCountdown.start(MANUAL_TEST_DELAY_SECONDS);
      notify('Gift simulation scheduled', `${label} x${giftTestCount} starts in ${MANUAL_TEST_DELAY_SECONDS} seconds, then uses random 0.2-1.0 second input intervals.`);
    }
    try {
      if (!hasWailsRuntime()) throw new Error('Open the desktop application to execute simulated events.');
      if (delayed) {
        await SimulateGiftCombo(condition, giftTestCount);
      } else {
        await SimulateEvent(trigger, condition);
      }
      notify(`${label} simulated`, delayed && giftTestCount > 1
        ? `${giftTestCount} gifts were sent as one combo with random 0.2-1.0 second input intervals.`
        : 'Processed by the same Action matcher as a real event, then discarded');
    } catch (error) {
      notify(`${label} simulation failed`, error instanceof Error ? error.message : String(error));
    } finally {
      simulationCountdown.stop();
      setSimulating('');
    }
  };
  const simulateSaweria = async (source: SaweriaSource) => {
    const matchCount = sawariaMatchCounts[source];
    const sourceLabel = source === 'alert' ? 'Saweria Alert' : 'Saweria MediaShare';
    if (matchCount === 0) {
      notify('Saweria test has no matching Event', `${sourceLabel} at Rp${saweriaAmount.toLocaleString('id-ID')} does not match an active Event rule.`);
      return;
    }
    const trigger: TriggerType = source === 'alert' ? 'saweria-donation' : 'saweria-mediashare';
    await simulate(trigger, String(saweriaAmount), `${sourceLabel} Rp${saweriaAmount.toLocaleString('id-ID')}`);
  };

  return (
    <>
      <div className="reference-page">
        <header className="page-intro">
          <h1>Actions &amp; Events</h1>
          <p>Turn TikTok LIVE and Saweria activity into repeatable reactions for the stream. An Action describes the result; an Event decides when it runs.</p>
          <p>Visual media travels through an <a href="#overlay-settings">Overlay Screen</a>, while audio and desktop integrations stay inside LiveFlow Studio.</p>
          <p>Create the response, attach a matching signal, then test the full route before going LIVE.</p>
        </header>

        <section className="preset-panel" aria-label="Actions and Events presets">
          <div className="preset-summary">
            <span>Active preset</span>
            <strong>{activePreset?.name || (loadingConfiguration ? 'Loading...' : 'No preset')}</strong>
            <small>{activePreset ? `${activePreset.actionCount} Actions · ${activePreset.eventCount} Events · independent Goals` : 'Each preset keeps its own automation and Goal workspace'}</small>
          </div>
          <div className="preset-controls">
            <div className="preset-picker" ref={presetDropdownRef}>
              <span className="preset-picker-label">Preset</span>
              <button className="preset-picker-trigger" aria-expanded={presetDropdownOpen} disabled={loadingConfiguration || presetBusy || presets.length === 0} onClick={() => setPresetDropdownOpen((open) => !open)} type="button">
                <span>{activePreset?.name || 'Select preset'}</span><ChevronDown className={presetDropdownOpen ? 'open' : ''} size={16}/>
              </button>
              {presetDropdownOpen && <div className="preset-dropdown" role="listbox" aria-label="Available presets">
                {presets.map((preset) => <div className={`preset-dropdown-row${preset.active ? ' active' : ''}`} key={preset.id}>
                  <button className="preset-dropdown-option" aria-selected={preset.active} onClick={() => void selectPreset(preset.id)} role="option" type="button">
                    <span><strong>{preset.name}</strong><small>{preset.actionCount} Actions · {preset.eventCount} Events</small></span>
                    {preset.active && <Check size={15}/>}
                  </button>
                  <button className="preset-dropdown-delete" aria-label={`Delete preset ${preset.name}`} disabled={presetBusy || presets.length <= 1} onClick={() => deletePreset(preset)} title={presets.length <= 1 ? 'The last preset cannot be deleted' : `Delete ${preset.name}`} type="button"><Trash2 size={14}/></button>
                </div>)}
              </div>}
            </div>
            <span className="preset-limit">{presets.length} / 10</span>
            <div className="preset-actions">
              <button disabled={loadingConfiguration || presetBusy || presets.length >= 10} onClick={() => setPresetEditor({mode: 'create', name: ''})} type="button"><Plus size={15}/> New</button>
              <button disabled={!activePreset || loadingConfiguration || presetBusy} onClick={() => setPresetEditor({mode: 'rename', name: activePreset?.name || ''})} type="button"><Pencil size={14}/> Rename</button>
            </div>
          </div>
        </section>

        <section className="reference-section actions-section">
          <h2>Actions</h2>
          <p>Build the responses LiveFlow Studio can perform, from media and sound to Minecraft commands or keystrokes.</p>
          <p>An Action can be reused by several Event rules.</p>
          <div className="grid-toolbar">
            <button className="create-button" disabled={loadingConfiguration} onClick={() => setActionEditor('new')} type="button"><Plus size={20}/> New Action</button>
            <label className="enabled-check"><input type="checkbox" checked={enabled} disabled={loadingConfiguration} onChange={(e) => void toggleActionsEnabled(e.target.checked)}/><span>Enabled</span></label>
            <label className="combo-delay-control"><span>Repeat delay</span><span><input aria-label="Repeat Gift Combo delay in seconds" disabled={!activePreset || loadingConfiguration || presetBusy} max={MAX_REPEAT_COMBO_DELAY_SECONDS} min="0" onBlur={() => void commitRepeatComboDelay()} onChange={(event) => setRepeatComboDelayDraft(event.target.value)} onKeyDown={(event) => {if (event.key === 'Enter') event.currentTarget.blur();}} step="0.001" type="number" value={repeatComboDelayDraft}/><small>sec</small></span></label>
            <button className={`keystroke-stop-button${keystrokeSafety.stopped ? ' stopped' : ''}`} disabled={loadingConfiguration} onClick={() => void toggleKeystrokeEmergencyStop()} title={`Maximum ${keystrokeSafety.maxPressesPerMinute} presses per minute`} type="button"><ShieldAlert size={16}/>{keystrokeSafety.stopped ? 'Resume Keystrokes' : 'Emergency Stop'}</button>
            <label className="test-count-control"><span>Test runs</span><input aria-label="Action test runs" disabled={Boolean(playingAction)} max={MANUAL_TEST_MAX_COUNT} min="1" onChange={(event) => setActionTestCount(normalizedTestCount(Number(event.target.value)))} type="number" value={actionTestCount}/></label>
            <label className="grid-search"><Search size={18}/><input aria-label="Find an Action" value={actionSearch} onChange={(e) => setActionSearch(e.target.value)} placeholder="Find an Action by name..."/>{actionSearch && <button aria-label="Clear action search" onClick={() => setActionSearch('')} type="button"><X size={14}/></button>}</label>
          </div>
          <div className="data-grid action-grid">
            <table><thead><tr><th>Enabled</th><th>Action name</th><th>Output</th><th>Visual duration</th><th className="media-column" title="Animation"><FontAwesomeIcon icon={faWandMagicSparkles}/></th><th className="media-column" title="Picture / GIF"><FontAwesomeIcon icon={faImage}/></th><th className="media-column" title="Sound"><FontAwesomeIcon icon={faVolumeHigh}/></th><th className="media-column" title="Video"><FontAwesomeIcon icon={faVideo}/></th><th className="media-column youtube-column" title="YouTube"><FontAwesomeIcon icon={faYoutube}/></th><th>Internal note</th><th>Controls</th></tr></thead>
              <tbody>{filteredActions.map((action) => {
                const rowBusy = savingActionRows.has(action.id);
                const activeEffects = activeActionEffects(action);
                const usesOverlay = usesOverlayScreen(activeEffects);
                return <tr className={rowBusy ? 'saving' : ''} key={action.id}>
                  <td><input aria-label={`Enable ${action.name}`} type="checkbox" checked={action.enabled} disabled={rowBusy} onChange={(e) => void toggleAction(action, e.target.checked)}/></td>
                  <td><span className="action-name-inline"><strong className="action-name-cell">{action.name}</strong>{rowBusy && <LoaderCircle className="spin" size={13}/>}</span></td>
                  <td><span className={usesOverlay ? 'screen-pill' : 'local-pill'}>{usesOverlay ? `Screen ${action.screen}` : 'Local PC'}</span></td>
                  <td>{usesOverlay ? <input
                    aria-label={`Duration for ${action.name}`}
                    className="inline-duration-input"
                    disabled={rowBusy}
                    min="1"
                    onBlur={() => void commitActionDuration(action)}
                    onChange={(event) => setActionDurationDraft(action.id, event.target.value)}
                    onKeyDown={(event) => {
                      if (event.key === 'Enter') event.currentTarget.blur();
                      if (event.key === 'Escape') {
                        setActionDurationDraft(action.id);
                        event.currentTarget.blur();
                      }
                    }}
                    step="1"
                    type="number"
                    value={durationDrafts[action.id] ?? String(action.duration)}
                  /> : <span className="inline-effect-empty" title="Local-only Actions do not use visual duration">—</span>}</td>
                  <td className="media-column"><InlineEffectToggle action={action} busy={rowBusy} effect="animation" icon={faWandMagicSparkles} onToggle={(item, effect) => void toggleActionEffect(item, effect)}/></td>
                  <td className="media-column"><InlineEffectToggle action={action} busy={rowBusy} effect="picture" icon={faImage} onToggle={(item, effect) => void toggleActionEffect(item, effect)}/></td>
                  <td className="media-column"><InlineEffectToggle action={action} busy={rowBusy} effect="audio" icon={faVolumeHigh} onToggle={(item, effect) => void toggleActionEffect(item, effect)}/></td>
                  <td className="media-column"><InlineEffectToggle action={action} busy={rowBusy} effect="video" icon={faVideo} onToggle={(item, effect) => void toggleActionEffect(item, effect)}/></td>
                  <td className="media-column youtube-column"><InlineEffectToggle action={action} busy={rowBusy} effect="youtube" icon={faYoutube} onToggle={(item, effect) => void toggleActionEffect(item, effect)}/></td>
                  <td title={action.description}>{action.description}</td>
                  <td><span className="row-buttons"><button className={`row-play-button${playingAction === action.id ? ' is-running' : ''}`} aria-label={playingAction === action.id && actionCountdown.seconds > 0 ? `Testing ${action.name} in ${actionCountdown.seconds} seconds` : `Test ${action.name}`} disabled={rowBusy || !enabled || !action.enabled || Boolean(playingAction)} onClick={() => void playAction(action)} title={playingAction === action.id && actionCountdown.seconds > 0 ? `Starts in ${actionCountdown.seconds} seconds` : 'Test Action (5-second delay)'} type="button">{playingAction === action.id ? actionCountdown.seconds > 0 ? <span className="action-test-countdown" aria-hidden="true">{actionCountdown.seconds}</span> : <LoaderCircle className="spin" size={15}/> : <FontAwesomeIcon icon={faPlay}/>}</button><button aria-label={`Edit ${action.name}`} disabled={rowBusy} onClick={() => setActionEditor(action)} type="button"><FontAwesomeIcon icon={faPen}/></button><button aria-label={`Duplicate ${action.name}`} disabled={rowBusy || Boolean(duplicatingAction)} onClick={() => void duplicateAction(action)} title="Duplicate Action" type="button">{duplicatingAction === action.id ? <LoaderCircle className="spin" size={15}/> : <FontAwesomeIcon icon={faClone}/>}</button><button aria-label={`Delete ${action.name}`} disabled={rowBusy} onClick={() => void deleteAction(action)} type="button"><FontAwesomeIcon icon={faTrashCan}/></button></span></td>
                </tr>;
              })}</tbody>
            </table>
            {!filteredActions.length && <div className="grid-empty">{loadingConfiguration ? 'Reading Actions from this workspace...' : actionSearch ? 'No Action matches that name' : 'This preset has no Actions yet'}</div>}
          </div>
        </section>

        <section className="reference-section">
          <h2>Events</h2>
          <p>Match incoming TikTok LIVE or Saweria activity with the Actions LiveFlow Studio should run.</p>
          <div className="grid-toolbar">
            <button
              className="create-button"
              disabled={loadingConfiguration}
              onClick={() => setEventEditor('new')}
              type="button"
            >
              <Plus size={20}/>
              New Event
            </button>
            <label className="grid-search">
              <Search size={18}/>
              <input
                aria-label="Find an Event rule"
                onChange={(event) => setEventSearch(event.target.value)}
                placeholder="Find a rule by audience or signal..."
                value={eventSearch}
              />
              {eventSearch && (
                <button aria-label="Clear event search" onClick={() => setEventSearch('')} type="button">
                  <X size={14}/>
                </button>
              )}
            </label>
          </div>
          <div className="data-grid event-grid">
            <table>
              <thead>
                <tr>
                  <th>Enabled</th>
                  <th>Audience</th>
                  <th>Matched signal</th>
                  <th>Runs</th>
                  <th>Controls</th>
                </tr>
              </thead>
              <tbody>
                {filteredEvents.map((event) => (
                  <tr key={event.id}>
                    <td>
                      <input
                        aria-label="Event active"
                        checked={event.active}
                        onChange={(changeEvent) => void toggleEvent(event, changeEvent.target.checked)}
                        type="checkbox"
                      />
                    </td>
                    <td>
                      {audienceLabels[event.audience]}
                      {event.audienceValue ? `: ${event.audienceValue}` : ''}
                    </td>
                    <td>{eventTrigger(event)}</td>
                    <td>{eventActionSummary(event)}</td>
                    <td>
                      <span className="row-buttons">
                        <button aria-label="Edit event" onClick={() => setEventEditor(event)} type="button">
                          <Pencil size={15}/>
                        </button>
                        <button aria-label="Delete event" onClick={() => void deleteEvent(event)} type="button">
                          <Trash2 size={15}/>
                        </button>
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!filteredEvents.length && (
              <div className="grid-empty">
                {loadingConfiguration
                  ? 'Reading Event rules from this workspace...'
                  : eventSearch
                    ? 'No Event rule matches this search'
                    : 'This preset has no Event rules yet'}
              </div>
            )}
          </div>
        </section>

        <EventListBox
          actions={actions}
          catalog={simulatorCatalog}
          events={events}
          loading={loadingConfiguration || presetBusy}
          notify={notify}
          presetId={activePreset?.id || ''}
        />

        <section className="reference-section" id="overlay-settings">
          <div className="reference-section-title"><h2>Visual Output Routing</h2><button className="save-settings-button" disabled={!overlaySettingsDirty || savingOverlaySettings || loadingConfiguration} onClick={() => void saveOverlaySettings()} type="button">{savingOverlaySettings ? 'Saving...' : 'Save settings'}</button></div>
          <p>Overlay Screens are dedicated visual lanes that connect LiveFlow Studio with OBS or TikTok LIVE Studio.</p>
          <p>These visual effects are delivered to the selected screen:</p>
          <div className="overlay-effect-list"><span>Display an Animation</span><span>Display an Image or GIF</span><span>Display a Local Video</span><span>Display a YouTube Video</span><span>Display a Viewer Alert</span></div>
          <p>Audio, Minecraft, keystrokes, and other desktop integrations remain on this computer and never enter the visual queue.</p>
          <p>Paste each permanent LiveFlow URL into your streaming software, then choose how many visual jobs that screen may hold.</p>
          <div className="data-grid overlay-table"><table><thead><tr><th>Visual output</th><th>Permanent LiveFlow URL</th><th>Queue capacity</th><th>Connection state</th></tr></thead><tbody>{screens.map((screen) => <tr key={screen.id}><td>Screen {screen.id}</td><td><button className="url-button" disabled={!screen.url || loadingConfiguration} onClick={() => copyUrl(screen)} title="Copy URL" type="button">{overlayUrl(screen)} <Clipboard size={13}/></button></td><td><input aria-label={`Screen ${screen.id} queue length`} type="number" min="0" max="1000" step="1" value={screen.queueLimit} onChange={(e) => updateQueue(screen.id, Number(e.target.value))}/></td><td><span className={`screen-status ${screen.status}`}>{screenStatusLabel(screen)}</span></td></tr>)}</tbody></table></div>
        </section>

        <section className="reference-section simulator-section">
          <h2>Event Simulator</h2><p>Send a safe test signal through the same matcher and Action pipeline used by real TikTok LIVE or Saweria activity.</p>
          <div className="simulator-row"><button disabled={!enabled || Boolean(simulating)} onClick={() => void simulate('follow', '', 'Follow')} type="button">Test a follow</button><button disabled={!enabled || Boolean(simulating)} onClick={() => void simulate('share', '', 'Share')} type="button">Test a share</button><button disabled={!enabled || Boolean(simulating)} onClick={() => void simulate('subscribe', '', 'Subscribe / Super Fan')} type="button">Test a subscription</button><button disabled={!enabled || Boolean(simulating)} onClick={() => void simulate('likes', '15', '15 Likes')} type="button">Test 15 Likes</button></div>
          <div className="gift-row"><CatalogItemSelect ariaLabel="Select gift" value={gift} items={simulatorGifts} placeholder={catalogLoading ? 'Loading gifts from TikTok...' : 'Select gift...'} disabled={catalogLoading || Boolean(simulating)} onChange={setGift}/><label className="test-count-control gift-test-count"><span>Gift count</span><input aria-label="Simulated gift count" disabled={Boolean(simulating)} max={MANUAL_TEST_MAX_COUNT} min="1" onChange={(event) => setGiftTestCount(normalizedTestCount(Number(event.target.value)))} type="number" value={giftTestCount}/></label><button className="refresh-catalog-button" disabled={catalogLoading || Boolean(simulating)} onClick={() => void refreshSimulatorCatalog()} type="button"><RefreshCw className={catalogLoading ? 'spin' : ''} size={15}/> Refresh gifts</button><button aria-live="polite" className={simulating === `gift-specific:${gift}` ? 'simulation-countdown-button' : undefined} disabled={!enabled || !gift || catalogLoading || Boolean(simulating)} onClick={() => {const selected = simulatorGifts.find((item) => item.id === gift); void simulate('gift-specific', gift, `${selected?.name || gift} Gift`);}} title="Simulate one gift combo after a 5-second delay with random 0.2-1.0 second input intervals" type="button">{simulating === `gift-specific:${gift}` ? simulationCountdown.seconds > 0 ? `Simulating in ${simulationCountdown.seconds}s` : <><LoaderCircle className="spin" size={15}/> Simulating x{giftTestCount}...</> : giftTestCount > 1 ? `Simulate x${giftTestCount} Gifts` : 'Simulate Gift'}</button></div>
          <div className="simulator-catalog-status">Gift combo input uses a random 0.2-1.0 second interval. Repeated Actions use the preset delay of {activePreset?.repeatGiftComboDelaySeconds ?? DEFAULT_REPEAT_COMBO_DELAY_SECONDS} seconds.</div>
          <div className="saweria-simulator-row"><label><span>Saweria amount (IDR)</span><input type="number" min="0" step="1000" value={saweriaAmount} onChange={(event) => setSaweriaAmount(Math.max(0, Number(event.target.value) || 0))}/></label><button disabled={!enabled || Boolean(simulating)} onClick={() => void simulateSaweria('alert')} title={`${sawariaMatchCounts.alert} active Event${sawariaMatchCounts.alert === 1 ? '' : 's'} match this test`} type="button"><FontAwesomeIcon icon={faMoneyBillWave}/> Test Donation</button><button disabled={!enabled || Boolean(simulating)} onClick={() => void simulateSaweria('mediashare')} title={`${sawariaMatchCounts.mediashare} active Event${sawariaMatchCounts.mediashare === 1 ? '' : 's'} match this test`} type="button"><FontAwesomeIcon icon={faPhotoFilm}/> Test MediaShare</button></div>
          <div className={`simulator-catalog-status${catalogError ? ' error' : ''}`}>{catalogError || (simulatorGifts.length > 0 ? `${simulatorGifts.length} gifts loaded for @${simulatorCatalog.username || 'unknown'} (${simulatorCatalog.online ? 'LIVE' : 'offline catalog'}), sorted from the lowest diamond value.` : 'No gifts loaded. Save a valid TikTok username on Setup, then refresh.')}</div>
          {!enabled && <div className="simulator-catalog-status error">Enable Actions before running the simulator.</div>}
        </section>

        <section className="reference-section audit-log-section">
          <div className="audit-log-heading">
            <div><h2>Audit Log</h2><p>Raw activity currently arriving from TikTok LIVE and Saweria, before any rule is matched.</p></div>
            <span className="audit-memory-badge"><span/>Memory only · {auditEvents.length} / 15</span>
          </div>
          <div className="data-grid audit-grid">
            <table>
              <thead><tr><th>Time</th><th>Event</th><th>User</th><th>Data received</th></tr></thead>
              <tbody>{auditEvents.map((event, index) => {
                const icon = auditTriggerIcons[event.trigger];
                const saweriaEvent = event.trigger === 'saweria-donation' || event.trigger === 'saweria-mediashare';
                const username = event.user?.uniqueId ? `${saweriaEvent ? '' : '@'}${event.user.uniqueId}` : event.user?.nickname || (saweriaEvent ? 'Saweria' : 'TikTok LIVE');
                return <tr key={`${event.sessionId}:${event.providerEventId || event.providerMessageId}:${event.receivedAt}:${index}`} title={event.providerEventId ? `Provider event ID: ${event.providerEventId}` : event.providerMessageId ? `TikTok message ID: ${event.providerMessageId}` : undefined}>
                  <td><time dateTime={event.receivedAt}>{auditEventTime(event.receivedAt)}</time></td>
                  <td><span className="audit-event-type">{icon && <FontAwesomeIcon fixedWidth icon={icon}/>}<span>{auditTriggerLabels[event.trigger] || event.trigger}</span></span></td>
                  <td><span className="audit-user"><strong>{username}</strong>{event.user?.nickname && event.user.nickname !== event.user.uniqueId && <small>{event.user.nickname}</small>}</span></td>
                  <td><span className="audit-event-detail">{auditEventDetail(event)}</span></td>
                </tr>;
              })}</tbody>
            </table>
            {!auditEvents.length && <div className="grid-empty audit-empty">Waiting for new TikTok LIVE or Saweria data...</div>}
          </div>
          <p className="audit-retention-note">LiveFlow Studio keeps only 15 recent inputs temporarily and does not save this activity history.</p>
        </section>

        <section className="reference-section execution-log-section">
          <div className="audit-log-heading">
            <div><h2>Live Execution Log</h2><p>Recent jobs created after an incoming signal successfully matches an Event rule.</p></div>
            <span className="audit-memory-badge"><span/>Memory only · {executionItems.length} / 15</span>
          </div>
          <div className="data-grid execution-grid">
            <table>
              <thead><tr><th>Time</th><th>Action</th><th>Target</th><th>Status</th><th>Detail</th></tr></thead>
              <tbody>{executionItems.map((item) => <tr key={item.jobId}>
                <td><time dateTime={item.updatedAt}>{auditEventTime(item.updatedAt)}</time></td>
                <td><span className="execution-action">{item.actionName || item.actionId || 'Action'}</span></td>
                <td>{item.target || 'Local PC'}</td>
                <td><span className={`execution-status ${item.status}`}><span/>{executionStatusLabels[item.status]}</span></td>
                <td>{item.effects.length > 0 ? <div className="execution-effects">{item.effects.map((effect) => <div className="execution-effect" key={`${item.jobId}:${effect.effectIndex}`}>
                  <span className={`execution-effect-status ${effect.status}`} title={executionStatusLabels[effect.status]}><span/></span>
                  <span className="execution-effect-copy"><strong>{effect.label}</strong><small title={redactDiagnosticText(effect.detail)}>{redactDiagnosticText(effect.target)} · {redactDiagnosticText(effect.detail)}</small></span>
                </div>)}</div> : <span className="execution-detail" title={redactDiagnosticText(item.detail)}>{redactDiagnosticText(item.detail) || '--'}</span>}</td>
              </tr>)}</tbody>
            </table>
            {!executionItems.length && <div className="grid-empty audit-empty">Waiting for an Event to trigger an Action...</div>}
          </div>
          <p className="audit-retention-note">Only 15 recent jobs remain visible in memory; LiveFlow Studio does not persist this execution history.</p>
        </section>
      </div>

      {actionEditor && <ActionEditorModal action={actionEditor === 'new' ? undefined : actionEditor} onClose={() => setActionEditor(null)} onSave={saveAction}/>}
      {eventEditor && <EventEditorModal rule={eventEditor === 'new' ? undefined : eventEditor} actions={actions} catalogState={tiktokCatalog} onClose={() => setEventEditor(null)} onSave={saveEvent}/>}
      {presetEditor && <Modal
        className="preset-modal"
        title={presetEditor.mode === 'create' ? 'Create preset' : 'Rename preset'}
        onClose={() => !presetBusy && setPresetEditor(null)}
        footer={<><button className="modal-button muted" disabled={presetBusy} onClick={() => setPresetEditor(null)} type="button">Cancel</button><button className="modal-button save" disabled={presetBusy || !presetEditor.name.trim()} onClick={() => void savePreset()} type="button">{presetBusy ? 'Saving...' : 'Save'}</button></>}
      >
        <form className="preset-form" onSubmit={(event) => {event.preventDefault(); void savePreset();}}>
          <label><span>Preset name</span><input autoFocus maxLength={50} value={presetEditor.name} onChange={(event) => setPresetEditor({...presetEditor, name: event.target.value})} placeholder="Example: Minecraft Stream"/></label>
          <p>A preset keeps its Actions, Events, Goal Overlays, Goal Settings, and master Enabled switch in one independent workspace.</p>
        </form>
      </Modal>}
      {presetToDelete && <Modal
        className="preset-modal"
        closeDisabled={presetBusy}
        title="Delete preset"
        onClose={() => !presetBusy && setPresetToDelete(null)}
        footer={<><button className="modal-button muted" disabled={presetBusy} onClick={() => setPresetToDelete(null)} type="button">Cancel</button><button className="modal-button danger" disabled={presetBusy} onClick={() => void confirmDeletePreset()} type="button">{presetBusy ? 'Deleting...' : 'Delete preset'}</button></>}
      >
        <div className="preset-delete-confirmation"><AlertTriangle size={28}/><div><strong>Delete “{presetToDelete.name}”?</strong><p>This permanently removes {presetToDelete.actionCount} Action{presetToDelete.actionCount === 1 ? '' : 's'}, {presetToDelete.eventCount} Event{presetToDelete.eventCount === 1 ? '' : 's'}, and its Goal configuration. Other presets are not changed.</p></div></div>
      </Modal>}
    </>
  );
}

function App() {
  const desktopRuntime = hasWailsRuntime();
  const [authState, setAuthState] = useState<AuthState>({
    authenticated: !desktopRuntime, authorized: !desktopRuntime, email: '', tiktokUsername: '',
    message: desktopRuntime ? 'Checking your saved session...' : '', expired: false,
  });
  const [authLoading, setAuthLoading] = useState(desktopRuntime);
  const tiktokCatalog = useTikTokCatalog(authState.authorized ? `${authState.email}\u0000${authState.tiktokUsername}` : '');
  const [module, setModule] = useState('Start');
  const [overlayLocation, setOverlayLocation] = useState('Overlay Gallery');
  const [live, setLive] = useState(false);
  const [connecting, setConnecting] = useState(false);
  const [liveSupervisor, setLiveSupervisor] = useState<LiveSupervisorStatus>({state: 'monitoring', detail: 'Watching for the assigned account to go LIVE'});
  const {toasts, notify, dismiss: dismissToast} = useToasts();
  const [profile, setProfile] = useState<ShellProfile>({username: '', nickname: '', avatarUrl: ''});
  const [auditEvents, setAuditEvents] = useState<TikTokAuditEvent[]>([]);
  const [executionState, dispatchExecution] = useReducer(actionExecutionReducer, initialActionExecutionState);
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);
  const [updateBusy, setUpdateBusy] = useState<'download' | 'install' | null>(null);
  const [updateError, setUpdateError] = useState('');
  const profileRequest = useRef(0);
  const updateCheckInFlight = useRef(false);
  const lastPromptedUpdate = useRef('');
  const executionSnapshotGeneration = useRef(0);
  const executionSnapshotInFlight = useRef<Promise<void> | null>(null);
  const executionSnapshotRefreshPending = useRef(false);
  const executionIdentity = useRef('');
  const authorizedExecutionIdentity = authState.authorized ? `${authState.email}\u0000${authState.tiktokUsername}` : '';
  const executionItems = executionIdentity.current === authorizedExecutionIdentity ? executionState.items : [];
  const visibleAuditEvents = executionIdentity.current === authorizedExecutionIdentity ? auditEvents : [];

  useEffect(() => {
    if (!desktopRuntime) return;
    let cancelled = false;
    const cancelAuth = EventsOn('auth.updated', (state: AuthState) => {
      if (!cancelled) {
        setAuthState(state);
        setAuthLoading(false);
      }
    });
    void GetAuthState().then((state) => {
      if (!cancelled) setAuthState(state);
    }).catch((error) => {
      if (!cancelled) setAuthState({authenticated: false, authorized: false, email: '', tiktokUsername: '', message: publicErrorMessage(error, 'Saved login could not be checked.'), expired: false});
    }).finally(() => {
      if (!cancelled) setAuthLoading(false);
    });
    return () => {cancelled = true; cancelAuth();};
  }, [desktopRuntime]);

  useEffect(() => {
    if (!desktopRuntime) return;
    let cancelled = false;
    const check = async () => {
      if (cancelled || updateCheckInFlight.current) return;
      updateCheckInFlight.current = true;
      try {
        const info = await CheckForUpdates() as UpdateInfo;
        if (!cancelled && info.available && info.latestVersion !== lastPromptedUpdate.current) {
          lastPromptedUpdate.current = info.latestVersion;
          setUpdateInfo(info);
        }
      } catch (error) {
        console.warn('LiveFlow Studio update check failed:', publicErrorMessage(error));
      } finally {
        updateCheckInFlight.current = false;
      }
    };
    const timer = window.setTimeout(() => void check(), 1500);
    const interval = window.setInterval(() => void check(), 6 * 60 * 60 * 1000);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
      window.clearInterval(interval);
    };
  }, [desktopRuntime]);

  const login = useCallback(async (email: string, password: string) => {
    setAuthLoading(true);
    try {
      const state = await Login(email, password);
      setAuthState(state);
    } finally {
      setAuthLoading(false);
    }
  }, []);

  const logout = useCallback(async () => {
    setAuthLoading(true);
    try {
      await Logout();
      setAuthState({authenticated: false, authorized: false, email: '', tiktokUsername: '', message: 'You have been signed out.', expired: false});
      setLive(false);
      setProfile({username: '', nickname: '', avatarUrl: ''});
      setAuditEvents([]);
      dispatchExecution({type: 'clear'});
    } finally {
      setAuthLoading(false);
    }
  }, []);

  const changeTikTokUsername = useCallback(async (username: string) => {
    const state = await ChangeTikTokUsername(username);
    setAuthState(state);
    if (!state.authorized) throw new Error(state.message || 'The updated account could not be authorized.');
  }, []);

  const refreshProfile = useCallback(async (username: string) => {
    const clean = username.trim().replace(/^@+/, '').toLowerCase();
    const request = ++profileRequest.current;
    setProfile((current) => current.username === clean ? current : {username: clean, nickname: '', avatarUrl: ''});
    if (!clean || !hasWailsRuntime()) return;
    try {
      const loaded = await GetTikTokProfile(clean);
      if (profileRequest.current === request) {
        setProfile({username: loaded.username || clean, nickname: loaded.nickname || '', avatarUrl: loaded.avatarUrl || ''});
      }
    } catch (error) {
      console.error(`TikTok profile for @${clean} could not be loaded:`, publicErrorMessage(error));
    }
  }, []);

  const refreshExecutionSnapshot = useCallback((): Promise<void> => {
    if (!desktopRuntime || !authorizedExecutionIdentity) return Promise.resolve();
    if (executionSnapshotInFlight.current) {
      executionSnapshotRefreshPending.current = true;
      return executionSnapshotInFlight.current;
    }
    const generation = ++executionSnapshotGeneration.current;
    const request = ListActionExecutions()
      .then((records) => {
        if (executionSnapshotGeneration.current !== generation) return;
        dispatchExecution({type: 'snapshot', records: records as unknown as ActionExecutionRecord[]});
      })
      .catch((error) => {
        if (executionSnapshotGeneration.current === generation) {
          console.warn('Live Execution Log could not be resynchronised:', publicErrorMessage(error));
        }
      });
    executionSnapshotInFlight.current = request;
    void request.finally(() => {
      if (executionSnapshotInFlight.current !== request) return;
      executionSnapshotInFlight.current = null;
      if (executionSnapshotRefreshPending.current && executionSnapshotGeneration.current === generation) {
        executionSnapshotRefreshPending.current = false;
        void refreshExecutionSnapshot();
      }
    });
    return request;
  }, [authorizedExecutionIdentity, desktopRuntime]);

  useEffect(() => {
    if (!hasWailsRuntime() || !authState.authorized) return;
    let cancelled = false;
    void Promise.all([GetSetupSettings(), GetBackendStatus()]).then(([settings, status]) => {
      if (cancelled) return;
      setLive(status.live);
      setLiveSupervisor(status.live
        ? {state: 'connected', detail: `Connected to @${settings.tiktokUsername}`}
        : {state: 'monitoring', detail: `Watching @${settings.tiktokUsername} for the next LIVE room`});
      void refreshProfile(settings.tiktokUsername);
    }).catch((error) => console.error('Shared application layout could not be initialised:', publicErrorMessage(error)));
    const cancelSetup = EventsOn('setup.updated', (settings: SetupSettings) => void refreshProfile(settings.tiktokUsername));
    const cancelLive = EventsOn('live.status', (status: {state?: string; detail?: string}) => {
      const state = status.state || 'monitoring';
      if (state === 'connected') setLive(true);
      if (state === 'ended' || state === 'disconnected' || state === 'error' || state === 'monitoring' || state === 'checking' || state === 'backoff') setLive(false);
      setLiveSupervisor({state, detail: status.detail || 'Watching for the assigned account to go LIVE'});
    });
    const timer = window.setInterval(() => {
      void GetBackendStatus().then((status) => setLive(status.live)).catch(() => undefined);
    }, 1500);
    return () => {
      cancelled = true;
      cancelSetup();
      cancelLive();
      window.clearInterval(timer);
    };
  }, [authState.authorized, authState.tiktokUsername, refreshProfile]);

  useEffect(() => {
    if (!desktopRuntime || !authorizedExecutionIdentity) {
      executionSnapshotGeneration.current++;
      executionSnapshotInFlight.current = null;
      executionSnapshotRefreshPending.current = false;
      executionIdentity.current = '';
      dispatchExecution({type: 'clear'});
      if (!authorizedExecutionIdentity) setAuditEvents([]);
      return;
    }
    if (executionIdentity.current !== authorizedExecutionIdentity) {
      executionSnapshotGeneration.current++;
      executionSnapshotInFlight.current = null;
      executionSnapshotRefreshPending.current = false;
      executionIdentity.current = authorizedExecutionIdentity;
      dispatchExecution({type: 'clear'});
      setAuditEvents([]);
    }
    const cancelAudit = EventsOn('activity.audit', (event: TikTokAuditEvent) => {
      if (!event || event.simulated) return;
      setAuditEvents((current) => [event, ...current].slice(0, 15));
    });
    const cancelExecution = EventsOn('action.execution', (item: ActionExecutionItem) => {
      if (!item?.jobId || !executionStatusLabels[item.status]) return;
      dispatchExecution({type: 'execution', item});
    });
    const cancelEffectExecution = EventsOn('action.effect.execution', (item: ActionEffectExecutionItem) => {
      if (!item?.jobId || !executionStatusLabels[item.status]) return;
      dispatchExecution({type: 'effect', item});
    });
    const restoreSnapshot = () => { void refreshExecutionSnapshot(); };
    const restoreVisibleSnapshot = () => {
      if (document.visibilityState === 'visible') restoreSnapshot();
    };
    window.addEventListener('focus', restoreSnapshot);
    document.addEventListener('visibilitychange', restoreVisibleSnapshot);
    void refreshExecutionSnapshot();
    return () => {
      executionSnapshotGeneration.current++;
      executionSnapshotInFlight.current = null;
      executionSnapshotRefreshPending.current = false;
      cancelAudit();
      cancelExecution();
      cancelEffectExecution();
      window.removeEventListener('focus', restoreSnapshot);
      document.removeEventListener('visibilitychange', restoreVisibleSnapshot);
    };
  }, [authorizedExecutionIdentity, desktopRuntime, refreshExecutionSnapshot]);

  const restartLiveSupervisor = useCallback(async () => {
    if (connecting) return;
    if (!profile.username) throw new Error('Save your TikTok username on Setup first.');
    setConnecting(true);
    setLiveSupervisor({state: 'checking', detail: `Checking @${profile.username} now`});
    try {
      await ConnectLive(profile.username);
      notify('LIVE watcher restarted', `LiveFlow is checking @${profile.username} now and will connect automatically when LIVE starts.`);
    } catch (error) {
      notify('LIVE watcher failed', error instanceof Error ? error.message : String(error));
      throw error;
    } finally {
      setConnecting(false);
    }
  }, [connecting, notify, profile.username]);

  const downloadUpdate = useCallback(async () => {
    setUpdateBusy('download');
    setUpdateError('');
    try {
      const info = await DownloadLatestUpdate() as UpdateInfo;
      setUpdateInfo(info);
      notify('Update siap dipasang', `LiveFlow Studio ${info.latestVersion} sudah diunduh dan diverifikasi.`);
    } catch (error) {
      setUpdateError(publicErrorMessage(error));
    } finally {
      setUpdateBusy(null);
    }
  }, [notify]);

  const installUpdate = useCallback(async () => {
    setUpdateBusy('install');
    setUpdateError('');
    try {
      await InstallDownloadedUpdate();
    } catch (error) {
      setUpdateError(publicErrorMessage(error));
      setUpdateBusy(null);
    }
  }, []);

  const location = module === 'Actions' ? 'Actions & Events' : module === 'Overlays' ? overlayLocation : module;
  const page = module === 'Start'
    ? <StartPage auditEvents={visibleAuditEvents} authorized={authState.authorized} avatarUrl={profile.avatarUrl} connecting={connecting} executionItems={executionItems} live={live} liveSupervisor={liveSupervisor} nickname={profile.nickname} onLiveReconnect={() => void restartLiveSupervisor().catch((error) => console.error('TikTok LIVE watcher restart failed:', publicErrorMessage(error)))} username={profile.username}/>
    : module === 'Setup'
    ? <SetupPage accountEmail={authState.email} assignedUsername={authState.tiktokUsername} connecting={connecting} live={live} liveSupervisor={liveSupervisor} notify={notify} onConfigurationImported={tiktokCatalog.refresh} onLiveReconnect={restartLiveSupervisor} onLogout={logout} onSettingsSaved={(settings) => void refreshProfile(settings.tiktokUsername)} onUsernameChange={changeTikTokUsername}/>
    : module === 'Actions'
      ? <ActionsEventsPage auditEvents={visibleAuditEvents} executionItems={executionItems} notify={notify} tiktokCatalog={tiktokCatalog}/>
      : module === 'Overlays'
        ? <GoalsPage notify={notify} onLocationChange={setOverlayLocation}/>
        : module === 'Support'
          ? <SupportPage/>
      : <div className="module-placeholder"><h1>{module}</h1><p>This module uses the shared LiveFlow header and navigation. Its feature page will be implemented in a later stage.</p></div>;

  const updatePrompt = updateInfo?.available
    ? <UpdateModal busy={updateBusy} error={updateError} info={updateInfo} onClose={() => setUpdateInfo(null)} onDownload={() => void downloadUpdate()} onInstall={() => void installUpdate()}/>
    : null;

  if (authLoading || !authState.authorized) return <>
    <LoginPage loading={authLoading} onLogin={login} onLogout={logout} state={authState}/>
    <ToastStack items={toasts} onDismiss={dismissToast}/>
    {updatePrompt}
  </>;

  return <>
    <AppShell activeModule={module} avatarUrl={profile.avatarUrl} connecting={connecting} expiresAt={authState.expiresAt} giftCatalogCount={tiktokCatalog.catalog.gifts.length} giftCatalogError={tiktokCatalog.error} giftCatalogLoading={tiktokCatalog.loading} live={live} liveSupervisor={liveSupervisor} location={location} nickname={profile.nickname} onGiftRefresh={() => void tiktokCatalog.refresh()} onLiveReconnect={() => void restartLiveSupervisor().catch((error) => console.error('TikTok LIVE watcher restart failed:', publicErrorMessage(error)))} onLogout={() => void logout()} onNavigate={setModule} username={profile.username}>{page}</AppShell>
    <ToastStack items={toasts} onDismiss={dismissToast}/>
    {updatePrompt}
  </>;
}

export default App;
