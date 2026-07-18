import {createClient, type RealtimeChannel} from '@supabase/supabase-js';
import {extractOverlayJob, extractQueueLimit} from './payload';
import {OverlayQueue} from './queue';
import {parseOverlayRoute} from './route';
import type {OverlayJob} from './types';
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

const defaultSupabaseURL = 'https://aarxesjnparsdpzrjbpt.supabase.co';
const defaultSupabasePublishableKey = 'sb_publishable_UB0QbjR7W_uQS3dNxpy4ww_Xe7d7y_P';

function setStatus(status: string): void {
  debug.textContent = status;
  console.info(`[LiveFlow Overlay] ${status}`);
}

const route = parseOverlayRoute(location.pathname);
if (!route) {
  setStatus('Invalid URL. Use /<tiktok-username>/screen/<1-8>.');
} else {
  const queue = new OverlayQueue(stage, route.screen, 20, setStatus);
  if (demoEnabled) {
    queue.enqueue(demoJob(route.screen));
    setStatus(`Demo: @${route.username} / Screen ${route.screen}`);
  } else {
    void connectRealtime(route.topic, route.username, queue);
  }
}

async function connectRealtime(topic: string, username: string, queue: OverlayQueue): Promise<void> {
  const projectURL = String(import.meta.env.VITE_SUPABASE_URL ?? defaultSupabaseURL).trim().replace(/\/$/, '');
  const publishableKey = String(import.meta.env.VITE_SUPABASE_PUBLISHABLE_KEY ?? defaultSupabasePublishableKey).trim();
  const privateChannel = false;
  if (!/^https:\/\/[^/]+\.supabase\.co$/.test(projectURL) || !publishableKey) {
    setStatus('Supabase environment variables are missing or invalid.');
    return;
  }

  const supabase = createClient(projectURL, publishableKey, {
    auth: {
      persistSession: true,
      autoRefreshToken: true,
      detectSessionInUrl: false,
      storageKey: `liveflow-overlay-${username}`,
    },
  });

  const channel = supabase.channel(topic, {
    config: {private: privateChannel, broadcast: {ack: false, self: false}},
  });
  const acceptJob = (message: unknown): void => {
	const queueLimit = extractQueueLimit(message);
	if (queueLimit != null) queue.setLimit(queueLimit);
    const job = extractOverlayJob(message);
    if (job) queue.enqueue(job);
  };
  channel
    .on('broadcast', {event: 'overlay.job'}, acceptJob)
    .on('broadcast', {event: 'job'}, acceptJob)
    .on('broadcast', {event: 'overlay.clear'}, () => queue.clear())
    .subscribe((status, error) => {
      if (status === 'SUBSCRIBED') setStatus(`Connected: @${username}`);
      else if (error) setStatus(`Realtime ${status}: ${error.message}`);
      else setStatus(`Realtime: ${status}`);
    });

  addEventListener('beforeunload', () => void closeChannel(channel), {once: true});
}

async function closeChannel(channel: RealtimeChannel): Promise<void> {
  await channel.unsubscribe();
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
