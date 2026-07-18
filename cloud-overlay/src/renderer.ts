import type {OverlayJob} from './types';

const allowedMediaProtocols = new Set(['https:', 'blob:', 'data:']);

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

export function localVideoURL(assetId: string, pathname = location.pathname, origin = location.origin): string {
  if (!/^[a-f0-9]{64}\.(?:mp4|webm|ogv|m4v)$/i.test(assetId)) return '';
  const parts = pathname.split('/').filter(Boolean);
  if (parts.length < 3 || parts[1]?.toLowerCase() !== 'screen') return '';
  return `${origin}/${encodeURIComponent(parts[0])}/media/video/${encodeURIComponent(assetId.toLowerCase())}`;
}

export function localPictureURL(assetId: string, pathname = location.pathname, origin = location.origin): string {
  if (!/^[a-f0-9]{64}\.(?:png|jpg|jpeg|gif|webp)$/i.test(assetId)) return '';
  const parts = pathname.split('/').filter(Boolean);
  if (parts.length < 3 || parts[1]?.toLowerCase() !== 'screen') return '';
  return `${origin}/${encodeURIComponent(parts[0])}/media/picture/${encodeURIComponent(assetId.toLowerCase())}`;
}

function youtubeEmbed(value: string): string {
  if (!value) return '';
  try {
    const parsed = new URL(value);
    const host = parsed.hostname.toLowerCase().replace(/^www\./, '');
    let id = '';
    if (host === 'youtu.be') id = parsed.pathname.split('/').filter(Boolean)[0] ?? '';
    if (host === 'youtube.com' || host === 'm.youtube.com') {
      id = parsed.searchParams.get('v') ?? parsed.pathname.match(/^\/(?:embed|shorts)\/([^/?]+)/)?.[1] ?? '';
    }
    return /^[a-zA-Z0-9_-]{6,20}$/.test(id)
      ? `https://www.youtube-nocookie.com/embed/${encodeURIComponent(id)}?autoplay=1&controls=0&rel=0`
      : '';
  } catch {
    return '';
  }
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

export function renderOverlayJob(stage: HTMLElement, job: OverlayJob): void {
  stage.replaceChildren();
  stage.classList.toggle('fade-enabled', Boolean(job.settings.fade));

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
    const source = youtubeEmbed(textSetting(job.settings, 'youtube'));
    if (source) {
      const frame = document.createElement('iframe');
      frame.src = source;
      frame.allow = 'autoplay; encrypted-media; picture-in-picture';
      frame.referrerPolicy = 'strict-origin-when-cross-origin';
      frame.allowFullscreen = true;
      layer(stage, 'media-layer youtube-layer').append(frame);
    }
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
}
