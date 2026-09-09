import {parseGoalMetric, parseOverlayID, parseScreenNumber, parseWidgetKind} from './route-validation';
import type {OverlayRoute} from './types';

export function parseOverlayRoute(pathname: string): OverlayRoute | null {
  const parts = pathname.split('/').filter(Boolean);
  if (parts.length !== 3) return null;
  let overlayIDPart: string;
  let valuePart: string;
  try {
    overlayIDPart = decodeURIComponent(parts[0]);
    valuePart = decodeURIComponent(parts[2]);
  } catch {
    return null;
  }
  const overlayID = parseOverlayID(overlayIDPart);
  if (!overlayID) return null;
  if (parts[1].toLowerCase() === 'screen') {
    const screen = parseScreenNumber(valuePart);
    if (screen == null) return null;
    return {kind: 'screen', overlayID, screen, topic: `overlay:${overlayID}:screen:${screen}`};
  }
  if (parts[1].toLowerCase() === 'goal') {
    const metric = parseGoalMetric(valuePart);
    if (!metric) return null;
    return {kind: 'goal', overlayID, metric, topic: `goals:${overlayID}`};
  }
  if (parts[1].toLowerCase() === 'widget') {
    const widget = parseWidgetKind(valuePart);
    if (!widget) return null;
    return {kind: 'widget', overlayID, widget, topic: `widgets:${overlayID}:${widget}`};
  }
  return null;
}
