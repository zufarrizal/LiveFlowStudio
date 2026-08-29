import {useCallback, useEffect, useMemo, useState} from 'react';
import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {
  faBolt, faCheckCircle, faCircle, faDatabase, faGift, faLayerGroup, faRotate,
  faMessage, faMoneyBillWave, faPhotoFilm, faPlay, faSatelliteDish, faUserPlus,
} from '@fortawesome/free-solid-svg-icons';
import {GetBackendStatus, ListActionPresets, ListActions, ListEventRules, ListOverlayScreens} from '../../wailsjs/go/main/App';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import type {ActionExecutionItem, TikTokAuditEvent} from '../types';
import {hasWailsRuntime} from '../lib/wailsRuntime';
import {redactSensitiveText} from '../lib/publicErrors';

type StartSnapshot = {
  ready: boolean;
  actionsEnabled: boolean;
  actionCount: number;
  eventCount: number;
  presetName: string;
  overlayReady: number;
  overlayTotal: number;
};

type StartPageProps = {
  live: boolean;
  connecting: boolean;
  username: string;
  nickname: string;
  avatarUrl: string;
  authorized: boolean;
  auditEvents: TikTokAuditEvent[];
  executionItems: ActionExecutionItem[];
  liveSupervisor: {state: string; detail: string};
  onLiveReconnect: () => void;
};

const emptySnapshot: StartSnapshot = {
  ready: false,
  actionsEnabled: false,
  actionCount: 0,
  eventCount: 0,
  presetName: 'No active preset',
  overlayReady: 0,
  overlayTotal: 0,
};

const activityIcon = (event: TikTokAuditEvent) => {
  if (event.trigger === 'gift-minimum' || event.trigger === 'gift-specific') return faGift;
  if (event.trigger === 'follow' || event.trigger === 'join' || event.trigger === 'subscribe') return faUserPlus;
  if (event.trigger === 'saweria-donation') return faMoneyBillWave;
  if (event.trigger === 'saweria-mediashare') return faPhotoFilm;
  return faMessage;
};

const activityTitle = (event: TikTokAuditEvent) => {
  if (event.trigger === 'gift-minimum' || event.trigger === 'gift-specific') {
    return `${event.giftName || 'Gift'} ×${Math.max(1, event.giftCount || 1)}`;
  }
  if (event.trigger === 'likes') return `${Math.max(0, event.likeCount || 0).toLocaleString()} likes`;
  if (event.trigger === 'chat' || event.trigger === 'command') return event.comment || 'Comment received';
  if (event.trigger === 'follow') return 'New follower';
  if (event.trigger === 'share') return 'LIVE shared';
  if (event.trigger === 'subscribe') return 'New subscriber';
  if (event.trigger === 'join') return 'Viewer joined';
  if (event.trigger === 'saweria-donation') return `Saweria ${event.saweriaCurrency || 'IDR'} ${Math.max(0, event.saweriaAmount || 0).toLocaleString('id-ID')}`;
  if (event.trigger === 'saweria-mediashare') return `MediaShare ${event.mediaTitle || event.mediaType || ''}`.trim();
  return 'Live activity';
};

const formatTime = (value: string) => {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? '--:--' : date.toLocaleTimeString('id-ID', {hour: '2-digit', minute: '2-digit', hour12: false});
};

