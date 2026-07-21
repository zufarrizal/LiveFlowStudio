import {describe, expect, it} from 'vitest';
import {decodeMediaData, parseWorkerMediaRoute} from './media';

describe('Worker media route', () => {
  const asset = `${'a'.repeat(64)}.mp4`;
  const pictureAsset = `${'b'.repeat(64)}.gif`;

  it('accepts a normalized local video asset route', () => {
    expect(parseWorkerMediaRoute(`/@WaletAgensi/media/video/${asset}`)).toEqual({
      username: 'waletagensi', kind: 'video', assetId: asset,
    });
  });

  it('accepts a normalized local Picture/GIF asset route', () => {
    expect(parseWorkerMediaRoute(`/@WaletAgensi/media/picture/${pictureAsset}`)).toEqual({
      username: 'waletagensi', kind: 'picture', assetId: pictureAsset,
    });
  });

  it('rejects traversal, unsupported media, and malformed assets', () => {
    expect(parseWorkerMediaRoute('/waletagensi/media/video/../secret.mp4')).toBeNull();
    expect(parseWorkerMediaRoute(`/waletagensi/media/audio/${asset}`)).toBeNull();
    expect(parseWorkerMediaRoute(`/waletagensi/media/picture/${asset}`)).toBeNull();
    expect(parseWorkerMediaRoute(`/waletagensi/media/video/${pictureAsset}`)).toBeNull();
    expect(parseWorkerMediaRoute('/waletagensi/media/video/movie.mp4')).toBeNull();
    expect(parseWorkerMediaRoute(`/bad-name/media/video/${asset}`)).toBeNull();
  });

  it('decodes a bounded base64 media chunk', () => {
    expect([...decodeMediaData('AQID') ?? []]).toEqual([1, 2, 3]);
    expect(decodeMediaData('not base64!')).toBeNull();
  });
});
