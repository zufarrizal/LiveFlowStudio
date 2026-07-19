import {useEffect, useState, type ReactNode} from 'react';
import {
  Bell, Bolt, BotMessageSquare, CircleHelp, Gamepad2, Headphones, Home, Link2,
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
  onNavigate?: (module: string) => void;
  onLiveToggle?: () => void;
  onLogout?: () => void;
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

export function AppShell({children, activeModule = 'Actions', location = activeModule, live = false, username = '', nickname = '', avatarUrl = '', connecting = false, onNavigate, onLiveToggle, onLogout}: AppShellProps) {
  const activeNavigation = nav.find((item) => item.label === activeModule) || nav[0];
  const ActiveIcon = activeNavigation.icon;
  const [avatarFailed, setAvatarFailed] = useState(false);
  useEffect(() => setAvatarFailed(false), [avatarUrl]);

  return (
    <div className="app-shell">
      <header className="topbar production-topbar">
        <div className="brand-tile" aria-label="LiveFlow"><span>LF</span></div>
        {productionUI.headerSearch && <button className="top-search" type="button"><Search size={17}/><span>Search</span><kbd>Ctrl K</kbd></button>}
        <div className="top-location"><ActiveIcon size={17}/><strong>{activeModule}</strong><span>/</span><span>{location}</span></div>
        <div className="top-spacer"><button className={`live-connect-button ${live ? 'connected' : ''}`} disabled={connecting || !username} onClick={onLiveToggle} type="button"><Link2 size={16}/>{connecting ? 'Connecting...' : live ? 'Disconnect TikTok LIVE' : 'Connect to TikTok LIVE'}</button><button className="header-logout-button" onClick={onLogout} type="button"><LogOut size={16}/>Logout</button></div>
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
