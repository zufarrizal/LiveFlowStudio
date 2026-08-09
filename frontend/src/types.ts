export type EffectType =
  | 'animation'
  | 'picture'
  | 'audio'
  | 'video'
  | 'youtube'
  | 'alert'
  | 'tts'
  | 'chatbot'
  | 'obs-scene'
  | 'obs-source'
  | 'webhook'
  | 'minecraft'
  | 'keystroke'
  | 'third-party'
  | 'goal'
  | 'voicemod'
  | 'streamerbot'
  | 'timer-control';

export const overlayEffectTypes = new Set<EffectType>([
  'animation', 'picture', 'video', 'youtube', 'alert',
]);

export const usesOverlayScreen = (effects: EffectType[]) => effects.some((effect) => overlayEffectTypes.has(effect));

export const activeActionEffects = (action: Pick<ActionItem, 'effects' | 'disabledEffects'>): EffectType[] => {
  const disabled = new Set(action.disabledEffects || []);
  return action.effects.filter((effect) => !disabled.has(effect));
};

export type ActionItem = {
  id: string;
  name: string;
  description: string;
  enabled: boolean;
  effects: EffectType[];
  disabledEffects: EffectType[];
  screen: number;
  duration: number;
  volume: number;
  globalCooldown: number;
  userCooldown: number;
  fade: boolean;
  repeatGiftCombo: boolean;
  skipOnNext: boolean;
  effectSettings?: Record<string, string | number | boolean>;
  createdAt?: unknown;
  updatedAt?: unknown;
};

export type ActionPreset = {
  id: string;
  name: string;
  active: boolean;
  actionsEnabled: boolean;
  actionCount: number;
  eventCount: number;
  createdAt?: unknown;
  updatedAt?: unknown;
};

export type SoundLibraryItem = {
  id: string;
  name: string;
  pageUrl: string;
  audioUrl: string;
};

export type AudienceType =
  | 'everyone'
  | 'follower'
  | 'subscriber'
  | 'moderator'
  | 'top-gifter'
  | 'specific-user';

export type TriggerType =
  | 'join'
  | 'first-activity'
  | 'share'
  | 'follow'
  | 'subscribe'
  | 'likes'
  | 'chat'
  | 'command'
  | 'gift-minimum'
  | 'gift-specific'
  | 'subscriber-emote'
  | 'fan-sticker'
  | 'saweria'
  | 'saweria-donation'
  | 'saweria-mediashare';

export type EventRule = {
  id: string;
  active: boolean;
  audience: AudienceType;
  audienceValue: string;
  trigger: TriggerType;
  condition: string;
  allActionIds: string[];
  randomActionIds: string[];
  teamLevel?: number;
  priority?: number;
  createdAt?: unknown;
  updatedAt?: unknown;
};

export type EventListBoxSettings = {
  presetId: string;
  hiddenEventIds: string[];
  itemsPerRow: number;
  darkBackground: boolean;
  updatedAt?: unknown;
};

export type TikTokCatalogItem = {
  id: string;
  name: string;
  coins: number;
  imageUrl: string;
};

export type TikTokEventCatalog = {
  username: string;
  roomId: string;
  online: boolean;
  gifts: TikTokCatalogItem[];
  subscriberEmotes: TikTokCatalogItem[];
  fanStickers: TikTokCatalogItem[];
  updatedAt?: string;
};

export type TikTokAuditEvent = {
  providerMessageId: number;
  providerEventId: string;
  sessionId: string;
  receivedAt: string;
  trigger: TriggerType | 'viewer-count';
  user: {
    id: string;
    uniqueId: string;
    nickname: string;
    avatarUrl: string;
    follower: boolean;
    subscriber: boolean;
    moderator: boolean;
    gifter: boolean;
    teamLevel: number;
  };
  comment: string;
  likeCount: number;
  likeTotal: number;
  shareTotal: number;
  followTotal: number;
  viewerCount: number;
  giftId: number;
  giftName: string;
  giftCount: number;
  giftCoins: number;
  giftGroupId: number;
  giftFinal: boolean;
  giftImageUrl: string;
  emoteId: string;
  emoteImageUrl: string;
  productName: string;
  saweriaAmount: number;
  saweriaCurrency: string;
  mediaType: string;
  mediaTitle: string;
  mediaUrl: string;
  simulated: boolean;
};

export type SaweriaConnectionStatus = {
  configured: boolean;
  connected: boolean;
  state: 'disabled' | 'connecting' | 'connected' | 'reconnecting' | 'error' | string;
  detail: string;
  updatedAt?: string;
};

