import {describe, expect, it, vi} from 'vitest';
import {
  localPictureURL, localVideoURL, mutedYouTubeEmbed, playVideoWithMutedFallback, retryYouTubeMuted, youtubeVideoID,
} from './renderer';

describe('cloud media renderer', () => {
  it('maps a local video asset to the username media relay', () => {
    const asset = `${'A'.repeat(64)}.MP4`;
    expect(localVideoURL(asset, '/waletagensi/screen/1', 'https://liveflow-overlay.example.workers.dev'))
      .toBe(`https://liveflow-overlay.example.workers.dev/waletagensi/media/video/${asset.toLowerCase()}`);
  });

  it('rejects malformed assets and non-Screen routes', () => {
    expect(localVideoURL('../movie.mp4', '/waletagensi/screen/1', 'https://example.com')).toBe('');
    expect(localVideoURL(`${'a'.repeat(64)}.mp4`, '/waletagensi/goal/likes', 'https://example.com')).toBe('');
    expect(localVideoURL(`${'a'.repeat(64)}.mp4`, '/bad-name/screen/1', 'https://example.com')).toBe('');
    expect(localVideoURL(`${'a'.repeat(64)}.mp4`, '/waletagensi/screen/9', 'https://example.com')).toBe('');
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

  it('extracts supported YouTube video IDs and rejects unrelated URLs', () => {
    expect(youtubeVideoID('https://www.youtube.com/watch?v=dQw4w9WgXcQ')).toBe('dQw4w9WgXcQ');
    expect(youtubeVideoID('https://youtu.be/dQw4w9WgXcQ?t=5')).toBe('dQw4w9WgXcQ');
    expect(youtubeVideoID('https://www.youtube.com/shorts/dQw4w9WgXcQ')).toBe('dQw4w9WgXcQ');
    expect(youtubeVideoID('https://example.com/watch?v=dQw4w9WgXcQ')).toBe('');
  });

  it('builds a reliable muted iframe when the YouTube API is unavailable', () => {
    const source = mutedYouTubeEmbed('dQw4w9WgXcQ');
    expect(source).toContain('/embed/dQw4w9WgXcQ?');
    expect(source).toContain('autoplay=1');
    expect(source).toContain('mute=1');
    expect(source).toContain('playsinline=1');
  });

  it('mutes and retries when YouTube reports autoplay blocked', () => {
    const player = {mute: vi.fn(), playVideo: vi.fn()};
    const warning = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    retryYouTubeMuted(player);
    expect(player.mute).toHaveBeenCalledOnce();
    expect(player.playVideo).toHaveBeenCalledOnce();
    warning.mockRestore();
  });
});
