import type {ActionItem, EffectType} from '../types';

type EffectSettings = NonNullable<ActionItem['effectSettings']>;

export type ActionEffectValidationCode =
  | 'audio-source-required'
  | 'picture-source-required'
  | 'video-source-required'
  | 'alert-text-required'
  | 'webhook-url-required'
  | 'webhook-url-invalid'
  | 'webhook-variable-invalid'
  | 'keystroke-required'
  | 'keystroke-hold-invalid'
  | 'keystroke-press-count-invalid';

export const eventVariableDefinitions = [
  {name: 'username', token: '{username}', description: 'TikTok username without @'},
  {name: 'nickname', token: '{nickname}', description: 'TikTok display name'},
  {name: 'comment', token: '{comment}', description: 'TikTok comment text'},
  {name: 'donator', token: '{donator}', description: 'Saweria donor name'},
  {name: 'amount', token: '{amount}', description: 'Saweria donation amount'},
  {name: 'currency', token: '{currency}', description: 'Saweria currency code'},
  {name: 'message', token: '{message}', description: 'Saweria donation message'},
  {name: 'mediatype', token: '{mediatype}', description: 'Saweria MediaShare type'},
  {name: 'mediatitle', token: '{mediatitle}', description: 'Saweria MediaShare title'},
  {name: 'mediaurl', token: '{mediaurl}', description: 'Saweria MediaShare video URL'},
  {name: 'giftname', token: '{giftname}', description: 'Name of the received gift'},
  {name: 'giftcount', token: '{giftcount}', description: 'Gift quantity or combo count'},
] as const;

const supportedEventVariables = new Set<string>(eventVariableDefinitions.map((item) => item.name));
const eventVariablePattern = /\{([a-zA-Z][a-zA-Z0-9_]*)\}/g;

export function findUnknownEventVariable(template: string): string | null {
  for (const match of template.matchAll(eventVariablePattern)) {
    if (!supportedEventVariables.has(match[1])) {
      return match[0];
    }
  }
  return null;
}

export function isValidWebhookURLTemplate(rawURL: string): boolean {
  const trimmed = rawURL.trim();
  if (!trimmed || /[\u0000-\u001f\u007f]/.test(trimmed)) return false;
  const schemeEnd = trimmed.indexOf('://');
  if (schemeEnd <= 0) return false;
  const scheme = trimmed.slice(0, schemeEnd).toLowerCase();
  if (scheme !== 'http' && scheme !== 'https') return false;
  const rest = trimmed.slice(schemeEnd + 3);
  const authorityEnd = rest.search(/[/?#]/);
  const authority = authorityEnd >= 0 ? rest.slice(0, authorityEnd) : rest;
  if (!authority.trim() || /\{[a-zA-Z][a-zA-Z0-9_]*\}/.test(authority)) return false;
  try {
    const parsed = new URL(trimmed.replace(eventVariablePattern, 'sample'));
    return (parsed.protocol === 'http:' || parsed.protocol === 'https:') && Boolean(parsed.hostname.trim());
  } catch {
    return false;
  }
}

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
  {
    id: 'webhook',
    label: 'Send a Webhook Request',
    defaults: {webhookMethod: 'POST'},
    validate: (settings) => {
      const errors: ActionEffectValidationCode[] = [];
      const rawURL = String(settings.webhook ?? '');
      const body = String(settings.webhookBody ?? '');
      if (!rawURL.trim()) {
        errors.push('webhook-url-required');
      } else if (!isValidWebhookURLTemplate(rawURL)) {
        errors.push('webhook-url-invalid');
      }
      if (findUnknownEventVariable(rawURL) || findUnknownEventVariable(body)) {
        errors.push('webhook-variable-invalid');
      }
      return errors;
    },
    normalizeSettings: (settings) => ({
      ...settings,
      webhook: String(settings.webhook ?? '').trim(),
      webhookMethod: String(settings.webhookMethod ?? 'POST').trim().toUpperCase() || 'POST',
      webhookBody: String(settings.webhookBody ?? ''),
    }),
  },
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
