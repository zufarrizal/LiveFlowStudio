import {useState} from 'react';
import {SelectPictureFile, SelectVideoFile} from '../../../wailsjs/go/main/App';
import {useTransientMessage} from '../../hooks/useTransientMessage';
import {publicErrorMessage} from '../../lib/publicErrors';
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
      setError(publicErrorMessage(selectError, 'The media file could not be selected.'));
    } finally {
      setSelecting(false);
    }
  };

  const hint = error || (settings[definition.assetKey]
    ? definition.savedText
    : settings[definition.sourceKey] ? definition.pendingText : definition.emptyText);

  return <div className="conditional-config media-config">
    <div className="media-field">
      <span>{definition.label}</span>
      <div className="media-control-row">
        <input readOnly value={String(settings[definition.nameKey] ?? '')} placeholder={definition.placeholder}/>
        <button className="field-button" disabled={selecting} onClick={() => void choose()} type="button">{selecting ? 'Opening...' : 'Browse...'}</button>
      </div>
      <small className={`audio-save-hint${error ? ' error' : ''}`}>{hint}</small>
    </div>
  </div>;
}

export function AudioEffectConfig({settings, onOpenLibrary}: {settings: EffectSettings; onOpenLibrary: () => void}) {
  return <div className="conditional-config media-config">
    <div className="media-field">
      <span>Selected audio</span>
      <div className="media-control-row">
        <input readOnly value={String(settings.audioName ?? '')} placeholder="Choose a sound from the library..."/>
        <button className="field-button" onClick={onOpenLibrary} type="button">Open Sound Library</button>
      </div>
      <small className="audio-save-hint">{settings.audioAsset ? 'Downloaded audio is available locally.' : settings.audioSourceURL ? 'This audio will be downloaded when you save.' : 'No audio selected.'}</small>
    </div>
  </div>;
}
