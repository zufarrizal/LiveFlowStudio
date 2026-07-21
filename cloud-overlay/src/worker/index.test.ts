import {describe, expect, it} from 'vitest';
import worker from './index';

describe('LiveFlow Worker health', () => {
  it('reports the TikTok room-scoped realtime protocol', async () => {
    const response = await worker.fetch(
      new Request('https://overlay.example/api/liveflow/health'),
      {} as never,
    );

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toMatchObject({
      ok: true,
      protocol: 2,
      sessionScope: 'tiktok-room-id',
    });
  });
});
