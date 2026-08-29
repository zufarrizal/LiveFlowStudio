import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {faGithub, faInstagram, faThreads} from '@fortawesome/free-brands-svg-icons';
import {
  faArrowUpRightFromSquare, faBookOpen, faBug, faCloudArrowUp, faCodeBranch, faEnvelope,
  faCircleInfo, faGlobe, faHeart, faPuzzlePiece, faServer, faShieldHalved,
} from '@fortawesome/free-solid-svg-icons';
import packageMetadata from '../../package.json';
import {openExternal} from '../lib/externalLinks';

const SUPPORT_EMAIL = 'zufarrizal24@gmail.com';
const GITHUB_URL = 'https://github.com/zufarrizal';
const INSTAGRAM_URL = 'https://www.instagram.com/zufarrizal';
const THREADS_URL = 'https://www.threads.com/@zufarrizal';
const PORTFOLIO_URL = 'https://zufarrizal.github.io/zufarrizal/';
const DONATION_URL = 'https://saweria.co/ZufarRizal';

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
            <h2>Bantu LiveFlow Studio terus tumbuh</h2>
            <p>LiveFlow Studio tetap menjadi aplikasi sekali bayar tanpa biaya langganan. Dukungan Anda membantu pengembangan terus berjalan sekaligus menjaga layanan online yang digunakan aplikasi.</p>
            <div className="support-donation-message">
              <span><FontAwesomeIcon icon={faHeart}/> Sekali bayar, pengembangan berkelanjutan</span>
              <strong>Setiap dukungan kembali menjadi waktu pengembangan, biaya layanan, dan peningkatan kualitas aplikasi.</strong>
            </div>
            <div className="support-cost-list">
              <span><FontAwesomeIcon icon={faShieldHalved}/><span><strong>Keamanan akun</strong><small>Autentikasi, otorisasi, dan perlindungan akses pengguna</small></span></span>
              <span><FontAwesomeIcon icon={faServer}/><span><strong>Layanan online</strong><small>Menjaga login, data akun, dan fitur online tetap tersedia</small></span></span>
              <span><FontAwesomeIcon icon={faCloudArrowUp}/><span><strong>Overlay tetap tersedia</strong><small>Menjaga pengiriman dan tampilan overlay tetap stabil saat LIVE</small></span></span>
              <span><FontAwesomeIcon icon={faCodeBranch}/><span><strong>Adaptasi perubahan TikTok</strong><small>Menyesuaikan konektor saat sistem TikTok LIVE berubah</small></span></span>
              <span><FontAwesomeIcon icon={faBug}/><span><strong>Perbaikan dan kompatibilitas</strong><small>Bug fix serta dukungan Windows, OBS, dan LIVE Studio</small></span></span>
              <span><FontAwesomeIcon icon={faPuzzlePiece}/><span><strong>Fitur interaktif baru</strong><small>Action, Event, Overlay, dan integrasi game berikutnya</small></span></span>
            </div>
            <div className="support-transparency-note"><FontAwesomeIcon icon={faBookOpen}/><span><strong>Dukungan Anda punya dampak langsung</strong><small>Membantu pengembang menyediakan waktu untuk maintenance, dokumentasi, dan bantuan pengguna.</small></span></div>
            <p className="support-hint donation-hint">Donasi sepenuhnya sukarela. Lisensi dan akses fitur Anda tetap sama tanpa kewajiban berdonasi.</p>
            <button className="support-button donation" onClick={() => openExternal(DONATION_URL)} type="button">
              <FontAwesomeIcon icon={faHeart}/><span><strong>Dukung via Saweria</strong><small>Bantu pengembangan LiveFlow Studio</small></span><FontAwesomeIcon icon={faArrowUpRightFromSquare}/>
            </button>
          </div>
        </section>
      </div>

      <footer className="support-about" aria-label="Informasi aplikasi">
        <FontAwesomeIcon icon={faCircleInfo}/>
        <span><strong>LiveFlow Studio</strong><small>Versi {packageMetadata.version}</small></span>
      </footer>
    </div>
  );
}
