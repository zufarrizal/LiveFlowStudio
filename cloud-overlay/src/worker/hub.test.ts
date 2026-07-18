import {describe, expect, it} from 'vitest';
import {LiveFlowUserHub} from './hub';

describe('LiveFlow media relay', () => {
  it('relays a ranged video request through the active publisher', async () => {
    let hub: LiveFlowUserHub;
    const publisher = {
      deserializeAttachment: () => ({role: 'publisher'}),
      send: (encoded: string) => {
        const request = JSON.parse(encoded) as {type: string; requestId: string; range: string};
        expect(request.type).toBe('media.request');
        expect(request.range).toBe('bytes=0-2');
        queueMicrotask(() => void hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
          type: 'media.response', requestId: request.requestId, status: 206,
          contentType: 'video/mp4', contentRange: 'bytes 0-2/10', data: 'AQID',
        })));
      },
    };
    const state = {getWebSockets: (tag: string) => tag === 'publisher' ? [publisher] : []};
    hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    const asset = `${'a'.repeat(64)}.mp4`;
    const response = await hub.fetch(new Request(`https://overlay.example/waletagensi/media/video/${asset}`, {
      headers: {Range: 'bytes=0-2'},
    }));

    expect(response.status).toBe(206);
    expect(response.headers.get('Content-Range')).toBe('bytes 0-2/10');
    expect([...new Uint8Array(await response.arrayBuffer())]).toEqual([1, 2, 3]);
  });

  it('returns an explicit offline response when no publisher is connected', async () => {
    const state = {getWebSockets: () => []};
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    const asset = `${'b'.repeat(64)}.mp4`;
    const response = await hub.fetch(new Request(`https://overlay.example/waletagensi/media/video/${asset}`));
    expect(response.status).toBe(503);
    expect(await response.text()).toContain('publisher is offline');
  });
});
