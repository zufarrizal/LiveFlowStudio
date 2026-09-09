import {describe, expect, it} from 'vitest';
import {parseOverlayRoute} from './route';

const overlayID = '48372615';

describe('overlay route', () => {
  it('creates a screen-specific Realtime topic', () => {
    expect(parseOverlayRoute(`/${overlayID}/screen/3`)).toEqual({
      kind: 'screen',
      overlayID,
      screen: 3,
      topic: `overlay:${overlayID}:screen:3`,
    });
  });

  it('creates an overlay goal topic and validates the metric', () => {
    expect(parseOverlayRoute(`/${overlayID}/goal/likes`)).toEqual({
      kind: 'goal', overlayID, metric: 'likes', topic: `goals:${overlayID}`,
    });
    expect(parseOverlayRoute(`/${overlayID}/goal/unknown`)).toBeNull();
  });

  it('creates widget routes for supported gallery widgets', () => {
    expect(parseOverlayRoute(`/${overlayID}/widget/chat`)).toEqual({
      kind: 'widget', overlayID, widget: 'chat', topic: `widgets:${overlayID}:chat`,
    });
    expect(parseOverlayRoute(`/${overlayID}/widget/unknown`)).toBeNull();
  });

  it('rejects usernames, malformed overlay IDs, and unsupported screens', () => {
    expect(parseOverlayRoute('/waletagensi/screen/1')).toBeNull();
    expect(parseOverlayRoute('/1234567/screen/1')).toBeNull();
    expect(parseOverlayRoute(`/${overlayID}/screen/0`)).toBeNull();
    expect(parseOverlayRoute(`/${overlayID}/screen/9`)).toBeNull();
    expect(parseOverlayRoute(`/${overlayID}/other/1`)).toBeNull();
  });
});
