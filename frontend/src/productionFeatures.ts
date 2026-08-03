import type {EffectType} from './types';

// Initial production surface. Features listed here have complete and tested
// execution paths.
export const productionModules = new Set(['Start', 'Setup', 'Overlays', 'Actions', 'Shop', 'Support']);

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
  'saweria',
  'minecraft',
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
