import type {OverlayRoute} from './types';

const usernamePattern = /^[a-z0-9._]{2,24}$/;

export function normalizeUsername(value: string): string {
  return value.trim().replace(/^@+/, '').toLowerCase();
}

export function parseOverlayRoute(pathname: string): OverlayRoute | null {
  const parts = pathname.split('/').filter(Boolean);
  if (parts.length !== 3 || parts[1].toLowerCase() !== 'screen') return null;
  const username = normalizeUsername(decodeURIComponent(parts[0]));
  const screen = Number(parts[2]);
  if (!usernamePattern.test(username) || !Number.isInteger(screen) || screen < 1 || screen > 8) return null;
  return {username, screen, topic: `overlay:${username}:screen:${screen}`};
}
