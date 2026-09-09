export const visualEffects = new Set(['animation', 'picture', 'video', 'youtube', 'alert'] as const);

export type VisualEffect = 'animation' | 'picture' | 'video' | 'youtube' | 'alert';

export type OverlayJob = {
  id: string;
  actionId?: string;
  screen: number;
  duration: number;
  volume: number;
  effects: VisualEffect[];
  settings: Record<string, unknown>;
  context: Record<string, string>;
  createdAt?: string;
};

export type ScreenOverlayRoute = {
  kind: 'screen';
  overlayID: string;
  screen: number;
  topic: string;
};

export const goalMetricValues = ['likes', 'shares', 'follows', 'viewers', 'coins', 'subscribers', 'custom1', 'custom2', 'custom3'] as const;
export type GoalMetric = typeof goalMetricValues[number];
export const goalMetrics = new Set<GoalMetric>(goalMetricValues);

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

export type GoalState = {
  metric: GoalMetric;
  label: string;
  unit: string;
  title: string;
  current: number;
  target: number;
  active: boolean;
  style: number;
  appearance: GoalAppearance;
  hidden: boolean;
};

export type GoalOverlayRoute = {
  kind: 'goal';
  overlayID: string;
  metric: GoalMetric;
  topic: string;
};

export const widgetKindValues = ['chat', 'gift-feed', 'top-gifter', 'top-liker'] as const;
export type WidgetKind = typeof widgetKindValues[number];
export const widgetKinds = new Set<WidgetKind>(widgetKindValues);

export type WidgetEntry = {
  id: string;
  userId?: string;
  username: string;
  nickname: string;
  avatarUrl?: string;
  text?: string;
  giftName?: string;
  giftCount?: number;
  giftCoins?: number;
  giftImageUrl?: string;
  value?: number;
  receivedAt?: string;
};

export type WidgetAppearance = {
  textColor: string;
  backgroundColor: string;
  accentColor: string;
  maxItems: number;
};

export type WidgetState = {
  kind: WidgetKind;
  active?: boolean;
  entries: WidgetEntry[];
  appearance?: WidgetAppearance;
};

export type WidgetOverlayRoute = {
  kind: 'widget';
  overlayID: string;
  widget: WidgetKind;
  topic: string;
};

export type OverlayRoute = ScreenOverlayRoute | GoalOverlayRoute | WidgetOverlayRoute;
