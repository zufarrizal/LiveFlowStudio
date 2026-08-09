import {afterEach, describe, expect, it, vi} from 'vitest';
import {authorizeSupabasePublisher, extractBearerToken, normalizeTikTokUsername} from './auth';

const env = {
  SUPABASE_URL: 'https://project.supabase.co',
  SUPABASE_PUBLISHABLE_KEY: 'publishable-key',
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('publisher authentication', () => {
  it('extracts bearer tokens', () => {
    expect(extractBearerToken('Bearer secret-token')).toBe('secret-token');
    expect(extractBearerToken('basic secret-token')).toBe('');
  });

  it('normalizes the assigned TikTok username', () => {
    expect(normalizeTikTokUsername('  @@WaletAgensi ')).toBe('waletagensi');
  });

  it('authorizes a valid Supabase user assigned to the requested TikTok username', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json('WaletAgensi'));
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher('access-token', '@waletagensi', env)).resolves.toBe(true);
    expect(fetchMock).toHaveBeenNthCalledWith(1, 'https://project.supabase.co/auth/v1/user', {
      method: 'GET',
      headers: {
        apikey: 'publishable-key', // secret-scan: allow-test-fixture
        Authorization: 'Bearer access-token',
      },
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('rejects a token that Supabase Auth does not accept', async () => {
    const fetchMock = vi.fn().mockResolvedValue(Response.json({message: 'invalid token'}, {status: 401}));
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher('invalid-token', 'waletagensi', env)).resolves.toBe(false);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('rejects a valid user assigned to another TikTok username', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(Response.json({id: 'user-id', aud: 'authenticated', role: 'authenticated'}))
      .mockResolvedValueOnce(Response.json('another-user'));
    vi.stubGlobal('fetch', fetchMock);

    await expect(authorizeSupabasePublisher('access-token', 'waletagensi', env)).resolves.toBe(false);
  });
});
