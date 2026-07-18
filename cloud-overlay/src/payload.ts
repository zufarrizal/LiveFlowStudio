import {visualEffects, type OverlayJob, type VisualEffect} from './types';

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
  const screen = Number(candidate.screen);
  const duration = Math.min(300, Math.max(1, Number(candidate.duration) || 1));
  const volume = Math.min(100, Math.max(0, Number(candidate.volume) || 0));
  if (!id || !Number.isInteger(screen) || screen < 1 || screen > 8 || !Array.isArray(candidate.effects)) return null;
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
