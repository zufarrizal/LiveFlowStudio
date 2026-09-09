import {describe, expect, it} from 'vitest';
import worker from './index';

describe('LiveFlow Worker health', () => {
  it('reports session-scoped auth and numeric overlay routing', async () => {
    const response = await worker.fetch(
      new Request('https://overlay.example/api/liveflow/health'),
      {} as never,
    );

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toMatchObject({
      ok: true,
      protocol: 3,
      sessionScope: 'supabase-session-id',
      overlayIdentity: 'numeric-8',
    });
  });
});
