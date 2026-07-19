import type {EffectType} from './types';

// Initial production surface. Features stay in the codebase and can be exposed
// again here after their backend execution path is complete and tested.
export const productionModules = new Set(['Setup', 'Overlays', 'Actions']);

export const productionActionEffects: ReadonlySet<EffectType> = new Set([
  'animation',
  'picture',
  'audio',
  'video',
  'youtube',
  'alert',
  'minecraft',
  'keystroke',
  'goal',
]);

export const productionSetupSections = new Set([
  'connect',
  'points',
  'subscriber',
  'levels',
  'minecraft',
  'reset',
  'account',
  'transfer',
  'advanced',
]);

export const productionUI = {
  headerSearch: false,
  headerNotifications: false,
  headerHelp: false,
  setupDesktopBanner: false,
  setupOBS: false,
  setupStreamerbot: false,
  setupDebug: false,
  setupLocalization: false,
  timerRules: false,
  actionFade: false,
  actionSkipOnNext: false,
  animationLibrary: false,
  globalOverlaySettings: false,
} as const;
