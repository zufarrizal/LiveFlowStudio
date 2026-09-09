import {goalMetrics, widgetKinds, type GoalMetric, type WidgetKind} from './types';

const overlayIDPattern = /^[0-9]{8}$/;

export function parseOverlayID(value: unknown): string | null {
  const overlayID = String(value ?? '').trim();
  return overlayIDPattern.test(overlayID) ? overlayID : null;
}

export function parseScreenNumber(value: unknown): number | null {
  const screen = Number(value);
  return Number.isInteger(screen) && screen >= 1 && screen <= 8 ? screen : null;
}

export function parseGoalMetric(value: unknown): GoalMetric | null {
  const metric = String(value).toLowerCase() as GoalMetric;
  return goalMetrics.has(metric) ? metric : null;
}

export function parseWidgetKind(value: unknown): WidgetKind | null {
  const widget = String(value).toLowerCase() as WidgetKind;
  return widgetKinds.has(widget) ? widget : null;
}
