import {parseOverlayRoute} from './route';
import type {OverlayJob} from './types';

const allowedMediaProtocols = new Set(['https:', 'blob:', 'data:']);

type YouTubePlayer = {
  destroy(): void;
  mute(): void;
  playVideo(): void;
  setVolume(volume: number): void;
};

type YouTubePlayerEvent = {target: YouTubePlayer};
type YouTubeAPI = {
  Player: new (element: HTMLElement, options: {
    videoId?: string;
    playerVars?: Record<string, string | number>;
    events: {
      onReady(event: YouTubePlayerEvent): void;
      onAutoplayBlocked(event: YouTubePlayerEvent): void;
    };
  }) => YouTubePlayer;
};

declare global {
  interface Window {
    YT?: YouTubeAPI;
    onYouTubeIframeAPIReady?: () => void;
  }
}

let youtubeAPIPromise: Promise<YouTubeAPI> | undefined;

function textSetting(settings: Record<string, unknown>, ...keys: string[]): string {
  for (const key of keys) {
    const value = String(settings[key] ?? '').trim();
    if (value) return value;
  }
  return '';
}

function safeMediaURL(value: string): string {
  if (!value) return '';
  try {
    const parsed = new URL(value, location.href);
    return allowedMediaProtocols.has(parsed.protocol) ? parsed.href : '';
  } catch {
    return '';
  }
}

function localMediaURL(kind: 'video' | 'picture', assetId: string, pathname: string, origin: string): string {
  const pattern = kind === 'video'
    ? /^[a-f0-9]{64}\.(?:mp4|webm|ogv|m4v)$/i
    : /^[a-f0-9]{64}\.(?:png|jpg|jpeg|gif|webp)$/i;
  if (!pattern.test(assetId)) return '';
  const route = parseOverlayRoute(pathname);
  if (route?.kind !== 'screen') return '';
  return `${origin}/${encodeURIComponent(route.overlayID)}/media/${kind}/${encodeURIComponent(assetId.toLowerCase())}`;
}

export function localVideoURL(assetId: string, pathname = location.pathname, origin = location.origin): string {
  return localMediaURL('video', assetId, pathname, origin);
}

export function localPictureURL(assetId: string, pathname = location.pathname, origin = location.origin): string {
  return localMediaURL('picture', assetId, pathname, origin);
}

export function youtubeVideoID(value: string): string {
  if (!value) return '';
  try {
    const parsed = new URL(value);
    const host = parsed.hostname.toLowerCase().replace(/^www\./, '');
    let id = '';
    if (host === 'youtu.be') id = parsed.pathname.split('/').filter(Boolean)[0] ?? '';
    if (host === 'youtube.com' || host === 'm.youtube.com') {
      id = parsed.searchParams.get('v') ?? parsed.pathname.match(/^\/(?:embed|shorts)\/([^/?]+)/)?.[1] ?? '';
    }
    return /^[a-zA-Z0-9_-]{6,20}$/.test(id) ? id : '';
  } catch {
    return '';
  }
}

export function mutedYouTubeEmbed(videoID: string): string {
  return videoID
    ? `https://www.youtube-nocookie.com/embed/${encodeURIComponent(videoID)}?autoplay=1&mute=1&playsinline=1&controls=0&rel=0`
    : '';
}

function audibleYouTubeEmbed(videoID: string): string {
  const origin = encodeURIComponent(location.origin);
  return videoID
    ? `https://www.youtube-nocookie.com/embed/${encodeURIComponent(videoID)}?autoplay=1&playsinline=1&controls=0&rel=0&enablejsapi=1&origin=${origin}`
    : '';
}

function loadYouTubeAPI(): Promise<YouTubeAPI> {
  if (window.YT?.Player) return Promise.resolve(window.YT);
  if (youtubeAPIPromise) return youtubeAPIPromise;
  youtubeAPIPromise = new Promise<YouTubeAPI>((resolve, reject) => {
    const previousReady = window.onYouTubeIframeAPIReady;
    const timeout = window.setTimeout(() => reject(new Error('YouTube IFrame API timed out')), 5000);
    window.onYouTubeIframeAPIReady = () => {
      window.clearTimeout(timeout);
      previousReady?.();
      if (window.YT?.Player) resolve(window.YT);
      else reject(new Error('YouTube IFrame API did not initialize'));
    };
    const script = document.createElement('script');
    script.src = 'https://www.youtube.com/iframe_api';
    script.async = true;
    script.addEventListener('error', () => {
      window.clearTimeout(timeout);
      reject(new Error('YouTube IFrame API failed to load'));
    }, {once: true});
    document.head.append(script);
  });
  return youtubeAPIPromise;
}

export function retryYouTubeMuted(player: Pick<YouTubePlayer, 'mute' | 'playVideo'>): void {
  player.mute();
  player.playVideo();
  console.warn('YouTube autoplay with sound was blocked; playback continued muted.');
}

