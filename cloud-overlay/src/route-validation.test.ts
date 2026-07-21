import {describe, expect, it} from 'vitest';
import {normalizeUsername, parseGoalMetric, parseScreenNumber, parseUsername, parseWidgetKind} from './route-validation';

describe('route validation primitives', () => {
  it('normalizes and validates TikTok usernames', () => {
    expect(normalizeUsername('  @@WaletAgensi ')).toBe('waletagensi');
    expect(parseUsername('@WaletAgensi')).toBe('waletagensi');
    expect(parseUsername('a')).toBeNull();
    expect(parseUsername('bad-name')).toBeNull();
    expect(parseUsername('a'.repeat(25))).toBeNull();
  });

  it('accepts only supported screen numbers', () => {
    expect(parseScreenNumber('1')).toBe(1);
    expect(parseScreenNumber(8)).toBe(8);
    expect(parseScreenNumber(0)).toBeNull();
    expect(parseScreenNumber(9)).toBeNull();
    expect(parseScreenNumber(1.5)).toBeNull();
  });

  it('normalizes supported Goal metrics and Widget kinds', () => {
    expect(parseGoalMetric('LIKES')).toBe('likes');
    expect(parseGoalMetric('unknown')).toBeNull();
    expect(parseWidgetKind('GIFT-FEED')).toBe('gift-feed');
    expect(parseWidgetKind('unknown')).toBeNull();
  });
});
