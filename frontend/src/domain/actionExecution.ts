import {actionEffectLabel} from './actionEffects.ts';
import type {ActionEffectExecutionItem, ActionExecutionItem, ActionExecutionRecord, ActionExecutionStatus} from '../types';

const executionHistoryDisplayLimit = 15;
const pendingExecutionJobLimit = 100;

const executionStatusRank: Record<ActionExecutionStatus, number> = {
  queued: 0,
  running: 1,
  success: 2,
  failed: 2,
  cancelled: 2,
};

const terminalExecutionStatuses = new Set<ActionExecutionStatus>(['success', 'failed', 'cancelled']);

type ActionEffectExecutionView = ActionEffectExecutionItem & {reported: boolean};
export type ActionExecutionView = ActionExecutionItem & {effects: ActionEffectExecutionView[]};
export type ActionExecutionState = {
  items: ActionExecutionView[];
  pendingEffects: Record<string, ActionEffectExecutionItem[]>;
};
export type ActionExecutionStateAction =
  | {type: 'clear'}
  | {type: 'execution'; item: ActionExecutionItem}
  | {type: 'effect'; item: ActionEffectExecutionItem}
  | {type: 'snapshot'; records: ActionExecutionRecord[]};

export const initialActionExecutionState: ActionExecutionState = {items: [], pendingEffects: {}};

const timestamp = (value: string): number => {
  const parsed = new Date(value).getTime();
  return Number.isNaN(parsed) ? 0 : parsed;
};

const canReplace = (
  currentStatus: ActionExecutionStatus,
  currentUpdatedAt: string,
  nextStatus: ActionExecutionStatus,
  nextUpdatedAt: string,
): boolean => {
  const currentRank = executionStatusRank[currentStatus];
  const nextRank = executionStatusRank[nextStatus];
  if (nextRank !== currentRank) return nextRank > currentRank;
  return timestamp(nextUpdatedAt) >= timestamp(currentUpdatedAt);
};

const reconcileEffectResults = (item: ActionExecutionItem, previous: ActionEffectExecutionView[]): ActionEffectExecutionView[] =>
  (item.effectTypes || []).map((effect, effectIndex) => {
    const existing = previous.find((result) => result.effectIndex === effectIndex);
    if (existing && (terminalExecutionStatuses.has(existing.status) || !terminalExecutionStatuses.has(item.status))) return existing;
    const success = item.status === 'success';
    const cancelled = item.status === 'failed' || item.status === 'cancelled';
    return {
      jobId: item.jobId,
      effectIndex,
      effect,
      label: actionEffectLabel(effect),
      status: success ? 'success' : cancelled ? 'cancelled' : 'queued',
      target: item.target,
      detail: success ? 'Effect completed' : cancelled ? 'Effect was not executed' : 'Waiting to run',
      updatedAt: item.updatedAt,
      reported: false,
    };
  });

export const reconcileExecutionEvent = (
  current: ActionExecutionView[],
  item: ActionExecutionItem,
  limit = executionHistoryDisplayLimit,
): ActionExecutionView[] => {
  const existing = current.find((entry) => entry.jobId === item.jobId);
  if (existing && !canReplace(existing.status, existing.updatedAt, item.status, item.updatedAt)) return current;
  const updated: ActionExecutionView = {...item, effects: reconcileEffectResults(item, existing?.effects || [])};
  return [updated, ...current.filter((entry) => entry.jobId !== item.jobId)].slice(0, limit);
};

