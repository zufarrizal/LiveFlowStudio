import {useEffect, useMemo, useRef, useState, type CSSProperties} from 'react';
import {Check, ChevronLeft, ChevronRight, Clipboard, LoaderCircle, Play, RotateCcw, Save, Settings2} from 'lucide-react';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import {AdjustGoal, GetGoalSettings, ListActions, ListGoals, ResetAllGoals, SaveGoal, SaveGoalSettings, TestGoal} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';
import type {ActionItem, GoalAppearance, GoalOverlay, GoalSettings} from '../types';
import {useTransientMessage} from '../hooks/useTransientMessage';
import {Modal} from './Modal';
import {OverlayGallery} from './OverlayGallery';

const emptySettings: GoalSettings = {resetCustomOnConnect: true, pollMode: false};
const isCustom = (goal: GoalOverlay) => goal.metric.startsWith('custom');
type OverlayCategory = {
  id: string;
  label: string;
  expandable?: boolean;
  items?: Array<{label: string; metric: string}>;
};

const overlayCategories: OverlayCategory[] = [
  {id: 'gallery', label: 'Overlay Gallery'},
  {id: 'goals', label: 'Goal Overlays', expandable: true, items: [
    {label: 'Likes', metric: 'likes'},
    {label: 'Shares', metric: 'shares'},
    {label: 'Follows', metric: 'follows'},
    {label: 'Viewer Count', metric: 'viewers'},
    {label: 'Coins Earned', metric: 'coins'},
    {label: 'Channel Points Earned', metric: 'points'},
    {label: 'New Subscribers', metric: 'subscribers'},
    {label: 'Custom Goal 1', metric: 'custom1'},
    {label: 'Custom Goal 2', metric: 'custom2'},
    {label: 'Custom Goal 3', metric: 'custom3'},
  ]},
  {id: 'followers', label: 'Follower Count'},
  {id: 'countdown', label: 'Countdown Goals', expandable: true},
  {id: 'gifts', label: 'Gift Overlays', expandable: true},
  {id: 'last-x', label: 'Last X Overlays', expandable: true},
  {id: 'graphics', label: 'Graphic Overlays', expandable: true},
  {id: 'obs-docks', label: 'OBS Docks'},
  {id: 'gift-browser', label: 'Gift Browser'},
];

