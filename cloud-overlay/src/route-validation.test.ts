import {describe, expect, it} from 'vitest';
import {parseGoalMetric, parseOverlayID, parseScreenNumber, parseWidgetKind} from './route-validation';

describe('route validation primitives', () => {
  it('accepts exactly eight numeric overlay ID digits, including leading zeroes', () => {
    expect(parseOverlayID('48372615')).toBe('48372615');
    expect(parseOverlayID('00000001')).toBe('00000001');
    expect(parseOverlayID('1234567')).toBeNull();
    expect(parseOverlayID('123456789')).toBeNull();
    expect(parseOverlayID('abcdefgh')).toBeNull();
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
