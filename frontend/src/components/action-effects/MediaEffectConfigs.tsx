import {useState} from 'react';
import {SelectPictureFile, SelectVideoFile} from '../../../wailsjs/go/main/App';
import {useTransientMessage} from '../../hooks/useTransientMessage';
import type {ActionItem} from '../../types';

type EffectSettings = NonNullable<ActionItem['effectSettings']>;

const localMedia = {
  picture: {
    label: 'Picture / GIF file', nameKey: 'pictureName', assetKey: 'pictureAsset', sourceKey: 'pictureSourcePath',
    placeholder: 'Choose PNG, JPG, GIF, or WebP...', savedText: 'The picture is saved locally.',
    pendingText: 'The picture will be copied locally when you save.', emptyText: 'No picture selected.',
    select: SelectPictureFile,
  },
  video: {
    label: 'Video file', nameKey: 'videoName', assetKey: 'videoAsset', sourceKey: 'videoSourcePath',
    placeholder: 'Choose MP4, WebM, OGV, or M4V...', savedText: 'The video is saved locally.',
    pendingText: 'The video will be copied locally when you save.', emptyText: 'No video selected.',
    select: SelectVideoFile,
  },
} as const;

export function LocalMediaEffectConfig({kind, settings, onPatch}: {
  kind: keyof typeof localMedia;
  settings: EffectSettings;
  onPatch: (patch: EffectSettings) => void;
}) {
  const definition = localMedia[kind];
  const [selecting, setSelecting] = useState(false);
  const [error, setError] = useTransientMessage();

  const choose = async () => {
    setSelecting(true);
    setError('');
    try {
      const selectedPath = await definition.select();
      if (!selectedPath) return;
      const name = selectedPath.split(/[\\/]/).pop() || selectedPath;
      onPatch({[definition.sourceKey]: selectedPath, [definition.nameKey]: name, [definition.assetKey]: ''});
    } catch (selectError) {
      setError(selectError instanceof Error ? selectError.message : String(selectError));
    } finally {
      setSelecting(false);
    }
  };

  const hint = error || (settings[definition.assetKey]
    ? definition.savedText
    : settings[definition.sourceKey] ? definition.pendingText : definition.emptyText);

  return <div className="conditional-config media-config">
    <label>{definition.label}<input readOnly value={String(settings[definition.nameKey] ?? '')} placeholder={definition.placeholder}/><small className={`audio-save-hint${error ? ' error' : ''}`}>{hint}</small></label>
    <button className="field-button" disabled={selecting} onClick={() => void choose()} type="button">{selecting ? 'Opening...' : 'Browse...'}</button>
  </div>;
}

export function AudioEffectConfig({settings, onOpenLibrary}: {settings: EffectSettings; onOpenLibrary: () => void}) {
  return <div className="conditional-config media-config"><label>Selected audio<input readOnly value={String(settings.audioName ?? '')} placeholder="Choose a sound from the library..."/><small className="audio-save-hint">{settings.audioAsset ? 'Downloaded audio is available locally.' : settings.audioSourceURL ? 'This audio will be downloaded when you save.' : 'No audio selected.'}</small></label><button className="field-button" onClick={onOpenLibrary} type="button">Open Sound Library</button></div>;
}
