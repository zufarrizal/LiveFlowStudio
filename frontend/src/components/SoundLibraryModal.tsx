import {useEffect, useRef, useState} from 'react';
import type {FormEvent} from 'react';
import {Pause, Play, Search} from 'lucide-react';
import {LoadSoundPreview, SearchSoundLibrary} from '../../wailsjs/go/main/App';
import type {SoundLibraryItem} from '../types';
import {useTransientMessage} from '../hooks/useTransientMessage';
import {publicErrorMessage} from '../lib/publicErrors';
import {Modal} from './Modal';

type Props = {
  selectedURL?: string;
  onClose: () => void;
  onSelect: (sound: SoundLibraryItem) => void;
};

export function SoundLibraryModal({selectedURL, onClose, onSelect}: Props) {
  const [query, setQuery] = useState('');
  const [items, setItems] = useState<SoundLibraryItem[]>([]);
  const [loadedQuery, setLoadedQuery] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useTransientMessage();
  const [playingURL, setPlayingURL] = useState('');
  const [previewLoadingURL, setPreviewLoadingURL] = useState('');
  const audioRef = useRef<HTMLAudioElement | null>(null);

  const loadItems = async (term: string) => {
    setLoading(true);
    setError('');
    try {
      const found = await SearchSoundLibrary(term);
      setItems((found ?? []).map((item) => ({id: item.id, name: item.name, pageUrl: item.pageUrl, audioUrl: item.audioUrl})));
      setLoadedQuery(term);
      if (!found?.length) setError(term ? 'No sounds found. Try a different keyword.' : 'Trending sounds are currently unavailable.');
    } catch (loadError) {
      setItems([]);
      setError(publicErrorMessage(loadError, 'The sound library could not be loaded.'));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadItems('');
    return () => {
      audioRef.current?.pause();
      audioRef.current = null;
    };
  }, []);

  const search = async (event?: FormEvent) => {
    event?.preventDefault();
    const term = query.trim();
    if (term && [...term].length < 2) {
      setError('Enter at least 2 characters to search MyInstants.');
      return;
    }
    await loadItems(term);
  };

  const togglePreview = async (item: SoundLibraryItem) => {
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current = null;
    }
    if (playingURL === item.audioUrl) {
      setPlayingURL('');
      return;
    }
    setPreviewLoadingURL(item.audioUrl);
    setError('');
    try {
      const previewURL = await LoadSoundPreview(item.audioUrl);
      const audio = new Audio(previewURL);
      audioRef.current = audio;
      setPlayingURL(item.audioUrl);
      audio.addEventListener('ended', () => setPlayingURL(''), {once: true});
      audio.addEventListener('error', () => {
        setPlayingURL('');
        setError('Preview could not be played.');
      }, {once: true});
      await audio.play();
    } catch (previewError) {
      setPlayingURL('');
      setError(publicErrorMessage(previewError, 'Preview could not be played.'));
    } finally {
      setPreviewLoadingURL('');
    }
  };

  return (
    <Modal title="Sound Library" onClose={onClose} className="sound-library-modal">
      <div className="sound-library-body">
        <form className="sound-library-search" onSubmit={search}>
          <Search size={17}/>
          <input autoFocus value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search sounds on MyInstants..."/>
          <button type="submit" disabled={loading}>{loading ? 'Loading...' : query.trim() ? 'Search' : 'Top sounds'}</button>
        </form>
        <p className="sound-library-note">Sounds are sourced from MyInstants. The selected audio is downloaded to this computer only when the Action is saved.</p>
        {error && <div className="sound-library-message">{error}</div>}
        {!!items.length && <div className="sound-library-heading">{loadedQuery ? `Search results for “${loadedQuery}”` : 'Trending on MyInstants'}</div>}
        <div className="sound-library-results">
          {items.map((item) => {
            const selected = selectedURL === item.audioUrl;
            const playing = playingURL === item.audioUrl;
            return <div className={`sound-library-item${selected ? ' selected' : ''}`} key={item.id}>
              <button className="sound-preview-button" disabled={!!previewLoadingURL} aria-label={`${playing ? 'Pause' : 'Play'} ${item.name}`} onClick={() => void togglePreview(item)} type="button">
                {playing ? <Pause size={17}/> : previewLoadingURL === item.audioUrl ? <span className="sound-loading-dot">…</span> : <Play size={17}/>} 
              </button>
              <div><strong>{item.name}</strong><small>myinstants.com</small></div>
              <button className="sound-select-button" onClick={() => {audioRef.current?.pause(); onSelect(item);}} type="button">{selected ? 'Selected' : 'Select'}</button>
            </div>;
          })}
        </div>
      </div>
    </Modal>
  );
}
