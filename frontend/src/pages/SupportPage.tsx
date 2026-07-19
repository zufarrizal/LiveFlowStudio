import {ExternalLink, HeartHandshake, Mail, Server, ShieldCheck} from 'lucide-react';
import {BrowserOpenURL} from '../../wailsjs/runtime/runtime';

const SUPPORT_EMAIL = 'masjuple96@gmail.com';
const DONATION_URL = 'https://saweria.co/ZufarRizal';

const openExternal = (url: string) => {
  if ((window as typeof window & {runtime?: unknown}).runtime) {
    BrowserOpenURL(url);
    return;
  }
  window.open(url, '_blank', 'noopener,noreferrer');
};

export function SupportPage() {
  return (
    <div className="support-page">
      <header className="support-heading">
        <span className="support-heading-icon"><HeartHandshake size={26}/></span>
        <div>
          <h1>Support</h1>
          <p>Hubungi pengembang atau bantu menjaga pengembangan dan layanan LiveFlow Studio tetap berjalan.</p>
        </div>
      </header>

      <div className="support-grid">
        <section className="support-card contact-card">
          <div className="support-card-icon contact"><Mail size={24}/></div>
          <div className="support-card-content">
            <span className="support-eyebrow">Informasi kontak</span>
            <h2>Butuh bantuan?</h2>
            <p>Untuk kendala aplikasi, lisensi, akun, atau laporan bug, hubungi pengembang melalui email berikut.</p>
            <div className="support-contact-box">
              <small>Email support</small>
              <strong>{SUPPORT_EMAIL}</strong>
            </div>
            <p className="support-hint">Sertakan versi aplikasi, username TikTok, dan detail kendala agar pemeriksaan lebih cepat.</p>
            <button className="support-button secondary" onClick={() => openExternal(`mailto:${SUPPORT_EMAIL}?subject=LiveFlow%20Studio%20Support`)} type="button">
              <Mail size={17}/> Hubungi via Email <ExternalLink size={15}/>
            </button>
          </div>
        </section>

        <section className="support-card donation-card">
          <div className="support-card-icon donation"><HeartHandshake size={24}/></div>
          <div className="support-card-content">
            <span className="support-eyebrow">Dukung pengembangan</span>
            <h2>Bantu LiveFlow Studio terus berkembang</h2>
            <p>LiveFlow Studio adalah aplikasi sekali bayar tanpa biaya langganan. Namun, layanan online tetap dibutuhkan untuk menjaga keamanan data, autentikasi, dan akses pengguna.</p>
            <div className="support-cost-list">
              <span><ShieldCheck size={17}/><span><strong>Keamanan pengguna</strong><small>Autentikasi dan otorisasi akun</small></span></span>
              <span><Server size={17}/><span><strong>Layanan server</strong><small>Infrastruktur online dan pemeliharaan</small></span></span>
            </div>
            <p className="support-hint">Donasi bersifat sukarela dan tidak memengaruhi lisensi maupun akses fitur Anda.</p>
            <button className="support-button donation" onClick={() => openExternal(DONATION_URL)} type="button">
              <HeartHandshake size={17}/> Dukung via Saweria <ExternalLink size={15}/>
            </button>
          </div>
        </section>
      </div>
    </div>
  );
}
