import {describe, expect, it} from 'vitest';
import {normalizeUsername, parseOverlayRoute} from './route';

describe('overlay route', () => {
  it('normalizes TikTok usernames', () => {
    expect(normalizeUsername('  @WaletAgensi ')).toBe('waletagensi');
  });

  it('creates a screen-specific Realtime topic', () => {
    expect(parseOverlayRoute('/waletagensi/screen/3')).toEqual({
	  kind: 'screen',
      username: 'waletagensi',
      screen: 3,
      topic: 'overlay:waletagensi:screen:3',
    });
  });

  it('creates a username goal topic and validates the metric', () => {
    expect(parseOverlayRoute('/waletagensi/goal/likes')).toEqual({
      kind: 'goal', username: 'waletagensi', metric: 'likes', topic: 'goals:waletagensi',
    });
    expect(parseOverlayRoute('/waletagensi/goal/unknown')).toBeNull();
  });

  it('creates widget routes for the supported gallery widgets', () => {
    expect(parseOverlayRoute('/waletagensi/widget/chat')).toEqual({
      kind: 'widget', username: 'waletagensi', widget: 'chat', topic: 'widgets:waletagensi:chat',
    });
    expect(parseOverlayRoute('/waletagensi/widget/unknown')).toBeNull();
  });

  it('rejects invalid usernames and screens', () => {
    expect(parseOverlayRoute('/bad username/screen/1')).toBeNull();
    expect(parseOverlayRoute('/waletagensi/screen/0')).toBeNull();
    expect(parseOverlayRoute('/waletagensi/screen/9')).toBeNull();
    expect(parseOverlayRoute('/waletagensi/other/1')).toBeNull();
    expect(parseOverlayRoute('/%ZZ/screen/1')).toBeNull();
  });
});
