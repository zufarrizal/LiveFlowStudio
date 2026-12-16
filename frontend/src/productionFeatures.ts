import type {EffectType} from './types';

// Initial production surface. Features listed here have complete and tested
// execution paths.
export const productionModules: Readonly<Record<string, true>> = {
  Start: true,
  Setup: true,
  Overlays: true,
  Actions: true,
  Support: true,
};

export const productionActionEffects: Readonly<Partial<Record<EffectType, true>>> = {
  animation: true,
  picture: true,
  audio: true,
  video: true,
  youtube: true,
  alert: true,
  webhook: true,
  minecraft: true,
  keystroke: true,
  goal: true,
};

export const productionSetupSections: Readonly<Record<string, true>> = {
  connect: true,
  saweria: true,
  minecraft: true,
  account: true,
  transfer: true,
  advanced: true,
};

export const productionUI = {
  headerSearch: false,
  headerNotifications: false,
  headerHelp: false,
  setupDesktopBanner: false,
  setupOBS: false,
  setupStreamerbot: false,
  setupDebug: false,
  setupLocalization: false,
  actionFade: false,
  actionSkipOnNext: false,
  animationLibrary: false,
  globalOverlaySettings: false,
} as const;
