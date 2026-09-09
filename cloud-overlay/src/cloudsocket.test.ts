import {describe, expect, it} from 'vitest';
import {cloudWebSocketURL, MessageOrder} from './cloudsocket';

describe('Cloudflare overlay WebSocket', () => {
  it('builds secure and local WebSocket URLs', () => {
    expect(cloudWebSocketURL('https://liveflow-overlay.example.workers.dev', '/ws/overlays/48372615/screens/1'))
      .toBe('wss://liveflow-overlay.example.workers.dev/ws/overlays/48372615/screens/1');
    expect(cloudWebSocketURL('http://127.0.0.1:5173', '/ws/overlays/48372615/goals/likes'))
      .toBe('ws://127.0.0.1:5173/ws/overlays/48372615/goals/likes');
  });

  it('rejects stale sequences in one session and accepts a new session', () => {
    const order = new MessageOrder();
    expect(order.accept({sessionId: 'live-a', sequence: 5})).toBe(true);
    expect(order.accept({sessionId: 'live-a', sequence: 5})).toBe(false);
    expect(order.accept({sessionId: 'live-a', sequence: 4})).toBe(false);
    expect(order.accept({sessionId: 'live-a', sequence: 6})).toBe(true);
    expect(order.accept({sessionId: 'live-b', sequence: 1})).toBe(true);
  });

  it('keeps compatibility with messages without ordering metadata', () => {
    const order = new MessageOrder();
    expect(order.accept({type: 'overlay.job'})).toBe(true);
    expect(order.accept({type: 'overlay.job'})).toBe(true);
  });
});
