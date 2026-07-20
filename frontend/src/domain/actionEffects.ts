import type {EffectType} from '../types';

export type ActionEffectDefinition = {
  id: EffectType;
  label: string;
};

export const defaultAlertText = 'Thanks for {giftname}!';
export const defaultAlertColor = '#dfdfdf';

export const actionEffectDefinitions: ActionEffectDefinition[] = [
  {id: 'animation', label: 'Show Animation'},
  {id: 'picture', label: 'Show Picture / GIF'},
  {id: 'audio', label: 'Play Audio'},
  {id: 'video', label: 'Play Video File'},
  {id: 'youtube', label: 'Play YouTube Video'},
  {id: 'alert', label: 'Show Alert (User + Text)'},
  {id: 'tts', label: 'Read Text (TTS)'},
  {id: 'chatbot', label: 'Send Chatbot Message'},
  {id: 'obs-scene', label: 'Switch OBS Scene'},
  {id: 'obs-source', label: 'Activate OBS Source'},
  {id: 'webhook', label: 'Trigger WebHook'},
  {id: 'minecraft', label: 'Exec Minecraft Command'},
  {id: 'keystroke', label: 'Simulate Keystrokes'},
  {id: 'third-party', label: 'Third-Party Action'},
  {id: 'goal', label: 'Control Custom Goal'},
  {id: 'voicemod', label: 'Set Voicemod Voice'},
  {id: 'streamerbot', label: 'Streamer.bot Action'},
  {id: 'timer-control', label: 'Control Timer'},
];
