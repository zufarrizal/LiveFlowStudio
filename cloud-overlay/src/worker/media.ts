import {normalizeUsername} from '../route';

const usernamePattern = /^[a-z0-9._]{2,24}$/;
const videoAssetPattern = /^[a-f0-9]{64}\.(?:mp4|webm|ogv|m4v)$/;
const pictureAssetPattern = /^[a-f0-9]{64}\.(?:png|jpg|jpeg|gif|webp)$/;

export type WorkerMediaRoute = {username: string; kind: 'video' | 'picture'; assetId: string};

export type MediaResponseMessage = {
  type: 'media.response';
  requestId: string;
  status: number;
  contentType?: string;
  contentRange?: string;
  data?: string;
  error?: string;
};

export function parseWorkerMediaRoute(pathname: string): WorkerMediaRoute | null {
  let parts: string[];
  try {
    parts = pathname.split('/').filter(Boolean).map(decodeURIComponent);
  } catch {
    return null;
  }
  if (parts.length !== 4 || parts[1].toLowerCase() !== 'media') return null;
  const username = normalizeUsername(parts[0]);
  const kind = parts[2].toLowerCase();
  if (kind !== 'video' && kind !== 'picture') return null;
  const assetId = parts[3].toLowerCase();
  const validAsset = kind === 'video'
    ? videoAssetPattern.test(assetId)
    : kind === 'picture' && pictureAssetPattern.test(assetId);
  if (!usernamePattern.test(username) || !validAsset) return null;
  return {username, kind, assetId};
}

export function decodeMediaData(value: string): Uint8Array | null {
  if (!value || value.length > 2_000_000) return null;
  try {
    const binary = atob(value);
    const bytes = new Uint8Array(binary.length);
    for (let index = 0; index < binary.length; index += 1) bytes[index] = binary.charCodeAt(index);
    return bytes;
  } catch {
    return null;
  }
}
