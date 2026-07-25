import type {TikTokCatalogItem} from '../types';

const catalogCollator = new Intl.Collator(undefined, {numeric: true, sensitivity: 'base'});

const normalizeSearchText = (value: string) => value
  .normalize('NFKD')
  .replace(/[\u0300-\u036f]/g, '')
  .toLocaleLowerCase()
  .replace(/[^\p{L}\p{N}]+/gu, ' ')
  .trim()
  .replace(/\s+/g, ' ');

const matchesCatalogSearch = (item: TikTokCatalogItem, query: string) => {
  const name = normalizeSearchText(item.name);
  const id = normalizeSearchText(item.id);
  const coins = String(item.coins);

  const idPrefix = query.match(/^id\s+(.+)$/)?.[1];
  if (idPrefix) return id === idPrefix || id.startsWith(idPrefix);

  const coinPrefix = query.match(/^(?:diamond|diamonds|coin|coins)\s+(\d+)$/)?.[1];
  if (coinPrefix) return coins === coinPrefix;

  if (/^\d+$/.test(query)) return id === query || coins === query;

  const tokens = query.split(' ').filter(Boolean);
  return tokens.length > 0 && tokens.every((token) => name.includes(token));
};

export const searchCatalogItems = (items: TikTokCatalogItem[], rawQuery: string) => {
  const query = normalizeSearchText(rawQuery.replace(/:/g, ' '));
  if (!query) return items;

  return items
    .filter((item) => matchesCatalogSearch(item, query))
    .sort((left, right) => left.coins - right.coins
      || catalogCollator.compare(left.name, right.name)
      || catalogCollator.compare(left.id, right.id));
};
