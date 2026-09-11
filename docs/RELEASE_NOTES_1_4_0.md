# LiveFlow Studio 1.4.0

Versi 1.4.0 memperbarui sistem akun, menambahkan bridge lokal Host Coins Counter, memperluas Event List Box, dan membuat data Minecraft Commands dari TikTok, Saweria, serta MediaShare lebih konsisten dengan perlindungan single-line.

## Akun dan TikTok username

- Satu email memiliki satu TikTok username aktif yang dapat diganti melalui **Setup > Account access > Change username**.
- Pergantian username mempertahankan Setup, preset, Actions, Events, Goal, Screen, dan credential integrasi akun.
- Login pertama mengikat akun ke satu identitas instalasi LiveFlow Studio dan satu IP publik.
- LiveFlow Admin menampilkan status binding dan dapat mereset device + IP.
- Pergantian username mengakhiri sesi overlay lama sebelum watcher berpindah ke username baru.

## Host Coins Counter

- Host Coins Counter menerima lifecycle room serta total coin gift final melalui koneksi lokal.
- Consumer dapat melakukan recovery dan deduplikasi menggunakan identitas sumber, urutan, total sesi, dan identitas event.
- Koneksi hanya tersedia pada komputer yang sama dan tidak meneruskan identitas gifter, komentar, atau data TikTok mentah.

## Event List Box

- Pengaturan per preset baru dapat menyembunyikan background/border box visual dan caption melalui **Hide boxes**.
- **Hide text** menghilangkan caption Action serta memusatkan visual.
- Preview dan PNG 1920 x 1080 memakai renderer yang sama; export konfigurasi meningkat ke `formatVersion: 4` dan import versi 1-3 tetap didukung.

## Minecraft Commands dan Saweria

- Placeholder Saweria menggunakan `{donator}`, `{amount}`, `{currency}`, dan `{message}` tanpa mencampur `{username}`, `{nickname}`, atau `{comment}` milik TikTok.
- MediaShare menyediakan `{mediatype}`, `{mediatitle}`, dan `{mediaurl}`. URL YouTube dibentuk dari `media.id` valid ketika payload tidak menyediakan URL eksplisit.
- Semua placeholder yang didukung dapat dipakai pada setiap posisi command, termasuk nama command dan argumen nested.
- Replacement tetap satu kali dan input dengan line break atau control character tetap ditolak.
- Test Action menyediakan preview deterministik untuk seluruh placeholder tanpa menganggapnya sebagai data produksi.

## Catatan upgrade

- Rilis ini memerlukan layanan akun dan online overlay yang sesuai.
- Pergantian komputer, reinstall, ISP/Wi-Fi, IP publik, atau VPN dapat memerlukan **Reset device + IP binding** dari Admin.
- Identitas device merupakan token instalasi, bukan hardware attestation.
- Installer belum memiliki Authenticode komersial dan Windows dapat menampilkan `Unknown Publisher`. Verifikasi sumber download dan SHA-256 sebelum menjalankan paket.

## Verifikasi yang diwajibkan

- Installer dan portable ZIP harus sesuai dengan `release-manifest.json` dan `SHA256SUMS.txt`.
- `release-manifest-signatures.json` harus berhasil diverifikasi menggunakan keyring Ed25519 produksi.
- Release hanya dipublikasikan setelah seluruh layanan production siap menerima desktop 1.4.0.
