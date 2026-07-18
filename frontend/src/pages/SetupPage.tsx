import {useEffect, useMemo, useState, type ReactNode} from 'react';
import {
  AlertTriangle, Check, ChevronRight, CircleHelp, Download, ExternalLink, Eye,
  EyeOff, Gamepad2, Link2, LoaderCircle, LogOut, RotateCcw, Save, Server,
  Settings2, ShieldCheck, Sparkles, Upload, Wifi, X,
} from 'lucide-react';
import type {SetupSettings, ToastItem} from '../types';
import {
  CheckTikTokUsernameAccess, ExportSettings, GetSetupSettings, ImportSettings,
  ResetAllPoints, SaveSetupSettings, TestMinecraftConnection, TestOBSConnection,
  TestStreamerbotConnection,
} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';

type SetupPageProps = {
  accountEmail: string;
  assignedUsername: string;
  live: boolean;
  connecting: boolean;
  onLiveToggle: () => Promise<void>;
  onLogout: () => Promise<void>;
  onSettingsSaved: (settings: SetupSettings) => void;
};
type UsernameAccess = {state: 'unknown' | 'checking' | 'allowed' | 'denied' | 'error'; message: string};

const defaults: SetupSettings = {
  tiktokUsername: '', currencyName: 'Points', pointsPerCoinEnabled: true, pointsPerCoin: 1,
  pointsPerShareEnabled: false, pointsPerShare: 3, pointsPerChatMinuteEnabled: false,
  pointsPerChatMinute: 0.5, subscriberBonusPercent: 0, levelPoints: 50, levelMultiplier: 1,
  obsAddress: '127.0.0.1', obsPort: 4455, obsPassword: '', streamerbotAddress: '127.0.0.1',
  streamerbotPort: 8080, streamerbotEndpoint: '/', streamerbotPassword: '', minecraftPlayer: '@a',
  minecraftAddress: '127.0.0.1', minecraftPort: 4567, minecraftKey: '', useLocalizedGiftNames: true,
  publicOverlayURL: '',
  useDisplayNames: true, processFirstEmoteOnly: true, queueKeystrokesByScreen: true,
  tiktokLanguage: 'en-US',
};

const sections = [
  ['connect', 'Connect TikTok Account'], ['points', 'Points System'], ['subscriber', 'Subscriber Bonus'],
  ['levels', 'Level Settings'], ['obs', 'OBS Connection'], ['streamerbot', 'Streamer.bot Connection'],
  ['minecraft', 'Minecraft Connection'], ['reset', 'Reset Points'], ['pro', 'LiveFlow Pro 🚀'],
  ['account', 'Your Account'], ['transfer', 'Import / Export Settings'],
  ['advanced', 'Advanced Settings'], ['debug', 'Debug Options'],
] as const;

const hasWailsRuntime = () => Boolean((window as typeof window & {go?: unknown}).go);

function ToggleRow({checked, label, onChange, children}: {checked: boolean; label: string; onChange: (checked: boolean) => void; children?: ReactNode}) {
  return <div className="setup-toggle-row"><label className="setup-check"><input type="checkbox" checked={checked} onChange={(event) => onChange(event.target.checked)}/><span><Check size={15}/></span><strong>{label}</strong></label>{children}</div>;
}