export function StartPage({live, connecting, username, nickname, avatarUrl, authorized, auditEvents, executionItems, liveSupervisor, onLiveReconnect}: StartPageProps) {
  const [snapshot, setSnapshot] = useState<StartSnapshot>(emptySnapshot);
  const [loading, setLoading] = useState(true);

  const refresh = useCallback(async () => {
    if (!hasWailsRuntime()) {
      setSnapshot({...emptySnapshot, ready: true});
      setLoading(false);
      return;
    }
    try {
      const [status, presets, actions, events, screens] = await Promise.all([
        GetBackendStatus(), ListActionPresets(), ListActions(), ListEventRules(), ListOverlayScreens(),
      ]);
      const activePreset = presets.find((preset) => preset.active);
      setSnapshot({
        ready: status.ready,
        actionsEnabled: status.actionsEnabled,
        actionCount: actions.filter((action) => action.enabled).length,
        eventCount: events.filter((event) => event.active).length,
        presetName: activePreset?.name || 'No active preset',
        overlayReady: screens.filter((screen) => screen.status !== 'offline' && screen.status !== 'waiting').length,
        overlayTotal: screens.length,
      });
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
    if (!hasWailsRuntime()) return;
    const cancelSetup = EventsOn('setup.updated', () => void refresh());
    const cancelLive = EventsOn('live.status', () => void refresh());
    const cancelOverlay = EventsOn('overlay.status', () => void refresh());
    return () => { cancelSetup(); cancelLive(); cancelOverlay(); };
  }, [refresh]);

  const initials = useMemo(() => {
    const label = nickname || username || 'LiveFlow';
    return label.split(/\s+/).slice(0, 2).map((part) => part[0]).join('').toUpperCase();
  }, [nickname, username]);
  const recentActivity = auditEvents.slice(0, 5);
  const recentExecutions = executionItems.slice(0, 3);
  const readiness = [
    {label: 'Account gate', detail: authorized ? 'Admin authorization confirmed' : 'Authorization still required', complete: authorized},
    {label: 'TikTok assignment', detail: username ? `Listening account: @${username}` : 'No account assigned yet', complete: Boolean(username)},
    {label: 'Automation workspace', detail: `${snapshot.actionCount} enabled Actions · ${snapshot.eventCount} active Events`, complete: snapshot.ready && snapshot.actionsEnabled},
    {label: 'Visual output', detail: `${snapshot.overlayReady} of ${snapshot.overlayTotal} screens can receive jobs`, complete: snapshot.overlayReady > 0},
  ];
  const readyCount = readiness.filter((item) => item.complete).length;
  const watcherLabel = live
    ? 'Room link active'
    : liveSupervisor.state === 'backoff'
      ? 'Watcher cooling down'
      : liveSupervisor.state === 'checking'
        ? 'Checking LIVE status'
        : 'LIVE watcher active';
  const watcherStatus = live
    ? 'Connected'
    : liveSupervisor.state === 'backoff'
      ? 'Backoff'
      : liveSupervisor.state === 'checking'
        ? 'Checking'
        : 'Watching';

  return (
    <div className="start-page">
      <header className="modern-page-intro">
        <span className="page-kicker">LIVE CONTROL</span>
        <h1>Start</h1>
        <p>Your control desk for turning TikTok LIVE and Saweria activity into real-time game and stream reactions.</p>
        <p>Confirm the essentials, enter the room, and watch LiveFlow Studio respond to incoming activity.</p>
      </header>

      <section className="start-hero modern-reveal">
        <div className="start-identity">
          <span className="start-avatar">{avatarUrl ? <img alt="TikTok profile" src={avatarUrl}/> : initials}</span>
          <div><small>TIKTOK ACCOUNT</small><h2>{nickname || (username ? `@${username}` : 'No account assigned')}</h2><p>{username ? `@${username}` : 'Admin assignment is required'}</p><span className={`start-live-state${live ? ' online' : ''}`}><FontAwesomeIcon icon={faCircle}/>{watcherLabel}</span></div>
        </div>
        <div className="start-hero-copy">
          <span><FontAwesomeIcon icon={faSatelliteDish}/></span>
          <div><h3>{live ? 'LiveFlow is linked to the room' : 'Watching for the next room'}</h3><p>{live ? 'Incoming activity now flows through the selected preset and its active rules.' : 'The watcher starts after login and attaches automatically as soon as the assigned account goes LIVE.'}</p></div>
        </div>
        <button className={`start-connect-button${live ? ' connected' : ''}`} disabled={connecting || !username} onClick={onLiveReconnect} title={redactSensitiveText(liveSupervisor.detail)} type="button"><FontAwesomeIcon icon={faRotate}/>{connecting ? 'Restarting...' : live ? 'Reconnect LIVE listener' : 'Check LIVE now'}</button>
      </section>

      <section className="start-status-grid modern-reveal delay-one">
        <article><span className="start-status-icon good"><FontAwesomeIcon icon={faDatabase}/></span><div><small>APP DATA</small><strong>{loading ? 'Checking...' : snapshot.ready ? 'Ready' : 'Unavailable'}</strong><p>{snapshot.ready ? 'Your settings are available' : 'Application data is temporarily unavailable'}</p></div></article>
        <article><span className={`start-status-icon${snapshot.actionsEnabled ? ' good' : ''}`}><FontAwesomeIcon icon={faBolt}/></span><div><small>ACTIONS</small><strong>{snapshot.actionCount} active</strong><p>{snapshot.presetName}</p></div></article>
        <article><span className="start-status-icon overlay"><FontAwesomeIcon icon={faLayerGroup}/></span><div><small>OVERLAY SCREENS</small><strong>{snapshot.overlayReady} ready</strong><p>{snapshot.overlayTotal} visual lanes available</p></div></article>
        <article><span className={`start-status-icon${live ? ' good' : ''}`}><FontAwesomeIcon icon={faSatelliteDish}/></span><div><small>LIVE SESSION</small><strong>{watcherStatus}</strong><p>{username ? redactSensitiveText(liveSupervisor.detail) || `Watching @${username}` : 'TikTok username not set'}</p></div></article>
      </section>

      <section className="start-columns modern-reveal delay-two">
        <article className="start-dashboard-card">
          <div className="start-card-heading"><div><h2>Room activity</h2><p>A short, in-memory view of signals arriving from TikTok.</p></div><span>15 maximum</span></div>
          <div className="start-activity-list">
            {recentActivity.length ? recentActivity.map((event, index) => {const isSaweria = event.trigger === 'saweria-donation' || event.trigger === 'saweria-mediashare'; return <div key={`${event.providerEventId || event.providerMessageId}-${event.receivedAt}-${index}`}><span className={`activity-icon activity-${event.trigger}`}><FontAwesomeIcon icon={activityIcon(event)}/></span><div><strong>{activityTitle(event)}</strong><small>{isSaweria ? '' : '@'}{event.user?.uniqueId || (isSaweria ? 'Saweria supporter' : 'viewer')} · {event.trigger.replace('-', ' ')}</small></div><time>{formatTime(event.receivedAt)}</time></div>;}) : <div className="start-empty"><FontAwesomeIcon icon={faPlay}/><span><strong>The room is quiet</strong><small>Incoming TikTok LIVE or Saweria activity will fill this panel automatically.</small></span></div>}
          </div>
        </article>

        <article className="start-dashboard-card readiness-card">
          <div className="start-card-heading"><div><h2>Connection readiness</h2><p>Everything needed before LiveFlow Studio can run a complete interaction.</p></div><strong className="readiness-score">{readyCount}/{readiness.length}</strong></div>
          <ul>{readiness.map((item) => <li className={item.complete ? 'complete' : ''} key={item.label}><FontAwesomeIcon icon={item.complete ? faCheckCircle : faCircle}/><span><strong>{item.label}</strong><small>{item.detail}</small></span></li>)}</ul>
          {recentExecutions.length > 0 && <div className="start-last-action"><span>LAST ACTION</span><strong>{recentExecutions[0].actionName}</strong><small>{recentExecutions[0].status} · {redactSensitiveText(recentExecutions[0].target) || 'Local action'}</small></div>}
        </article>
      </section>
    </div>
  );
}
