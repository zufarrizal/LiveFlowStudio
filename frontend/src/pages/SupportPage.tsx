import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {faGithub, faInstagram, faThreads} from '@fortawesome/free-brands-svg-icons';
import {faArrowUpRightFromSquare, faEnvelope, faGlobe, faHeart, faServer, faShieldHalved} from '@fortawesome/free-solid-svg-icons';
import {BrowserOpenURL} from '../../wailsjs/runtime/runtime';

const SUPPORT_EMAIL = 'zufarrizal24@gmail.com';
const GITHUB_URL = 'https://github.com/zufarrizal';
const INSTAGRAM_URL = 'https://www.instagram.com/zufarrizal';
const THREADS_URL = 'https://www.threads.com/@zufarrizal';
const PORTFOLIO_URL = 'https://zufarrizal.github.io/zufarrizal/';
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
        <span className="support-heading-icon"><FontAwesomeIcon icon={faHeart}/></span>
        <div>
          <h1>Support</h1>
          <p>Hubungi pengembang atau bantu menjaga pengembangan dan layanan LiveFlow Studio tetap berjalan.</p>
        </div>
      </header>

      <div className="support-grid">
        <section className="support-card contact-card">
          <div className="support-card-icon contact"><FontAwesomeIcon icon={faEnvelope}/></div>
          <div className="support-card-content">
            <span className="support-eyebrow">Informasi kontak</span>
            <h2>Butuh bantuan?</h2>
            <p>Untuk kendala aplikasi, lisensi, akun, atau laporan bug, hubungi pengembang melalui email berikut.</p>
            <div className="support-contact-list">
              <button className="support-contact-wide" onClick={() => openExternal(`mailto:${SUPPORT_EMAIL}?subject=LiveFlow%20Studio%20Support`)} type="button">
                <FontAwesomeIcon fixedWidth icon={faEnvelope}/><span><small>Email support</small><strong>{SUPPORT_EMAIL}</strong></span><FontAwesomeIcon icon={faArrowUpRightFromSquare}/>
              </button>
              <button onClick={() => openExternal(GITHUB_URL)} type="button">
                <FontAwesomeIcon fixedWidth icon={faGithub}/><span><small>GitHub</small><strong>@zufarrizal</strong></span><FontAwesomeIcon icon={faArrowUpRightFromSquare}/>
              </button>
              <button onClick={() => openExternal(INSTAGRAM_URL)} type="button">
                <FontAwesomeIcon fixedWidth icon={faInstagram}/><span><small>Instagram</small><strong>@zufarrizal</strong></span><FontAwesomeIcon icon={faArrowUpRightFromSquare}/>
              </button>
              <button onClick={() => openExternal(THREADS_URL)} type="button">
                <FontAwesomeIcon fixedWidth icon={faThreads}/><span><small>Threads</small><strong>@zufarrizal</strong></span><FontAwesomeIcon icon={faArrowUpRightFromSquare}/>
              </button>
              <button onClick={() => openExternal(PORTFOLIO_URL)} type="button">
                <FontAwesomeIcon fixedWidth icon={faGlobe}/><span><small>Website</small><strong>zufarrizal.github.io</strong></span><FontAwesomeIcon icon={faArrowUpRightFromSquare}/>
              </button>
            </div>
            <p className="support-hint">Sertakan versi aplikasi, username TikTok, dan detail kendala agar pemeriksaan lebih cepat.</p>
            <button className="support-button secondary" onClick={() => openExternal(GITHUB_URL)} type="button">
              <FontAwesomeIcon icon={faGithub}/> Lihat Profil GitHub <FontAwesomeIcon icon={faArrowUpRightFromSquare}/>
            </button>
          </div>
        </section>

        <section className="support-card donation-card">
          <div className="support-card-icon donation"><FontAwesomeIcon icon={faHeart}/></div>
          <div className="support-card-content">
            <span className="support-eyebrow">Dukung pengembangan</span>
            <h2>Bantu LiveFlow Studio terus berkembang</h2>
            <p>LiveFlow Studio adalah aplikasi sekali bayar tanpa biaya langganan. Namun, layanan online tetap dibutuhkan untuk menjaga keamanan data, autentikasi, dan akses pengguna.</p>
            <div className="support-cost-list">
              <span><FontAwesomeIcon icon={faShieldHalved}/><span><strong>Keamanan pengguna</strong><small>Autentikasi dan otorisasi akun</small></span></span>
              <span><FontAwesomeIcon icon={faServer}/><span><strong>Layanan server</strong><small>Infrastruktur online dan pemeliharaan</small></span></span>
            </div>
            <p className="support-hint">Donasi bersifat sukarela dan tidak memengaruhi lisensi maupun akses fitur Anda.</p>
            <button className="support-button donation" onClick={() => openExternal(DONATION_URL)} type="button">
              <FontAwesomeIcon icon={faHeart}/> Dukung via Saweria <FontAwesomeIcon icon={faArrowUpRightFromSquare}/>
            </button>
          </div>
        </section>
      </div>
    </div>
  );
}
