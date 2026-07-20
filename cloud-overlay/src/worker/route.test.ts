import {describe, expect, it} from 'vitest';
import {parseWorkerWebSocketRoute} from './route';

describe('Worker WebSocket route', () => {
  it('parses publisher, goal, and screen routes', () => {
    expect(parseWorkerWebSocketRoute('/ws/users/@WaletAgensi/publisher')).toEqual({
      kind: 'publisher', username: 'waletagensi',
    });
    expect(parseWorkerWebSocketRoute('/ws/users/waletagensi/goals/likes')).toEqual({
      kind: 'goal', username: 'waletagensi', metric: 'likes',
    });
    expect(parseWorkerWebSocketRoute('/ws/users/waletagensi/screens/8')).toEqual({
      kind: 'screen', username: 'waletagensi', screen: 8,
    });
    expect(parseWorkerWebSocketRoute('/ws/users/waletagensi/widgets/gift-feed')).toEqual({
      kind: 'widget', username: 'waletagensi', widget: 'gift-feed',
    });
  });

  it('rejects unsupported metrics, screens, and extra path segments', () => {
    expect(parseWorkerWebSocketRoute('/ws/users/waletagensi/goals/unknown')).toBeNull();
    expect(parseWorkerWebSocketRoute('/ws/users/waletagensi/screens/9')).toBeNull();
    expect(parseWorkerWebSocketRoute('/ws/users/waletagensi/widgets/unknown')).toBeNull();
    expect(parseWorkerWebSocketRoute('/ws/users/waletagensi/publisher/extra')).toBeNull();
    expect(parseWorkerWebSocketRoute('/ws/users/%ZZ/publisher')).toBeNull();
  });
});
