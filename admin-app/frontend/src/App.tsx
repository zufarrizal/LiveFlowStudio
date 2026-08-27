import {useCallback, useEffect, useMemo, useState} from 'react';
import {AlertTriangle, Check, Clock3, Eye, EyeOff, KeyRound, LoaderCircle, MonitorSmartphone, Pencil, Plus, RefreshCw, Save, ShieldCheck, Trash2, UserRound, Users, X} from 'lucide-react';
import {ClearConfig, CreateUser, DeleteUser, GetConfig, ListUsers, ResetUserDevice, ResetUserPassword, SaveConfig, UpdateUser} from '../wailsjs/go/main/App';
import {main} from '../wailsjs/go/models';

type Notice = {id: string; title: string; detail: string; error?: boolean};
type Confirmation =
  | {kind: 'delete-user'; user: main.AdminUser}
  | {kind: 'reset-device'; user: main.AdminUser}
  | {kind: 'clear-credentials'};

const cleanError = (value: unknown) => String(value)
  .replace(/^Error:\s*/, '')
  .replace(/\b(?:https?|wss?):\/\/[^\s<>"']+/gi, '[redacted URL]')
  .replace(/\bAuthorization\s*:\s*(?:Basic|Bearer)\s+[^\s,;]+/gi, 'Authorization: [redacted]')
  .replace(/\bBearer\s+[A-Za-z0-9._~+/=-]+/gi, 'Bearer [redacted]')
  .replace(/\b(?:Set-Cookie|Cookie)\s*:[^\r\n]+/gi, 'Cookie: [redacted]')
  .replace(/\bsb_(?:secret|publishable)_[A-Za-z0-9_-]+/gi, '[redacted credential]')
  .replace(/\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b/g, '[redacted token]')
  .replace(/\b(api[_-]?key|access[_-]?token|refresh[_-]?token|id[_-]?token|session[_-]?token|publisher[_-]?token|password|secret|stream[_-]?key|token)\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s,;]+)/gi, '$1=[redacted]')
  .replace(/(?:\b[A-Z]:\\|\\\\)[^\r\n<>"|]+/gi, '[redacted path]')
  .replace(/(?:\/Users\/|\/home\/|\/tmp\/|\/var\/tmp\/)[^\s<>"']+/g, '[redacted path]');
const dayMs = 24 * 60 * 60 * 1000;
const remainingTrialDays = (expiresAt?: unknown) => expiresAt ? Math.max(1, Math.ceil((new Date(expiresAt as string).getTime() - Date.now()) / dayMs)) : 0;
const accessPeriod = (user: main.AdminUser) => {
  if (!user.expiresAt) return {title: 'Permanent', detail: 'No expiry date'};
  const date = new Date(user.expiresAt as unknown as string);
  return user.expired
    ? {title: 'Expired', detail: date.toLocaleString()}
    : {title: `${remainingTrialDays(user.expiresAt)} days left`, detail: `Until ${date.toLocaleDateString()}`};
};

function App() {
  const [config, setConfig] = useState<main.AdminConfigState | null>(null);
  const [users, setUsers] = useState<main.AdminUser[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState('');
  const [notices, setNotices] = useState<Notice[]>([]);
  const [search, setSearch] = useState('');
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<main.AdminUser | null>(null);
  const [resettingUser, setResettingUser] = useState<main.AdminUser | null>(null);
  const [confirmation, setConfirmation] = useState<Confirmation | null>(null);
  const [confirming, setConfirming] = useState(false);

  const notify = useCallback((title: string, detail: string, error = false) => {
    const notice = {id: crypto.randomUUID(), title, detail, error};
    setNotices((current) => [...current, notice]);
    window.setTimeout(() => setNotices((current) => current.filter((item) => item.id !== notice.id)), 3000);
  }, []);

  const refresh = useCallback(async () => {
    setBusy('refresh');
    try {
      setUsers(await ListUsers());
    } catch (error) {
      notify('Could not load users', cleanError(error), true);
    } finally {
      setBusy('');
    }
  }, [notify]);

  useEffect(() => {
    void GetConfig().then(async (state) => {
      setConfig(state);
      if (state.configured) setUsers(await ListUsers());
    }).catch((error) => notify('Admin could not start', cleanError(error), true)).finally(() => setLoading(false));
  }, [notify]);

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase();
    if (!query) return users;
    return users.filter((user) => `${user.email} ${user.tiktokUsername} ${user.id}`.toLowerCase().includes(query));
  }, [search, users]);

  const runConfirmation = async () => {
    if (!confirmation || confirming) return;
    setConfirming(true);
    try {
      if (confirmation.kind === 'delete-user') {
        setBusy('delete');
        await DeleteUser(confirmation.user.id);
        setUsers((current) => current.filter((item) => item.id !== confirmation.user.id));
        setEditing(null);
        notify('User deleted', `${confirmation.user.email} was removed.`);
      } else if (confirmation.kind === 'reset-device') {
        setBusy('device');
        await ResetUserDevice(confirmation.user.id);
        setUsers(await ListUsers());
        setEditing(null);
        notify('Device binding reset', `${confirmation.user.email} may bind its next device and public IP.`);
      } else {
        setBusy('credentials');
        await ClearConfig();
        setUsers([]);
        setConfig(await GetConfig());
      }
    } catch (error) {
      const title = confirmation.kind === 'delete-user' ? 'Delete failed' : confirmation.kind === 'reset-device' ? 'Device reset failed' : 'Credential removal failed';
      notify(title, cleanError(error), true);
    } finally {
      setBusy('');
      setConfirming(false);
      setConfirmation(null);
    }
  };

  if (loading || !config) return <div className="loading-screen"><LoaderCircle className="spin"/>Opening LiveFlow Admin...</div>;
  if (!config.configured) return <ConfigPage initialURL={config.projectUrl} onConfigured={async () => {const state = await GetConfig(); setConfig(state); await refresh();}} notify={notify}/>;

  return <div className="admin-shell">
    <header className="topbar"><div className="brand"><span><ShieldCheck size={23}/></span><div><strong>LiveFlow Admin</strong><small>Local Supabase account management</small></div></div><div className="top-actions"><button disabled={Boolean(busy)} onClick={() => void refresh()} type="button"><RefreshCw className={busy === 'refresh' ? 'spin' : ''} size={16}/>Refresh</button><button disabled={Boolean(busy)} onClick={() => setConfirmation({kind: 'clear-credentials'})} type="button"><KeyRound size={16}/>Credentials</button></div></header>
    <main>
      <section className="summary-row"><div><Users size={22}/><span><strong>{users.length}</strong><small>Total users</small></span></div><div><Check size={22}/><span><strong>{users.filter((user) => user.active && !user.expired).length}</strong><small>Active accounts</small></span></div><div><Clock3 size={22}/><span><strong>{users.filter((user) => user.expiresAt && !user.expired).length}</strong><small>Active trials</small></span></div><button className="primary" onClick={() => setCreating(true)} type="button"><Plus size={17}/>Register user</button></section>
      <section className="users-panel"><header><div><h1>User Management</h1><p>Create Supabase login accounts and assign their TikTok usernames.</p></div><input onChange={(event) => setSearch(event.target.value)} placeholder="Search email or username..." value={search}/></header>
        <div className="table-wrap"><table><thead><tr><th>User</th><th>TikTok username</th><th>Status</th><th>Access period</th><th>Last sign in</th><th>Actions</th></tr></thead><tbody>{filtered.map((user) => {const period = accessPeriod(user); return <tr key={user.id}><td><div className="user-cell"><span><UserRound size={17}/></span><div><strong>{user.email}</strong><small>{user.id}</small></div></div></td><td>{user.tiktokUsername ? `@${user.tiktokUsername}` : <em>Not assigned</em>}</td><td><span className={`status ${user.expired ? 'expired' : user.active ? 'active' : 'inactive'}`}>{user.expired ? 'Expired' : user.active ? 'Active' : 'Disabled'}</span><small className="device-status">{user.deviceBound ? 'Device + IP bound' : 'Awaiting device'}</small></td><td><span className={`access-period ${user.expired ? 'expired' : ''}`}><strong>{period.title}</strong><small>{period.detail}</small></span></td><td>{user.lastSignInAt ? new Date(user.lastSignInAt as unknown as string).toLocaleString() : 'Never'}</td><td><div className="action-buttons"><button className="row-action reset" disabled={Boolean(busy)} onClick={() => setResettingUser(user)} type="button">{busy === `password:${user.id}` ? <LoaderCircle className="spin" size={14}/> : <KeyRound size={14}/>}Reset</button><button className="row-action edit" disabled={Boolean(busy)} onClick={() => setEditing(user)} type="button"><Pencil size={14}/>Edit</button></div></td></tr>;})}</tbody></table>{filtered.length === 0 && <div className="empty">No users match the current search.</div>}</div>
      </section>
    </main>
    {creating && <CreateModal busy={busy === 'create'} onClose={() => setCreating(false)} onCreate={async (input) => {setBusy('create'); try {const created = await CreateUser(new main.CreateAdminUserInput(input)); setUsers((current) => [created, ...current]); setCreating(false); notify('User registered', `${created.email} can now login as @${created.tiktokUsername}.`);} catch (error) {notify('Registration failed', cleanError(error), true);} finally {setBusy('');}}}/>}
    {editing && <EditModal busy={Boolean(busy)} user={editing} onClose={() => setEditing(null)} onDelete={() => setConfirmation({kind: 'delete-user', user: editing})} onResetDevice={() => setConfirmation({kind: 'reset-device', user: editing})} onSave={async (input) => {
      setBusy('save');
      try {
        await UpdateUser(new main.UpdateAdminUserInput(input));
        setUsers(await ListUsers());
        setEditing(null);
        notify('User updated', `${input.email.trim().toLowerCase()} was saved.`);
      } catch (error) {
        notify('Update failed', cleanError(error), true);
      } finally {
        setBusy('');
      }
    }}/>}
    {resettingUser && <ResetPasswordModal busy={busy === `password:${resettingUser.id}`} user={resettingUser} onClose={() => setResettingUser(null)} onReset={async (password) => {
      setBusy(`password:${resettingUser.id}`);
      try {
        await ResetUserPassword(resettingUser.id, password);
        notify('Password reset', `Password for ${resettingUser.email} was changed.`);
        setResettingUser(null);
      } catch (error) {
        notify('Password reset failed', cleanError(error), true);
      } finally {
        setBusy('');
      }
    }}/>}
    {confirmation && <ConfirmationModal busy={confirming} confirmation={confirmation} onCancel={() => setConfirmation(null)} onConfirm={() => void runConfirmation()}/>}
    <div className="notice-stack">{notices.map((notice) => <div className={`notice ${notice.error ? 'error' : ''}`} key={notice.id}>{notice.error ? <X size={17}/> : <Check size={17}/>}<span><strong>{notice.title}</strong><small>{notice.detail}</small></span></div>)}</div>
  </div>;
}

function ConfigPage({initialURL, onConfigured, notify}: {initialURL: string; onConfigured: () => Promise<void>; notify: (title: string, detail: string, error?: boolean) => void}) {
  const [url, setURL] = useState(initialURL);
  const [secret, setSecret] = useState('');
  const [visible, setVisible] = useState(false);
  const [saving, setSaving] = useState(false);
  return <main className="config-page"><section><div className="config-title"><span><KeyRound size={25}/></span><div><h1>Connect Supabase</h1><p>Configure this owner-only tool once.</p></div></div><label><span>Supabase project URL</span><input onChange={(event) => setURL(event.target.value)} value={url}/></label><label><span>Secret API key</span><span className="secret-field"><input onChange={(event) => setSecret(event.target.value)} placeholder="Secret key from Supabase" type={visible ? 'text' : 'password'} value={secret}/><button aria-label={visible ? 'Hide secret key' : 'Show secret key'} onClick={() => setVisible((value) => !value)} type="button">{visible ? <EyeOff size={17}/> : <Eye size={17}/>}</button></span><small>Stored only in Windows Credential Manager. Never distribute this Admin app.</small></label><button className="primary wide" disabled={saving || !secret.trim()} onClick={async () => {setSaving(true); try {await SaveConfig(url, secret); await onConfigured(); notify('Supabase connected', 'The secret was verified and stored on this PC.');} catch (error) {notify('Connection failed', cleanError(error), true);} finally {setSaving(false);}}} type="button">{saving ? <LoaderCircle className="spin" size={17}/> : <Save size={17}/>}Save and connect</button></section></main>;
}

function CreateModal({busy, onClose, onCreate}: {busy: boolean; onClose: () => void; onCreate: (input: {email: string; password: string; tiktokUsername: string; trialDays: number}) => Promise<void>}) {
  const [email, setEmail] = useState(''); const [password, setPassword] = useState(''); const [username, setUsername] = useState('');
  const [trialDays, setTrialDays] = useState(0);
  const [passwordVisible, setPasswordVisible] = useState(false);
  const trialInvalid = !Number.isInteger(trialDays) || trialDays < 0 || trialDays > 3650;
  return <div className="backdrop"><section className="modal"><header><div><h2>Register user</h2><p>Create the login, username mapping, and access period together.</p></div><button onClick={onClose} type="button"><X/></button></header><div className="form"><label><span>Email</span><input onChange={(event) => setEmail(event.target.value)} type="email" value={email}/></label><label><span>Initial password</span><span className="password-field"><input autoComplete="new-password" minLength={8} onChange={(event) => setPassword(event.target.value)} type={passwordVisible ? 'text' : 'password'} value={password}/><button aria-label={passwordVisible ? 'Hide password' : 'Show password'} onClick={() => setPasswordVisible((visible) => !visible)} type="button">{passwordVisible ? <EyeOff size={17}/> : <Eye size={17}/>}</button></span><small>Use a unique password with at least 8 characters and share it through a secure channel.</small></label><label><span>TikTok username</span><input onChange={(event) => setUsername(event.target.value)} placeholder="without @" value={username}/></label><label><span>Access period (days)</span><input max={3650} min={0} onChange={(event) => setTrialDays(Number(event.target.value))} step={1} type="number" value={trialDays}/><small>Enter trial duration in days. Use 0 for a permanent account.</small></label></div><footer><button onClick={onClose} type="button">Cancel</button><button className="primary" disabled={busy || !email || password.length < 8 || !username || trialInvalid} onClick={() => void onCreate({email, password, tiktokUsername: username, trialDays})} type="button">{busy ? <LoaderCircle className="spin" size={16}/> : <Plus size={16}/>}Register user</button></footer></section></div>;
}

function ResetPasswordModal({user, busy, onClose, onReset}: {user: main.AdminUser; busy: boolean; onClose: () => void; onReset: (password: string) => Promise<void>}) {
  const [password, setPassword] = useState('');
  const [visible, setVisible] = useState(false);
  return <div className="backdrop"><section className="modal" role="dialog" aria-modal="true" aria-labelledby="reset-password-title"><header><div><h2 id="reset-password-title">Reset user password</h2><p>Set a unique replacement password for {user.email}.</p></div><button aria-label="Close password reset" disabled={busy} onClick={onClose} type="button"><X/></button></header><div className="form"><label><span>New password</span><span className="password-field"><input autoComplete="new-password" autoFocus minLength={8} onChange={(event) => setPassword(event.target.value)} type={visible ? 'text' : 'password'} value={password}/><button aria-label={visible ? 'Hide password' : 'Show password'} onClick={() => setVisible((current) => !current)} type="button">{visible ? <EyeOff size={17}/> : <Eye size={17}/>}</button></span><small>The password is sent directly to Supabase and is never shown in notifications or stored by LiveFlow Admin.</small></label></div><footer><button disabled={busy} onClick={onClose} type="button">Cancel</button><button className="primary" disabled={busy || password.length < 8} onClick={() => void onReset(password)} type="button">{busy ? <LoaderCircle className="spin" size={16}/> : <KeyRound size={16}/>}Reset password</button></footer></section></div>;
}

function EditModal({user, busy, onClose, onSave, onDelete, onResetDevice}: {user: main.AdminUser; busy: boolean; onClose: () => void; onSave: (input: {id: string; email: string; password: string; tiktokUsername: string; active: boolean; trialDays: number}) => Promise<void>; onDelete: () => void; onResetDevice: () => void}) {
  const [email, setEmail] = useState(user.email);
  const [username, setUsername] = useState(user.tiktokUsername);
  const [password, setPassword] = useState('');
  const [active, setActive] = useState(user.active);
  const [trialDays, setTrialDays] = useState(remainingTrialDays(user.expiresAt));
  const [passwordVisible, setPasswordVisible] = useState(false);
  const passwordInvalid = password.length > 0 && password.length < 8;
  const trialInvalid = !Number.isInteger(trialDays) || trialDays < 0 || trialDays > 3650;
  return <div className="backdrop"><section className="modal"><header><div><h2>Edit user</h2><p>Change the login, TikTok mapping, and access period.</p></div><button onClick={onClose} type="button"><X/></button></header><div className="form"><label><span>Email</span><input onChange={(event) => setEmail(event.target.value)} type="email" value={email}/></label><label><span>TikTok username</span><input onChange={(event) => setUsername(event.target.value)} placeholder="without @" value={username}/></label><label><span>New password</span><span className="password-field"><input minLength={8} onChange={(event) => setPassword(event.target.value)} placeholder="Leave blank to keep current password" type={passwordVisible ? 'text' : 'password'} value={password}/><button aria-label={passwordVisible ? 'Hide password' : 'Show password'} onClick={() => setPasswordVisible((visible) => !visible)} type="button">{passwordVisible ? <EyeOff size={17}/> : <Eye size={17}/>}</button></span><small>Leave blank if the password should not change.</small></label><label><span>Access period (days from now)</span><input max={3650} min={0} onChange={(event) => setTrialDays(Number(event.target.value))} step={1} type="number" value={trialDays}/><small>Use 0 for permanent. Saving a positive value starts that duration again from now.</small></label><label className="check-row"><input checked={active} onChange={(event) => setActive(event.target.checked)} type="checkbox"/><span>Account may use LiveFlow Studio</span></label><button className="device-reset" disabled={busy || !user.deviceBound} onClick={onResetDevice} type="button"><MonitorSmartphone size={16}/>{user.deviceBound ? 'Reset device + IP binding' : 'No device is bound yet'}</button><button className="danger" disabled={busy} onClick={onDelete} type="button"><Trash2 size={16}/>Permanently delete user</button></div><footer><button onClick={onClose} type="button">Cancel</button><button className="primary" disabled={busy || !email.trim() || !username.trim() || passwordInvalid || trialInvalid} onClick={() => void onSave({id: user.id, email, password, tiktokUsername: username, active, trialDays})} type="button">{busy ? <LoaderCircle className="spin" size={16}/> : <Save size={16}/>}Save changes</button></footer></section></div>;
}

function ConfirmationModal({confirmation, busy, onCancel, onConfirm}: {confirmation: Confirmation; busy: boolean; onCancel: () => void; onConfirm: () => void}) {
  const content = confirmation.kind === 'delete-user'
      ? {title: 'Permanently delete user?', detail: `${confirmation.user.email} and its LiveFlow account mapping will be permanently removed. This action cannot be undone.`, action: 'Delete permanently', danger: true}
      : confirmation.kind === 'reset-device'
        ? {title: 'Reset device and IP?', detail: `${confirmation.user.email}'s current device token will be revoked. The next successful login from a new device identity may claim a new device and public IP.`, action: 'Reset binding', danger: false}
        : {title: 'Remove saved credentials?', detail: 'The Supabase secret will be removed from Windows Credential Manager. You must enter it again to use LiveFlow Admin.', action: 'Remove credentials', danger: false};

  return <div className="backdrop confirmation-backdrop"><section className="modal confirmation-modal" role="alertdialog" aria-modal="true" aria-labelledby="confirmation-title"><header><div><h2 id="confirmation-title">{content.title}</h2><p>Confirm this Admin action before continuing.</p></div><button aria-label="Close confirmation" disabled={busy} onClick={onCancel} type="button"><X/></button></header><div className="confirmation-content"><span className={content.danger ? 'danger' : ''}><AlertTriangle size={24}/></span><p>{content.detail}</p></div><footer><button disabled={busy} onClick={onCancel} type="button">Cancel</button><button className={content.danger ? 'confirm-danger' : 'confirm-warning'} disabled={busy} onClick={onConfirm} type="button">{busy ? <LoaderCircle className="spin" size={16}/> : content.danger ? <Trash2 size={16}/> : <Check size={16}/>} {content.action}</button></footer></section></div>;
}

export default App;
