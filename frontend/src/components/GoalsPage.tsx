import {useEffect, useMemo, useRef, useState, type CSSProperties} from 'react';
import {ChevronLeft, ChevronRight, GalleryHorizontalEnd, LoaderCircle, Save, Target} from 'lucide-react';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import {AdjustGoal, GetGoalPresetSnapshot, SaveGoal, SaveGoalSettings, TestGoal} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';
import {useAsyncAction} from '../hooks/useAsyncAction';
import {copyToClipboard} from '../lib/clipboard';
import {scrollContainerToTop, scrollElementIntoView} from '../lib/smoothScroll';
import type {ActionItem, GoalAppearance, GoalOverlay, GoalSettings} from '../types';
import {Modal} from './Modal';
import {OverlayCardHeading, OverlayColorField, OverlayModalFooter, OverlayURLControls} from './OverlayControls';
import {OverlayGallery} from './OverlayGallery';
import {SectionSidebar, type SectionSidebarGroup} from './SectionSidebar';

const emptySettings: GoalSettings = {presetId: '', resetCustomOnConnect: true, pollMode: false};
const isCustom = (goal: GoalOverlay) => goal.metric.startsWith('custom');
const overlayNavigationGroups: SectionSidebarGroup[] = [
  {
    id: 'gallery',
    title: 'Overlay Gallery',
    icon: <GalleryHorizontalEnd size={16}/>,
    items: [
      {id: 'widget-gift-feed', label: 'Gift Feed'},
      {id: 'widget-chat', label: 'Chat'},
      {id: 'widget-top-gifter', label: 'Top Gifter'},
      {id: 'widget-top-liker', label: 'Top Liker'},
    ],
  },
  {
    id: 'goals',
    title: 'Goal Overlays',
    icon: <Target size={16}/>,
    items: [
      {id: 'goal-likes', label: 'Likes'},
      {id: 'goal-shares', label: 'Shares'},
      {id: 'goal-follows', label: 'Follows'},
      {id: 'goal-viewers', label: 'Viewer Count'},
      {id: 'goal-coins', label: 'Coins Earned'},
      {id: 'goal-subscribers', label: 'New Subscribers'},
      {id: 'goal-custom1', label: 'Custom Goal 1'},
      {id: 'goal-custom2', label: 'Custom Goal 2'},
      {id: 'goal-custom3', label: 'Custom Goal 3'},
    ],
  },
];

const editableGoalFields: Array<keyof GoalOverlay> = ['active', 'initialTarget', 'title', 'whenReached', 'increaseBy', 'actionId', 'style', 'appearance'];

function changedGoalFields(goal: GoalOverlay, saved?: GoalOverlay): Set<keyof GoalOverlay> {
  if (!saved) return new Set(editableGoalFields);
  return new Set(editableGoalFields.filter((field) => JSON.stringify(goal[field]) !== JSON.stringify(saved[field])));
}

const goalIsDirty = (goal: GoalOverlay, saved?: GoalOverlay) => changedGoalFields(goal, saved).size > 0;

