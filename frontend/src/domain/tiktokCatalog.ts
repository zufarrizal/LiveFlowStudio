import type {TikTokEventCatalog} from '../types';

export function emptyTikTokCatalog(): TikTokEventCatalog {
  return {username: '', roomId: '', online: false, gifts: [], subscriberEmotes: [], fanStickers: []};
}

export function normaliseTikTokCatalog(catalog?: Partial<TikTokEventCatalog>): TikTokEventCatalog {
  return {
    username: catalog?.username || '',
    roomId: catalog?.roomId || '',
    online: Boolean(catalog?.online),
    gifts: catalog?.gifts || [],
    subscriberEmotes: catalog?.subscriberEmotes || [],
    fanStickers: catalog?.fanStickers || [],
    updatedAt: catalog?.updatedAt,
  };
}
