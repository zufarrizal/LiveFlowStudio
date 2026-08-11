import type {ActionItem, EffectType} from '../types';

type EffectSettings = NonNullable<ActionItem['effectSettings']>;

export type ActionEffectValidationCode =
  | 'audio-source-required'
  | 'picture-source-required'
  | 'video-source-required'
  | 'alert-text-required'
  | 'keystroke-required'
  | 'keystroke-hold-invalid'
  | 'keystroke-press-count-invalid';

export type ActionEffectDefinition = {
  id: EffectType;
  label: string;
  defaults?: EffectSettings;
  validate?: (settings: EffectSettings) => ActionEffectValidationCode[];
  normalizeSettings?: (settings: EffectSettings) => EffectSettings;
};

export const defaultAlertText = 'Thanks for {giftname}!';
export const defaultAlertColor = '#dfdfdf';

export const actionEffectDefinitions: ActionEffectDefinition[] = [
  {id: 'animation', label: 'Display an Animation'},
  {id: 'picture', label: 'Display an Image or GIF', validate: (settings) => settings.pictureSourcePath || settings.pictureAsset ? [] : ['picture-source-required']},
  {id: 'audio', label: 'Play a Local Sound', validate: (settings) => settings.audioSourceURL || settings.audioAsset ? [] : ['audio-source-required']},
  {id: 'video', label: 'Display a Local Video', validate: (settings) => settings.videoSourcePath || settings.videoAsset ? [] : ['video-source-required']},
  {id: 'youtube', label: 'Display a YouTube Video'},
  {
    id: 'alert',
    label: 'Display a Viewer Alert',
    defaults: {alertText: defaultAlertText, alertColor: defaultAlertColor},
    validate: (settings) => String(settings.alertText ?? defaultAlertText).trim() ? [] : ['alert-text-required'],
    normalizeSettings: (settings) => ({...settings, alertText: String(settings.alertText ?? defaultAlertText).trim(), alertColor: String(settings.alertColor ?? defaultAlertColor)}),
  },
  {id: 'tts', label: 'Speak Text Aloud'},
  {id: 'chatbot', label: 'Post a Chatbot Message'},
  {id: 'obs-scene', label: 'Change the OBS Scene'},
  {id: 'obs-source', label: 'Enable an OBS Source'},
  {id: 'webhook', label: 'Send a Webhook Request'},
  {id: 'minecraft', label: 'Run Minecraft Commands'},
  {
    id: 'keystroke',
    label: 'Press Keyboard Shortcuts',
    validate: (settings) => {
      const errors: ActionEffectValidationCode[] = [];
      const holdMs = Number(settings.keystrokeHoldMs ?? 50);
      const pressCount = Number(settings.keystrokePressCount ?? 1);
      if (!String(settings.keystroke ?? '').trim()) errors.push('keystroke-required');
      if (!Number.isInteger(holdMs) || holdMs < 0 || holdMs > 60000) errors.push('keystroke-hold-invalid');
      if (!Number.isInteger(pressCount) || pressCount < 1 || pressCount > 1000) errors.push('keystroke-press-count-invalid');
      return errors;
    },
  },
  {id: 'third-party', label: 'Run an External Action'},
  {id: 'goal', label: 'Adjust a Custom Goal'},
  {id: 'voicemod', label: 'Change the Voicemod Voice'},
  {id: 'streamerbot', label: 'Run a Streamer.bot Action'},
];

const definitionByID = new Map(actionEffectDefinitions.map((definition) => [definition.id, definition]));

export function actionEffectLabel(effect: EffectType): string {
  return definitionByID.get(effect)?.label || effect;
}

export function initializeActionEffectSettings(effect: EffectType, settings: EffectSettings): EffectSettings {
  const defaults = definitionByID.get(effect)?.defaults;
  if (!defaults) return {...settings};
  const initialized = {...settings};
  Object.entries(defaults).forEach(([key, value]) => {
    if (initialized[key] == null) initialized[key] = value;
  });
  return initialized;
}

export function validateActionEffectSettings(effects: EffectType[], settings: EffectSettings): ActionEffectValidationCode[] {
  return effects.flatMap((effect) => definitionByID.get(effect)?.validate?.(settings) ?? []);
}

export function normalizeActionEffectSettings(effects: EffectType[], settings: EffectSettings): EffectSettings {
  return effects.reduce((normalized, effect) => definitionByID.get(effect)?.normalizeSettings?.(normalized) ?? normalized, {...settings});
}