export function GoalsPage({notify, onLocationChange}: {notify: (title: string, detail: string) => void; onLocationChange?: (location: string) => void}) {
  const [goals, setGoals] = useState<GoalOverlay[]>([]);
  const [savedGoals, setSavedGoals] = useState<GoalOverlay[]>([]);
  const [actions, setActions] = useState<ActionItem[]>([]);
  const [settings, setSettings] = useState<GoalSettings>(emptySettings);
  const [savedSettings, setSavedSettings] = useState<GoalSettings>(emptySettings);
  const [customValues, setCustomValues] = useState<Record<string, number>>({});
  const [customizing, setCustomizing] = useState<GoalOverlay | null>(null);
  const {busy: saving, run: runSaving} = useAsyncAction<string>('');
  const [loading, setLoading] = useState(true);
  const [activeCategory, setActiveCategory] = useState<'gallery' | 'goals'>('gallery');
  const [activeOverlayItem, setActiveOverlayItem] = useState('widget-gift-feed');
  const dirtyGoalFields = useRef(new Map<string, Set<keyof GoalOverlay>>());
  const presetIdRef = useRef('');
  const reloadGeneration = useRef(0);

  const reload = async () => {
    const generation = ++reloadGeneration.current;
    const snapshot = await GetGoalPresetSnapshot();
    if (generation !== reloadGeneration.current) return;
    const loadedGoals = snapshot.goals as GoalOverlay[];
    const loadedSettings = snapshot.settings as GoalSettings;
    const loadedActions = snapshot.actions as ActionItem[];
    presetIdRef.current = snapshot.presetId;
    setGoals(loadedGoals as GoalOverlay[]);
    setSavedGoals(loadedGoals as GoalOverlay[]);
    setSettings(loadedSettings as GoalSettings);
    setSavedSettings(loadedSettings as GoalSettings);
    setActions(loadedActions as ActionItem[]);
    dirtyGoalFields.current.clear();
  };

  useEffect(() => {
    let cancelled = false;
    void reload().catch((error) => !cancelled && notify('Goal Overlays could not be loaded', error instanceof Error ? error.message : String(error))).finally(() => !cancelled && setLoading(false));
    const cancelGoals = EventsOn('goals.updated', (incoming: GoalOverlay[]) => {
      if (!incoming.length || incoming[0].presetId !== presetIdRef.current) return;
      setSavedGoals(incoming);
      setGoals((current) => incoming.map((goal) => mergeGoalUpdate(current.find((item) => item.metric === goal.metric), goal, dirtyGoalFields.current.get(goal.metric))));
    });
    const cancelPreset = EventsOn('preset.changed', () => {
      reloadGeneration.current++;
      presetIdRef.current = '';
      dirtyGoalFields.current.clear();
      setLoading(true);
      setGoals([]);
      setSavedGoals([]);
      setActions([]);
      setSettings(emptySettings);
      setSavedSettings(emptySettings);
      setCustomValues({});
      setCustomizing(null);
      void reload()
        .catch((error) => !cancelled && notify('Preset Goals could not be loaded', error instanceof Error ? error.message : String(error)))
        .finally(() => !cancelled && setLoading(false));
    });
    return () => {cancelled = true; cancelGoals(); cancelPreset();};
  }, [notify]);

  useEffect(() => onLocationChange?.('Overlay Gallery'), [onLocationChange]);

  const updateGoal = (metric: string, patch: Partial<GoalOverlay>) => {
    setGoals((current) => current.map((goal) => {
      if (goal.metric !== metric) return goal;
      const next = {...goal, ...patch};
      const fields = changedGoalFields(next, savedGoals.find((saved) => saved.metric === metric));
      if (fields.size > 0) dirtyGoalFields.current.set(metric, fields);
      else dirtyGoalFields.current.delete(metric);
      return next;
    }));
  };
  const saveGoal = async (goal: GoalOverlay, appearance?: GoalAppearance) => {
    await runSaving(goal.metric, async () => {
      try {
        const saved = await SaveGoal(new domain.GoalOverlay({...goal, appearance: appearance ?? goal.appearance}));
        dirtyGoalFields.current.delete(goal.metric);
        setGoals((current) => current.map((item) => item.metric === goal.metric ? saved as GoalOverlay : item));
        setSavedGoals((current) => current.map((item) => item.metric === goal.metric ? saved as GoalOverlay : item));
        notify('Goal saved', `${goal.label} was saved to SQLite and sent to Cloudflare.`);
        setCustomizing(null);
      } catch (error) {
        notify('Goal was not saved', error instanceof Error ? error.message : String(error));
      }
    });
  };
  const saveSettings = async () => {
    await runSaving('settings', async () => {
      try {
        const saved = await SaveGoalSettings(new domain.GoalSettings(settings));
        setSettings(saved as GoalSettings);
        setSavedSettings(saved as GoalSettings);
        notify('Goal settings saved', 'Custom Goal settings were saved to SQLite.');
      } catch (error) {
        notify('Goal settings were not saved', error instanceof Error ? error.message : String(error));
      }
    });
  };
  const setProgress = async (goal: GoalOverlay, value: number) => {
    await runSaving(`adjust-${goal.metric}`, async () => {
      try {
        const adjusted = await AdjustGoal(goal.presetId, goal.metric, 'set', Math.max(0, Math.trunc(value))) as GoalOverlay;
        setGoals((current) => current.map((item) => item.metric === goal.metric ? mergeGoalUpdate(item, adjusted, dirtyGoalFields.current.get(goal.metric)) : item));
        if (isCustom(goal)) setCustomValues((current) => ({...current, [goal.metric]: adjusted.current}));
        notify('Goal value updated', `${goal.label} value was updated.`);
      } catch (error) {
        notify('Goal progress was not updated', error instanceof Error ? error.message : String(error));
      }
    });
  };
  const testGoal = async (goal: GoalOverlay) => {
    await runSaving(`test-${goal.metric}`, async () => {
      try {
        await TestGoal(goal.presetId, goal.metric);
        notify('Goal test sent', goal.url || goal.label);
      } catch (error) {
        notify('Goal test failed', error instanceof Error ? error.message : String(error));
      }
    });
  };
  const copyURL = async (goal: GoalOverlay) => {
    if (!goal.url) return;
    await copyToClipboard(goal.url);
    notify('Goal URL copied', goal.label);
  };

  const builtInGoals = useMemo(() => goals.filter((goal) => !isCustom(goal)), [goals]);
  const customGoals = useMemo(() => goals.filter(isCustom), [goals]);
  const settingsDirty = settings.resetCustomOnConnect !== savedSettings.resetCustomOnConnect || settings.pollMode !== savedSettings.pollMode;

  return (
    <div className="goals-layout">
      <SectionSidebar
        activeGroupId={activeCategory}
        activeItemId={activeOverlayItem}
        groups={overlayNavigationGroups}
        onGroupSelect={(group) => {
          if (group.id !== 'gallery' && group.id !== 'goals') return;
          const firstItem = group.items[0];
          setActiveCategory(group.id);
          setActiveOverlayItem(firstItem?.id ?? '');
          onLocationChange?.(group.title);
          scrollContainerToTop(document.querySelector<HTMLElement>('.content-shell'));
        }}
        onItemSelect={(group, item) => {
          if (group.id !== 'gallery' && group.id !== 'goals') return;
          setActiveCategory(group.id);
          setActiveOverlayItem(item.id);
          onLocationChange?.(group.title);
          window.requestAnimationFrame(() => scrollElementIntoView(item.id));
        }}
      />

      <main className="goals-page"><div className="overlay-category-content" key={activeCategory}>
      {activeCategory === 'gallery' ? <OverlayGallery goalURL={goals[0]?.url ?? ''} onNotify={notify}/> : <>
      <section className="goals-intro">
        <div className="goals-intro-heading"><h1>Goal Overlays</h1></div>
        <p>Build on-stream milestones for Likes, Shares, Follows, viewers, coins, subscribers, or your own custom counter.</p>
        <p>LiveFlow Studio tracks room progress locally and sends only the latest display snapshot to each permanent Cloudflare URL.</p>
        {!loading && goals.length > 0 && !goals[0].url && <div className="goals-warning">An authorized TikTok assignment is required before LiveFlow Studio can create public Goal URLs.</div>}
      </section>

      {loading ? <div className="goals-loading"><LoaderCircle className="spin" size={20}/> Loading Goal Overlays...</div> : builtInGoals.map((goal) => (
        <GoalCard key={goal.metric} goal={goal} actions={actions} dirty={goalIsDirty(goal, savedGoals.find((saved) => saved.metric === goal.metric))} saving={saving} onChange={(patch) => updateGoal(goal.metric, patch)} onCopy={() => void copyURL(goal)} onCustomize={() => setCustomizing(goal)} onSave={() => void saveGoal(goal)} onTest={() => void testGoal(goal)}/>
      ))}

      {!loading && <section className="custom-goals-heading">
        <h2>Custom Goals</h2>
        <p>Adjust these flexible counters by hand or let the <strong>Adjust a Custom Goal</strong> effect update them during a LIVE session.</p>
        <div className="goal-general-settings">
          <h3>Room behavior</h3>
          <label><input type="checkbox" checked={settings.resetCustomOnConnect} onChange={(event) => setSettings((current) => ({...current, resetCustomOnConnect: event.target.checked}))}/> Start each new LIVE room from the saved initial values</label>
          <label><input type="checkbox" checked={settings.pollMode} onChange={(event) => setSettings((current) => ({...current, pollMode: event.target.checked}))}/> When one custom goal completes, return every custom goal to its initial value</label>
          <button className="goal-save-button" disabled={!settingsDirty || saving === 'settings'} onClick={() => void saveSettings()} type="button">{saving === 'settings' ? <LoaderCircle className="spin" size={15}/> : <Save size={15}/>} Save settings</button>
        </div>
      </section>}

      {customGoals.map((goal) => (
        <GoalCard key={goal.metric} goal={goal} actions={actions} dirty={goalIsDirty(goal, savedGoals.find((saved) => saved.metric === goal.metric))} saving={saving} onChange={(patch) => updateGoal(goal.metric, patch)} onCopy={() => void copyURL(goal)} onCustomize={() => setCustomizing(goal)} onSave={() => void saveGoal(goal)} onTest={() => void testGoal(goal)} customControl={{value: customValues[goal.metric] ?? goal.current, onValue: (value) => setCustomValues((current) => ({...current, [goal.metric]: value})), onSet: () => void setProgress(goal, customValues[goal.metric] ?? goal.current)}}/>
      ))}

      {customizing && <GoalCustomizeModal goal={customizing} saving={saving === customizing.metric} onClose={() => setCustomizing(null)} onSave={(appearance) => saveGoal(customizing, appearance)}/>}
      </>}
      </div></main>
    </div>
  );
}

