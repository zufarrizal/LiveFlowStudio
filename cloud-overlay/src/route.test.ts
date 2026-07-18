import {describe, expect, it} from 'vitest';
import {normalizeUsername, parseOverlayRoute} from './route';

describe('overlay route', () => {
  it('normalizes TikTok usernames', () => {
    expect(normalizeUsername('  @WaletAgensi ')).toBe('waletagensi');
  });

  it('creates a screen-specific Realtime topic', () => {
    expect(parseOverlayRoute('/waletagensi/screen/3')).toEqual({
      username: 'waletagensi',
      screen: 3,
      topic: 'overlay:waletagensi:screen:3',
    });
  });

  it('rejects invalid usernames and screens', () => {
    expect(parseOverlayRoute('/bad username/screen/1')).toBeNull();
    expect(parseOverlayRoute('/waletagensi/screen/0')).toBeNull();
    expect(parseOverlayRoute('/waletagensi/screen/9')).toBeNull();
    expect(parseOverlayRoute('/waletagensi/other/1')).toBeNull();
  });
});
