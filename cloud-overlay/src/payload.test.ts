import {describe, expect, it} from 'vitest';
import {extractGoalState, extractOverlayJob, extractQueueLimit} from './payload';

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
    expect(extractOverlayJob({id: 'job-3', screen: 9, duration: 1, effects: ['alert']})).toBeNull();
  });

  it('reads and clamps the screen queue limit from the broadcast envelope', () => {
    expect(extractQueueLimit({payload: {queueLimit: 12}})).toBe(12);
    expect(extractQueueLimit({payload: {queueLimit: 5000}})).toBe(1000);
  });

  it('extracts one metric from a goal snapshot', () => {
    expect(extractGoalState({payload: {goals: [{
      metric: 'likes', title: 'Like Goal', current: 64, target: 100, style: 3,
      appearance: {font: 'Nunito', showTitle: true},
    }]}}, 'likes')).toMatchObject({metric: 'likes', current: 64, target: 100, style: 3});
    expect(extractGoalState({payload: {goals: []}}, 'likes')).toBeNull();
    expect(extractGoalState({payload: {goals: [{metric: 'LIKES', current: 3, target: 10}]}}, 'likes')).toMatchObject({metric: 'likes', current: 3});
  });

  it('extracts a Goal state from the Cloudflare WebSocket envelope', () => {
    expect(extractGoalState({
      type: 'goal.state', metric: 'likes', sessionId: 'live-a', sequence: 7,
      goal: {metric: 'likes', title: 'Like Goal', current: 65, target: 100, style: 3},
    }, 'likes')).toMatchObject({metric: 'likes', current: 65, target: 100, style: 3});
  });

  it('hides a non-active Goal state', () => {
    expect(extractGoalState({payload: {goals: [{
      metric: 'likes', title: 'Like Goal', current: 64, target: 100, active: false,
    }]}}, 'likes')).toMatchObject({metric: 'likes', active: false, hidden: true});
  });
});
