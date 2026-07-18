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

export type OverlayRoute = {
  username: string;
  screen: number;
  topic: string;
};