function ConnectionFields({kind, address, port, onAddress, onPort, password, onPassword, onTest, testing, extraField}: {
  kind: string; address: string; port: number; onAddress: (value: string) => void; onPort: (value: number) => void;
  password: string; onPassword: (value: string) => void; onTest: () => void; testing: boolean; extraField?: ReactNode;
}) {
  const [showPassword, setShowPassword] = useState(false);
  const credentialLabel = kind === 'Minecraft' ? 'ServerTap Key' : 'Password';
  const credentialPlaceholder = kind === 'Minecraft' ? 'Required when useKeyAuth=true' : 'Optional credential';
  return <div className="connection-fields">
    <label><span>IP / Address</span><input value={address} onChange={(event) => onAddress(event.target.value)} placeholder="127.0.0.1"/></label>
    <label><span>Port</span><input type="number" min="1" max="65535" value={port} onChange={(event) => onPort(Number(event.target.value))}/></label>
    <label><span>{credentialLabel}</span><span className="password-input"><input type={showPassword ? 'text' : 'password'} value={password} onChange={(event) => onPassword(event.target.value)} placeholder={credentialPlaceholder}/><button aria-label={`${showPassword ? 'Hide' : 'Show'} ${kind} credential`} onClick={() => setShowPassword((value) => !value)} type="button">{showPassword ? <EyeOff size={16}/> : <Eye size={16}/>}</button></span><small>Saved locally in SQLite when you click Save settings.</small></label>
    {extraField && <div className="connection-extra-field">{extraField}</div>}
    <button className="secondary-button" disabled={testing} onClick={onTest} type="button">{testing ? <LoaderCircle className="spin" size={16}/> : <Wifi size={16}/>} Test Connection</button>
  </div>;
}

