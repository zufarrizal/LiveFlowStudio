import {afterEach, describe, expect, it, vi} from 'vitest';
import {authorizeSupabasePublisher, claimLiveFlowAccount, extractBearerToken, extractClientIPAddress, extractDeviceToken, normalizeTikTokUsername, updateLiveFlowUsername} from './auth';

const env = {
  SUPABASE_URL: 'https://project.supabase.co',
  SUPABASE_PUBLISHABLE_KEY: 'publishable-key',
};
const deviceToken = 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
const ipAddress = '203.0.113.10';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('publisher authentication', () => {
  it('extracts bearer tokens', () => {
    expect(extractBearerToken('Bearer secret-token')).toBe('secret-token');
    expect(extractBearerToken('basic secret-token')).toBe('');
  });

  it('accepts only bounded opaque device tokens without whitespace or control characters', () => {
    expect(extractDeviceToken(` ${deviceToken} `)).toBe(deviceToken);
    expect(extractDeviceToken(null)).toBe('');
    expect(extractDeviceToken('')).toBe('');
    expect(extractDeviceToken('too-short')).toBe('');
    expect(extractDeviceToken('A'.repeat(42))).toBe('');
    expect(extractDeviceToken('A'.repeat(44))).toBe('');
  });

  it('uses only the Cloudflare-derived client IP header', () => {
    expect(extractClientIPAddress(new Request('https://example.com', {headers: {'CF-Connecting-IP': ipAddress}}))).toBe(ipAddress);
    expect(extractClientIPAddress(new Request('https://example.com', {headers: {'X-Forwarded-For': ipAddress}}))).toBe('');
  });

  it('normalizes the assigned TikTok username', () => {
    expect(normalizeTikTokUsername('  @@WaletAgensi ')).toBe('waletagensi');
  });

  it('authorizes a valid Supabase user assigned to the requested TikTok username', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json('WaletAgensi'));
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher('access-token', deviceToken, ipAddress, '@waletagensi', env)).resolves.toBe(true);
    expect(fetchMock).toHaveBeenNthCalledWith(1, 'https://project.supabase.co/auth/v1/user', {
      method: 'GET',
      headers: {
        apikey: 'publishable-key', // secret-scan: allow-test-fixture
        Authorization: 'Bearer access-token',
      },
    });
    expect(fetchMock).toHaveBeenNthCalledWith(2, 'https://project.supabase.co/rest/v1/rpc/get_my_tiktok_username', {
      method: 'POST',
      headers: {
        apikey: 'publishable-key', // secret-scan: allow-test-fixture
        Authorization: 'Bearer access-token',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({p_device_token: deviceToken, p_ip_address: ipAddress}),
    });
  });

  it('rejects a missing or malformed device token before contacting Supabase', async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher('access-token', '', ipAddress, 'waletagensi', env)).resolves.toBe(false);
    await expect(authorizeSupabasePublisher('access-token', 'too-short', ipAddress, 'waletagensi', env)).resolves.toBe(false);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('rejects a token that Supabase Auth does not accept', async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json({message: 'invalid token'}, {status: 401}));
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher('invalid-token', deviceToken, ipAddress, 'waletagensi', env)).resolves.toBe(false);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('rejects a device token that the username RPC does not accept', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json({message: 'device mismatch'}, {status: 403}));
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher(
      'access-token',
      deviceToken,
      ipAddress,
      'waletagensi',
      env,
    )).resolves.toBe(false);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('rejects a valid user assigned to another TikTok username', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json('another-user'));
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher(
      'access-token',
      deviceToken,
      ipAddress,
      'waletagensi',
      env,
    )).resolves.toBe(false);
  });

  it('claims the first device and IP before returning account access', async () => {
    const access = {tiktok_username: 'waletagensi', active: true, expired: false, device_bound: true};
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json(true))
      .mockResolvedValueOnce(Response.json(access));
    vi.stubGlobal('fetch', fetchMock);

    await expect(claimLiveFlowAccount('access-token', deviceToken, ipAddress, env)).resolves.toEqual({ok: true, access});
    expect(fetchMock).toHaveBeenNthCalledWith(2, 'https://project.supabase.co/rest/v1/rpc/claim_my_liveflow_device', expect.objectContaining({
      body: JSON.stringify({p_device_token: deviceToken, p_ip_address: ipAddress}),
    }));
  });

  it('rejects another device or IP when the atomic claim fails', async () => {
    vi.stubGlobal('fetch', vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json(false))
      .mockResolvedValueOnce(Response.json({tiktok_username: 'waletagensi', active: true, expired: false, device_bound: true})));
    await expect(claimLiveFlowAccount('access-token', deviceToken, '203.0.113.11', env)).resolves.toEqual({
      ok: false, error: 'device_or_ip_mismatch', status: 403,
    });
  });

  it('returns expired account status without authorizing a failed claim', async () => {
    const expired = {tiktok_username: 'waletagensi', active: true, expired: true, device_bound: true};
    vi.stubGlobal('fetch', vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json(false))
      .mockResolvedValueOnce(Response.json(expired)));

    await expect(claimLiveFlowAccount('access-token', deviceToken, ipAddress, env)).resolves.toEqual({ok: true, access: expired});
  });

  it('updates a username through the bound device and IP', async () => {
    const access = {tiktok_username: 'new.creator', active: true, expired: false, device_bound: true};
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json(access));
    vi.stubGlobal('fetch', fetchMock);

    await expect(updateLiveFlowUsername('access-token', deviceToken, ipAddress, '@New.Creator', env)).resolves.toEqual({ok: true, access});
    expect(fetchMock).toHaveBeenNthCalledWith(2, 'https://project.supabase.co/rest/v1/rpc/update_my_tiktok_username', expect.objectContaining({
      body: JSON.stringify({p_tiktok_username: 'new.creator', p_device_token: deviceToken, p_ip_address: ipAddress}),
    }));
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});
