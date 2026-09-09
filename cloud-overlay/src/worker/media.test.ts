import {describe, expect, it} from 'vitest';
import {decodeMediaData, parseWorkerMediaRoute} from './media';

describe('Worker media route', () => {
  const overlayID = '48372615';
  const asset = `${'a'.repeat(64)}.mp4`;
  const pictureAsset = `${'b'.repeat(64)}.gif`;

  it('accepts local video and Picture/GIF routes scoped by overlay ID', () => {
    expect(parseWorkerMediaRoute(`/${overlayID}/media/video/${asset}`)).toEqual({
      overlayID, kind: 'video', assetId: asset,
    });
    expect(parseWorkerMediaRoute(`/${overlayID}/media/picture/${pictureAsset}`)).toEqual({
      overlayID, kind: 'picture', assetId: pictureAsset,
    });
  });

  it('rejects usernames, traversal, unsupported media, and malformed assets', () => {
    expect(parseWorkerMediaRoute(`/waletagensi/media/video/${asset}`)).toBeNull();
    expect(parseWorkerMediaRoute(`/${overlayID}/media/video/../secret.mp4`)).toBeNull();
    expect(parseWorkerMediaRoute(`/${overlayID}/media/audio/${asset}`)).toBeNull();
    expect(parseWorkerMediaRoute(`/${overlayID}/media/picture/${asset}`)).toBeNull();
    expect(parseWorkerMediaRoute(`/${overlayID}/media/video/${pictureAsset}`)).toBeNull();
    expect(parseWorkerMediaRoute(`/${overlayID}/media/video/movie.mp4`)).toBeNull();
  });

  it('decodes a bounded base64 media chunk', () => {
    expect([...decodeMediaData('AQID') ?? []]).toEqual([1, 2, 3]);
    expect(decodeMediaData('not base64!')).toBeNull();
  });
});