function renderYouTube(stage: HTMLElement, value: string, volume: number): () => void {
  const videoID = youtubeVideoID(value);
  if (!videoID) return () => undefined;
  const target = layer(stage, 'media-layer youtube-layer');
  const frame = document.createElement('iframe');
  frame.src = audibleYouTubeEmbed(videoID);
  frame.allow = 'autoplay; encrypted-media; picture-in-picture';
  frame.referrerPolicy = 'strict-origin-when-cross-origin';
  frame.allowFullscreen = true;
  target.append(frame);
  let disposed = false;
  let fallbackAttempted = false;
  let player: YouTubePlayer | undefined;
  void loadYouTubeAPI().then((api) => {
    if (disposed || !frame.isConnected) return;
    player = new api.Player(frame, {
      events: {
        onReady: (event) => {
          event.target.setVolume(Math.max(0, Math.min(100, volume)));
          event.target.playVideo();
        },
        onAutoplayBlocked: (event) => {
          if (fallbackAttempted) return;
          fallbackAttempted = true;
          retryYouTubeMuted(event.target);
        },
      },
    });
  }).catch((error: unknown) => {
    if (disposed || !frame.isConnected) return;
    console.warn('YouTube API unavailable; using muted autoplay iframe.', error);
    frame.src = mutedYouTubeEmbed(videoID);
  });
  return () => {
    disposed = true;
    player?.destroy();
  };
}

function replaceTokens(value: string, context: Record<string, string>): string {
  return value.replace(/\{([a-zA-Z0-9_]+)\}/g, (_match, key: string) => context[key] ?? '');
}

function layer(stage: HTMLElement, className: string): HTMLDivElement {
  const element = document.createElement('div');
  element.className = `overlay-layer ${className}`;
  stage.append(element);
  return element;
}

export async function playVideoWithMutedFallback(video: HTMLVideoElement): Promise<boolean> {
  try {
    await video.play();
    return true;
  } catch {
    video.muted = true;
    try {
      await video.play();
      console.warn('Video autoplay with sound was blocked; playback continued muted.');
      return true;
    } catch (error: unknown) {
      console.error('Video playback failed', error);
      return false;
    }
  }
}

function renderAnimation(stage: HTMLElement, name: string): void {
  if (!name) return;
  const target = layer(stage, 'animation-layer');
  const normalized = name.toLowerCase();
  const symbols = normalized.includes('heart')
    ? ['❤', '💖', '💕']
    : normalized.includes('firework')
      ? ['✨', '🎆', '🎇']
      : ['🎉', '◆', '●', '■'];
  for (let index = 0; index < 32; index += 1) {
    const symbol = document.createElement('span');
    symbol.className = 'animation-symbol';
    symbol.textContent = symbols[index % symbols.length];
    symbol.style.left = `${(index * 37) % 101}%`;
    symbol.style.animationDelay = `${-(index % 9) * 0.37}s`;
    symbol.style.animationDuration = `${2.8 + (index % 7) * 0.24}s`;
    target.append(symbol);
  }
}

export function renderOverlayJob(stage: HTMLElement, job: OverlayJob): () => void {
  stage.replaceChildren();
  stage.classList.toggle('fade-enabled', Boolean(job.settings.fade));
  let cleanupYouTube: () => void = () => undefined;

  if (job.effects.includes('picture')) {
    const asset = textSetting(job.settings, 'pictureAsset');
    const source = localPictureURL(asset) || safeMediaURL(textSetting(job.settings, 'pictureUrl', 'pictureURL', 'picture'));
    if (source) {
      const image = document.createElement('img');
      image.src = source;
      image.alt = '';
      layer(stage, 'media-layer picture-layer').append(image);
    }
  }

  if (job.effects.includes('video')) {
    const asset = textSetting(job.settings, 'videoAsset');
    const source = localVideoURL(asset) || safeMediaURL(textSetting(job.settings, 'videoUrl', 'videoURL', 'video'));
    if (source) {
      const video = document.createElement('video');
      video.src = source;
      video.autoplay = true;
      video.playsInline = true;
      video.volume = Math.max(0, Math.min(1, job.volume / 100));
      layer(stage, 'media-layer video-layer').append(video);
      void playVideoWithMutedFallback(video);
    }
  }

  if (job.effects.includes('youtube')) {
    cleanupYouTube = renderYouTube(stage, textSetting(job.settings, 'youtube'), job.volume);
  }

  if (job.effects.includes('animation')) {
    renderAnimation(stage, textSetting(job.settings, 'animation'));
  }

  if (job.effects.includes('alert')) {
    const alertText = textSetting(job.settings, 'alertText');
    if (alertText) {
      const card = document.createElement('div');
      card.className = 'alert-card';
      card.textContent = replaceTokens(alertText, job.context);
      const color = textSetting(job.settings, 'alertColor');
      if (/^#[0-9a-fA-F]{6}$/.test(color)) card.style.color = color;
      layer(stage, 'alert-layer').append(card);
    }
  }
  return () => cleanupYouTube();
}
