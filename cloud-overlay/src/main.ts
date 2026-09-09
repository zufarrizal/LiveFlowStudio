import {CloudOverlaySocket, MessageOrder} from './cloudsocket';
import {demoGoal, renderGoal} from './goal';
import {extractGoalState, extractOverlayJob, extractQueueLimit} from './payload';
import {OverlayQueue, type OverlayQueueState} from './queue';
import {parseOverlayRoute} from './route';
import type {GoalMetric, OverlayJob} from './types';
import type {WidgetKind, WidgetState} from './types';
import {demoWidgetState, renderWidget} from './widget';
import './style.css';

const stageElement = document.querySelector<HTMLElement>('#stage');
const debugElement = document.querySelector<HTMLElement>('#debug');
if (!stageElement || !debugElement) throw new Error('Overlay stage is missing');
const stage = stageElement;
const debug = debugElement;

const parameters = new URLSearchParams(location.search);
const debugEnabled = parameters.get('debug') === '1';
const demoEnabled = parameters.get('demo') === '1';
document.documentElement.dataset.debug = String(debugEnabled);

function setStatus(status: string): void {
  debug.textContent = status;
  console.info(`[LiveFlow Overlay] ${status}`);
}

const route = parseOverlayRoute(location.pathname);
if (!route) {
  setStatus('Invalid URL. Use /<overlay-id>/screen/<1-8>, /<overlay-id>/goal/<metric>, or /<overlay-id>/widget/<kind>.');
} else {
  if (route.kind === 'screen') {
    if (demoEnabled) {
      const queue = new OverlayQueue(stage, route.screen, 20, (state) => setStatus(queueStateText(state)));
      queue.enqueue(demoJob(route.screen));
      setStatus(`Demo: Overlay ${route.overlayID} / Screen ${route.screen}`);
    } else {
      connectScreenCloudflare(route.overlayID, route.screen);
    }
  } else if (route.kind === 'goal' && demoEnabled) {
    renderGoal(stage, demoGoal(route.metric));
    setStatus(`Demo: Overlay ${route.overlayID} / Goal ${route.metric}`);
  } else if (route.kind === 'goal') {
    connectGoalCloudflare(route.overlayID, route.metric);
  } else if (demoEnabled) {
    renderWidget(stage, demoWidgetState(route.widget));
    setStatus(`Demo: Overlay ${route.overlayID} / Widget ${route.widget}`);
  } else {
    connectWidgetCloudflare(route.overlayID, route.widget);
  }
}

function connectWidgetCloudflare(overlayID: string, widget: WidgetKind): void {
  const order = new MessageOrder();
  const socket = new CloudOverlaySocket(`/ws/overlays/${encodeURIComponent(overlayID)}/widgets/${widget}`, (message) => {
    if (!order.accept(message) || message == null || typeof message !== 'object') return;
    if (!('type' in message) || message.type !== 'widget.state' || !('entries' in message) || !Array.isArray(message.entries)) return;
    const active = !('active' in message) || message.active !== false;
    renderWidget(stage, {...message, kind: widget, active, entries: message.entries} as WidgetState);
    setStatus(active ? `Widget updated: ${message.entries.length} entries` : 'Widget is non-active');
  }, (status) => setStatus(`${status}: Overlay ${overlayID} / Widget ${widget}`));
  socket.start();
  addEventListener('beforeunload', () => socket.stop(), {once: true});
}

function queueStateText(state: OverlayQueueState): string {
  if (state.status === 'playing') return state.queueDepth > 0 ? `Playing · ${state.queueDepth} queued` : 'Playing';
  if (state.status === 'queued') return `Queued ${state.queueDepth}`;
  return 'Ready';
}

function connectScreenCloudflare(overlayID: string, screen: number): void {
  const order = new MessageOrder();
  let socket: CloudOverlaySocket;
  const reportState = (state: OverlayQueueState): void => {
    setStatus(queueStateText(state));
    socket?.send({type: 'screen.state', status: state.status, queueDepth: state.queueDepth});
  };
  const queue = new OverlayQueue(stage, screen, 20, reportState);
  socket = new CloudOverlaySocket(`/ws/overlays/${encodeURIComponent(overlayID)}/screens/${screen}`, (message) => {
    if (!order.accept(message) || message == null || typeof message !== 'object') return;
    if ('type' in message && message.type === 'overlay.clear') {
      queue.clear();
      return;
    }
    if ('type' in message && message.type !== 'overlay.job') return;
    const queueLimit = extractQueueLimit(message);
    if (queueLimit != null) queue.setLimit(queueLimit);
    const job = extractOverlayJob(message);
    if (job) queue.enqueue(job);
  }, (status) => {
    setStatus(`${status}: Overlay ${overlayID} / Screen ${screen}`);
    if (status === 'Connected') socket.send({type: 'screen.state', ...queue.snapshot()});
  });
  socket.start();
  addEventListener('beforeunload', () => socket.stop(), {once: true});
}

function connectGoalCloudflare(overlayID: string, metric: GoalMetric): void {
  const order = new MessageOrder();
  const socket = new CloudOverlaySocket(`/ws/overlays/${encodeURIComponent(overlayID)}/goals/${metric}`, (message) => {
    if (!order.accept(message) || message == null || typeof message !== 'object') return;
    if ('type' in message && message.type !== 'goal.state') return;
    const goal = extractGoalState(message, metric);
    if (!goal) return;
    renderGoal(stage, goal);
    setStatus(`Goal updated: ${goal.current} / ${goal.target}`);
  }, (status) => setStatus(`${status}: Overlay ${overlayID} / Goal ${metric}`));
  socket.start();
  addEventListener('beforeunload', () => socket.stop(), {once: true});
}

function demoJob(screen: number): OverlayJob {
  return {
    id: `demo-${crypto.randomUUID()}`,
    screen,
    duration: 8,
    volume: 100,
    effects: ['animation', 'alert'],
    settings: {animation: 'Hearts', alertText: 'Overlay @waletagensi berhasil!', alertColor: '#ffffff', fade: true},
    context: {username: 'waletagensi'},
  };
}
