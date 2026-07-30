import {useEffect, useMemo, useState, type ReactNode} from 'react';
import {
  AlertTriangle, BadgeDollarSign, Check, CircleHelp, Download, ExternalLink, Eye,
  EyeOff, Gamepad2, LoaderCircle, LogOut, RefreshCw, Save, Server,
  Settings2, ShieldCheck, Upload, Wifi,
} from 'lucide-react';
import type {SaweriaConnectionStatus, SetupSettings} from '../types';
import {
  CheckTikTokUsernameAccess, ExportSettings, GetBackendStatus, GetSetupSettings, ImportSettings,
  SaveSetupSettings, TestMinecraftConnection, TestOBSConnection,
  TestStreamerbotConnection,
} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';
import {hasWailsRuntime} from '../lib/wailsRuntime';
import {scrollElementIntoView} from '../lib/smoothScroll';
import {productionSetupSections, productionUI} from '../productionFeatures';
import {SectionSidebar, type SectionSidebarGroup, type SectionSidebarItem} from '../components/SectionSidebar';

type SetupPageProps = {
  accountEmail: string;
  assignedUsername: string;
  live: boolean;
  connecting: boolean;
  liveSupervisor: {state: string; detail: string};
  onLiveReconnect: () => Promise<void>;
  onLogout: () => Promise<void>;
  onSettingsSaved: (settings: SetupSettings) => void;
  notify: (title: string, detail: string) => void;
};
type UsernameAccess = {state: 'unknown' | 'checking' | 'allowed' | 'denied' | 'error'; message: string};

const defaults: SetupSettings = {
  tiktokUsername: '', autoConnectTikTokLive: true,
  saweriaStreamKey: '',
  obsAddress: '127.0.0.1', obsPort: 4455, obsPassword: '', streamerbotAddress: '127.0.0.1',
  streamerbotPort: 8080, streamerbotEndpoint: '/', streamerbotPassword: '', minecraftPlayer: '@a',
  minecraftAddress: '127.0.0.1', minecraftPort: 4567, minecraftKey: '', useLocalizedGiftNames: true,
  publicOverlayURL: '',
  useDisplayNames: true, processFirstEmoteOnly: true, queueKeystrokesByScreen: true,
  tiktokLanguage: 'en-US',
};

const allSections = [
  ['connect', 'TikTok LIVE link'], ['saweria', 'Saweria Events'], ['obs', 'OBS Connection'], ['streamerbot', 'Streamer.bot Connection'],
  ['minecraft', 'Minecraft Connection'],
  ['account', 'Account access'], ['transfer', 'Configuration transfer'],
  ['advanced', 'Runtime preferences'], ['debug', 'Diagnostic tools'],
] as const;

const sections = allSections.filter(([id]) => productionSetupSections.has(id));
const setupNavigationItems: SectionSidebarItem[] = sections.map(([id, label]) => ({id, label}));
const setupNavigationGroups: SectionSidebarGroup[] = [{
  id: 'setup',
  title: 'Setup',
  icon: <Settings2 size={16}/>,
  items: setupNavigationItems,
}];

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
    <label><span>{credentialLabel}</span><span className="password-input"><input type={showPassword ? 'text' : 'password'} value={password} onChange={(event) => onPassword(event.target.value)} placeholder={credentialPlaceholder}/><button aria-label={`${showPassword ? 'Hide' : 'Show'} ${kind} credential`} onClick={() => setShowPassword((value) => !value)} type="button">{showPassword ? <EyeOff size={16}/> : <Eye size={16}/>}</button></span><small>LiveFlow Studio writes this value to local SQLite only after Save settings is pressed.</small></label>
    {extraField && <div className="connection-extra-field">{extraField}</div>}
    <button className="secondary-button" disabled={testing} onClick={onTest} type="button">{testing ? <LoaderCircle className="spin" size={16}/> : <Wifi size={16}/>} Test Connection</button>
  </div>;
}

