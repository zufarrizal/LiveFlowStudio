import {useEffect, useMemo, useRef, useState, type ReactNode} from 'react';
import {
  AlertTriangle, BadgeDollarSign, Check, CircleHelp, Download, ExternalLink, Eye,
  EyeOff, Gamepad2, LoaderCircle, LogOut, Pencil, RefreshCw, Save, Server,
  Settings2, ShieldCheck, Upload, Wifi,
} from 'lucide-react';
import type {SaweriaConnectionStatus, SetupSettings} from '../types';
import {
  CancelSettingsImport, CheckTikTokUsernameAccess, ConfirmSettingsImport, ExportSettings, GetBackendStatus, GetSetupSettings, PrepareSettingsImport,
  SaveSetupSettings, TestMinecraftConnection, TestOBSConnection,
  TestStreamerbotConnection,
} from '../../wailsjs/go/main/App';
import {domain} from '../../wailsjs/go/models';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import {hasWailsRuntime} from '../lib/wailsRuntime';
import {publicErrorMessage, redactSensitiveText} from '../lib/publicErrors';
import {scrollElementIntoView} from '../lib/smoothScroll';
import {productionSetupSections, productionUI} from '../productionFeatures';
import {SectionSidebar, type SectionSidebarGroup, type SectionSidebarItem} from '../components/SectionSidebar';
import {Modal} from '../components/Modal';
import {isValidTikTokUsername, normalizeTikTokUsername} from '../domain/tiktokUsername';

type SetupPageProps = {
  accountEmail: string;
  assignedUsername: string;
  live: boolean;
  connecting: boolean;
  liveSupervisor: {state: string; detail: string};
  onLiveReconnect: () => Promise<void>;
  onLogout: () => Promise<void>;
  onUsernameChange: (username: string) => Promise<void>;
  onConfigurationImported: () => Promise<void>;
  onSettingsSaved: (settings: SetupSettings) => void;
  notify: (title: string, detail: string) => void;
};
type UsernameAccess = {state: 'unknown' | 'checking' | 'allowed' | 'denied' | 'error'; message: string};
type ImportDialogState = {
  status: 'selecting' | 'preflight' | 'running' | 'success' | 'warning' | 'error' | 'cancelled';
  stage: string;
  detail: string;
  current: number;
  total: number;
  preview?: domain.ImportPreview;
  result?: domain.ImportResult;
};

