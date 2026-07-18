import {describe, expect, it} from 'vitest';
import {extractBearerToken, normalizeTikTokUsername, publisherTokenForUsername, tokensMatch} from './auth';

describe('publisher authentication', () => {
  it('extracts bearer tokens', () => {
    expect(extractBearerToken('Bearer secret-token')).toBe('secret-token');
    expect(extractBearerToken('basic secret-token')).toBe('');
  });

  it('selects the token for the requested username', () => {
    const serialized = JSON.stringify({waletagensi: 'secret-a', another: 'secret-b'});
    expect(publisherTokenForUsername(serialized, 'waletagensi')).toBe('secret-a');
    expect(publisherTokenForUsername(serialized, 'missing')).toBe('');
    expect(publisherTokenForUsername('{bad-json', 'waletagensi')).toBe('');
  });

  it('compares tokens without returning early on differing characters', () => {
    expect(tokensMatch('same-token', 'same-token')).toBe(true);
    expect(tokensMatch('same-token', 'other-token')).toBe(false);
    expect(tokensMatch('short', 'longer')).toBe(false);
  });

  it('normalizes the assigned TikTok username', () => {
    expect(normalizeTikTokUsername('  @@WaletAgensi ')).toBe('waletagensi');
  });
});