export function SetupPage({accountEmail, assignedUsername, live, connecting, liveSupervisor, notify, onLiveReconnect, onLogout, onSettingsSaved}: SetupPageProps) {
  const [settings, setSettings] = useState<SetupSettings>(defaults);
  const [savedSettings, setSavedSettings] = useState<SetupSettings>(defaults);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [activeSection, setActiveSection] = useState('connect');
  const [testing, setTesting] = useState('');
  const [showSaweriaKey, setShowSaweriaKey] = useState(false);
  const [saweriaStatus, setSaweriaStatus] = useState<SaweriaConnectionStatus>({configured: false, connected: false, state: 'disabled', detail: 'Save a stream key to enable Saweria events.'});
  const [usernameAccess, setUsernameAccess] = useState<UsernameAccess>({state: 'unknown', message: 'Save Setup once to validate this assignment with Supabase.'});
  const dirty = useMemo(() => JSON.stringify(settings) !== JSON.stringify(savedSettings), [settings, savedSettings]);
  const draftUsername = settings.tiktokUsername.trim().replace(/^@+/, '').toLowerCase();
  const storedUsername = savedSettings.tiktokUsername.trim().replace(/^@+/, '').toLowerCase();
  const usernameChanged = draftUsername !== storedUsername;

  const patch = <K extends keyof SetupSettings>(key: K, value: SetupSettings[K]) => setSettings((current) => ({...current, [key]: value}));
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
    if (!hasWailsRuntime()) return;
    let cancelled = false;
    const refresh = () => void GetBackendStatus().then((status) => {
      if (!cancelled) setSaweriaStatus(((status as unknown as {saweria?: SaweriaConnectionStatus}).saweria) || {configured: false, connected: false, state: 'disabled', detail: 'Save a stream key to enable Saweria events.'});
    }).catch(() => undefined);
    refresh();
    const timer = window.setInterval(refresh, 1500);
    return () => {cancelled = true; window.clearInterval(timer);};
  }, []);

  useEffect(() => {
    if (!hasWailsRuntime() || !storedUsername) {
      setUsernameAccess({state: 'unknown', message: 'Save Setup once to validate this assignment with Supabase.'});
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
        const stored = await SaveSetupSettings(settings as unknown as domain.SetupSettings);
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

  const restartLiveWatcher = async () => {
    if (connecting) return;
    if (!settings.tiktokUsername.trim()) {
      notify('TikTok name required', 'Enter your TikTok @username first.');
      scrollToSection('connect');
      return;
    }
    if (settings.tiktokUsername.trim().replace(/^@/, '') !== savedSettings.tiktokUsername.trim().replace(/^@/, '')) {
      notify('Save TikTok name first', 'Save the username on Setup before loading TikTok data.');
      scrollToSection('connect');
      return;
    }
    try {
      if (!hasWailsRuntime()) {
        notify('Desktop app required', 'TikTok LIVE connections run from the Wails desktop application.');
        return;
      }
      await onLiveReconnect();
    } catch {/* The shared application notifier reports connection failures. */}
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
    scrollElementIntoView(`setup-${id}`);
  };
  const importConfiguration = async () => {
    if (!hasWailsRuntime()) {notify('Desktop app required', 'Open the Wails desktop application to choose a configuration file.'); return;}
    try {
      const result = await ImportSettings();
      if (!result.path) return;
      const stored = await GetSetupSettings();
      const loaded = {...defaults, ...stored} as SetupSettings;
      setSettings(loaded); setSavedSettings(loaded);
      const source = result.appVersion ? ` from LiveFlow Studio ${result.appVersion}` : '';
      const extras = result.formatVersion >= 2
        ? `, ${result.goals} goals, and ${result.overlayWidgets} overlay widgets`
        : '';
      notify('Settings imported', `${result.actions} actions, ${result.eventRules} events, ${result.timers} timers${extras} loaded${source}.`);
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
      <SectionSidebar
        activeGroupId="setup"
        activeItemId={activeSection}
        groups={setupNavigationGroups}
        onItemSelect={(_, item) => scrollToSection(item.id)}
      />

      <div className="setup-content">
        {productionUI.setupDesktopBanner && <div className="desktop-banner">Run LiveFlow Studio on Windows for direct access to local media, game integrations, and desktop controls.</div>}
        <header className="setup-heading"><div><h1>Setup</h1><p>Connect the services and local tools used by your LiveFlow workspace.</p></div><button className="save-settings-button" disabled={!dirty || saving || loading} onClick={save} type="button">{saving ? <LoaderCircle className="spin" size={17}/> : <Save size={17}/>}Save settings</button></header>

        {loading ? <div className="setup-loading"><LoaderCircle className="spin"/>Loading configuration...</div> : <>
          <section className="setup-card" id="setup-connect"><div className="setup-connect-grid"><div className="tiktok-name-field"><label><span>Authorized TikTok account <em>(Managed by Admin)</em></span><input readOnly value={settings.tiktokUsername} placeholder="Assigned @username"/></label><div className={`username-access ${usernameChanged ? 'unknown' : usernameAccess.state}`}>{usernameChanged || usernameAccess.state === 'unknown' ? <CircleHelp size={15}/> : usernameAccess.state === 'checking' ? <LoaderCircle className="spin" size={15}/> : usernameAccess.state === 'allowed' ? <ShieldCheck size={15}/> : <AlertTriangle size={15}/>}<span>{usernameChanged ? 'LiveFlow Studio is applying the latest account assignment.' : usernameAccess.message}</span></div></div><button className={`secondary-button live-button ${live ? 'connected' : ''}`} disabled={connecting} onClick={restartLiveWatcher} title={liveSupervisor.detail} type="button">{connecting ? <LoaderCircle className="spin" size={16}/> : <RefreshCw size={16}/>} {connecting ? 'Restarting...' : live ? 'Reconnect LIVE listener' : 'Check LIVE now'}</button></div><div className="integration-note"><Wifi size={20}/><span><strong>{live ? 'Connected to the LIVE room.' : liveSupervisor.state === 'backoff' ? 'Watcher is cooling down after TikTok throttled a check.' : liveSupervisor.state === 'checking' ? 'Checking the assigned account now.' : 'LIVE watcher is active.'}</strong> {liveSupervisor.detail || 'It starts automatically after login and connects when the assigned account goes LIVE.'}</span></div></section>

          <section className="setup-card" id="setup-saweria"><h2>Saweria Events</h2><p>Use one stream key for both Donation Alert and MediaShare. LiveFlow opens one lightweight realtime connection, separates both event types, and reconnects automatically.</p><div className="saweria-setup-grid"><label className="saweria-key-field"><span>Saweria stream key</span><span className="password-input"><input autoComplete="off" type={showSaweriaKey ? 'text' : 'password'} value={settings.saweriaStreamKey} onChange={(event) => patch('saweriaStreamKey', event.target.value)} placeholder="Paste the streamKey value from a Saweria overlay URL"/><button aria-label={`${showSaweriaKey ? 'Hide' : 'Show'} Saweria stream key`} onClick={() => setShowSaweriaKey((value) => !value)} type="button">{showSaweriaKey ? <EyeOff size={16}/> : <Eye size={16}/>}</button></span><small>Find it after <strong>streamKey=</strong> in either Saweria Alert or MediaShare overlay URL. It is saved per LiveFlow account in Windows Credential Manager, never exported, and never written to SQLite.</small></label><div className="saweria-status-panel"><div className="saweria-status-title"><BadgeDollarSign size={20}/><strong>Realtime listeners</strong></div><div className="saweria-status-row"><span>Donation Alert</span><em className={`saweria-state ${saweriaStatus.state}`}><span/>{saweriaStatus.connected ? 'Connected' : saweriaStatus.configured ? saweriaStatus.state : 'Disabled'}</em></div><div className="saweria-status-row"><span>MediaShare</span><em className={`saweria-state ${saweriaStatus.state}`}><span/>{saweriaStatus.connected ? 'Connected' : saweriaStatus.configured ? saweriaStatus.state : 'Disabled'}</em></div><small>{saweriaStatus.detail}</small></div></div><div className="integration-note"><Wifi size={20}/><span>No Start button is needed. An empty saved key disables Saweria; a saved key starts automatically after login and reconnects when needed.</span></div></section>

          {productionUI.setupOBS && <section className="setup-card" id="setup-obs"><h2>OBS Connection</h2><p>Give LiveFlow Actions permission to change scenes and control sources in OBS.</p><p>Use OBS 28 or newer and turn on its WebSocket server from Tools → WebSocket Server Settings.</p><ConnectionFields kind="OBS" address={settings.obsAddress} port={settings.obsPort} onAddress={(value) => patch('obsAddress', value)} onPort={(value) => patch('obsPort', value)} password={settings.obsPassword} onPassword={(value) => patch('obsPassword', value)} onTest={() => testConnection('OBS')} testing={testing === 'OBS'}/></section>}

          {productionUI.setupStreamerbot && <section className="setup-card" id="setup-streamerbot"><h2>Streamer.bot Connection</h2><p>Forward matched LiveFlow Events to automations managed by Streamer.bot.</p><p>Enable the Streamer.bot WebSocket server from its Servers/Clients section before testing.</p><ConnectionFields kind="Streamer.bot" address={settings.streamerbotAddress} port={settings.streamerbotPort} onAddress={(value) => patch('streamerbotAddress', value)} onPort={(value) => patch('streamerbotPort', value)} password={settings.streamerbotPassword} onPassword={(value) => patch('streamerbotPassword', value)} onTest={() => testConnection('Streamer.bot')} testing={testing === 'Streamer.bot'} extraField={<label><span>Endpoint</span><input value={settings.streamerbotEndpoint} onChange={(event) => patch('streamerbotEndpoint', event.target.value)} placeholder="/"/></label>}/></section>}

          <section className="setup-card" id="setup-minecraft"><h2>Minecraft Connection</h2><p>Route Action commands into a compatible Minecraft world or server.</p><div className="integration-note"><Gamepad2 size={22}/><span>Choose one command bridge for a session: either the local client mod or the server plugin.</span><ExternalLink size={16}/></div><ConnectionFields kind="Minecraft" address={settings.minecraftAddress} port={settings.minecraftPort} onAddress={(value) => patch('minecraftAddress', value)} onPort={(value) => patch('minecraftPort', value)} password={settings.minecraftKey} onPassword={(value) => patch('minecraftKey', value)} onTest={() => testConnection('Minecraft')} testing={testing === 'Minecraft'} extraField={<label><span>Command target</span><input value={settings.minecraftPlayer} onChange={(event) => patch('minecraftPlayer', event.target.value)} placeholder="@a"/><small>Server plugins use this value as the player context, including its original letter case.</small></label>}/></section>

          <section className="setup-card" id="setup-account"><h2>Account access</h2><div className="account-placeholder"><ShieldCheck size={32}/><div><strong>{accountEmail}</strong><p>Admin has linked this login to TikTok @{assignedUsername}. Windows Credential Manager protects the saved session on this computer.</p></div><button className="secondary-button" onClick={() => void onLogout()} type="button"><LogOut size={16}/>Logout</button></div></section>

          <section className="setup-card" id="setup-transfer"><h2>Configuration transfer</h2><p>Create a portable backup of this workspace or load one on another installation. LIVE activity and account credentials are excluded.</p><div className="button-row"><button className="secondary-button" onClick={importConfiguration} type="button"><Upload size={16}/>Load configuration file</button><button className="secondary-button" onClick={exportConfiguration} type="button"><Download size={16}/>Create backup file</button></div></section>

          <section className="setup-card" id="setup-advanced"><h2>Runtime preferences</h2><div className="advanced-list">{productionUI.setupLocalization && <><ToggleRow checked={settings.useLocalizedGiftNames} label="Show gift names in the selected TikTok language" onChange={(value) => patch('useLocalizedGiftNames', value)}/><ToggleRow checked={settings.useDisplayNames} label="Prefer viewer display names over @usernames" onChange={(value) => patch('useDisplayNames', value)}/><ToggleRow checked={settings.processFirstEmoteOnly} label="Match only the first emote found in each message" onChange={(value) => patch('processFirstEmoteOnly', value)}/></>}</div><p>Actions and effects run in parallel. Keystroke Actions are always kept in a single safe queue until each Action finishes.</p>{productionUI.setupLocalization && <label className="wide-field"><span>TikTok locale</span><input value={settings.tiktokLanguage} onChange={(event) => patch('tiktokLanguage', event.target.value)} placeholder="en-US"/><small>Enter a locale pair such as en-US or id-ID.</small></label>}</section>

          {productionUI.setupDebug && <section className="setup-card" id="setup-debug"><h2>Diagnostic tools</h2><div className="debug-box"><AlertTriangle size={25}/><div><strong>Open diagnostics when a connection or Action needs investigation.</strong><p>Incoming TikTok details stay in memory and are never written to a debug file.</p></div><button className="secondary-button" onClick={() => notify('Diagnostic monitor ready', 'Live Monitor shows redacted runtime summaries only.')} type="button"><Server size={16}/>Open Live Monitor</button></div></section>}

          <div className="settings-save-bar"><span>{dirty ? 'This workspace has changes waiting to be saved.' : 'The saved Setup matches every field above.'}</span><button className="save-settings-button" disabled={!dirty || saving} onClick={save} type="button">{saving ? <LoaderCircle className="spin" size={17}/> : <Save size={17}/>}Save settings</button></div>
        </>}
      </div>
    </div>

  </>;
}
