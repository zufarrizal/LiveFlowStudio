import {parseGoalMetric, parseOverlayID, parseScreenNumber, parseWidgetKind} from '../route-validation';
import type {GoalMetric, WidgetKind} from '../types';

export type WorkerWebSocketRoute =
  | {kind: 'publisher'; overlayID: string}
  | {kind: 'goal'; overlayID: string; metric: GoalMetric}
  | {kind: 'widget'; overlayID: string; widget: WidgetKind}
  | {kind: 'screen'; overlayID: string; screen: number};

export function parseWorkerWebSocketRoute(pathname: string): WorkerWebSocketRoute | null {
  let parts: string[];
  try {
    parts = pathname.split('/').filter(Boolean).map(decodeURIComponent);
  } catch {
    return null;
  }
  if (parts.length < 4 || parts[0].toLowerCase() !== 'ws' || parts[1].toLowerCase() !== 'overlays') return null;

  const overlayID = parseOverlayID(parts[2]);
  if (!overlayID) return null;

  if (parts.length === 4 && parts[3].toLowerCase() === 'publisher') {
    return {kind: 'publisher', overlayID};
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'goals') {
    const metric = parseGoalMetric(parts[4]);
    return metric ? {kind: 'goal', overlayID, metric} : null;
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'screens') {
    const screen = parseScreenNumber(parts[4]);
    return screen == null ? null : {kind: 'screen', overlayID, screen};
  }

  if (parts.length === 5 && parts[3].toLowerCase() === 'widgets') {
    const widget = parseWidgetKind(parts[4]);
    return widget ? {kind: 'widget', overlayID, widget} : null;
  }

  return null;
}
