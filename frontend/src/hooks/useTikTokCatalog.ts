import {useCallback, useEffect, useRef, useState} from 'react';
import {GetTikTokEventCatalog, RefreshTikTokEventCatalog} from '../../wailsjs/go/main/App';
import {EventsOn} from '../../wailsjs/runtime/runtime';
import {emptyTikTokCatalog, normaliseTikTokCatalog} from '../domain/tiktokCatalog';
import {hasWailsRuntime} from '../lib/wailsRuntime';
import {publicErrorMessage} from '../lib/publicErrors';
import type {TikTokEventCatalog} from '../types';
import {useTransientMessage} from './useTransientMessage';

export type TikTokCatalogController = {
  catalog: TikTokEventCatalog;
  loading: boolean;
  error: string;
  refresh: () => Promise<void>;
};

export function useTikTokCatalog(identity: string): TikTokCatalogController {
  const enabled = Boolean(identity);
  const [catalog, setCatalog] = useState<TikTokEventCatalog>(emptyTikTokCatalog);
  const [loading, setLoading] = useState(enabled && hasWailsRuntime());
  const [error, setError] = useTransientMessage();
  const requestVersion = useRef(0);
  const active = useRef(false);

  const load = useCallback(async (refresh: boolean) => {
    if (!enabled || !hasWailsRuntime()) {
      setLoading(false);
      if (refresh) setError('TikTok catalog is only available inside the desktop app.');
      return;
    }

    const version = ++requestVersion.current;
    setLoading(true);
    setError('');
    try {
      const loaded = normaliseTikTokCatalog(await (refresh ? RefreshTikTokEventCatalog() : GetTikTokEventCatalog()));
      if (active.current && version === requestVersion.current) setCatalog(loaded);
    } catch (loadError) {
      if (active.current && version === requestVersion.current) {
        setError(publicErrorMessage(loadError, 'The TikTok gift catalog could not be loaded.'));
      }
    } finally {
      if (active.current && version === requestVersion.current) setLoading(false);
    }
  }, [enabled, identity, setError]);

  useEffect(() => {
    active.current = true;
    if (!enabled || !hasWailsRuntime()) {
      requestVersion.current += 1;
      setCatalog(emptyTikTokCatalog());
      setLoading(false);
      setError('');
      return () => { active.current = false; };
    }

    void load(false);
    const cancelCatalogListener = EventsOn('tiktok.catalog', (loaded: TikTokEventCatalog) => {
      if (!active.current) return;
      requestVersion.current += 1;
      setCatalog(normaliseTikTokCatalog(loaded));
      setLoading(false);
      setError('');
    });
    return () => {
      active.current = false;
      requestVersion.current += 1;
      cancelCatalogListener();
    };
  }, [enabled, identity, load, setError]);

  return {catalog, loading, error, refresh: () => load(true)};
}