const defaults: SetupSettings = {
  tiktokUsername: '', autoConnectTikTokLive: true,
  saweriaStreamKey: '', saweriaStreamKeyConfigured: false, clearSaweriaStreamKey: false,
  obsAddress: '127.0.0.1', obsPort: 4455, obsPassword: '', obsPasswordConfigured: false, clearObsPassword: false,
  streamerbotAddress: '127.0.0.1', streamerbotPort: 8080, streamerbotEndpoint: '/', streamerbotPassword: '', streamerbotPasswordConfigured: false, clearStreamerbotPassword: false, minecraftPlayer: '@a',
  minecraftAddress: '127.0.0.1', minecraftPort: 4567, minecraftKey: 'change_me', minecraftKeyConfigured: false, clearMinecraftKey: false, useLocalizedGiftNames: true,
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

function ConnectionFields({kind, address, port, onAddress, onPort, password, onPassword, credentialConfigured, clearCredential, onClearCredential, onTest, testing, extraField}: {
  kind: string; address: string; port: number; onAddress: (value: string) => void; onPort: (value: number) => void;
  password: string; onPassword: (value: string) => void; credentialConfigured: boolean; clearCredential: boolean;
  onClearCredential: (clear: boolean) => void; onTest: () => void; testing: boolean; extraField?: ReactNode;
}) {
  const [showPassword, setShowPassword] = useState(false);
  const serverTap = kind === 'Minecraft';
  const credentialLabel = serverTap ? 'ServerTap Key' : 'Password';
  const credentialPlaceholder = serverTap ? 'change_me' : 'Optional credential';
  return <div className="connection-fields">
    <label><span>IP / Address</span><input value={address} onChange={(event) => onAddress(event.target.value)} placeholder="127.0.0.1"/></label>
    <label><span>Port</span><input type="number" min="1" max="65535" value={port} onChange={(event) => onPort(Number(event.target.value))}/></label>
    <label><span>{credentialLabel}</span><span className={`password-input${serverTap ? ' always-visible' : ''}`}><input autoComplete={serverTap ? 'off' : 'new-password'} type={serverTap || showPassword ? 'text' : 'password'} value={password} onChange={(event) => {onPassword(event.target.value); if (event.target.value) onClearCredential(false);}} placeholder={credentialConfigured && !clearCredential && !serverTap ? 'Saved securely — enter only to replace' : credentialPlaceholder}/>{!serverTap && <button aria-label={`${showPassword ? 'Hide' : 'Show'} ${kind} credential`} onClick={() => setShowPassword((value) => !value)} type="button">{showPassword ? <EyeOff size={16}/> : <Eye size={16}/>}</button>}</span>{serverTap ? <small>Default: <strong>change_me</strong>. The saved key remains visible and can be changed to match ServerTap.</small> : <small>{clearCredential ? 'The saved credential will be removed when you save.' : credentialConfigured ? 'A credential is saved securely. Leave this field blank to keep it.' : 'No credential is currently saved.'} {(credentialConfigured || clearCredential) && <button className="credential-clear-button" onClick={() => onClearCredential(!clearCredential)} type="button">{clearCredential ? 'Keep saved credential' : 'Remove saved credential'}</button>}</small>}</label>
    {extraField && <div className="connection-extra-field">{extraField}</div>}
    <button className="secondary-button" disabled={testing} onClick={onTest} type="button">{testing ? <LoaderCircle className="spin" size={16}/> : <Wifi size={16}/>} Test Connection</button>
  </div>;
}

export function SetupPage({accountEmail, assignedUsername, live, connecting, liveSupervisor, notify, onConfigurationImported, onLiveReconnect, onLogout, onSettingsSaved, onUsernameChange}: SetupPageProps) {
  const [settings, setSettings] = useState<SetupSettings>(defaults);
  const [savedSettings, setSavedSettings] = useState<SetupSettings>(defaults);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [activeSection, setActiveSection] = useState('connect');
  const [testing, setTesting] = useState('');
  const [showSaweriaKey, setShowSaweriaKey] = useState(false);
  const [saweriaStatus, setSaweriaStatus] = useState<SaweriaConnectionStatus>({configured: false, connected: false, state: 'disabled', detail: 'Save a stream key to enable Saweria events.'});
  const [usernameAccess, setUsernameAccess] = useState<UsernameAccess>({state: 'unknown', message: 'Save Setup once to verify this account.'});
  const [importDialog, setImportDialog] = useState<ImportDialogState | null>(null);
  const [usernameDialogOpen, setUsernameDialogOpen] = useState(false);
  const [usernameDraft, setUsernameDraft] = useState('');
  const [usernameSaving, setUsernameSaving] = useState(false);
  const [usernameError, setUsernameError] = useState('');
  const assignedUsernameRef = useRef(assignedUsername);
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
          const loaded = {...defaults, ...stored, tiktokUsername: normalizeTikTokUsername(assignedUsernameRef.current) || stored.tiktokUsername} as SetupSettings;
          setSettings(loaded); setSavedSettings(loaded);
        }
      } catch (error) {
        if (!cancelled) notify('Setup could not be loaded', publicErrorMessage(error));
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    void load();
    return () => {cancelled = true;};
  }, []);

  useEffect(() => {
    const normalized = normalizeTikTokUsername(assignedUsername);
    assignedUsernameRef.current = assignedUsername;
    if (!normalized) return;
    setSettings((current) => ({...current, tiktokUsername: normalized}));
    setSavedSettings((current) => ({...current, tiktokUsername: normalized}));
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
      setUsernameAccess({state: 'unknown', message: 'Save Setup once to verify this account.'});
      return;
    }
    let cancelled = false;
    setUsernameAccess({state: 'checking', message: `Verifying @${storedUsername}...`});
    void CheckTikTokUsernameAccess(storedUsername).then((result) => {
      if (!cancelled) setUsernameAccess({state: result.allowed ? 'allowed' : 'denied', message: result.message});
    }).catch((error) => {
      if (!cancelled) setUsernameAccess({state: 'error', message: publicErrorMessage(error)});
    });
    return () => {cancelled = true;};
  }, [storedUsername]);

  useEffect(() => {
    if (!hasWailsRuntime()) return;
    return EventsOn('config.import.progress', (progress: {stage?: string; detail?: string; current?: number; total?: number}) => {
      setImportDialog((current) => current ? {
        ...current,
        stage: progress.stage || current.stage,
        detail: progress.detail || current.detail,
        current: Number(progress.current) || 0,
        total: Number(progress.total) || 0,
      } : current);
    });
  }, []);

  const save = async () => {
    setSaving(true);
    try {
      if (hasWailsRuntime()) {
        const stored = await SaveSetupSettings(settings as unknown as domain.SetupSettings);
        const normalized = {...defaults, ...stored} as SetupSettings;
        setSettings(normalized); setSavedSettings(normalized);
        onSettingsSaved(normalized);
        if (normalized.tiktokUsername) setUsernameAccess({state: 'allowed', message: `@${normalized.tiktokUsername} is verified for this account.`});
      } else {
        setSavedSettings(settings);
      }
      notify('Settings saved', 'All Setup changes were saved explicitly.');
    } catch (error) {
      const message = publicErrorMessage(error);
      if (settings.tiktokUsername.trim()) setUsernameAccess({state: message.toLowerCase().includes('not allowed') ? 'denied' : 'error', message});
      notify('Settings were not saved', message);
    } finally {setSaving(false);}
  };

  const openUsernameDialog = () => {
    setUsernameDraft(assignedUsername);
    setUsernameError('');
    setUsernameDialogOpen(true);
  };

  const changeUsername = async () => {
    const normalized = normalizeTikTokUsername(usernameDraft);
    if (!isValidTikTokUsername(normalized)) {
      setUsernameError('Use 2-24 letters, numbers, dots, or underscores.');
      return;
    }
    if (normalized === normalizeTikTokUsername(assignedUsername)) {
      setUsernameError('Enter a different TikTok username.');
      return;
    }
    setUsernameSaving(true);
    setUsernameError('');
    try {
      await onUsernameChange(normalized);
      setUsernameDialogOpen(false);
      notify('TikTok username changed', `LiveFlow Studio now uses @${normalized}.`);
    } catch (error) {
      setUsernameError(publicErrorMessage(error, 'The TikTok username could not be changed.'));
    } finally {
      setUsernameSaving(false);
    }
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
        notify('Desktop app required', 'TikTok LIVE connections run from the desktop application.');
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
        notify(`${name} preview`, 'Connection tests run from the desktop application.');
        return;
      }
      const result = name === 'OBS'
        ? await TestOBSConnection(settings.obsAddress, settings.obsPort, settings.obsPassword)
        : name === 'Streamer.bot'
          ? await TestStreamerbotConnection(settings.streamerbotAddress, settings.streamerbotPort, settings.streamerbotEndpoint)
          : await TestMinecraftConnection(settings.minecraftAddress, settings.minecraftPort, settings.minecraftKey);
      notify(result.success ? `${name} connected` : `${name} connection failed`, `${result.message} (${result.latencyMs} ms)`);
    } catch (error) {notify(`${name} connection failed`, publicErrorMessage(error));}
    finally {setTesting('');}
  };
  const scrollToSection = (id: string) => {
    setActiveSection(id);
    scrollElementIntoView(`setup-${id}`);
  };
  const importConfiguration = async () => {
    if (!hasWailsRuntime()) {notify('Desktop app required', 'Open the desktop application to choose a configuration file.'); return;}
    setImportDialog({status: 'selecting', stage: 'selecting', detail: 'Choose a LiveFlow Studio JSON configuration file.', current: 0, total: 0});
    try {
      const preview = await PrepareSettingsImport();
      if (!preview.path) {setImportDialog(null); return;}
      setImportDialog({status: 'preflight', stage: 'ready', detail: 'Review what will change before importing.', current: 0, total: preview.audioToDownload, preview});
    } catch (error) {
      const detail = publicErrorMessage(error, 'The configuration could not be inspected.');
      setImportDialog({status: 'error', stage: 'failed', detail, current: 0, total: 0});
    }
  };
  const confirmConfigurationImport = async () => {
    setImportDialog((current) => current ? {...current, status: 'running', stage: 'validating', detail: 'Validating configuration again...', current: 0} : current);
    try {
      const result = await ConfirmSettingsImport();
      let setupWarning = '';
      try {
        const stored = await GetSetupSettings();
        const loaded = {...defaults, ...stored} as SetupSettings;
        setSettings(loaded); setSavedSettings(loaded);
      } catch (error) {
        setupWarning = ` The Setup screen could not refresh: ${publicErrorMessage(error)}`;
      }
      const source = result.appVersion ? ` from LiveFlow Studio ${result.appVersion}` : '';
      const extras = result.formatVersion >= 2
        ? `, ${result.goals} goals, and ${result.overlayWidgets} overlay widgets`
        : '';
      const summary = `${result.actions} actions and ${result.eventRules} events${extras} loaded${source}. Actions remain disabled.${setupWarning}`;
      const warning = !result.runtimeReady || Boolean(setupWarning);
      setImportDialog({status: warning ? 'warning' : 'success', stage: warning ? 'warning' : 'complete', detail: warning ? `${summary} ${result.runtimeWarning || ''}`.trim() : summary, current: result.audioDownloaded, total: result.audioDownloaded, result});
      notify(warning ? 'Settings imported with a warning' : 'Settings imported', summary);
      void onConfigurationImported().catch((error) => notify('Gift catalog refresh failed', publicErrorMessage(error)));
    } catch (error) {
      const detail = publicErrorMessage(error, 'The configuration could not be imported.');
      const cancelled = /context canceled|cancelled|canceled/i.test(detail);
      setImportDialog((current) => ({status: cancelled ? 'cancelled' : 'error', stage: cancelled ? 'cancelled' : 'failed', detail: cancelled ? 'The import was cancelled before the configuration was replaced.' : detail, current: 0, total: 0, preview: current?.preview}));
    }
  };
  const cancelConfigurationImport = async () => {
    const running = importDialog?.status === 'running';
    if (running) setImportDialog((current) => current ? {...current, stage: 'cancelling', detail: 'Cancelling import...'} : current);
    await CancelSettingsImport();
    if (!running) setImportDialog(null);
  };
  const exportConfiguration = async () => {
    if (!hasWailsRuntime()) {notify('Desktop app required', 'Open the desktop application to export configuration.'); return;}
    try {
      const path = await ExportSettings();
      if (path) notify('Settings exported', path);
    } catch (error) {notify('Export failed', publicErrorMessage(error));}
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
          <section className="setup-card" id="setup-connect"><div className="setup-connect-grid"><div className="tiktok-name-field"><label><span>Active TikTok account <em>(Verified for this login)</em></span><input readOnly value={settings.tiktokUsername} placeholder="Account @username"/></label><div className={`username-access ${usernameChanged ? 'unknown' : usernameAccess.state}`}>{usernameChanged || usernameAccess.state === 'unknown' ? <CircleHelp size={15}/> : usernameAccess.state === 'checking' ? <LoaderCircle className="spin" size={15}/> : usernameAccess.state === 'allowed' ? <ShieldCheck size={15}/> : <AlertTriangle size={15}/>}<span>{usernameChanged ? 'LiveFlow Studio is applying the latest account username.' : redactSensitiveText(usernameAccess.message)}</span></div></div><button className={`secondary-button live-button ${live ? 'connected' : ''}`} disabled={connecting} onClick={restartLiveWatcher} title={redactSensitiveText(liveSupervisor.detail)} type="button">{connecting ? <LoaderCircle className="spin" size={16}/> : <RefreshCw size={16}/>}{connecting ? 'Restarting...' : live ? 'Reconnect LIVE listener' : 'Check LIVE now'}</button></div><div className="integration-note"><Wifi size={20}/><span><strong>{live ? 'Connected to the LIVE room.' : liveSupervisor.state === 'backoff' ? 'Watcher is cooling down after TikTok throttled a check.' : liveSupervisor.state === 'checking' ? 'Checking the account now.' : 'LIVE watcher is active.'}</strong> {redactSensitiveText(liveSupervisor.detail) || 'It starts automatically after login and connects when the account goes LIVE.'}</span></div></section>

          <section className="setup-card" id="setup-saweria"><h2>Saweria Events</h2><p>Use one stream key for both Donation Alert and MediaShare. LiveFlow receives both event types automatically and reconnects when needed.</p><div className="saweria-setup-grid"><label className="saweria-key-field"><span>Saweria stream key</span><span className="password-input"><input autoComplete="new-password" type={showSaweriaKey ? 'text' : 'password'} value={settings.saweriaStreamKey} onChange={(event) => {patch('saweriaStreamKey', event.target.value); if (event.target.value) patch('clearSaweriaStreamKey', false);}} placeholder={settings.saweriaStreamKeyConfigured && !settings.clearSaweriaStreamKey ? 'Saved securely — enter only to replace' : 'Paste the streamKey value from a Saweria overlay URL'}/><button aria-label={`${showSaweriaKey ? 'Hide' : 'Show'} Saweria stream key`} onClick={() => setShowSaweriaKey((value) => !value)} type="button">{showSaweriaKey ? <EyeOff size={16}/> : <Eye size={16}/>}</button></span><small>Find it after <strong>streamKey=</strong> in either Saweria Alert or MediaShare overlay URL. {settings.clearSaweriaStreamKey ? 'The saved key will be removed when you save.' : settings.saweriaStreamKeyConfigured ? 'A key is saved securely; leave this field blank to keep it.' : 'No key is currently saved.'} {(settings.saweriaStreamKeyConfigured || settings.clearSaweriaStreamKey) && <button className="credential-clear-button" onClick={() => patch('clearSaweriaStreamKey', !settings.clearSaweriaStreamKey)} type="button">{settings.clearSaweriaStreamKey ? 'Keep saved key' : 'Remove saved key'}</button>}</small></label><div className="saweria-status-panel"><div className="saweria-status-title"><BadgeDollarSign size={20}/><strong>Event connections</strong></div><div className="saweria-status-row"><span>Donation Alert</span><em className={`saweria-state ${saweriaStatus.state}`}><span/>{saweriaStatus.connected ? 'Connected' : saweriaStatus.configured ? saweriaStatus.state : 'Disabled'}</em></div><div className="saweria-status-row"><span>MediaShare</span><em className={`saweria-state ${saweriaStatus.state}`}><span/>{saweriaStatus.connected ? 'Connected' : saweriaStatus.configured ? saweriaStatus.state : 'Disabled'}</em></div><small>{redactSensitiveText(saweriaStatus.detail)}</small></div></div><div className="integration-note"><Wifi size={20}/><span>No Start button is needed. Use Remove saved key and Save settings to disable Saweria explicitly.</span></div></section>

          {productionUI.setupOBS && <section className="setup-card" id="setup-obs"><h2>OBS Connection</h2><p>Give LiveFlow Actions permission to change scenes and control sources in OBS.</p><p>Use OBS 28 or newer and turn on its WebSocket server from Tools → WebSocket Server Settings.</p><ConnectionFields kind="OBS" address={settings.obsAddress} port={settings.obsPort} onAddress={(value) => patch('obsAddress', value)} onPort={(value) => patch('obsPort', value)} password={settings.obsPassword} onPassword={(value) => patch('obsPassword', value)} credentialConfigured={settings.obsPasswordConfigured} clearCredential={settings.clearObsPassword} onClearCredential={(value) => patch('clearObsPassword', value)} onTest={() => testConnection('OBS')} testing={testing === 'OBS'}/></section>}

          {productionUI.setupStreamerbot && <section className="setup-card" id="setup-streamerbot"><h2>Streamer.bot Connection</h2><p>Forward matched LiveFlow Events to automations managed by Streamer.bot.</p><p>Enable the Streamer.bot WebSocket server from its Servers/Clients section before testing.</p><ConnectionFields kind="Streamer.bot" address={settings.streamerbotAddress} port={settings.streamerbotPort} onAddress={(value) => patch('streamerbotAddress', value)} onPort={(value) => patch('streamerbotPort', value)} password={settings.streamerbotPassword} onPassword={(value) => patch('streamerbotPassword', value)} credentialConfigured={settings.streamerbotPasswordConfigured} clearCredential={settings.clearStreamerbotPassword} onClearCredential={(value) => patch('clearStreamerbotPassword', value)} onTest={() => testConnection('Streamer.bot')} testing={testing === 'Streamer.bot'} extraField={<label><span>Endpoint</span><input value={settings.streamerbotEndpoint} onChange={(event) => patch('streamerbotEndpoint', event.target.value)} placeholder="/"/></label>}/></section>}

          <section className="setup-card" id="setup-minecraft"><h2>Minecraft Connection</h2><p>Route Action commands into a compatible Minecraft world or server.</p><div className="integration-note"><Gamepad2 size={22}/><span>Choose one command bridge for a session: either the local client mod or the server plugin.</span><ExternalLink size={16}/></div><ConnectionFields kind="Minecraft" address={settings.minecraftAddress} port={settings.minecraftPort} onAddress={(value) => patch('minecraftAddress', value)} onPort={(value) => patch('minecraftPort', value)} password={settings.minecraftKey} onPassword={(value) => patch('minecraftKey', value)} credentialConfigured={settings.minecraftKeyConfigured} clearCredential={settings.clearMinecraftKey} onClearCredential={(value) => patch('clearMinecraftKey', value)} onTest={() => testConnection('Minecraft')} testing={testing === 'Minecraft'} extraField={<label><span>Command target</span><input value={settings.minecraftPlayer} onChange={(event) => patch('minecraftPlayer', event.target.value)} placeholder="@a"/><small>Server plugins use this value as the player context, including its original letter case.</small></label>}/></section>

          <section className="setup-card" id="setup-account"><h2>Account access</h2><div className="account-placeholder"><ShieldCheck size={32}/><div><strong>{accountEmail}</strong><p>This login uses TikTok @{assignedUsername} and is approved for this installation. Network changes on the same device do not require a reset.</p></div><div className="account-actions"><button className="secondary-button" disabled={usernameSaving} onClick={openUsernameDialog} type="button"><Pencil size={16}/>Change username</button><button className="secondary-button" onClick={() => void onLogout()} type="button"><LogOut size={16}/>Logout</button></div></div></section>

          <section className="setup-card" id="setup-transfer"><h2>Configuration transfer</h2><p>Create a portable JSON backup of the active preset and shared workspace settings, or load one on another installation. Audio files are not exported; missing MyInstants audio is downloaded automatically during import. LIVE activity and account credentials are excluded.</p><div className="button-row"><button className="secondary-button" disabled={Boolean(importDialog)} onClick={importConfiguration} type="button"><Upload size={16}/>Load configuration file</button><button className="secondary-button" disabled={Boolean(importDialog)} onClick={exportConfiguration} type="button"><Download size={16}/>Create backup file</button></div></section>

          <section className="setup-card" id="setup-advanced"><h2>Runtime preferences</h2><div className="advanced-list">{productionUI.setupLocalization && <><ToggleRow checked={settings.useLocalizedGiftNames} label="Show gift names in the selected TikTok language" onChange={(value) => patch('useLocalizedGiftNames', value)}/><ToggleRow checked={settings.useDisplayNames} label="Prefer viewer display names over @usernames" onChange={(value) => patch('useDisplayNames', value)}/><ToggleRow checked={settings.processFirstEmoteOnly} label="Match only the first emote found in each message" onChange={(value) => patch('processFirstEmoteOnly', value)}/></>}</div><p>Actions and effects run in parallel. Keystroke Actions are always kept in a single safe queue until each Action finishes.</p>{productionUI.setupLocalization && <label className="wide-field"><span>TikTok locale</span><input value={settings.tiktokLanguage} onChange={(event) => patch('tiktokLanguage', event.target.value)} placeholder="en-US"/><small>Enter a locale pair such as en-US or id-ID.</small></label>}</section>

          {productionUI.setupDebug && <section className="setup-card" id="setup-debug"><h2>Diagnostic tools</h2><div className="debug-box"><AlertTriangle size={25}/><div><strong>Open diagnostics when a connection or Action needs investigation.</strong><p>Incoming TikTok details stay in memory and are never written to a debug file.</p></div><button className="secondary-button" onClick={() => notify('Diagnostic monitor ready', 'Live Monitor shows redacted runtime summaries only.')} type="button"><Server size={16}/>Open Live Monitor</button></div></section>}

          <div className="settings-save-bar"><span>{dirty ? 'This workspace has changes waiting to be saved.' : 'The saved Setup matches every field above.'}</span><button className="save-settings-button" disabled={!dirty || saving} onClick={save} type="button">{saving ? <LoaderCircle className="spin" size={17}/> : <Save size={17}/>}Save settings</button></div>
        </>}
      </div>
    </div>

    {importDialog && <ImportConfigurationModal state={importDialog} onCancel={() => void cancelConfigurationImport()} onConfirm={() => void confirmConfigurationImport()} onClose={() => setImportDialog(null)}/>}

    {usernameDialogOpen && <Modal className="username-change-modal" closeDisabled={usernameSaving} footer={<><button className="modal-button muted" disabled={usernameSaving} onClick={() => setUsernameDialogOpen(false)} type="button">Cancel</button><button className="modal-button save" disabled={usernameSaving || !isValidTikTokUsername(usernameDraft) || normalizeTikTokUsername(usernameDraft) === normalizeTikTokUsername(assignedUsername)} onClick={() => void changeUsername()} type="button">{usernameSaving ? <LoaderCircle className="spin" size={15}/> : <Save size={15}/>}Change username</button></>} onClose={() => setUsernameDialogOpen(false)} title="Change TikTok username">
      <div className="username-change-content"><p>Your email and device approval stay the same. LIVE monitoring and overlay URLs will switch to the new username.</p><label><span>New TikTok username</span><input autoFocus disabled={usernameSaving} onChange={(event) => {setUsernameDraft(event.target.value); setUsernameError('');}} placeholder="without @" value={usernameDraft}/><small>Use 2-24 letters, numbers, dots, or underscores.</small></label>{usernameError && <p className="username-change-error" role="alert">{redactSensitiveText(usernameError)}</p>}</div>
    </Modal>}

  </>;
}

