import {useEffect, useId, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {createPortal} from 'react-dom';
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

type MenuPosition = {
  left: number;
  width: number;
  maxHeight: number;
  edge: number;
  openUp: boolean;
};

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
  if (idPrefix) {
    return id === idPrefix || id.startsWith(idPrefix);
  }

  const coinPrefix = query.match(/^(?:diamond|diamonds|coin|coins)\s+(\d+)$/)?.[1];
  if (coinPrefix) return coins === coinPrefix;

  if (/^\d+$/.test(query)) {
    return id === query || coins === query;
  }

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

export function CatalogIcon({item}: {item?: TikTokCatalogItem}) {
  const [failed, setFailed] = useState(false);

  useEffect(() => setFailed(false), [item?.imageUrl]);

  if (!item?.imageUrl || failed) return <span className="catalog-item-icon fallback"><Gift size={17}/></span>;
  return <span className="catalog-item-icon"><img alt="" decoding="async" loading="eager" referrerPolicy="no-referrer" src={item.imageUrl} onError={() => setFailed(true)}/></span>;
}

export function CatalogItemSelect({ariaLabel, value, items, placeholder, disabled = false, onChange}: Props) {
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState('');
  const [menuPosition, setMenuPosition] = useState<MenuPosition>();
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const optionsRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const listboxId = useId();
  const selectedItem = items.find((item) => item.id === value);
  const filteredItems = useMemo(() => searchCatalogItems(items, search), [items, search]);

  useEffect(() => {
    const closeOutside = (event: MouseEvent) => {
      const target = event.target as Node;
      if (!rootRef.current?.contains(target) && !optionsRef.current?.contains(target)) setOpen(false);
    };
    document.addEventListener('mousedown', closeOutside);
    return () => document.removeEventListener('mousedown', closeOutside);
  }, []);

  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);

  useEffect(() => {
    if (!open || !menuPosition) {
      setSearch('');
      return;
    }
    const frame = window.requestAnimationFrame(() => searchRef.current?.focus());
    return () => window.cancelAnimationFrame(frame);
  }, [open, menuPosition]);

  useLayoutEffect(() => {
    if (!open) return;
    const updatePosition = () => {
      const trigger = triggerRef.current;
      if (!trigger) return;
      const rect = trigger.getBoundingClientRect();
      const gap = 4;
      const viewportPadding = 8;
      const preferredHeight = 340;
      const spaceBelow = window.innerHeight - rect.bottom - gap - viewportPadding;
      const spaceAbove = rect.top - gap - viewportPadding;
      const openUp = spaceBelow < 220 && spaceAbove > spaceBelow;
      const availableHeight = openUp ? spaceAbove : spaceBelow;
      const width = Math.min(rect.width, window.innerWidth - viewportPadding * 2);
      const left = Math.min(
        Math.max(viewportPadding, rect.left),
        Math.max(viewportPadding, window.innerWidth - viewportPadding - width),
      );
      setMenuPosition({
        left,
        width,
        maxHeight: Math.max(140, Math.min(preferredHeight, availableHeight)),
        edge: openUp ? window.innerHeight - rect.top + gap : rect.bottom + gap,
        openUp,
      });
    };
    updatePosition();
    window.addEventListener('resize', updatePosition);
    document.addEventListener('scroll', updatePosition, true);
    return () => {
      window.removeEventListener('resize', updatePosition);
      document.removeEventListener('scroll', updatePosition, true);
    };
  }, [open]);

  const select = (nextValue: string) => {
    onChange(nextValue);
    setOpen(false);
    setSearch('');
  };

  return <div className={`catalog-item-select${open ? ' open' : ''}`} ref={rootRef}>
    <button aria-controls={listboxId} aria-expanded={open} aria-haspopup="listbox" aria-label={ariaLabel} className="catalog-select-trigger" disabled={disabled} onClick={() => setOpen((current) => !current)} onKeyDown={(event) => {if (event.key === 'Escape') setOpen(false);}} ref={triggerRef} type="button">
      {value ? <CatalogIcon item={selectedItem}/> : <span className="catalog-item-icon placeholder"><Gift size={17}/></span>}
      <span className={`catalog-selected-name${value ? '' : ' placeholder'}`}>{selectedItem?.name || value || placeholder}</span>
      {selectedItem && selectedItem.coins > 0 ? <span className="catalog-selected-coins">{selectedItem.coins} ♦</span> : null}
      <ChevronDown className="catalog-select-chevron" size={16}/>
    </button>
    {open && menuPosition && createPortal(<div className="catalog-options catalog-options-portal" ref={optionsRef} style={{
      left: menuPosition.left,
      width: menuPosition.width,
      maxHeight: menuPosition.maxHeight,
      ...(menuPosition.openUp ? {bottom: menuPosition.edge} : {top: menuPosition.edge}),
    }}>
      <label className="catalog-search"><Search size={15}/><input aria-label={`Search ${ariaLabel.toLowerCase()}`} autoComplete="off" placeholder="Search by name, ID, or diamonds..." ref={searchRef} value={search} onChange={(event) => setSearch(event.target.value)} onKeyDown={(event) => {if (event.key === 'Escape') setOpen(false);}}/>{search ? <button aria-label="Clear catalog search" onClick={() => setSearch('')} type="button"><X size={14}/></button> : null}</label>
      <div aria-label={ariaLabel} className="catalog-listbox" id={listboxId} role="listbox" style={{maxHeight: Math.max(90, menuPosition.maxHeight - 50)}}>
        <button aria-selected={!value} className="catalog-option clear-option" onClick={() => select('')} role="option" type="button"><span className="catalog-item-icon placeholder"><Gift size={17}/></span><span>{placeholder}</span></button>
        {filteredItems.map((item) => <button aria-selected={item.id === value} className="catalog-option" key={item.id} onClick={() => select(item.id)} role="option" type="button">
          <CatalogIcon item={item}/><span className="catalog-option-name">{item.name || item.id}</span>{item.coins > 0 ? <span className="catalog-option-coins">{item.coins} ♦</span> : null}
        </button>)}
        {items.length === 0 ? <div className="catalog-options-empty">No catalog items available</div> : filteredItems.length === 0 ? <div className="catalog-options-empty">No items match “{search.trim()}”</div> : null}
      </div>
    </div>, document.body)}
  </div>;
}
