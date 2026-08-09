import {useEffect, useRef, useState, type CSSProperties, type ReactNode} from 'react';
import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {
  faBell, faBolt, faCalendarDays, faCircleQuestion, faComments, faGamepad, faGear, faHandshakeAngle,
  faHeadphones, faHouse, faLayerGroup, faMagnifyingGlass, faMusic, faRightFromBracket, faRotate,
  faRobot, faStore, faUser,
} from '@fortawesome/free-solid-svg-icons';
import {productionModules, productionUI} from '../productionFeatures';
import {scrollContainerToTop} from '../lib/smoothScroll';
import {redactSensitiveText} from '../lib/publicErrors';

type AppShellProps = {
  children: ReactNode;
  activeModule?: string;
  location?: string;
  live?: boolean;
  username?: string;
  nickname?: string;
  avatarUrl?: string;
  connecting?: boolean;
  liveSupervisor?: {state: string; detail: string};
  expiresAt?: string;
  onNavigate?: (module: string) => void;
  onLiveReconnect?: () => void;
  giftCatalogLoading?: boolean;
  giftCatalogCount?: number;
  giftCatalogError?: string;
  onGiftRefresh?: () => void;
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
  {label: 'Start', icon: faHouse, color: 'pink'},
  {label: 'Setup', icon: faGear, color: 'green'},
  {label: 'Overlays', icon: faLayerGroup, color: 'blue'},
  {label: 'Actions', icon: faBolt, color: 'violet'},
  {label: 'Shop', icon: faStore, color: 'shop'},
  {label: 'Sounds', icon: faHeadphones, color: 'teal'},
  {label: 'Chat', icon: faComments, color: 'lime'},
  {label: 'Song', icon: faMusic, color: 'magenta'},
  {label: 'Tools', icon: faGamepad, color: 'indigo'},
  {label: 'Agencies', icon: faRobot, color: 'orange'},
  {label: 'Support', icon: faHandshakeAngle, color: 'support'},
];

const nav = allNavigationItems.filter((item) => productionModules.has(item.label));

export function AppShell({children, activeModule = 'Start', location = activeModule, live = false, username = '', nickname = '', avatarUrl = '', connecting = false, liveSupervisor = {state: 'monitoring', detail: 'Watching for LIVE'}, expiresAt, giftCatalogLoading = false, giftCatalogCount = 0, giftCatalogError = '', onNavigate, onLiveReconnect, onGiftRefresh, onLogout}: AppShellProps) {
  const activeNavigation = nav.find((item) => item.label === activeModule) || nav[0];
  const activeNavigationIndex = nav.findIndex((item) => item.label === activeModule);
  const liveStateLabel = live
    ? 'Connected'
    : liveSupervisor.state === 'backoff'
      ? 'Backoff'
      : liveSupervisor.state === 'checking' || liveSupervisor.state === 'connecting' || liveSupervisor.state === 'reconnecting'
        ? 'Checking'
        : 'Watching';
  const [avatarFailed, setAvatarFailed] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const contentRef = useRef<HTMLElement>(null);
  useEffect(() => setAvatarFailed(false), [avatarUrl]);
  useEffect(() => {
    if (!expiresAt || Number.isNaN(new Date(expiresAt).getTime())) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [expiresAt]);
  useEffect(() => scrollContainerToTop(contentRef.current), [activeModule, location]);

  const navigate = (label: string) => {
    if (label === activeModule) scrollContainerToTop(contentRef.current);
    onNavigate?.(label);
  };

  const trialExpiresAt = expiresAt ? new Date(expiresAt) : null;
  const trialCountdown = trialExpiresAt && !Number.isNaN(trialExpiresAt.getTime()) ? trialRemainingLabel(expiresAt!, now) : '';
  const trialExpiryTitle = trialExpiresAt
    ? `Trial ends ${trialExpiresAt.toLocaleString('id-ID', {dateStyle: 'long', timeStyle: 'medium'})}`
    : '';

  return (
    <div className="app-shell">
      <header className="topbar production-topbar">
        <div className="brand-tile" aria-label="LiveFlow"><span>LF</span></div>
        {productionUI.headerSearch && <button className="top-search" type="button"><FontAwesomeIcon icon={faMagnifyingGlass}/><span>Search</span><kbd>Ctrl K</kbd></button>}
        <div className="top-location"><span className={`top-location-icon ${activeNavigation.color}`}><FontAwesomeIcon icon={activeNavigation.icon}/></span><strong>{activeModule}</strong><span>/</span><span>{location}</span></div>
        <div className="top-spacer">
          {trialCountdown && <div className="trial-countdown" title={trialExpiryTitle}><FontAwesomeIcon icon={faCalendarDays}/><span><small>Trial remaining</small><strong>{trialCountdown}</strong></span></div>}
          <button className={`live-connect-button ${live ? 'connected' : ''}`} disabled={connecting || !username} onClick={onLiveReconnect} title={redactSensitiveText(liveSupervisor.detail)} type="button"><FontAwesomeIcon icon={faRotate}/>{connecting ? 'Restarting...' : live ? 'Reconnect LIVE listener' : 'Check LIVE now'}</button>
          <button className={`gift-refresh-button${giftCatalogError ? ' error' : ''}`} disabled={giftCatalogLoading || !username || !onGiftRefresh} onClick={onGiftRefresh} title={giftCatalogError || (giftCatalogCount > 0 ? `${giftCatalogCount} gifts loaded for @${username}` : `Load gifts for @${username}`)} type="button"><FontAwesomeIcon className={giftCatalogLoading ? 'spin' : ''} icon={faRotate}/><span>{giftCatalogLoading ? 'Refreshing...' : 'Refresh gifts'}</span></button>
          <button className="header-logout-button" onClick={onLogout} type="button"><FontAwesomeIcon icon={faRightFromBracket}/>Logout</button>
        </div>
        {productionUI.headerNotifications && <button className="top-icon" aria-label="Notifications" type="button"><FontAwesomeIcon icon={faBell}/></button>}
        {productionUI.headerHelp && <button className="top-icon" aria-label="Help" type="button"><FontAwesomeIcon icon={faCircleQuestion}/></button>}
        {(productionUI.headerNotifications || productionUI.headerHelp) && <div className="top-divider"/>}
        <div className="profile-summary"><span className="profile-avatar">{avatarUrl && !avatarFailed ? <img alt={`TikTok profile @${username}`} onError={() => setAvatarFailed(true)} src={avatarUrl}/> : <FontAwesomeIcon icon={faUser}/>}</span><span><strong>{nickname || (username ? `@${username}` : 'Local User')}</strong><small className={live ? 'profile-online' : ''}>{username ? `@${username} · ${liveStateLabel}` : 'TikTok username not set'}</small></span></div>
      </header>

      <aside
        className="module-sidebar"
        aria-label="Main navigation"
        style={{'--active-navigation-index': Math.max(activeNavigationIndex, 0)} as CSSProperties}
      >
        <span aria-hidden="true" className={`module-active-indicator${activeNavigationIndex < 0 ? ' hidden' : ''}`}/>
        {nav.map(({label, icon, color}) => (
          <button className={`module-nav ${activeModule === label ? 'active' : ''}`} key={label} onClick={() => navigate(label)} type="button">
            <span className={`module-icon ${color}`}><FontAwesomeIcon icon={icon}/></span>
            <span>{label}</span>
          </button>
        ))}
      </aside>

      <main className="content-shell" ref={contentRef}>
        <div className="module-page-transition" key={activeModule}>{children}</div>
      </main>
    </div>
  );
}
