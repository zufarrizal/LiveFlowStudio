import {describe, expect, it} from 'vitest';
import {parseWorkerWebSocketRoute} from './route';

const overlayID = '48372615';

describe('Worker WebSocket route', () => {
  it('parses publisher, goal, screen, and widget routes by overlay ID', () => {
    expect(parseWorkerWebSocketRoute(`/ws/overlays/${overlayID}/publisher`)).toEqual({
      kind: 'publisher', overlayID,
    });
    expect(parseWorkerWebSocketRoute(`/ws/overlays/${overlayID}/goals/likes`)).toEqual({
      kind: 'goal', overlayID, metric: 'likes',
    });
    expect(parseWorkerWebSocketRoute(`/ws/overlays/${overlayID}/screens/8`)).toEqual({
      kind: 'screen', overlayID, screen: 8,
    });
    expect(parseWorkerWebSocketRoute(`/ws/overlays/${overlayID}/widgets/gift-feed`)).toEqual({
      kind: 'widget', overlayID, widget: 'gift-feed',
    });
  });

  it('rejects usernames, malformed IDs, unsupported values, and extra segments', () => {
    expect(parseWorkerWebSocketRoute('/ws/overlays/waletagensi/publisher')).toBeNull();
    expect(parseWorkerWebSocketRoute('/ws/overlays/1234567/publisher')).toBeNull();
    expect(parseWorkerWebSocketRoute(`/ws/overlays/${overlayID}/goals/unknown`)).toBeNull();
    expect(parseWorkerWebSocketRoute(`/ws/overlays/${overlayID}/screens/9`)).toBeNull();
    expect(parseWorkerWebSocketRoute(`/ws/overlays/${overlayID}/widgets/unknown`)).toBeNull();
    expect(parseWorkerWebSocketRoute(`/ws/overlays/${overlayID}/publisher/extra`)).toBeNull();
  });
});
