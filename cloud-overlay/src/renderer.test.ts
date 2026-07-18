import {describe, expect, it, vi} from 'vitest';
import {localPictureURL, localVideoURL, playVideoWithMutedFallback} from './renderer';

describe('cloud media renderer', () => {
  it('maps a local video asset to the username media relay', () => {
    const asset = `${'A'.repeat(64)}.MP4`;
    expect(localVideoURL(asset, '/waletagensi/screen/1', 'https://liveflow-overlay.example.workers.dev'))
      .toBe(`https://liveflow-overlay.example.workers.dev/waletagensi/media/video/${asset.toLowerCase()}`);
  });

  it('rejects malformed assets and non-Screen routes', () => {
    expect(localVideoURL('../movie.mp4', '/waletagensi/screen/1', 'https://example.com')).toBe('');
    expect(localVideoURL(`${'a'.repeat(64)}.mp4`, '/waletagensi/goal/likes', 'https://example.com')).toBe('');
  });

  it('maps a local Picture/GIF asset to the username media relay', () => {
    const asset = `${'B'.repeat(64)}.GIF`;
    expect(localPictureURL(asset, '/waletagensi/screen/1', 'https://liveflow-overlay.example.workers.dev'))
      .toBe(`https://liveflow-overlay.example.workers.dev/waletagensi/media/picture/${asset.toLowerCase()}`);
  });

  it('rejects malformed pictures and Picture/GIF routes outside a Screen', () => {
    expect(localPictureURL('../picture.gif', '/waletagensi/screen/1', 'https://example.com')).toBe('');
    expect(localPictureURL(`${'b'.repeat(64)}.gif`, '/waletagensi/goal/likes', 'https://example.com')).toBe('');
  });

  it('retries video playback muted when audible autoplay is blocked', async () => {
    const play = vi.fn().mockRejectedValueOnce(new Error('autoplay blocked')).mockResolvedValueOnce(undefined);
    const video = {muted: false, play} as unknown as HTMLVideoElement;

    await expect(playVideoWithMutedFallback(video)).resolves.toBe(true);
    expect(video.muted).toBe(true);
    expect(play).toHaveBeenCalledTimes(2);
  });
});
