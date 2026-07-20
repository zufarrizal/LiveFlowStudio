import type {ReactNode} from 'react';
import {productionUI} from '../../productionFeatures';
import type {ActionItem, EffectType} from '../../types';
import {GoalEffectConfig, MinecraftEffectConfig, WebhookEffectConfig} from './CommandEffectConfigs';
import {OBSSceneEffectConfig, OBSSourceEffectConfig, StreamerbotEffectConfig, ThirdPartyEffectConfig, TimerControlEffectConfig, VoicemodEffectConfig} from './IntegrationEffectConfigs';
import {KeystrokeEffectConfig} from './KeystrokeEffectConfig';
import {AudioEffectConfig, LocalMediaEffectConfig} from './MediaEffectConfigs';
import {AlertEffectConfig, AnimationEffectConfig, ChatbotEffectConfig, TTSEffectConfig, YouTubeEffectConfig} from './VisualTextEffectConfigs';

type EffectSettings = NonNullable<ActionItem['effectSettings']>;

type EffectConfigContext = {
  settings: EffectSettings;
  onPatch: (patch: EffectSettings) => void;
  onSettingChange: (key: string, value: string | number | boolean) => void;
  onOpenSoundLibrary: () => void;
  selectingKeystroke: boolean;
  keystrokeHoldMs: number;
  keystrokeHoldInvalid: boolean;
  keystrokePressCount: number;
  keystrokePressCountInvalid: boolean;
  onSelectingKeystrokeChange: (selecting: boolean) => void;
};

type EffectConfigRenderer = (context: EffectConfigContext) => ReactNode;

const effectConfigRenderers: Record<EffectType, EffectConfigRenderer> = {
  animation: ({settings, onSettingChange}) => <AnimationEffectConfig settings={settings} onSettingChange={onSettingChange} showLibrary={productionUI.animationLibrary}/>,
  picture: ({settings, onPatch}) => <LocalMediaEffectConfig kind="picture" settings={settings} onPatch={onPatch}/>,
  audio: ({settings, onOpenSoundLibrary}) => <AudioEffectConfig settings={settings} onOpenLibrary={onOpenSoundLibrary}/>,
  video: ({settings, onPatch}) => <LocalMediaEffectConfig kind="video" settings={settings} onPatch={onPatch}/>,
  youtube: ({settings, onSettingChange}) => <YouTubeEffectConfig settings={settings} onSettingChange={onSettingChange}/>,
  alert: ({settings, onSettingChange}) => <AlertEffectConfig settings={settings} onSettingChange={onSettingChange} showGlobalSettings={productionUI.globalOverlaySettings}/>,
  tts: ({settings, onSettingChange}) => <TTSEffectConfig settings={settings} onSettingChange={onSettingChange}/>,
  chatbot: ({settings, onSettingChange}) => <ChatbotEffectConfig settings={settings} onSettingChange={onSettingChange}/>,
  'obs-scene': () => <OBSSceneEffectConfig/>,
  'obs-source': () => <OBSSourceEffectConfig/>,
  webhook: ({settings, onSettingChange}) => <WebhookEffectConfig settings={settings} onSettingChange={onSettingChange}/>,
  minecraft: ({settings, onSettingChange}) => <MinecraftEffectConfig settings={settings} onSettingChange={onSettingChange}/>,
  keystroke: ({settings, selectingKeystroke, keystrokeHoldMs, keystrokeHoldInvalid, keystrokePressCount, keystrokePressCountInvalid, onSelectingKeystrokeChange, onSettingChange}) => <KeystrokeEffectConfig settings={settings} selecting={selectingKeystroke} holdMs={keystrokeHoldMs} holdInvalid={keystrokeHoldInvalid} pressCount={keystrokePressCount} pressCountInvalid={keystrokePressCountInvalid} onSelectingChange={onSelectingKeystrokeChange} onSettingChange={onSettingChange}/>,
  'third-party': () => <ThirdPartyEffectConfig/>,
  goal: ({settings, onSettingChange}) => <GoalEffectConfig settings={settings} onSettingChange={onSettingChange}/>,
  voicemod: () => <VoicemodEffectConfig/>,
  streamerbot: () => <StreamerbotEffectConfig/>,
  'timer-control': () => <TimerControlEffectConfig/>,
};

export function ActionEffectConfig({effect, ...context}: EffectConfigContext & {effect: EffectType}) {
  return effectConfigRenderers[effect](context);
}
