import {parseGoalMetric, parseScreenNumber, parseUsername, parseWidgetKind} from '../route-validation';
import type {GoalMetric, WidgetKind} from '../types';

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

  const username = parseUsername(parts[2]);
  if (!username) return null;

  if (parts.length === 4 && parts[3].toLowerCase() === 'publisher') {
    return {kind: 'publisher', username};
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'goals') {
    const metric = parseGoalMetric(parts[4]);
    return metric ? {kind: 'goal', username, metric} : null;
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'screens') {
    const screen = parseScreenNumber(parts[4]);
    return screen == null ? null : {kind: 'screen', username, screen};
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'widgets') {
    const widget = parseWidgetKind(parts[4]);
    return widget ? {kind: 'widget', username, widget} : null;
  }

  return null;
}
