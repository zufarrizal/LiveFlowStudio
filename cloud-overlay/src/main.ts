import {CloudOverlaySocket, MessageOrder} from './cloudsocket';
import {demoGoal, renderGoal} from './goal';
import {extractGoalState, extractOverlayJob, extractQueueLimit} from './payload';
import {OverlayQueue} from './queue';
import {parseOverlayRoute} from './route';
import type {GoalMetric, OverlayJob} from './types';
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
  setStatus('Invalid URL. Use /<username>/screen/<1-8> or /<username>/goal/<metric>.');
} else {
  if (route.kind === 'screen') {
    const queue = new OverlayQueue(stage, route.screen, 20, setStatus);
    if (demoEnabled) {
      queue.enqueue(demoJob(route.screen));
      setStatus(`Demo: @${route.username} / Screen ${route.screen}`);
    } else {
      connectScreenCloudflare(route.username, route.screen, queue);
    }
  } else if (demoEnabled) {
    renderGoal(stage, demoGoal(route.metric));
    setStatus(`Demo: @${route.username} / Goal ${route.metric}`);
  } else {
    connectGoalCloudflare(route.username, route.metric);
  }
}

function connectScreenCloudflare(username: string, screen: number, queue: OverlayQueue): void {
  const order = new MessageOrder();
  const socket = new CloudOverlaySocket(`/ws/users/${encodeURIComponent(username)}/screens/${screen}`, (message) => {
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
  }, (status) => setStatus(`${status}: @${username} / Screen ${screen}`));
  socket.start();
  addEventListener('beforeunload', () => socket.stop(), {once: true});
}

function connectGoalCloudflare(username: string, metric: GoalMetric): void {
  const order = new MessageOrder();
  const socket = new CloudOverlaySocket(`/ws/users/${encodeURIComponent(username)}/goals/${metric}`, (message) => {
    if (!order.accept(message) || message == null || typeof message !== 'object') return;
    if ('type' in message && message.type !== 'goal.state') return;
    const goal = extractGoalState(message, metric);
    if (!goal) return;
    renderGoal(stage, goal);
    setStatus(`Goal updated: ${goal.current} / ${goal.target}`);
  }, (status) => setStatus(`${status}: @${username} / Goal ${metric}`));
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
