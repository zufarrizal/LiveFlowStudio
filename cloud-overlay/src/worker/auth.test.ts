import {afterEach, describe, expect, it, vi} from 'vitest';
import {
  activateLiveFlowSession,
  authorizeSupabasePublisher,
  extractBearerToken,
  getLiveFlowAccount,
  normalizeTikTokUsername,
  updateLiveFlowUsername,
} from './auth';

const env = {
  SUPABASE_URL: 'https://project.supabase.co',
  SUPABASE_PUBLISHABLE_KEY: 'publishable-key',
};
const overlayID = '48372615';
const activeAccess = {
  tiktok_username: 'waletagensi',
  overlay_id: overlayID,
  active: true,
  expired: false,
  expires_at: null,
  session_active: true,
};
const authenticatedUser = {id: 'user-id', aud: 'authenticated', role: 'authenticated'};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('publisher authentication', () => {
  it('extracts bearer tokens and normalizes TikTok usernames', () => {
    expect(extractBearerToken('Bearer secret-token')).toBe('secret-token');
    expect(extractBearerToken('basic secret-token')).toBe('');
    expect(normalizeTikTokUsername('  @@WaletAgensi ')).toBe('waletagensi');
  });

  it('authorizes a publisher only for its assigned overlay ID', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json(authenticatedUser))
      .mockResolvedValueOnce(Response.json(overlayID));
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher('access-token', overlayID, env)).resolves.toBe(true);
    expect(fetchMock).toHaveBeenNthCalledWith(2, 'https://project.supabase.co/rest/v1/rpc/get_my_liveflow_overlay_id', expect.objectContaining({
      body: JSON.stringify({}),
    }));
  });

  it('rejects malformed overlay IDs before contacting Supabase', async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher('access-token', 'waletagensi', env)).resolves.toBe(false);
    await expect(authorizeSupabasePublisher('access-token', '1234567', env)).resolves.toBe(false);
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe('single-session account access', () => {
  it('activates the current session and revokes other Supabase sessions', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json(authenticatedUser))
      .mockResolvedValueOnce(Response.json(activeAccess))
      .mockResolvedValueOnce(new Response(null, {status: 204}));
    vi.stubGlobal('fetch', fetchMock);

    await expect(activateLiveFlowSession('access-token', env)).resolves.toEqual({ok: true, access: activeAccess});
    expect(fetchMock).toHaveBeenNthCalledWith(2, 'https://project.supabase.co/rest/v1/rpc/activate_my_liveflow_session', expect.objectContaining({
      body: JSON.stringify({}),
    }));
    expect(fetchMock).toHaveBeenNthCalledWith(3, 'https://project.supabase.co/auth/v1/logout?scope=others', expect.objectContaining({
      method: 'POST',
    }));
  });

  it('rejects a superseded session without revoking the winner', async () => {
    const replaced = {...activeAccess, session_active: false};
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json(authenticatedUser))
      .mockResolvedValueOnce(Response.json(replaced));
    vi.stubGlobal('fetch', fetchMock);

    await expect(getLiveFlowAccount('old-access-token', env)).resolves.toEqual({
      ok: false,
      error: 'session_replaced',
      status: 409,
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('changes the TikTok username without changing the overlay ID', async () => {
    const updated = {...activeAccess, tiktok_username: 'new.creator'};
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json(authenticatedUser))
      .mockResolvedValueOnce(Response.json(updated));
    vi.stubGlobal('fetch', fetchMock);

    await expect(updateLiveFlowUsername('access-token', '@New.Creator', env)).resolves.toEqual({ok: true, access: updated});
    expect(fetchMock).toHaveBeenNthCalledWith(2, 'https://project.supabase.co/rest/v1/rpc/update_my_tiktok_username', expect.objectContaining({
      body: JSON.stringify({p_tiktok_username: 'new.creator'}),
    }));
  });
});
