import {BrowserOpenURL} from '../../wailsjs/runtime/runtime';
import {hasWailsRuntime} from './wailsRuntime';

export function openExternal(url: string): void {
  const parsed = new URL(url);
  if (!['https:', 'mailto:'].includes(parsed.protocol)) throw new Error('Unsupported external URL');
  if (hasWailsRuntime()) {
    BrowserOpenURL(parsed.toString());
    return;
  }
  window.open(parsed.toString(), '_blank', 'noopener,noreferrer');
}
