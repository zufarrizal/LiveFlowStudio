import type {OverlayScreen} from './types';
export const initialScreens: OverlayScreen[] = Array.from({length: 8}, (_, index) => ({
  id: index + 1,
  queueLimit: 5,
  status: 'offline',
  queueDepth: 0,
  url: '',
}));
