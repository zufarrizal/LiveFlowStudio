import {parseGoalMetric, parseScreenNumber} from './route-validation';
import {visualEffects, type GoalAppearance, type GoalMetric, type GoalState, type OverlayJob, type VisualEffect} from './types';

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function stringRecord(value: unknown): Record<string, string> {
  if (!isRecord(value)) return {};
  return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, String(item ?? '')]));
}

export function extractOverlayJob(message: unknown): OverlayJob | null {
  if (!isRecord(message)) return null;
  const outer = isRecord(message.payload) ? message.payload : message;
  const candidate = isRecord(outer.job) ? outer.job : outer;
  const id = String(candidate.id ?? '').trim();
  const screen = parseScreenNumber(candidate.screen);
  const duration = Math.min(300, Math.max(1, Number(candidate.duration) || 1));
  const volume = Math.min(100, Math.max(0, Number(candidate.volume) || 0));
  if (!id || screen == null || !Array.isArray(candidate.effects)) return null;
  const effects = candidate.effects
    .map((effect) => String(effect))
    .filter((effect): effect is VisualEffect => visualEffects.has(effect as VisualEffect));
  if (effects.length === 0) return null;
  return {
    id,
    actionId: candidate.actionId == null ? undefined : String(candidate.actionId),
    screen,
    duration,
    volume,
    effects,
    settings: isRecord(candidate.settings) ? candidate.settings : {},
    context: stringRecord(candidate.context),
    createdAt: candidate.createdAt == null ? undefined : String(candidate.createdAt),
  };
}

export function extractQueueLimit(message: unknown): number | null {
  if (!isRecord(message)) return null;
  const outer = isRecord(message.payload) ? message.payload : message;
  const value = Number(outer.queueLimit);
  return Number.isFinite(value) ? Math.min(1000, Math.max(0, Math.trunc(value))) : null;
}

function finiteNumber(value: unknown, fallback: number): number {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
}

function goalAppearance(value: unknown): GoalAppearance {
  const item = isRecord(value) ? value : {};
  return {
    font: String(item.font ?? 'Exo 2'),
    fontSize: Math.min(160, Math.max(10, finiteNumber(item.fontSize, 50))),
    lineSpacing: Math.min(200, Math.max(0, finiteNumber(item.lineSpacing, 80))),
    letterSpacing: Math.min(200, Math.max(0, finiteNumber(item.letterSpacing, 50))),
    variation: String(item.variation ?? 'default'),
    backgroundColor: String(item.backgroundColor ?? 'rgba(23, 139, 189, 0.6)'),
    fontColor: String(item.fontColor ?? '#d6eaff'),
    percentageColor: String(item.percentageColor ?? '#d6eaff'),
    progressColor: String(item.progressColor ?? '#941e41'),
    remainingColor: String(item.remainingColor ?? '#5ab1d6'),
    showTitle: item.showTitle !== false,
    parallelogram: item.parallelogram !== false,
  };
}

export function extractGoalState(message: unknown, wanted: GoalMetric): GoalState | null {
  if (!isRecord(message)) return null;
  const outer = isRecord(message.payload) ? message.payload : message;
  const candidate = isRecord(outer.goal)
    ? outer.goal
    : Array.isArray(outer.goals)
      ? outer.goals.find((item) => isRecord(item) && parseGoalMetric(item.metric) === wanted)
      : null;
  if (!isRecord(candidate)) return null;
  const metric = parseGoalMetric(candidate.metric);
  const target = Math.max(1, Math.trunc(finiteNumber(candidate.target, 1)));
  if (!metric) return null;
  return {
    metric,
    label: String(candidate.label ?? metric),
    unit: String(candidate.unit ?? ''),
    title: String(candidate.title ?? candidate.label ?? metric),
    current: Math.max(0, Math.trunc(finiteNumber(candidate.current, 0))),
    target,
    active: candidate.active !== false,
    style: Math.min(7, Math.max(1, Math.trunc(finiteNumber(candidate.style, 1)))),
    appearance: goalAppearance(candidate.appearance),
    hidden: candidate.active === false || candidate.hidden === true,
  };
}
