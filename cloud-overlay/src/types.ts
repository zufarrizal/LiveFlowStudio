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
  username: string;
  screen: number;
  topic: string;
};

export const goalMetrics = new Set(['likes', 'shares', 'follows', 'viewers', 'coins', 'points', 'subscribers', 'custom1', 'custom2', 'custom3'] as const);
export type GoalMetric = 'likes' | 'shares' | 'follows' | 'viewers' | 'coins' | 'points' | 'subscribers' | 'custom1' | 'custom2' | 'custom3';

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
  style: number;
  appearance: GoalAppearance;
  hidden: boolean;
};

export type GoalOverlayRoute = {
  kind: 'goal';
  username: string;
  metric: GoalMetric;
  topic: string;
};

export type OverlayRoute = ScreenOverlayRoute | GoalOverlayRoute;