type GoalCardProps = {
  goal: GoalOverlay;
  actions: ActionItem[];
  dirty: boolean;
  saving: string;
  onChange: (patch: Partial<GoalOverlay>) => void;
  onCopy: () => void;
  onCustomize: () => void;
  onSave: () => void;
  onTest: () => void;
  customControl?: {value: number; onValue: (value: number) => void; onSet: () => void};
};

function GoalCard({goal, actions, dirty, saving, onChange, onCopy, onCustomize, onSave, onTest, customControl}: GoalCardProps) {
  const busy = saving === goal.metric;
  return <section className="goal-card" id={`goal-${goal.metric}`}>
    <div className="goal-card-title">
      <OverlayCardHeading title={goal.label} active={goal.active} saving={busy} saveDisabled={!dirty || !goal.title.trim()} className="goal-card-heading" onActiveChange={(active) => onChange({active})} onSave={onSave}/>
      {customControl && <div className="goal-manual-control"><label>Manual progress:<input disabled={!goal.active} type="number" min="0" value={customControl.value} onChange={(event) => customControl.onValue(Number(event.target.value))}/></label><button disabled={!goal.active || saving === `adjust-${goal.metric}`} onClick={customControl.onSet} type="button">Apply</button></div>}
    </div>
    <div className="goal-config-grid goal-config-header"><span>Starting target:</span><span>Overlay label:</span><span>After completion:</span><span>Completion Action:</span></div>
    <div className="goal-config-grid">
      <input aria-label={`${goal.label} initial target`} type="number" min="1" value={goal.initialTarget} onChange={(event) => onChange({initialTarget: Math.max(1, Number(event.target.value))})}/>
      <input aria-label={`${goal.label} title`} maxLength={100} value={goal.title} onChange={(event) => onChange({title: event.target.value})}/>
      <div className="goal-reached-control"><select value={goal.whenReached} onChange={(event) => onChange({whenReached: event.target.value as GoalOverlay['whenReached']})}><option value="keep">Leave the target as-is</option><option value="increase">Raise the target by</option><option value="double">Multiply the target by two</option><option value="hide">Hide the overlay</option></select>{goal.whenReached === 'increase' && <input aria-label={`${goal.label} increase amount`} type="number" min="1" value={goal.increaseBy} onChange={(event) => onChange({increaseBy: Math.max(1, Number(event.target.value))})}/>}</div>
      <select value={goal.actionId} onChange={(event) => onChange({actionId: event.target.value})}><option value="">Select...</option>{actions.filter((action) => action.enabled).map((action) => <option key={action.id} value={action.id}>{action.name}</option>)}</select>
    </div>
    <OverlayURLControls className="goal-url-row" url={goal.url} active={goal.active} testing={saving === `test-${goal.metric}`} onCopy={onCopy} onTest={onTest} onCustomize={onCustomize}/>
    <div className="goal-preview-row"><button aria-label="Previous goal style" disabled={goal.style <= 1} onClick={() => onChange({style: Math.max(1, goal.style - 1)})} type="button"><ChevronLeft size={18}/></button><GoalPreview goal={goal}/><button aria-label="Next goal style" disabled={goal.style >= 7} onClick={() => onChange({style: Math.min(7, goal.style + 1)})} type="button"><ChevronRight size={18}/></button><span>Style: {goal.style}/7</span></div>
  </section>;
}

