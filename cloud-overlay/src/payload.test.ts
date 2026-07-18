import {describe, expect, it} from 'vitest';
import {extractOverlayJob} from './payload';

describe('overlay payload', () => {
  it('keeps only visual effects and accepts the broadcast envelope', () => {
    expect(extractOverlayJob({payload: {job: {
      id: 'job-1', screen: 2, duration: 5, volume: 90,
      effects: ['alert', 'minecraft', 'audio'],
      settings: {alertText: 'Thanks {username}!'},
      context: {username: 'viewer'},
    }}})).toMatchObject({id: 'job-1', screen: 2, effects: ['alert']});
  });

  it('rejects jobs without a supported visual effect', () => {
    expect(extractOverlayJob({id: 'job-2', screen: 1, duration: 1, effects: ['minecraft']})).toBeNull();
  });
});