export function GoalsPage({onLocationChange}: {onLocationChange?: (location: string) => void}) {
  const [goals, setGoals] = useState<GoalOverlay[]>([]);
  const [actions, setActions] = useState<ActionItem[]>([]);
  const [settings, setSettings] = useState<GoalSettings>(emptySettings);
  const [savedSettings, setSavedSettings] = useState<GoalSettings>(emptySettings);
  const [customValues, setCustomValues] = useState<Record<string, number>>({});
  const [customizing, setCustomizing] = useState<GoalOverlay | null>(null);
  const [saving, setSaving] = useState('');
  const [loading, setLoading] = useState(true);
  const [confirmResetAll, setConfirmResetAll] = useState(false);
  const [activeCategory, setActiveCategory] = useState<'gallery' | 'goals'>('gallery');
  const [notice, setNotice] = useTransientMessage();
  const dirtyGoalFields = useRef(new Map<string, Set<keyof GoalOverlay>>());

  const reload = async () => {
    const [loadedGoals, loadedSettings, loadedActions] = await Promise.all([ListGoals(), GetGoalSettings(), ListActions()]);
    setGoals(loadedGoals as GoalOverlay[]);
    setSettings(loadedSettings as GoalSettings);
    setSavedSettings(loadedSettings as GoalSettings);
    setActions(loadedActions as ActionItem[]);
    dirtyGoalFields.current.clear();
  };

  useEffect(() => {
    let cancelled = false;
    void reload().catch((error) => !cancelled && setNotice(error instanceof Error ? error.message : String(error))).finally(() => !cancelled && setLoading(false));
    const cancelGoals = EventsOn('goals.updated', (incoming: GoalOverlay[]) => {
      setGoals((current) => incoming.map((goal) => mergeGoalUpdate(current.find((item) => item.metric === goal.metric), goal, dirtyGoalFields.current.get(goal.metric))));
    });
    return () => {cancelled = true; cancelGoals();};
  }, []);

  useEffect(() => onLocationChange?.('Overlay Gallery'), [onLocationChange]);

  const updateGoal = (metric: string, patch: Partial<GoalOverlay>) => {
    const fields = dirtyGoalFields.current.get(metric) ?? new Set<keyof GoalOverlay>();
    (Object.keys(patch) as Array<keyof GoalOverlay>).forEach((field) => fields.add(field));
    dirtyGoalFields.current.set(metric, fields);
    setGoals((current) => current.map((goal) => goal.metric === metric ? {...goal, ...patch} : goal));
  };
  const saveGoal = async (goal: GoalOverlay, appearance?: GoalAppearance) => {
    setSaving(goal.metric);
    try {
      const saved = await SaveGoal(new domain.GoalOverlay({...goal, appearance: appearance ?? goal.appearance}));
      dirtyGoalFields.current.delete(goal.metric);
      setGoals((current) => current.map((item) => item.metric === goal.metric ? saved as GoalOverlay : item));
      setNotice(`${goal.label} saved to SQLite and sent to Cloudflare.`);
      setCustomizing(null);
    } catch (error) {
      setNotice(error instanceof Error ? error.message : String(error));
    } finally {
      setSaving('');
    }
  };
  const saveSettings = async () => {
    setSaving('settings');
    try {
      const saved = await SaveGoalSettings(new domain.GoalSettings(settings));
      setSettings(saved as GoalSettings);
      setSavedSettings(saved as GoalSettings);
      setNotice('Custom Goal settings saved to SQLite.');
    } catch (error) {
      setNotice(error instanceof Error ? error.message : String(error));
    } finally {
      setSaving('');
    }
  };
  const adjustProgress = async (goal: GoalOverlay, operation: 'set' | 'reset', value = 0) => {
    setSaving(`adjust-${goal.metric}`);
    try {
      const adjusted = await AdjustGoal(goal.metric, operation, Math.max(0, Math.trunc(value))) as GoalOverlay;
      setGoals((current) => current.map((item) => item.metric === goal.metric ? mergeGoalUpdate(item, adjusted, dirtyGoalFields.current.get(goal.metric)) : item));
      if (isCustom(goal)) setCustomValues((current) => ({...current, [goal.metric]: adjusted.current}));
      setNotice(operation === 'reset' ? `${goal.label} progress reset to 0.` : `${goal.label} value updated.`);
    } catch (error) {
      setNotice(error instanceof Error ? error.message : String(error));
    } finally {
      setSaving('');
    }
  };
  const testGoal = async (goal: GoalOverlay) => {
    setSaving(`test-${goal.metric}`);
    try {
      await TestGoal(goal.metric);
      setNotice(`Test sent to ${goal.url || goal.label}.`);
    } catch (error) {
      setNotice(error instanceof Error ? error.message : String(error));
    } finally {
      setSaving('');
    }
  };
  const resetAllGoals = async () => {
    setSaving('reset-all');
    try {
      const resetGoals = await ResetAllGoals() as GoalOverlay[];
      setGoals((current) => resetGoals.map((goal) => mergeGoalUpdate(current.find((item) => item.metric === goal.metric), goal, dirtyGoalFields.current.get(goal.metric))));
      setCustomValues({});
      setConfirmResetAll(false);
      setNotice('All Goal Overlay progress reset to 0.');
    } catch (error) {
      setNotice(error instanceof Error ? error.message : String(error));
    } finally {
      setSaving('');
    }
  };
  const copyURL = async (goal: GoalOverlay) => {
    if (!goal.url) return;
    try {await navigator.clipboard.writeText(goal.url);} catch {/* clipboard can be unavailable in web preview */}
    setNotice(`${goal.label} URL copied.`);
  };

  const builtInGoals = useMemo(() => goals.filter((goal) => !isCustom(goal)), [goals]);
  const customGoals = useMemo(() => goals.filter(isCustom), [goals]);
  const settingsDirty = settings.resetCustomOnConnect !== savedSettings.resetCustomOnConnect || settings.pollMode !== savedSettings.pollMode;

  return (
    <div className="goals-layout">
      <aside className="setup-subnav goals-subnav">
        <nav>
          <ul className="goals-subnav-list">
            {overlayCategories.map((category) => (
              <li key={category.label}>
                <a aria-current={activeCategory === category.id ? 'page' : undefined} className={activeCategory === category.id ? 'active' : ''} href="#" onClick={(event) => {
                  if (category.id !== 'gallery' && category.id !== 'goals') return;
                  event.preventDefault();
                  setActiveCategory(category.id);
                  onLocationChange?.(category.label);
                }}>
                  <span>{category.label}</span>
                  <span className="goals-subnav-meta">
                    {category.expandable && <ChevronRight size={16}/>}
                  </span>
                </a>
                {activeCategory === category.id && category.items && <ul className="goals-subnav-items">
                  {category.items.map((item) => <li key={item.metric}>
                    <a href={`#goal-${item.metric}`}><span>{item.label}</span></a>
                  </li>)}
                </ul>}
              </li>
            ))}
          </ul>
        </nav>
      </aside>

      <main className="goals-page">
      {notice && <div className="goals-notice"><Check size={15}/>{notice}</div>}
      {activeCategory === 'gallery' ? <OverlayGallery goalURL={goals[0]?.url ?? ''} onNotice={setNotice}/> : <>
      <section className="goals-intro">
        <div className="goals-intro-heading"><h1>Goal Overlays</h1><button className="danger-button goal-reset-all" disabled={loading || Boolean(saving)} onClick={() => setConfirmResetAll(true)} type="button">{saving === 'reset-all' ? <LoaderCircle className="spin" size={15}/> : <RotateCcw size={15}/>} Reset All</button></div>
        <p>Define Like, Share, Follow, Viewer, Coin, Point, Subscriber, and Custom Goals as public progress indicators.</p>
        <p>Copy a Cloudflare URL into OBS Browser Source or TikTok LIVE Studio. Goal values stay in local SQLite; only transient snapshots are sent through the Cloudflare WebSocket.</p>
        {!loading && goals.length > 0 && !goals[0].url && <div className="goals-warning">Save an allowed TikTok username on Setup to generate public goal URLs.</div>}
      </section>

      {loading ? <div className="goals-loading"><LoaderCircle className="spin" size={20}/> Loading Goal Overlays...</div> : builtInGoals.map((goal) => (
        <GoalCard key={goal.metric} goal={goal} actions={actions} saving={saving} onChange={(patch) => updateGoal(goal.metric, patch)} onCopy={() => void copyURL(goal)} onCustomize={() => setCustomizing(goal)} onReset={() => void adjustProgress(goal, 'reset')} onSave={() => void saveGoal(goal)} onTest={() => void testGoal(goal)}/>
      ))}

      {!loading && <section className="custom-goals-heading">
        <h2>Custom Goals</h2>
        <p>Custom Goals can be changed manually here or controlled through the <strong>Control Custom Goal</strong> effect in Actions & Events.</p>
        <div className="goal-general-settings">
          <h3>Settings</h3>
          <label><input type="checkbox" checked={settings.resetCustomOnConnect} onChange={(event) => setSettings((current) => ({...current, resetCustomOnConnect: event.target.checked}))}/> Reset Custom Goals when starting a new stream</label>
          <label><input type="checkbox" checked={settings.pollMode} onChange={(event) => setSettings((current) => ({...current, pollMode: event.target.checked}))}/> Reset all Custom Goals when one goal has been reached (Poll Mode)</label>
          <button className="goal-save-button" disabled={!settingsDirty || saving === 'settings'} onClick={() => void saveSettings()} type="button">{saving === 'settings' ? <LoaderCircle className="spin" size={15}/> : <Save size={15}/>} Save settings</button>
        </div>
      </section>}

      {customGoals.map((goal) => (
        <GoalCard key={goal.metric} goal={goal} actions={actions} saving={saving} onChange={(patch) => updateGoal(goal.metric, patch)} onCopy={() => void copyURL(goal)} onCustomize={() => setCustomizing(goal)} onReset={() => void adjustProgress(goal, 'reset')} onSave={() => void saveGoal(goal)} onTest={() => void testGoal(goal)} customControl={{value: customValues[goal.metric] ?? goal.current, onValue: (value) => setCustomValues((current) => ({...current, [goal.metric]: value})), onSet: () => void adjustProgress(goal, 'set', customValues[goal.metric] ?? goal.current)}}/>
      ))}

      {customizing && <GoalCustomizeModal goal={customizing} saving={saving === customizing.metric} onClose={() => setCustomizing(null)} onSave={(appearance) => saveGoal(customizing, appearance)}/>}
      {confirmResetAll && <Modal title="Reset all Goal progress?" onClose={() => setConfirmResetAll(false)} className="goal-reset-modal" footer={<><button className="modal-button muted" disabled={saving === 'reset-all'} onClick={() => setConfirmResetAll(false)} type="button">Cancel</button><button className="danger-button compact-danger" disabled={saving === 'reset-all'} onClick={() => void resetAllGoals()} type="button">{saving === 'reset-all' ? 'Resetting...' : 'Reset All'}</button></>}><p>This resets all built-in and Custom Goal progress to 0. Goal configuration and appearance will not be changed.</p></Modal>}
      </>}
      </main>
    </div>
  );
}

