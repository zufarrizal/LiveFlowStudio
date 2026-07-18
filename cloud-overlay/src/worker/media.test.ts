import {describe, expect, it} from 'vitest';
import {decodeMediaData, parseWorkerMediaRoute} from './media';

describe('Worker media route', () => {
  const asset = `${'a'.repeat(64)}.mp4`;

  it('accepts a normalized local video asset route', () => {
    expect(parseWorkerMediaRoute(`/@WaletAgensi/media/video/${asset}`)).toEqual({
      username: 'waletagensi', kind: 'video', assetId: asset,
    });
  });

  it('rejects traversal, unsupported media, and malformed assets', () => {
    expect(parseWorkerMediaRoute('/waletagensi/media/video/../secret.mp4')).toBeNull();
    expect(parseWorkerMediaRoute(`/waletagensi/media/audio/${asset}`)).toBeNull();
    expect(parseWorkerMediaRoute('/waletagensi/media/video/movie.mp4')).toBeNull();
  });

  it('decodes a bounded base64 media chunk', () => {
    expect([...decodeMediaData('AQID') ?? []]).toEqual([1, 2, 3]);
    expect(decodeMediaData('not base64!')).toBeNull();
  });
});