export const reconcileEffectEvent = (
  current: ActionExecutionView[],
  item: ActionEffectExecutionItem,
): ActionExecutionView[] => current.map((entry) => {
  if (entry.jobId !== item.jobId) return entry;
  const existing = entry.effects.find((effect) => effect.effectIndex === item.effectIndex);
  const incoming: ActionEffectExecutionView = {...item, reported: true};
  if (existing) {
    if (existing.reported && !canReplace(existing.status, existing.updatedAt, item.status, item.updatedAt)) return entry;
    if (!existing.reported && executionStatusRank[item.status] < executionStatusRank[existing.status]) return entry;
  }
  const effects = [...entry.effects.filter((effect) => effect.effectIndex !== item.effectIndex), incoming]
    .sort((left, right) => left.effectIndex - right.effectIndex);
  return {...entry, effects, updatedAt: timestamp(item.updatedAt) > timestamp(entry.updatedAt) ? item.updatedAt : entry.updatedAt};
});

export const reconcilePendingEffect = (
  current: ActionEffectExecutionItem[],
  item: ActionEffectExecutionItem,
): ActionEffectExecutionItem[] => {
  const existing = current.find((effect) => effect.effectIndex === item.effectIndex);
  if (existing && !canReplace(existing.status, existing.updatedAt, item.status, item.updatedAt)) return current;
  return [...current.filter((effect) => effect.effectIndex !== item.effectIndex), item]
    .sort((left, right) => left.effectIndex - right.effectIndex);
};

export const mergeExecutionSnapshot = (
  current: ActionExecutionView[],
  records: ActionExecutionRecord[],
  limit = executionHistoryDisplayLimit,
): ActionExecutionView[] => {
  const liveOrder = new Map(current.map((item, index) => [item.jobId, index]));
  const snapshotOrder = new Map(records.map((record, index) => [record.execution.jobId, index]));
  let merged = current;
  for (const record of [...records].reverse()) {
    if (!record?.execution?.jobId) continue;
    merged = reconcileExecutionEvent(merged, record.execution, Number.MAX_SAFE_INTEGER);
    for (const effect of record.effects || []) merged = reconcileEffectEvent(merged, effect);
  }
  return [...merged].sort((left, right) => {
    const byTime = timestamp(right.updatedAt) - timestamp(left.updatedAt);
    if (byTime !== 0) return byTime;
    const leftLive = liveOrder.has(left.jobId);
    const rightLive = liveOrder.has(right.jobId);
    if (leftLive !== rightLive) return leftLive ? -1 : 1;
    if (leftLive && rightLive) return (liveOrder.get(left.jobId) || 0) - (liveOrder.get(right.jobId) || 0);
    return (snapshotOrder.get(left.jobId) || 0) - (snapshotOrder.get(right.jobId) || 0);
  }).slice(0, limit);
};

const applyPendingEffects = (state: ActionExecutionState): ActionExecutionState => {
  let items = state.items;
  const pendingEffects: Record<string, ActionEffectExecutionItem[]> = {};
  for (const [jobId, effects] of Object.entries(state.pendingEffects)) {
    if (!items.some((entry) => entry.jobId === jobId)) {
      pendingEffects[jobId] = effects;
      continue;
    }
    for (const effect of effects) items = reconcileEffectEvent(items, effect);
  }
  return {items, pendingEffects};
};

export function actionExecutionReducer(state: ActionExecutionState, action: ActionExecutionStateAction): ActionExecutionState {
  switch (action.type) {
    case 'clear':
      return {items: [], pendingEffects: {}};
    case 'execution':
      return applyPendingEffects({...state, items: reconcileExecutionEvent(state.items, action.item)});
    case 'effect': {
      if (state.items.some((entry) => entry.jobId === action.item.jobId)) {
        return {...state, items: reconcileEffectEvent(state.items, action.item)};
      }
      const pendingEffects = {...state.pendingEffects, [action.item.jobId]: reconcilePendingEffect(state.pendingEffects[action.item.jobId] || [], action.item)};
      const jobIDs = Object.keys(pendingEffects);
      if (jobIDs.length > pendingExecutionJobLimit) delete pendingEffects[jobIDs[0]];
      return {...state, pendingEffects};
    }
    case 'snapshot':
      return applyPendingEffects({...state, items: mergeExecutionSnapshot(state.items, action.records)});
  }
}