function mergeGoalUpdate(draft: GoalOverlay | undefined, incoming: GoalOverlay, dirtyFields?: Set<keyof GoalOverlay>): GoalOverlay {
  if (!draft) return incoming;
  const merged = {...incoming, url: draft.url || incoming.url};
  dirtyFields?.forEach((field) => {
    (merged as unknown as Record<keyof GoalOverlay, GoalOverlay[keyof GoalOverlay]>)[field] = draft[field];
  });
  return merged;
}

function GoalPreview({goal}: {goal: GoalOverlay}) {
  const percentage = Math.min(100, Math.max(0, goal.current / Math.max(1, goal.target) * 100));
  const style = {'--preview-progress': goal.appearance.progressColor, '--preview-remaining': goal.appearance.remainingColor, '--preview-background': goal.appearance.backgroundColor, '--preview-font': goal.appearance.fontColor} as CSSProperties;
  return <div className={`goal-preview preview-style-${goal.style}${goal.appearance.parallelogram ? ' preview-parallelogram' : ''}`} style={style}><div className="goal-preview-header">{goal.appearance.showTitle && <strong>{goal.title}</strong>}<span className="goal-preview-data"><b>{goal.current.toLocaleString()}</b><i>/</i><b>{goal.target.toLocaleString()}</b>{goal.unit && <small>{goal.unit}</small>}</span></div><div className="goal-preview-track"><i style={{width: `${percentage}%`}}/><span>{Math.round(percentage)}%</span></div></div>;
}

