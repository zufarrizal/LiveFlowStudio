import {describe, expect, it} from 'vitest';
import {extractBearerToken, normalizeTikTokUsername} from './auth';

describe('publisher authentication', () => {
  it('extracts bearer tokens', () => {
    expect(extractBearerToken('Bearer secret-token')).toBe('secret-token');
    expect(extractBearerToken('basic secret-token')).toBe('');
  });

  it('normalizes the assigned TikTok username', () => {
    expect(normalizeTikTokUsername('  @@WaletAgensi ')).toBe('waletagensi');
  });
});
