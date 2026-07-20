import {goalMetrics, widgetKinds, type GoalMetric, type WidgetKind} from '../types';
import {normalizeUsername} from '../route';

const usernamePattern = /^[a-z0-9._]{2,24}$/;

export type WorkerWebSocketRoute =
  | {kind: 'publisher'; username: string}
  | {kind: 'goal'; username: string; metric: GoalMetric}
  | {kind: 'widget'; username: string; widget: WidgetKind}
  | {kind: 'screen'; username: string; screen: number};

export function parseWorkerWebSocketRoute(pathname: string): WorkerWebSocketRoute | null {
  let parts: string[];
  try {
    parts = pathname.split('/').filter(Boolean).map(decodeURIComponent);
  } catch {
    return null;
  }
  if (parts.length < 4 || parts[0].toLowerCase() !== 'ws' || parts[1].toLowerCase() !== 'users') return null;

  const username = normalizeUsername(parts[2]);
  if (!usernamePattern.test(username)) return null;

  if (parts.length === 4 && parts[3].toLowerCase() === 'publisher') {
    return {kind: 'publisher', username};
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'goals') {
    const metric = parts[4].toLowerCase() as GoalMetric;
    return goalMetrics.has(metric) ? {kind: 'goal', username, metric} : null;
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'screens') {
    const screen = Number(parts[4]);
    return Number.isInteger(screen) && screen >= 1 && screen <= 8 ? {kind: 'screen', username, screen} : null;
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'widgets') {
    const widget = parts[4].toLowerCase() as WidgetKind;
    return widgetKinds.has(widget) ? {kind: 'widget', username, widget} : null;
  }

  return null;
}
