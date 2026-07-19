import {useEffect, useState, type ReactNode} from 'react';
import {
  Bell, Bolt, BotMessageSquare, CalendarClock, CircleHelp, Gamepad2, Headphones, Home, Link2,
  HeartHandshake, LayoutDashboard, LogOut, MessageSquare, Music2, Search, Settings2, UserRound, WalletCards,
} from 'lucide-react';
import {productionModules, productionUI} from '../productionFeatures';

type AppShellProps = {
  children: ReactNode;
  activeModule?: string;
  location?: string;
  live?: boolean;
  username?: string;
  nickname?: string;
  avatarUrl?: string;
  connecting?: boolean;
  expiresAt?: string;
  onNavigate?: (module: string) => void;
  onLiveToggle?: () => void;
  onLogout?: () => void;
};

const trialRemainingLabel = (expiresAt: string, now: number): string => {
  const remainingSeconds = Math.max(0, Math.floor((new Date(expiresAt).getTime() - now) / 1000));
  const days = Math.floor(remainingSeconds / 86400);
  const hours = Math.floor((remainingSeconds % 86400) / 3600);
  const minutes = Math.floor((remainingSeconds % 3600) / 60);
  const seconds = remainingSeconds % 60;
  const clock = [hours, minutes, seconds].map((value) => String(value).padStart(2, '0')).join(':');
  return days > 0 ? `${days}d ${clock}` : clock;
};

const allNavigationItems = [
  {label: 'Start', icon: Home, color: 'pink'},
  {label: 'Setup', icon: Settings2, color: 'green'},
  {label: 'Overlays', icon: LayoutDashboard, color: 'blue'},
  {label: 'Actions', icon: Bolt, color: 'violet'},
  {label: 'Sounds', icon: Headphones, color: 'teal'},
  {label: 'Chat', icon: MessageSquare, color: 'lime'},
  {label: 'Points', icon: WalletCards, color: 'red'},
  {label: 'Song', icon: Music2, color: 'magenta'},
  {label: 'Tools', icon: Gamepad2, color: 'indigo'},
  {label: 'Agencies', icon: BotMessageSquare, color: 'orange'},
  {label: 'Support', icon: HeartHandshake, color: 'support'},
];

const nav = allNavigationItems.filter((item) => productionModules.has(item.label));

export function AppShell({children, activeModule = 'Actions', location = activeModule, live = false, username = '', nickname = '', avatarUrl = '', connecting = false, expiresAt, onNavigate, onLiveToggle, onLogout}: AppShellProps) {
  const activeNavigation = nav.find((item) => item.label === activeModule) || nav[0];
  const ActiveIcon = activeNavigation.icon;
  const [avatarFailed, setAvatarFailed] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => setAvatarFailed(false), [avatarUrl]);
  useEffect(() => {
    if (!expiresAt || Number.isNaN(new Date(expiresAt).getTime())) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [expiresAt]);

  const trialExpiresAt = expiresAt ? new Date(expiresAt) : null;
  const trialCountdown = trialExpiresAt && !Number.isNaN(trialExpiresAt.getTime()) ? trialRemainingLabel(expiresAt!, now) : '';
  const trialExpiryTitle = trialExpiresAt
    ? `Trial ends ${trialExpiresAt.toLocaleString('id-ID', {dateStyle: 'long', timeStyle: 'medium'})}`
    : '';

  return (
    <div className="app-shell">
      <header className="topbar production-topbar">
        <div className="brand-tile" aria-label="LiveFlow"><span>LF</span></div>
        {productionUI.headerSearch && <button className="top-search" type="button"><Search size={17}/><span>Search</span><kbd>Ctrl K</kbd></button>}
        <div className="top-location"><ActiveIcon size={17}/><strong>{activeModule}</strong><span>/</span><span>{location}</span></div>
        <div className="top-spacer">{trialCountdown && <div className="trial-countdown" title={trialExpiryTitle}><CalendarClock size={16}/><span><small>Trial remaining</small><strong>{trialCountdown}</strong></span></div>}<button className={`live-connect-button ${live ? 'connected' : ''}`} disabled={connecting || !username} onClick={onLiveToggle} type="button"><Link2 size={16}/>{connecting ? 'Connecting...' : live ? 'Disconnect TikTok LIVE' : 'Connect to TikTok LIVE'}</button><button className="header-logout-button" onClick={onLogout} type="button"><LogOut size={16}/>Logout</button></div>
        {productionUI.headerNotifications && <button className="top-icon" aria-label="Notifications" type="button"><Bell size={20}/></button>}
        {productionUI.headerHelp && <button className="top-icon" aria-label="Help" type="button"><CircleHelp size={19}/></button>}
        {(productionUI.headerNotifications || productionUI.headerHelp) && <div className="top-divider"/>}
        <div className="profile-summary"><span className="profile-avatar">{avatarUrl && !avatarFailed ? <img alt={`TikTok profile @${username}`} onError={() => setAvatarFailed(true)} src={avatarUrl}/> : <UserRound size={22}/>}</span><span><strong>{nickname || (username ? `@${username}` : 'Local User')}</strong><small className={live ? 'profile-online' : ''}>{username ? `@${username} · ${live ? 'Connected' : 'Disconnected'}` : 'TikTok username not set'}</small></span></div>
      </header>

      <aside className="module-sidebar" aria-label="Main navigation">
        {nav.map(({label, icon: Icon, color}) => (
          <button className={`module-nav ${activeModule === label ? 'active' : ''}`} key={label} onClick={() => onNavigate?.(label)} type="button">
            <span className={`module-icon ${color}`}><Icon size={20}/></span>
            <span>{label}</span>
          </button>
        ))}
      </aside>

      <main className="content-shell">{children}</main>
    </div>
  );
}
