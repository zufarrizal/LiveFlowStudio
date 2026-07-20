import {goalMetrics, widgetKinds, type GoalMetric, type OverlayRoute, type WidgetKind} from './types';

const usernamePattern = /^[a-z0-9._]{2,24}$/;

export function normalizeUsername(value: string): string {
  return value.trim().replace(/^@+/, '').toLowerCase();
}

export function parseOverlayRoute(pathname: string): OverlayRoute | null {
  const parts = pathname.split('/').filter(Boolean);
  if (parts.length !== 3) return null;
  const username = normalizeUsername(decodeURIComponent(parts[0]));
  if (!usernamePattern.test(username)) return null;
  if (parts[1].toLowerCase() === 'screen') {
    const screen = Number(parts[2]);
    if (!Number.isInteger(screen) || screen < 1 || screen > 8) return null;
    return {kind: 'screen', username, screen, topic: `overlay:${username}:screen:${screen}`};
  }
  if (parts[1].toLowerCase() === 'goal') {
    const metric = decodeURIComponent(parts[2]).toLowerCase() as GoalMetric;
    if (!goalMetrics.has(metric)) return null;
    return {kind: 'goal', username, metric, topic: `goals:${username}`};
  }
  if (parts[1].toLowerCase() === 'widget') {
    const widget = decodeURIComponent(parts[2]).toLowerCase() as WidgetKind;
    if (!widgetKinds.has(widget)) return null;
    return {kind: 'widget', username, widget, topic: `widgets:${username}:${widget}`};
  }
  return null;
}