export type ActionExecutionStatus = 'queued' | 'running' | 'success' | 'failed' | 'cancelled';

export type ActionExecutionItem = {
  jobId: string;
  actionId: string;
  actionName: string;
  status: ActionExecutionStatus;
  target: string;
  detail: string;
  effectTypes: EffectType[];
  createdAt: string;
  updatedAt: string;
};

export type ActionEffectExecutionItem = {
  jobId: string;
  effectIndex: number;
  effect: EffectType;
  label: string;
  status: ActionExecutionStatus;
  target: string;
  detail: string;
  updatedAt: string;
};

export type OverlayScreen = {
  id: number;
  queueLimit: number;
  status: 'offline' | 'waiting' | 'ready' | 'queued' | 'playing';
  queueDepth: number;
  url: string;
};

export type GoalMetric = 'likes' | 'shares' | 'follows' | 'viewers' | 'coins' | 'subscribers' | 'custom1' | 'custom2' | 'custom3';
export type GoalCompletion = 'keep' | 'increase' | 'double' | 'hide';

export type GoalAppearance = {
  font: string;
  fontSize: number;
  lineSpacing: number;
  letterSpacing: number;
  variation: string;
  backgroundColor: string;
  fontColor: string;
  percentageColor: string;
  progressColor: string;
  remainingColor: string;
  showTitle: boolean;
  parallelogram: boolean;
};

export type GoalOverlay = {
  presetId: string;
  metric: GoalMetric;
  label: string;
  unit: string;
  title: string;
  current: number;
  target: number;
  initialTarget: number;
  active: boolean;
  whenReached: GoalCompletion;
  increaseBy: number;
  actionId: string;
  style: number;
  appearance: GoalAppearance;
  hidden: boolean;
  url: string;
  updatedAt?: unknown;
};

export type GoalSettings = {
  presetId: string;
  resetCustomOnConnect: boolean;
  pollMode: boolean;
};

export type OverlayWidgetKind = 'gift-feed' | 'chat' | 'top-gifter' | 'top-liker';

export type OverlayWidgetSettings = {
  kind: OverlayWidgetKind;
  active: boolean;
  textColor: string;
  backgroundColor: string;
  accentColor: string;
  maxItems: number;
  url: string;
  updatedAt?: unknown;
};

export type OverlayWidgetEntry = {
  id: string;
  userId?: string;
  username: string;
  nickname: string;
  avatarUrl: string;
  text: string;
  giftName: string;
  giftCount: number;
  giftCoins: number;
  giftImageUrl: string;
  value: number;
  receivedAt?: unknown;
};

export type OverlayWidgetState = {
  kind: OverlayWidgetKind;
  active: boolean;
  entries: OverlayWidgetEntry[];
};

export type TimerRule = {
  id: string;
  active: boolean;
  interval: number;
  actionId: string;
};

export type ActivityItem = {
  id: string;
  kind: 'event' | 'action' | 'system';
  title: string;
  detail: string;
  status: 'success' | 'neutral' | 'warning';
  time: string;
};

export type ToastItem = {
  id: string;
  title: string;
  detail: string;
};

export type AuthState = {
  authenticated: boolean;
  authorized: boolean;
  email: string;
  tiktokUsername: string;
  message: string;
  expired: boolean;
  expiresAt?: string;
};

export type UpdateInfo = {
  available: boolean;
  currentVersion: string;
  latestVersion: string;
  name: string;
  notes: string;
  publishedAt: string;
  webUrl: string;
  installerName: string;
  downloaded: boolean;
};

export type SetupSettings = {
  tiktokUsername: string;
  autoConnectTikTokLive: boolean;
  saweriaStreamKey: string;
  saweriaStreamKeyConfigured: boolean;
  clearSaweriaStreamKey: boolean;
  obsAddress: string;
  obsPort: number;
  obsPassword: string;
  obsPasswordConfigured: boolean;
  clearObsPassword: boolean;
  streamerbotAddress: string;
  streamerbotPort: number;
  streamerbotEndpoint: string;
  streamerbotPassword: string;
  streamerbotPasswordConfigured: boolean;
  clearStreamerbotPassword: boolean;
  minecraftPlayer: string;
  minecraftAddress: string;
  minecraftPort: number;
  minecraftKey: string;
  minecraftKeyConfigured: boolean;
  clearMinecraftKey: boolean;
  publicOverlayURL: string;
  useLocalizedGiftNames: boolean;
  useDisplayNames: boolean;
  processFirstEmoteOnly: boolean;
  queueKeystrokesByScreen: boolean;
  tiktokLanguage: string;
};
