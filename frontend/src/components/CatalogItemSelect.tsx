import {useEffect, useId, useMemo, useRef, useState} from 'react';
import {ChevronDown, Gift, Search, X} from 'lucide-react';
import type {TikTokCatalogItem} from '../types';

type Props = {
  ariaLabel: string;
  value: string;
  items: TikTokCatalogItem[];
  placeholder: string;
  disabled?: boolean;
  onChange: (value: string) => void;
};

type RankedCatalogItem = {
  item: TikTokCatalogItem;
  score: number;
};

const catalogCollator = new Intl.Collator(undefined, {numeric: true, sensitivity: 'base'});

const normalizeSearchText = (value: string) => value
  .normalize('NFKD')
  .replace(/[\u0300-\u036f]/g, '')
  .toLocaleLowerCase()
  .replace(/[^\p{L}\p{N}]+/gu, ' ')
  .trim()
  .replace(/\s+/g, ' ');

const editDistance = (left: string, right: string) => {
  if (left === right) return 0;
  if (!left.length) return right.length;
  if (!right.length) return left.length;

  const previous = Array.from({length: right.length + 1}, (_, index) => index);
  for (let leftIndex = 1; leftIndex <= left.length; leftIndex += 1) {
    const current = [leftIndex];
    for (let rightIndex = 1; rightIndex <= right.length; rightIndex += 1) {
      current[rightIndex] = Math.min(
        current[rightIndex - 1] + 1,
        previous[rightIndex] + 1,
        previous[rightIndex - 1] + (left[leftIndex - 1] === right[rightIndex - 1] ? 0 : 1),
      );
    }
    previous.splice(0, previous.length, ...current);
  }
  return previous[right.length];
};

const directSearchScore = (item: TikTokCatalogItem, query: string): number | null => {
  const name = normalizeSearchText(item.name);
  const id = normalizeSearchText(item.id);
  const coins = String(item.coins);
  const nameWords = name.split(' ').filter(Boolean);
  const tokens = query.split(' ').filter(Boolean);

  const idPrefix = query.match(/^id\s+(.+)$/)?.[1];
  if (idPrefix) {
    if (id === idPrefix) return 0;
    if (id.startsWith(idPrefix)) return 10;
    return id.includes(idPrefix) ? 20 : null;
  }

  const coinPrefix = query.match(/^(?:diamond|diamonds|coin|coins)\s+(\d+)$/)?.[1];
  if (coinPrefix) return coins === coinPrefix ? 0 : null;

  if (/^\d+$/.test(query)) {
    if (id === query) return 0;
    if (coins === query) return 10;
    if (query.length >= 4 && id.startsWith(query)) return 20;
    return null;
  }

  if (name === query) return 0;
  if (name.startsWith(query)) return 10;
  if (nameWords.some((word) => word.startsWith(query))) return 20;
  if (tokens.length > 1 && tokens.every((token) => nameWords.some((word) => word.startsWith(token)))) return 30;
  if (name.includes(query)) return 40;
  if (tokens.every((token) => name.includes(token))) return 50;
  if (id === query) return 60;
  if (query.length >= 3 && id.startsWith(query)) return 70;
  if (query.length >= 3 && id.includes(query)) return 80;
  if (tokens.every((token) => name.includes(token) || (token.length >= 3 && id.includes(token)) || coins === token)) return 90;
  return null;
};

const fuzzySearchScore = (item: TikTokCatalogItem, query: string): number | null => {
  const nameWords = normalizeSearchText(item.name).split(' ').filter(Boolean);
  const tokens = query.split(' ').filter((token) => token.length >= 3 && !/^\d+$/.test(token));
  if (!tokens.length) return null;

  let totalDistance = 0;
  for (const token of tokens) {
    const allowedDistance = token.length >= 7 ? 2 : 1;
    const distance = Math.min(...nameWords.map((word) => editDistance(token, word)));
    if (distance > allowedDistance) return null;
    totalDistance += distance;
  }
  return 200 + totalDistance;
};