function GoalCustomizeModal({goal, saving, onClose, onSave}: {goal: GoalOverlay; saving: boolean; onClose: () => void; onSave: (appearance: GoalAppearance) => Promise<void>}) {
  const [appearance, setAppearance] = useState<GoalAppearance>({...goal.appearance});
  const update = <K extends keyof GoalAppearance>(key: K, value: GoalAppearance[K]) => setAppearance((current) => ({...current, [key]: value}));
  const dirty = JSON.stringify(appearance) !== JSON.stringify(goal.appearance);
  const footer = <OverlayModalFooter dirty={dirty} saving={saving} saveLabel="Save appearance" onCancel={onClose} onSave={() => void onSave(appearance)}/>;
  return <Modal title={`${goal.label} Display Design`} onClose={onClose} footer={footer} className="goal-customize-modal"><div className="goal-customize-form">
    <OverlayColorField label="Background color" value={appearance.backgroundColor} pickerFallback="#178bbd" spanClassName="goal-color-field" onChange={(value) => update('backgroundColor', value)}/><OverlayColorField label="Percentage text color" value={appearance.percentageColor} pickerFallback="#178bbd" spanClassName="goal-color-field" onChange={(value) => update('percentageColor', value)}/><OverlayColorField label="Filled progress color" value={appearance.progressColor} pickerFallback="#178bbd" spanClassName="goal-color-field" onChange={(value) => update('progressColor', value)}/><OverlayColorField label="Unfilled track color" value={appearance.remainingColor} pickerFallback="#178bbd" spanClassName="goal-color-field" onChange={(value) => update('remainingColor', value)}/>
    <label className="goal-custom-check"><span>Display the overlay title</span><input type="checkbox" checked={appearance.showTitle} onChange={(event) => update('showTitle', event.target.checked)}/></label>
    <label className="goal-custom-check"><span>Use a slanted progress bar</span><input type="checkbox" checked={appearance.parallelogram} onChange={(event) => update('parallelogram', event.target.checked)}/></label>
    <GoalPreview goal={{...goal, appearance}}/>
  </div></Modal>;
}