export function SetupPage({accountEmail, assignedUsername, live, connecting, onLiveToggle, onLogout, onSettingsSaved}: SetupPageProps) {
  const [settings, setSettings] = useState<SetupSettings>(defaults);
  const [savedSettings, setSavedSettings] = useState<SetupSettings>(defaults);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [activeSection, setActiveSection] = useState('connect');
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const [testing, setTesting] = useState('');
  const [confirmReset, setConfirmReset] = useState(false);
  const [usernameAccess, setUsernameAccess] = useState<UsernameAccess>({state: 'unknown', message: 'Save the TikTok username to verify access with Supabase.'});
  const dirty = useMemo(() => JSON.stringify(settings) !== JSON.stringify(savedSettings), [settings, savedSettings]);
  const draftUsername = settings.tiktokUsername.trim().replace(/^@+/, '').toLowerCase();
  const storedUsername = savedSettings.tiktokUsername.trim().replace(/^@+/, '').toLowerCase();
  const usernameChanged = draftUsername !== storedUsername;

  const patch = <K extends keyof SetupSettings>(key: K, value: SetupSettings[K]) => setSettings((current) => ({...current, [key]: value}));
  const notify = (title: string, detail: string) => {
    const toast = {id: crypto.randomUUID(), title, detail};
    setToasts((items) => [...items, toast]);
    window.setTimeout(() => setToasts((items) => items.filter((item) => item.id !== toast.id)), 3000);
  };

  useEffect(() => {
    let cancelled = false;
    const load = async () => {
      if (!hasWailsRuntime()) {
        setLoading(false);
        return;
      }
      try {
        const stored = await GetSetupSettings();
        if (!cancelled) {
          const loaded = {...defaults, ...stored, tiktokUsername: assignedUsername || stored.tiktokUsername} as SetupSettings;
          setSettings(loaded); setSavedSettings(loaded);
        }
      } catch (error) {
        if (!cancelled) notify('Setup could not be loaded', String(error));
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    void load();
    return () => {cancelled = true;};
  }, [assignedUsername]);

  useEffect(() => {
    if (!hasWailsRuntime() || !storedUsername) {
      setUsernameAccess({state: 'unknown', message: 'Save the TikTok username to verify access with Supabase.'});
      return;
    }
    let cancelled = false;
    setUsernameAccess({state: 'checking', message: `Checking @${storedUsername} with Supabase...`});
    void CheckTikTokUsernameAccess(storedUsername).then((result) => {
      if (!cancelled) setUsernameAccess({state: result.allowed ? 'allowed' : 'denied', message: result.message});
    }).catch((error) => {
      if (!cancelled) setUsernameAccess({state: 'error', message: String(error)});
    });
    return () => {cancelled = true;};
  }, [storedUsername]);

  const save = async () => {
    setSaving(true);
    try {
      if (hasWailsRuntime()) {
        const stored = await SaveSetupSettings(new domain.SetupSettings(settings));
        const normalized = {...defaults, ...stored} as SetupSettings;
        setSettings(normalized); setSavedSettings(normalized);
        onSettingsSaved(normalized);
        if (normalized.tiktokUsername) setUsernameAccess({state: 'allowed', message: `@${normalized.tiktokUsername} is allowed by Admin.`});
      } else {
        setSavedSettings(settings);
      }
      notify('Settings saved', 'All Setup changes were saved explicitly.');
    } catch (error) {
      const message = String(error);
      if (settings.tiktokUsername.trim()) setUsernameAccess({state: message.toLowerCase().includes('not allowed') ? 'denied' : 'error', message});
      notify('Settings were not saved', String(error));
    } finally {setSaving(false);}
  };

  const toggleLive = async () => {
    if (connecting) return;
    if (!settings.tiktokUsername.trim() && !live) {
      notify('TikTok name required', 'Enter your TikTok @username first.');
      scrollToSection('connect');
      return;
    }
    if (!live && settings.tiktokUsername.trim().replace(/^@/, '') !== savedSettings.tiktokUsername.trim().replace(/^@/, '')) {
      notify('Save TikTok name first', 'Save the username on Setup before loading TikTok data.');
      scrollToSection('connect');
      return;
    }
    try {
      if (!hasWailsRuntime()) {
        notify('Desktop app required', 'TikTok LIVE connections run from the Wails desktop application.');
        return;
      }
      await onLiveToggle();
      notify(live ? 'Disconnected' : 'TikTok LIVE connected', live ? 'The TikTok LIVE session was stopped.' : `Connected to @${savedSettings.tiktokUsername}.`);
    } catch (error) {
      notify('TikTok connection failed', String(error));
    }
  };

  const testConnection = async (name: string) => {
    setTesting(name);
    try {
      if (!hasWailsRuntime()) {
        await new Promise((resolve) => window.setTimeout(resolve, 450));
        notify(`${name} preview`, 'Connection tests run from the Wails desktop application.');
        return;
      }
      const result = name === 'OBS'
        ? await TestOBSConnection(settings.obsAddress, settings.obsPort, settings.obsPassword)
        : name === 'Streamer.bot'
          ? await TestStreamerbotConnection(settings.streamerbotAddress, settings.streamerbotPort, settings.streamerbotEndpoint)
          : await TestMinecraftConnection(settings.minecraftAddress, settings.minecraftPort, settings.minecraftKey);
      notify(result.success ? `${name} connected` : `${name} connection failed`, `${result.message} (${result.latencyMs} ms)`);
    } catch (error) {notify(`${name} connection failed`, String(error));}
    finally {setTesting('');}
  };
  const scrollToSection = (id: string) => {
    setActiveSection(id);
    document.getElementById(`setup-${id}`)?.scrollIntoView({behavior: 'smooth', block: 'start'});
  };
  const resetPoints = async () => {
    try {
      if (hasWailsRuntime()) await ResetAllPoints();
      setConfirmReset(false); notify('Points reset', 'All current point balances and levels were reset.');
    } catch (error) {notify('Points could not be reset', String(error));}
  };
  const importConfiguration = async () => {
    if (!hasWailsRuntime()) {notify('Desktop app required', 'Open the Wails desktop application to choose a configuration file.'); return;}
    try {
      const result = await ImportSettings();
      if (!result.path) return;
      const stored = await GetSetupSettings();
      const loaded = {...defaults, ...stored} as SetupSettings;
      setSettings(loaded); setSavedSettings(loaded);
      notify('Settings imported', `${result.actions} actions, ${result.eventRules} events, and ${result.timers} timers loaded.`);
    } catch (error) {notify('Import failed', String(error));}
  };
  const exportConfiguration = async () => {
    if (!hasWailsRuntime()) {notify('Desktop app required', 'Open the Wails desktop application to export configuration.'); return;}
    try {
      const path = await ExportSettings();
      if (path) notify('Settings exported', path);
    } catch (error) {notify('Export failed', String(error));}
  };

  return <>
    <div className="setup-layout">
      <aside className="setup-subnav">
        <button className="setup-subnav-title" type="button"><Settings2 size={16}/><span>Setup</span><ChevronRight size={16}/></button>
        <nav>{sections.map(([id, label]) => <button className={activeSection === id ? 'active' : ''} key={id} onClick={() => scrollToSection(id)} type="button">{label}</button>)}</nav>
        <div className="setup-side-footer"><button type="button"><Sparkles size={16}/>Upgrade to <strong>PRO</strong><ChevronRight size={16}/></button><button type="button"><CircleHelp size={16}/>Need help?</button></div>
      </aside>

      <div className="setup-content">
        <div className="desktop-banner">Get the free <strong>LiveFlow Desktop App</strong> for Windows to enjoy additional features and stability improvements!</div>
        <header className="setup-heading"><div><h1>Setup</h1><p>Here you can define the basic settings.</p></div><button className="save-settings-button" disabled={!dirty || saving || loading} onClick={save} type="button">{saving ? <LoaderCircle className="spin" size={17}/> : <Save size={17}/>}Save settings</button></header>

        {loading ? <div className="setup-loading"><LoaderCircle className="spin"/>Loading configuration...</div> : <>
          <section className="setup-card" id="setup-connect"><div className="setup-connect-grid"><div className="tiktok-name-field"><label><span>Your TikTok Name <em>(Assigned by Admin)</em></span><input readOnly value={settings.tiktokUsername} placeholder="TikTok @username"/></label><div className={`username-access ${usernameChanged ? 'unknown' : usernameAccess.state}`}>{usernameChanged || usernameAccess.state === 'unknown' ? <CircleHelp size={15}/> : usernameAccess.state === 'checking' ? <LoaderCircle className="spin" size={15}/> : usernameAccess.state === 'allowed' ? <ShieldCheck size={15}/> : <AlertTriangle size={15}/>}<span>{usernameChanged ? 'The account assignment is being applied.' : usernameAccess.message}</span></div></div><button className={`secondary-button live-button ${live ? 'connected' : ''}`} disabled={connecting} onClick={toggleLive} type="button">{connecting ? <LoaderCircle className="spin" size={16}/> : <Link2 size={16}/>} {live ? 'Disconnect TikTok LIVE' : 'Connect to TikTok LIVE'}</button></div></section>

          <section className="setup-card" id="setup-points"><h2>Points System</h2><label className="wide-field"><span>Name of your currency</span><input value={settings.currencyName} onChange={(event) => patch('currencyName', event.target.value)}/></label><div className="point-rates"><ToggleRow checked={settings.pointsPerCoinEnabled} label="Points per coin" onChange={(value) => patch('pointsPerCoinEnabled', value)}><input type="number" min="0" step="0.1" value={settings.pointsPerCoin} onChange={(event) => patch('pointsPerCoin', Number(event.target.value))}/></ToggleRow><ToggleRow checked={settings.pointsPerShareEnabled} label="Points per share" onChange={(value) => patch('pointsPerShareEnabled', value)}><input type="number" min="0" step="0.1" value={settings.pointsPerShare} onChange={(event) => patch('pointsPerShare', Number(event.target.value))}/></ToggleRow><ToggleRow checked={settings.pointsPerChatMinuteEnabled} label="Points per chat minute" onChange={(value) => patch('pointsPerChatMinuteEnabled', value)}><input type="number" min="0" step="0.1" value={settings.pointsPerChatMinute} onChange={(event) => patch('pointsPerChatMinute', Number(event.target.value))}/></ToggleRow></div></section>

          <section className="setup-card" id="setup-subscriber"><h2>Subscriber Bonus</h2><p>If you have subscribers, you can set a points multiplier for them.</p><p>Then your subscribers will get more points for their activities.</p><label className="wide-field"><span>Subscriber Bonus Ratio</span><span className="input-suffix"><input type="number" min="0" max="1000" value={settings.subscriberBonusPercent} onChange={(event) => patch('subscriberBonusPercent', Number(event.target.value))}/><em>%</em></span></label></section>

          <section className="setup-card" id="setup-levels"><h2>Level Settings</h2><p>Viewers increase their level by collecting points. The multiplier raises the required points with each level.</p><div className="two-field-grid"><label><span>Level Points</span><input type="number" min="1" value={settings.levelPoints} onChange={(event) => patch('levelPoints', Number(event.target.value))}/></label><label><span>Level Multiplier</span><input type="number" min="1" step="0.1" value={settings.levelMultiplier} onChange={(event) => patch('levelMultiplier', Number(event.target.value))}/></label></div><button className="text-button" onClick={() => notify('Level preview', `Level 2 requires approximately ${Math.round(settings.levelPoints * settings.levelMultiplier)} ${settings.currencyName}.`)} type="button">Show list of levels <ChevronRight size={14}/></button></section>

          <section className="setup-card" id="setup-obs"><h2>OBS Connection</h2><p>Control OBS to switch scenes and sources automatically from your Actions.</p><p>OBS 28 or newer is required. Enable the WebSocket Server in Tools → WebSocket Server Settings.</p><ConnectionFields kind="OBS" address={settings.obsAddress} port={settings.obsPort} onAddress={(value) => patch('obsAddress', value)} onPort={(value) => patch('obsPort', value)} password={settings.obsPassword} onPassword={(value) => patch('obsPassword', value)} onTest={() => testConnection('OBS')} testing={testing === 'OBS'}/></section>

          <section className="setup-card" id="setup-streamerbot"><h2>Streamer.bot Connection</h2><p>Trigger Streamer.bot Actions through your LiveFlow Actions &amp; Events.</p><p>Activate the WebSocket Server in Streamer.bot under Servers/Clients.</p><ConnectionFields kind="Streamer.bot" address={settings.streamerbotAddress} port={settings.streamerbotPort} onAddress={(value) => patch('streamerbotAddress', value)} onPort={(value) => patch('streamerbotPort', value)} password={settings.streamerbotPassword} onPassword={(value) => patch('streamerbotPassword', value)} onTest={() => testConnection('Streamer.bot')} testing={testing === 'Streamer.bot'} extraField={<label><span>Endpoint</span><input value={settings.streamerbotEndpoint} onChange={(event) => patch('streamerbotEndpoint', event.target.value)} placeholder="/"/></label>}/></section>

          <section className="setup-card" id="setup-minecraft"><h2>Minecraft Connection</h2><p>Control Minecraft to summon mobs or execute commands from your Actions.</p><div className="integration-note"><Gamepad2 size={22}/><span>Use either a local client mod or a compatible server plugin. Do not activate both at the same time.</span><ExternalLink size={16}/></div><ConnectionFields kind="Minecraft" address={settings.minecraftAddress} port={settings.minecraftPort} onAddress={(value) => patch('minecraftAddress', value)} onPort={(value) => patch('minecraftPort', value)} password={settings.minecraftKey} onPassword={(value) => patch('minecraftKey', value)} onTest={() => testConnection('Minecraft')} testing={testing === 'Minecraft'} extraField={<label><span>Player Name</span><input value={settings.minecraftPlayer} onChange={(event) => patch('minecraftPlayer', event.target.value)} placeholder="@a"/><small>Required for server plugins. Upper and lower case matter.</small></label>}/></section>

          <section className="setup-card" id="setup-reset"><h2>Reset Points</h2><p>Reset all current points and levels. This cannot be undone.</p><button className="danger-button" onClick={() => setConfirmReset(true)} type="button"><RotateCcw size={16}/>Erase all Points and Levels</button></section>

          <section className="setup-card pro-card" id="setup-pro"><div><span className="plan-pill">FREE</span><h2>LiveFlow Pro 🚀</h2><p>TikTok username access is managed remotely through Supabase.</p></div><div className="plan-features"><span><Check/>Actions &amp; Events</span><span><Check/>8 Overlay Screens</span><span><Check/>Event Simulator</span><span><Check/>In-memory event processing</span></div><button className="secondary-button" disabled type="button"><Sparkles size={16}/>Upgrade later</button></section>

          <section className="setup-card" id="setup-account"><h2>Your Account</h2><div className="account-placeholder"><ShieldCheck size={32}/><div><strong>{accountEmail}</strong><p>Your account is enabled by Admin for TikTok @{assignedUsername}. The login session is stored in Windows Credential Manager.</p></div><button className="secondary-button" onClick={() => void onLogout()} type="button"><LogOut size={16}/>Logout</button></div></section>

          <section className="setup-card" id="setup-transfer"><h2>Import / Export Settings</h2><p>Move the current profile configuration between desktop installations. Event data and point balances are never included.</p><div className="button-row"><button className="secondary-button" onClick={importConfiguration} type="button"><Upload size={16}/>Import Settings from file</button><button className="secondary-button" onClick={exportConfiguration} type="button"><Download size={16}/>Export Settings</button></div></section>

          <section className="setup-card" id="setup-advanced"><h2>Advanced Settings</h2><div className="advanced-list"><ToggleRow checked={settings.useLocalizedGiftNames} label="Use localized gift names in overlays" onChange={(value) => patch('useLocalizedGiftNames', value)}/><ToggleRow checked={settings.useDisplayNames} label="Use display names of users in overlays (instead of @handles)" onChange={(value) => patch('useDisplayNames', value)}/><ToggleRow checked={settings.processFirstEmoteOnly} label="Process only first emote of message by Actions & Events" onChange={(value) => patch('processFirstEmoteOnly', value)}/><ToggleRow checked={settings.queueKeystrokesByScreen} label="Queue keystrokes by action screen" onChange={(value) => patch('queueKeystrokesByScreen', value)}/></div><label className="wide-field"><span>TikTok Language</span><input value={settings.tiktokLanguage} onChange={(event) => patch('tiktokLanguage', event.target.value)} placeholder="en-US"/><small>Use a language-country code such as en-US or id-ID.</small></label></section>

          <section className="setup-card" id="setup-debug"><h2>Debug Options</h2><div className="debug-box"><AlertTriangle size={25}/><div><strong>Use these options only when troubleshooting.</strong><p>Debug mode never writes raw TikTok events to disk.</p></div><button className="secondary-button" onClick={() => notify('Debug monitor ready', 'Use Live Monitor to inspect redacted runtime summaries.')} type="button"><Server size={16}/>Open Live Monitor</button></div></section>

          <div className="settings-save-bar"><span>{dirty ? 'You have unsaved Setup changes.' : 'All Setup settings are saved.'}</span><button className="save-settings-button" disabled={!dirty || saving} onClick={save} type="button">{saving ? <LoaderCircle className="spin" size={17}/> : <Save size={17}/>}Save settings</button></div>
        </>}
      </div>
    </div>

    {confirmReset && <div className="confirm-backdrop"><div className="confirm-box"><h3>Erase all points and levels?</h3><p>This resets the current balance and level for every viewer.</p><div><button onClick={() => setConfirmReset(false)} type="button">Cancel</button><button className="danger-button compact-danger" onClick={resetPoints} type="button">Erase all</button></div></div></div>}
    <div className="toast-stack" aria-live="polite">{toasts.map((toast) => <div className="toast" key={toast.id}><Check size={16}/><span><strong>{toast.title}</strong><small>{toast.detail}</small></span><button aria-label="Dismiss notification" onClick={() => setToasts((items) => items.filter((item) => item.id !== toast.id))} type="button"><X size={14}/></button></div>)}</div>
  </>;
}
