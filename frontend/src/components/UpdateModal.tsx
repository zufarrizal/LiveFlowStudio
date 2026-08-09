import {Download, LoaderCircle, ShieldCheck} from 'lucide-react';
import type {UpdateInfo} from '../types';
import {redactSensitiveText} from '../lib/publicErrors';
import {Modal} from './Modal';

type UpdateModalProps = {
  info: UpdateInfo;
  busy: 'download' | 'install' | null;
  error: string;
  onClose: () => void;
  onDownload: () => void;
  onInstall: () => void;
};

export function UpdateModal({info, busy, error, onClose, onDownload, onInstall}: UpdateModalProps) {
  const footer = <>
    <button className="modal-button muted" disabled={busy !== null} onClick={onClose} type="button">Nanti</button>
    {info.downloaded
      ? <button className="modal-button save update-primary" disabled={busy !== null} onClick={onInstall} type="button">
          {busy === 'install' ? <><LoaderCircle className="spin" size={16}/>Membuka installer...</> : <><ShieldCheck size={16}/>Pasang update</>}
        </button>
      : <button className="modal-button save update-primary" disabled={busy !== null} onClick={onDownload} type="button">
          {busy === 'download' ? <><LoaderCircle className="spin" size={16}/>Mengunduh...</> : <><Download size={16}/>Unduh update</>}
        </button>}
  </>;

  return <Modal className="update-modal" footer={footer} onClose={() => busy === null && onClose()} title="Update LiveFlow Studio tersedia">
    <div className="update-summary">
      <span className="update-badge">VERSI BARU</span>
      <div>
        <h3>{info.name || `LiveFlow Studio ${info.latestVersion}`}</h3>
        <p>Versi {info.currentVersion} <span aria-hidden="true">→</span> {info.latestVersion}</p>
      </div>
    </div>
    <div className="update-security"><ShieldCheck size={18}/><span>Manifest rilis diverifikasi dengan tanda tangan digital Ed25519, lalu checksum SHA-256 installer diperiksa sebelum dijalankan.</span></div>
    <section className="update-notes">
      <h4>Yang baru</h4>
      <pre>{info.notes || 'Pembaruan stabil terbaru untuk LiveFlow Studio.'}</pre>
    </section>
	{error && <p className="update-error" role="alert">{redactSensitiveText(error)}</p>}
    {info.downloaded && !error && <p className="update-ready">Unduhan selesai dan terverifikasi. Aplikasi akan ditutup setelah installer dibuka.</p>}
  </Modal>;
}
