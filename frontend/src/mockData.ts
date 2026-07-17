import type {ActionItem, EventRule, OverlayScreen, TimerRule} from './types';

export const initialActions: ActionItem[] = [];
export const initialEvents: EventRule[] = [];
export const initialScreens: OverlayScreen[] = Array.from({length: 8}, (_, index) => ({
  id: index + 1,
  queueLimit: 5,
  status: 'offline',
  queueDepth: 0,
  url: '',
}));
export const initialTimers: TimerRule[] = [];