type GoalCardProps = {
  goal: GoalOverlay;
  actions: ActionItem[];
  saving: string;
  onChange: (patch: Partial<GoalOverlay>) => void;
  onCopy: () => void;
  onCustomize: () => void;
  onReset: () => void;
  onSave: () => void;
  onTest: () => void;
  customControl?: {value: number; onValue: (value: number) => void; onSet: () => void};
};

function GoalCard({goal, actions, saving, onChange, onCopy, onCustomize, onReset, onSave, onTest, customControl}: GoalCardProps) {
  const busy = saving === goal.metric;
  return <section className="goal-card" id={`goal-${goal.metric}`}>
    <div className="goal-card-title"><h2>{goal.label}</h2><div className="goal-manual-control"><label className="goal-active-toggle"><input type="checkbox" checked={goal.active} onChange={(event) => onChange({active: event.target.checked})}/><span>{goal.active ? 'Active' : 'Non-active'}</span></label>{customControl && <><label>Change Value:<input disabled={!goal.active} type="number" min="0" value={customControl.value} onChange={(event) => customControl.onValue(Number(event.target.value))}/></label><button disabled={!goal.active || saving === `adjust-${goal.metric}`} onClick={customControl.onSet} type="button">Set</button></>}<button disabled={saving === `adjust-${goal.metric}`} onClick={onReset} type="button"><RotateCcw size={14}/> Reset progress</button><button className="goal-save-button" disabled={busy || !goal.title.trim()} onClick={onSave} type="button">{busy ? <LoaderCircle className="spin" size={15}/> : <Save size={15}/>} Save goal</button></div></div>
    <div className="goal-config-grid goal-config-header"><span>Goal:</span><span>Title:</span><span>When reached:</span><span>Action on reaching:</span></div>
    <div className="goal-config-grid">
      <input aria-label={`${goal.label} target`} type="number" min="1" value={goal.target} onChange={(event) => {const target = Math.max(1, Number(event.target.value)); onChange({target, initialTarget: target});}}/>
      <input aria-label={`${goal.label} title`} maxLength={100} value={goal.title} onChange={(event) => onChange({title: event.target.value})}/>
      <div className="goal-reached-control"><select value={goal.whenReached} onChange={(event) => onChange({whenReached: event.target.value as GoalOverlay['whenReached']})}><option value="keep">Keep Goal unchanged</option><option value="increase">Increase Goal</option><option value="double">Double Goal</option><option value="hide">Hide</option></select>{goal.whenReached === 'increase' && <input aria-label={`${goal.label} increase amount`} type="number" min="1" value={goal.increaseBy} onChange={(event) => onChange({increaseBy: Math.max(1, Number(event.target.value))})}/>}</div>
      <select value={goal.actionId} onChange={(event) => onChange({actionId: event.target.value})}><option value="">Select...</option>{actions.filter((action) => action.enabled).map((action) => <option key={action.id} value={action.id}>{action.name}</option>)}</select>
    </div>
    <div className="goal-url-row"><input readOnly value={goal.url}/><button disabled={!goal.url} onClick={onCopy} type="button"><Clipboard size={15}/> Copy URL</button><button disabled={!goal.active || !goal.url || saving === `test-${goal.metric}`} onClick={onTest} type="button"><Play size={15}/> Test</button><button onClick={onCustomize} type="button"><Settings2 size={15}/> Customize</button></div>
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
  const footer = <><button className="modal-button muted" disabled={saving} onClick={onClose} type="button">Cancel</button><button className="modal-button save" disabled={saving} onClick={() => void onSave(appearance)} type="button">{saving ? 'Saving...' : 'Save appearance'}</button></>;
  return <Modal title={`${goal.label} Overlay Settings`} onClose={onClose} footer={footer} className="goal-customize-modal"><div className="goal-customize-form">
    <label>Font<select value={appearance.font} onChange={(event) => update('font', event.target.value)}><option>Exo 2</option><option>Nunito</option><option>Arial</option><option>Impact</option><option>Georgia</option><option>Trebuchet MS</option></select></label>
    <label>Font Size<input type="number" min="10" max="160" value={appearance.fontSize} onChange={(event) => update('fontSize', Number(event.target.value))}/></label>
    <label>Font Line Spacing<input type="number" min="0" max="200" value={appearance.lineSpacing} onChange={(event) => update('lineSpacing', Number(event.target.value))}/></label>
    <label>Font Letter Spacing<input type="number" min="0" max="200" value={appearance.letterSpacing} onChange={(event) => update('letterSpacing', Number(event.target.value))}/></label>
    <label>Variation<select value={appearance.variation} onChange={(event) => update('variation', event.target.value)}><option value="default">Default</option><option value="bold">Bold</option><option value="light">Light</option><option value="uppercase">Uppercase</option></select></label>
    <ColorField label="Color Background" value={appearance.backgroundColor} onChange={(value) => update('backgroundColor', value)}/><ColorField label="Font Color" value={appearance.fontColor} onChange={(value) => update('fontColor', value)}/><ColorField label="Percentage Color" value={appearance.percentageColor} onChange={(value) => update('percentageColor', value)}/><ColorField label="Progress Color" value={appearance.progressColor} onChange={(value) => update('progressColor', value)}/><ColorField label="Remaining Color" value={appearance.remainingColor} onChange={(value) => update('remainingColor', value)}/>
    <label className="goal-custom-check"><span>Show Title</span><input type="checkbox" checked={appearance.showTitle} onChange={(event) => update('showTitle', event.target.checked)}/></label>
    <label className="goal-custom-check"><span>Parallelogram Shape</span><input type="checkbox" checked={appearance.parallelogram} onChange={(event) => update('parallelogram', event.target.checked)}/></label>
    <GoalPreview goal={{...goal, appearance}}/>
  </div></Modal>;
}

function ColorField({label, value, onChange}: {label: string; value: string; onChange: (value: string) => void}) {
  const color = /^#[0-9a-f]{6}$/i.test(value) ? value : '#178bbd';
  return <label>{label}<span className="goal-color-field"><input type="color" value={color} onChange={(event) => onChange(event.target.value)}/><input value={value} onChange={(event) => onChange(event.target.value)}/></span></label>;
}
