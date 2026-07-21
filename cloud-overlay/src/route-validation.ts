import {goalMetrics, widgetKinds, type GoalMetric, type WidgetKind} from './types';

const usernamePattern = /^[a-z0-9._]{2,24}$/;

export function normalizeUsername(value: string): string {
  return value.trim().replace(/^@+/, '').toLowerCase();
}

export function parseUsername(value: string): string | null {
  const username = normalizeUsername(value);
  return usernamePattern.test(username) ? username : null;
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
