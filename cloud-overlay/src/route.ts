import {parseGoalMetric, parseScreenNumber, parseUsername, parseWidgetKind} from './route-validation';
import type {OverlayRoute} from './types';

export {normalizeUsername} from './route-validation';

export function parseOverlayRoute(pathname: string): OverlayRoute | null {
  const parts = pathname.split('/').filter(Boolean);
  if (parts.length !== 3) return null;
  let usernamePart: string;
  let valuePart: string;
  try {
    usernamePart = decodeURIComponent(parts[0]);
    valuePart = decodeURIComponent(parts[2]);
  } catch {
    return null;
  }
  const username = parseUsername(usernamePart);
  if (!username) return null;
  if (parts[1].toLowerCase() === 'screen') {
    const screen = parseScreenNumber(valuePart);
    if (screen == null) return null;
    return {kind: 'screen', username, screen, topic: `overlay:${username}:screen:${screen}`};
  }
  if (parts[1].toLowerCase() === 'goal') {
    const metric = parseGoalMetric(valuePart);
    if (!metric) return null;
    return {kind: 'goal', username, metric, topic: `goals:${username}`};
  }
  if (parts[1].toLowerCase() === 'widget') {
    const widget = parseWidgetKind(valuePart);
    if (!widget) return null;
    return {kind: 'widget', username, widget, topic: `widgets:${username}:${widget}`};
  }
  return null;
}