export const searchCatalogItems = (items: TikTokCatalogItem[], rawQuery: string) => {
  const query = normalizeSearchText(rawQuery.replace(/:/g, ' '));
  if (!query) return items;

  const sortRanked = (ranked: RankedCatalogItem[]) => ranked
    .sort((left, right) => left.score - right.score
      || left.item.coins - right.item.coins
      || catalogCollator.compare(left.item.name, right.item.name)
      || catalogCollator.compare(left.item.id, right.item.id))
    .map(({item}) => item);

  const directMatches = items.flatMap((item) => {
    const score = directSearchScore(item, query);
    return score === null ? [] : [{item, score}];
  });
  if (directMatches.length) return sortRanked(directMatches);

  return sortRanked(items.flatMap((item) => {
    const score = fuzzySearchScore(item, query);
    return score === null ? [] : [{item, score}];
  }));
};

export function CatalogIcon({item}: {item?: TikTokCatalogItem}) {
  const [failed, setFailed] = useState(false);

  useEffect(() => setFailed(false), [item?.imageUrl]);

  if (!item?.imageUrl || failed) return <span className="catalog-item-icon fallback"><Gift size={17}/></span>;
  return <span className="catalog-item-icon"><img alt="" decoding="async" loading="eager" referrerPolicy="no-referrer" src={item.imageUrl} onError={() => setFailed(true)}/></span>;
}

export function CatalogItemSelect({ariaLabel, value, items, placeholder, disabled = false, onChange}: Props) {
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState('');
  const rootRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const listboxId = useId();
  const selectedItem = items.find((item) => item.id === value);
  const filteredItems = useMemo(() => searchCatalogItems(items, search), [items, search]);

  useEffect(() => {
    const closeOutside = (event: MouseEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', closeOutside);
    return () => document.removeEventListener('mousedown', closeOutside);
  }, []);

  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);

  useEffect(() => {
    if (!open) {
      setSearch('');
      return;
    }
    const frame = window.requestAnimationFrame(() => searchRef.current?.focus());
    return () => window.cancelAnimationFrame(frame);
  }, [open]);

  const select = (nextValue: string) => {
    onChange(nextValue);
    setOpen(false);
    setSearch('');
  };

  return <div className={`catalog-item-select${open ? ' open' : ''}`} ref={rootRef}>
    <button aria-controls={listboxId} aria-expanded={open} aria-haspopup="listbox" aria-label={ariaLabel} className="catalog-select-trigger" disabled={disabled} onClick={() => setOpen((current) => !current)} onKeyDown={(event) => {if (event.key === 'Escape') setOpen(false);}} type="button">
      {value ? <CatalogIcon item={selectedItem}/> : <span className="catalog-item-icon placeholder"><Gift size={17}/></span>}
      <span className={`catalog-selected-name${value ? '' : ' placeholder'}`}>{selectedItem?.name || value || placeholder}</span>
      {selectedItem && selectedItem.coins > 0 ? <span className="catalog-selected-coins">{selectedItem.coins} ♦</span> : null}
      <ChevronDown className="catalog-select-chevron" size={16}/>
    </button>
    {open && <div className="catalog-options">
      <label className="catalog-search"><Search size={15}/><input aria-label={`Search ${ariaLabel.toLowerCase()}`} autoComplete="off" placeholder="Search by name, ID, or diamonds..." ref={searchRef} value={search} onChange={(event) => setSearch(event.target.value)} onKeyDown={(event) => {if (event.key === 'Escape') setOpen(false);}}/>{search ? <button aria-label="Clear catalog search" onClick={() => setSearch('')} type="button"><X size={14}/></button> : null}</label>
      <div aria-label={ariaLabel} className="catalog-listbox" id={listboxId} role="listbox">
        <button aria-selected={!value} className="catalog-option clear-option" onClick={() => select('')} role="option" type="button"><span className="catalog-item-icon placeholder"><Gift size={17}/></span><span>{placeholder}</span></button>
        {filteredItems.map((item) => <button aria-selected={item.id === value} className="catalog-option" key={item.id} onClick={() => select(item.id)} role="option" type="button">
          <CatalogIcon item={item}/><span className="catalog-option-name">{item.name || item.id}</span>{item.coins > 0 ? <span className="catalog-option-coins">{item.coins} ♦</span> : null}
        </button>)}
        {items.length === 0 ? <div className="catalog-options-empty">No catalog items available</div> : filteredItems.length === 0 ? <div className="catalog-options-empty">No items match “{search.trim()}”</div> : null}
      </div>
    </div>}
  </div>;
}