function ImportConfigurationModal({state, onCancel, onConfirm, onClose}: {state: ImportDialogState; onCancel: () => void; onConfirm: () => void; onClose: () => void}) {
  const running = state.status === 'running';
  const selecting = state.status === 'selecting';
  const preflight = state.status === 'preflight';
  const progress = state.total > 0 ? Math.min(100, Math.round((state.current / state.total) * 100)) : state.stage === 'applying' ? 92 : state.stage === 'validating' ? 18 : 8;
  const footer = preflight
    ? <><button className="modal-button muted" onClick={onCancel} type="button">Cancel</button><button className="modal-button save" onClick={onConfirm} type="button">Import configuration</button></>
    : running
      ? <button className="modal-button muted" disabled={state.stage === 'cancelling'} onClick={onCancel} type="button">{state.stage === 'cancelling' ? 'Cancelling...' : 'Cancel import'}</button>
      : selecting ? undefined : <button className="modal-button save" onClick={onClose} type="button">Close</button>;
  const title = preflight ? 'Review configuration import' : running || selecting ? 'Importing configuration' : state.status === 'success' ? 'Configuration imported' : state.status === 'warning' ? 'Configuration imported with a warning' : state.status === 'cancelled' ? 'Import cancelled' : 'Import failed';
  const successful = state.status === 'success' || state.status === 'warning';
  return <Modal className={`config-import-modal ${state.status}`} closeDisabled={running || selecting} footer={footer} onClose={preflight ? onCancel : onClose} title={title}>
    {preflight && state.preview ? <>
      <div className="config-import-status preflight"><span className="config-import-icon"><ShieldCheck size={25}/></span><div><strong>{state.preview.fileName}</strong><p>Format {state.preview.formatVersion}{state.preview.appVersion ? ` · LiveFlow Studio ${state.preview.appVersion}` : ''}</p></div></div>
      <div className="config-import-preview-grid"><span><small>ACTIONS</small><strong>{state.preview.actions}</strong></span><span><small>EVENTS</small><strong>{state.preview.eventRules}</strong></span><span><small>AUDIO DOWNLOADS</small><strong>{state.preview.audioToDownload}</strong></span></div>
      <div className="config-import-notes"><p><Check size={15}/>An automatic JSON backup will be created before existing data is replaced.</p><p><ShieldCheck size={15}/>Global Actions will be disabled and running or queued Action jobs will be cancelled.</p><p><Download size={15}/>{state.preview.audioToDownload} missing MyInstants audio file{state.preview.audioToDownload === 1 ? '' : 's'} will be downloaded; {state.preview.audioReused} local file{state.preview.audioReused === 1 ? '' : 's'} can be reused.</p></div>
      {state.preview.mediaActionsDisabled > 0 && <div className="config-import-missing"><strong><AlertTriangle size={15}/>{state.preview.mediaActionsDisabled} Action{state.preview.mediaActionsDisabled === 1 ? '' : 's'} will be disabled because local media is missing</strong><ul>{(state.preview.missingMedia || []).map((item) => <li key={item}>{item}</li>)}</ul></div>}
      <small className="config-import-safety">Only the active preset is replaced. Account identity, credentials, and LIVE activity are not imported.</small>
    </> : <>
    <div className={`config-import-status ${state.status}`}>
      <span className="config-import-icon">{running || selecting ? <LoaderCircle className="spin" size={24}/> : state.status === 'success' ? <Check size={25}/> : <AlertTriangle size={25}/>}</span>
      <div><strong>{running || selecting ? redactSensitiveText(state.detail) : state.status === 'success' ? 'Your configuration is ready.' : state.status === 'warning' ? 'Your configuration was saved.' : state.status === 'cancelled' ? 'No configuration data was replaced.' : 'The configuration was not imported.'}</strong>{!running && !selecting && <p>{redactSensitiveText(state.detail)}</p>}</div>
    </div>
    {running && <><div className="config-import-progress" aria-label="Import progress" aria-valuemax={100} aria-valuemin={0} aria-valuenow={progress} role="progressbar"><span style={{width: `${progress}%`}}/></div>{state.total > 0 && <small className="config-import-count">Audio {state.current} of {state.total}</small>}</>}
    {successful && state.result && <><div className="config-import-audio-summary"><span><small>DOWNLOADED FROM MYINSTANTS</small><strong>{state.result.audioDownloaded}</strong></span><span><small>REUSED FROM THIS COMPUTER</small><strong>{state.result.audioReused}</strong></span></div><small className="config-import-backup">Automatic backup: {state.result.backupPath}</small></>}
    {state.status === 'error' && <small className="config-import-safety">Your existing configuration remains unchanged when validation or audio recovery fails.</small>}
    </>}
  </Modal>;
}
