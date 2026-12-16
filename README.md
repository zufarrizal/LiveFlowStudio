# LiveFlow Studio

![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-1674CE?logo=windows11&logoColor=white)
![Repository](https://img.shields.io/badge/Repository-Private-24292F?logo=github)
![Version](https://img.shields.io/badge/Source-1.5.3-38C8ED)

LiveFlow Studio adalah aplikasi desktop Windows untuk mengubah interaksi TikTok LIVE menjadi Action otomatis. Gift, follow, share, subscribe, komentar, dan event lain dapat menjalankan media overlay, audio lokal, webhook URL, perintah Minecraft, keystroke, dan Goal update.

Konfigurasi automasi dan media pengguna tetap berada di komputer. Aktivitas LIVE terbaru hanya ditampilkan sementara dan tidak disimpan sebagai riwayat permanen.

> Repository ini bersifat privat dan proprietary. Jangan membagikan source code, aplikasi Admin, credential, atau data pelanggan.

Versi source terbaru adalah **LiveFlow Studio 1.5.3**. Windows dapat menampilkan `Unknown Publisher` karena paket belum memiliki sertifikat code-signing komersial.

## Ringkasan fitur

- Login invite-only dengan satu sesi aktif untuk setiap akun. Login terbaru menggantikan sesi sebelumnya, sedangkan gangguan jaringan sementara tidak menghapus sesi yang sudah terverifikasi.
- Dashboard Start menampilkan kesiapan aplikasi, Actions, Events, Overlay Screens, dan aktivitas LIVE terbaru.
- Setiap akun memiliki satu TikTok username aktif dan satu Overlay ID 8 digit yang stabil.
- Watcher TikTok LIVE terhubung otomatis ketika akun terdeteksi sedang LIVE.
- Gift catalog menampilkan ikon, nama, dan diamond value serta dapat diperbarui dari header.
- Saweria Donation Alert dan MediaShare menggunakan satu stream key dan tersambung kembali secara otomatis.
- Maksimal 10 preset Actions, Events, dan Goal Overlay untuk setiap akun.
- Setiap Action dapat menggunakan satu atau beberapa efek yang didukung dan setiap efek dapat diaktifkan atau dinonaktifkan tanpa menghapus pengaturannya.
- Event Simulator, Test Action, dan Gift Simulator tersedia untuk memeriksa konfigurasi sebelum siaran.
- Test Action mendukung 1–100 pengulangan. Gift Simulator membentuk satu combo 1–100 gift dengan interval input acak 0,2–1,0 detik.
- Repeat Gift Combo aktif pada Action baru. **Repeat delay** dapat diatur per preset dari 0 sampai 60 detik dan bernilai awal 0,125 detik.
- Audit Log dan Live Execution Log menampilkan aktivitas terbaru sementara tanpa membuat riwayat permanen.
- Event List Box menghasilkan gambar referensi PNG 1920 × 1080 dari Event pada preset aktif.
- Delapan Overlay Screen, Goal Overlay, dan Overlay Gallery menggunakan URL Browser Source permanen.
- Picture/GIF, video, dan audio pengguna tetap berada di komputer dan digunakan hanya saat dibutuhkan.
- Integrasi yang tersedia meliputi webhook URL (HTTP `GET`), Minecraft command, dan keystroke.
- Goal tersedia untuk likes, followers, subscribers, shares, diamonds, gifts, dan nilai custom.
- MyInstants Sound Library menyediakan preview, pencarian, dan penyimpanan audio lokal.
- Import/export memindahkan konfigurasi tanpa membawa sesi login, credential, identitas akun tujuan, atau file media pengguna.
- Aplikasi Admin terpisah digunakan untuk registrasi, perubahan akun, reset password, dan pengelolaan akses.
- Pemeriksaan, download, dan pemasangan update tersedia langsung dari layar login dan tetap memerlukan persetujuan pengguna.

## Update aplikasi

Source code tetap berada di repository privat. Pembeli menerima installer dari kanal publik binary-only di [LiveFlowStudio-Releases](https://github.com/zufarrizal/LiveFlowStudio-Releases/releases).

Rilis saat ini:

- **Versi stable:** 1.5.1
- **Halaman versi 1.5.1:** [v1.5.1](https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/tag/v1.5.1)
- **Stable Latest:** [LiveFlow Studio 1.5.1](https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/latest)
- **Platform:** Windows 10/11 x64
- **Verifikasi rilis 1.5.1:** `release-manifest.json`, `release-manifest-signatures.json`, dan `SHA256SUMS.txt` wajib tersedia bersama
- **Rilis 1.2.1 lama:** manifest belum memiliki signature Ed25519; upgrade bootstrap ke 1.3.0 wajib mengikuti catatan manual di bawah
- **Catatan:** installer saat ini belum memakai sertifikat code-signing komersial sehingga Windows dapat menampilkan `Unknown Publisher`

Sejak startup, termasuk saat masih berada di layar login, aplikasi memeriksa release stabil terbaru secara berkala. Jika versi baru tersedia, pengguna dapat mengunduhnya dari aplikasi. File update hanya diterima dari kanal resmi, diperiksa integritasnya, lalu dibuka setelah pengguna memberikan persetujuan.

Aplikasi membersihkan installer lama yang tidak lagi diperlukan setelah pembaruan berhasil.

Untuk menerbitkan versi baru:

1. Naikkan `info.productVersion` di `wails.json` dan versi frontend. Script build akan berhenti jika kedua versi tidak sama.
2. Tambahkan release notes di `docs/RELEASE_NOTES_<versi>.md` dengan titik diganti underscore.
3. Perbarui `docs/PUBLIC_RELEASE_README.md` dengan versi dan ringkasan terbaru.
4. Pastikan update signing key produksi tersedia melalui Windows Credential Manager atau environment variable yang aman, lalu jalankan `build-installer.bat`.
5. Jalankan `powershell -ExecutionPolicy Bypass -File .\scripts\publish-github-release.ps1`. Untuk versi unsigned yang telah disetujui owner, tambahkan `-AllowUnsignedStableLatest`. Script publikasi menolak versi unsigned lain dan menyinkronkan README ke repository release publik.

Release yang sudah dipublikasikan tidak boleh ditimpa. Gunakan nomor versi baru agar checksum dan update pelanggan tetap deterministik.

### Maintenance dependensi & rilis lokal

Untuk memperbarui dependensi, menjalankan seluruh audit/test di lokal (tanpa Dependabot/CI otomatis), serta mengecek apakah aplikasi desktop perlu di-build ulang:

1. **Update, audit, test, dan push ke `main`:**
   ```bat
   update-deps.bat
   ```
   - Memperbarui dan meng-audit seluruh workspace JS (`frontend`, `admin-app/frontend`, `cloud-overlay`, `examples/saweria-event-demo`) serta modul Go (root & `third_party/live-go`), lalu menjalankan test, build, `go vet`, dead-code check, dan `govulncheck`.
   - Menampilkan `git status` dan `git diff --stat`, membuatkan commit message otomatis sesuai workspace yang berubah, lalu menawarkan `commit` & `push` ke `main`.
   - Opsi tambahan: `--audit-only`, `--skip-go`, `--skip-tests`, `--no-git`, `--auto-push`, `--no-pause`.
2. **Deploy ulang Cloud Overlay** *(hanya jika `cloud-overlay` berubah)*:
   ```bat
   cd cloud-overlay && npm run deploy && cd ..
   ```
3. **Cek & build rilis aplikasi desktop** *(hanya jika ada perubahan file desktop sejak rilis terakhir)*:
   ```bat
   release-if-needed.bat
   ```
   - Mengecek apakah ada perubahan pada file desktop (`*.go`, `go.mod`, `go.sum`, `third_party/live-go/`, `frontend/`, `build/`, `wails.json`). Jika tidak ada, script langsung berhenti.
   - Jika ada, menawarkan bump versi patch otomatis, memperbarui dokumen rilis + template `docs/RELEASE_NOTES_*.md`, dan menjalankan build installer Windows.
   - Gunakan `release-if-needed.bat --check` untuk mengecek saja, atau `release-if-needed.bat --publish` untuk sekalian mempublikasikan ke GitHub Releases.
4. **Log eksekusi script `.bat`:**
   - Setiap script `.bat` (`build-installer.bat`, `build-portable.bat`, `build-admin.bat`, `update-deps.bat`, dan `release-if-needed.bat`) otomatis mencatat seluruh output konsol dan exit code ke file log ber-timestamp di folder `LOGBAT/` (diabaikan oleh Git dan pemindaian secret release).

## Upcoming Features

Fitur berikut belum ditampilkan kepada pengguna sampai alur penggunaannya selesai dan telah diuji menyeluruh.

### Modul utama

- Sounds
- Chat
- Song
- Tools
- Agencies

### Setup dan sistem pengguna

- OBS Connection
- Streamer.bot Connection
- Localized gift names
- Pemakaian TikTok display name sebagai pengganti username
- Pemrosesan emote pertama saja
- Pilihan TikTok Language
- Debug Options dan Live Monitor

### Action dan automasi

- Read Text / Text-to-Speech (TTS) - deferred design: [`docs/FUTURE_COMMENT_TTS.md`](docs/FUTURE_COMMENT_TTS.md)
- Send Chatbot Message
- Switch OBS Scene
- Activate OBS Source
- Third-Party Action
- Set Voicemod Voice
- Streamer.bot Action
- Action Fade-In/Out
- Skip on next action

### Antarmuka pendukung

- Search pada header
- Notifications
- Help
- Animation Library
- Global Overlay Settings
- Banner promosi desktop

## Persyaratan pengguna

- Windows 10 atau Windows 11 64-bit (x64).
- Microsoft Edge WebView2 Runtime; installer dapat memasangnya jika belum tersedia.
- Koneksi internet untuk login, TikTok LIVE, gift catalog, cloud overlay, dan Sound Library.
- Akun LiveFlow yang sudah dibuat dan diaktifkan oleh Admin.
- Satu sesi login aktif untuk setiap email; login terbaru otomatis menggantikan sesi sebelumnya.
- Plugin/server yang kompatibel jika memakai Minecraft.
- [AutoIt](https://www.autoitscript.com/site/autoit/downloads/) yang sudah terpasang jika memakai Keystroke Action.

## Instalasi dan mulai menggunakan

### 1. Instal aplikasi

Jalankan file berikut dari paket resmi:

```text
LiveFlowStudio-Setup-<version>-x64.exe
```

Selesaikan installer, lalu buka **LiveFlow Studio** dari Start Menu atau shortcut Desktop.

### 2. Login

Masukkan email dan password yang diberikan Admin. Setiap login menjadi satu-satunya sesi aktif untuk akun tersebut. Login yang lebih baru menonaktifkan sesi aplikasi sebelumnya. Jika masa aktif trial telah habis, login ditolak dan modal kedaluwarsa menampilkan waktu berakhirnya akses.

Sesi login dipulihkan otomatis saat aplikasi dibuka kembali selama sesi tersebut masih menjadi sesi aktif akun. Gunakan tombol **Logout** pada header untuk keluar.

### 3. Periksa Setup

Pada halaman **Setup**:

- pastikan Your TikTok Name sesuai akun;
- gunakan **Account access -> Change username** untuk mengganti username tanpa mengganti email, Overlay ID, atau URL Browser Source;
- periksa status watcher TikTok LIVE; watcher mulai otomatis setelah login;
- masukkan Saweria stream key jika Donation Alert atau MediaShare akan dipakai;
- konfigurasi Minecraft jika dibutuhkan;
- klik **Test Connection** untuk memeriksa koneksi;
- klik **Save settings** untuk menyimpan pengaturan dengan aman.

Credential yang sudah tersimpan tidak ditampilkan kembali. Biarkan kolom kosong untuk mempertahankan nilai lama, masukkan nilai baru untuk menggantinya, atau gunakan **Remove saved credential/key** lalu **Save settings** untuk menghapusnya.

Data lokal dipisahkan untuk setiap akun. Mengganti TikTok username tidak membuat konfigurasi baru serta tidak mengubah Overlay ID atau URL Browser Source.


### 4. Buat preset, Action, dan Event

Pada halaman **Actions**:

1. Pilih preset atau klik **New** untuk membuat preset baru.
2. Buat Action dan tentukan efek yang akan dijalankan.
3. Buat Event, pilih trigger, lalu hubungkan Action.
4. Aktifkan checkbox Action, Event, dan status Enabled. Durasi Action dapat diubah langsung dari tabel dengan Enter atau keluar dari input.
5. Uji melalui **Event Simulator**.
6. Periksa **Live Execution Log** untuk melihat lifecycle Action dan hasil setiap efek dari simulator maupun event LIVE.
7. Gunakan **Audit Log** hanya untuk melihat maksimal 15 data mentah TikTok LIVE asli terbaru; event simulator memang tidak dimasukkan ke log ini.
8. Gunakan **Event List Box** di bawah tabel Events untuk memilih rule yang ingin ditampilkan dan mengunduh gambar PNG.

Setiap akun dapat memiliki maksimal 10 preset. Action, Event, status Enabled, seluruh Goal Overlay, Goal Settings, progress, dan binding Action Goal dipisahkan untuk setiap preset. Preset baru memperoleh Goal default; preset terakhir tidak dapat dihapus. Pergantian preset juga langsung menyinkronkan Goal aktif ke Cloud Overlay.

Ikon Animation, Picture/GIF, Sound, Video, dan YouTube pada tabel Action adalah toggle untuk efek yang sudah dikonfigurasi. Efek yang dinonaktifkan tetap menyimpan file serta pengaturannya dan dapat diaktifkan kembali tanpa membuka modal Edit. Efek baru tetap harus ditambahkan melalui modal Edit, dan minimal satu efek harus aktif; gunakan checkbox Action jika seluruh Action ingin dihentikan.

Pengaturan Event List Box mengikuti preset aktif. Tombol **Save settings** menyimpan daftar Event yang disembunyikan, jumlah kolom, pilihan background, serta opsi **Hide boxes** dan **Hide text**. Gambar yang diunduh berukuran 1920 × 1080, memuat empat baris per halaman, dan tetap berada di komputer pengguna.

File konfigurasi dapat dipindahkan ke akun lain melalui **Export Settings** dan **Import Settings from file**. Format arsip v5 mencatat versi aplikasi dan mencakup Setup, preset aktif, Action, Event, Screen, konfigurasi serta nilai awal Goal, Goal Settings, Overlay Gallery, Event List Box, dan delay Repeat Gift Combo. Progress Goal sesi, isi feed/ranking realtime, TikTok username, URL overlay akun, password integrasi, sesi login, dan file audio tidak ikut diekspor. File lama yang masih memiliki field `timers` tetap dapat diimpor; data Timer lama diabaikan dan Action khusus Timer dibersihkan karena fitur tersebut telah dihentikan.

Saat file dipilih, modal preflight memvalidasi seluruh arsip dan menampilkan jumlah Action, Event, audio yang perlu diunduh, audio lokal yang dapat digunakan kembali, serta media Picture/GIF/Video yang hilang. Tahap ini belum mengubah database dan belum mengunduh audio. SHA-256 file dicatat agar file yang berubah setelah preflight ditolak.

Setelah pengguna mengonfirmasi, identitas akun tujuan tetap dipertahankan dan ID Action serta Event dibuat ulang beserta seluruh referensinya agar tidak bentrok dengan akun lain pada database lokal yang sama. Aplikasi membuat backup JSON otomatis di folder data `backups\automatic`, mematikan Actions global, serta membatalkan job Action aktif dan menunggu. Actions tetap nonaktif setelah import sampai pengguna meninjaunya dan mengaktifkannya kembali.

Audio Action yang masih tersedia di folder lokal digunakan kembali; audio yang hilang diunduh otomatis dari `audioSourceURL` MyInstants sebelum konfigurasi diterapkan. URL di luar domain dan jalur media resmi MyInstants ditolak, SHA-256 audio diverifikasi jika tersedia dari export, setiap file dibatasi 12 MB, maksimal 100 audio unik dan 256 MB total per import, serta audio yang sama hanya diunduh sekali. Import dapat dibatalkan selama pemulihan audio; kegagalan validasi, download, checksum, atau pembatalan sebelum commit mempertahankan konfigurasi lama dan melakukan rollback file staged. Import JSON dibatasi maksimal 16 MB.

File Picture/GIF dan Video tidak disertakan ke JSON. Jalur file dari komputer asal selalu dibuang; Action terkait otomatis dinonaktifkan jika aset content-addressed yang sama tidak tersedia pada komputer tujuan. Action Minecraft dan keystroke hasil import juga otomatis dinonaktifkan. Jika database sudah berhasil di-commit tetapi komponen runtime gagal dimuat ulang, modal melaporkannya sebagai peringatan bahwa konfigurasi telah tersimpan, bukan sebagai kegagalan import. Export baru memakai `formatVersion: 5` agar Repeat delay berbasis detik dan style Event List Box tersimpan dengan kontrak versi yang jelas. File lama dengan `formatVersion: 1` sampai `formatVersion: 4` tetap dapat diimpor; opsi lama Add 0.5 delay dimigrasikan menjadi nilai detik dan opsi Event List Box yang belum tersedia memakai default box serta teks tetap terlihat. Audio yang tidak memiliki file lokal maupun URL sumber MyInstants tidak dapat dipulihkan, sedangkan bagian Goal, Overlay Gallery, dan Event List Box milik akun tujuan dipertahankan ketika belum tersedia dalam format lama.

### 5. Watcher TikTok LIVE otomatis

Setelah login berhasil, aplikasi langsung mengawasi username aktif akun. Tombol Connect tidak diperlukan. Status header menampilkan **Watching**, **Checking**, **Backoff**, atau **Connected**.

Pemeriksaan LIVE berjalan otomatis dan berhenti setelah koneksi berhasil. Ketika LIVE berakhir atau jaringan terganggu, aplikasi mencoba kembali dengan jeda perlindungan agar tidak membuat permintaan berlebihan.

Tombol **Check LIVE now** meminta pemeriksaan langsung. Saat koneksi sudah aktif, tombol berubah menjadi **Reconnect LIVE listener**. Tombol ini digunakan untuk pemulihan manual, bukan syarat agar deteksi otomatis berjalan.

Gift catalog dimuat saat aplikasi dibuka atau ketika pengguna meminta refresh. Username yang sedang offline tetap dapat memakai metadata gift yang tersedia, tetapi event realtime hanya masuk saat LIVE.

### Bridge Host Coins Counter

LiveFlow Studio dapat membagikan status sesi dan total gift coin final kepada aplikasi Host Coins Counter pada komputer yang sama tanpa membuat koneksi TikTok kedua.


Host Counter harus dibuka dan host dipilih sebelum LIVE agar seluruh sesi tercatat. Koneksi yang pulih melanjutkan data sesi tanpa menghitung ulang total lama.

Bridge ini hanya untuk penggunaan lokal dan tidak boleh diekspos ke jaringan lain.

## Actions dan efek

### Event Saweria

- Satu stream key Saweria dipakai untuk menerima Donation Alert dan MediaShare.
- Stream key diambil dari nilai setelah `streamKey=` pada URL overlay Alert atau MediaShare milik streamer.
- Stream key disimpan dengan aman per akun dan tidak ikut saat export konfigurasi.
- Koneksi Saweria mulai otomatis setelah key disimpan dan pengguna login; gunakan **Remove saved key** lalu **Save settings** untuk menonaktifkannya.
- Event dapat memilih **Saweria Alert**, **Saweria MediaShare**, atau keduanya, kemudian difilter berdasarkan nominal bebas, minimum, tepat, atau rentang.
- Satu data Saweria hanya memilih satu rule Saweria pemenang agar Action tidak dieksekusi dua kali.
- Data Saweria dapat diteruskan ke Action **Minecraft Commands** memakai `{donator}` untuk nama donatur, `{amount}` untuk nominal, `{currency}` untuk kode mata uang, dan `{message}` untuk pesan, misalnya `say {donator} donasi {currency} {amount}: {message}`. Token TikTok `{username}`, `{nickname}`, dan `{comment}` tetap terpisah serta kosong pada event Saweria. Semua placeholder dapat dipakai di mana pun dalam template, termasuk nama command, argumen `execute`/`tellraw`, dan command plugin. Pesan kosong menghasilkan teks kosong; line break/control character tetap ditolak agar satu event tidak menambahkan baris command baru, dan panjang teks maksimum 256 karakter.
- Event Saweria MediaShare juga menyediakan `{mediatype}`, `{mediatitle}`, dan `{mediaurl}`. `{mediaurl}` memakai URL video dari payload Saweria; jika Saweria hanya mengirim `media.type=yt` dan `media.id`, LiveFlow membentuk URL YouTube kanonis setelah memvalidasi ID tersebut. Action yang memakai `{mediaurl}` akan gagal dengan pesan yang jelas dan tidak mengirim command Minecraft apabila URL tetap tidak tersedia. Ketiga placeholder kosong pada event yang tidak membawa media.
- Data yang diterima hanya diproses di memori dan dapat dilihat sementara melalui Audit Log.

### Logika Repeat with gift combos

Aplikasi menerapkan perilaku gift combo berikut:

- Jika **Repeat with gift combos tidak aktif**, Action dijalankan tepat satu kali saat gift pertama dalam suatu combo diterima. Pembaruan berikutnya untuk combo yang sama tidak menjalankan Action lagi. Pembatasan ini berakhir ketika TikTok mengirim laporan final/total combo; combo baru dari gifter yang sama dapat menjalankan Action lagi.
- Jika **Repeat with gift combos aktif**, Action dijalankan berdasarkan jumlah gift baru atau delta pada setiap pembaruan combo. Total combo kumulatif dari TikTok harus dikurangi total sebelumnya agar urutan `1 -> 2 -> 3` menghasilkan tiga eksekusi keseluruhan, bukan `1 + 2 + 3` eksekusi.
- Setelah satu combo diterima, seluruh delta berikutnya dari combo yang sama tetap dijalankan walaupun eksekusi pertama mengaktifkan cooldown Action. Cooldown tetap berlaku untuk combo baru dan Event lain.
- Input **Repeat delay** di atas tabel Actions mengatur pacing seluruh Action **Repeat with gift combos** pada preset aktif. Nilai awalnya `0,125 detik`, dapat diatur dari `0` sampai `60` detik, dan memakai satu target pacing bersama. Event biasa tidak ikut diperlambat.
- Action visual pada Overlay Screen yang sama dijalankan berurutan sesuai durasi playback. Jika antrean penuh, pengiriman menunggu kapasitas dan dibatalkan secara aman saat sesi LIVE berubah.
- Laporan final combo dengan delta `0` hanya menutup status combo dan tidak menghasilkan eksekusi tambahan.
- Gift non-combo yang langsung berstatus final tetap menghasilkan satu eksekusi.
- Identitas combo harus dibedakan menggunakan sesi LIVE, `GiftGroupID`, pengguna, dan gift. Username tidak boleh diblokir permanen; hanya combo aktif yang sama yang ditahan.
- Nilai diamond kumulatif untuk tampilan atau Goal tidak boleh digunakan sebagai jumlah pengulangan Action.

Contoh saat combo berkembang dari `x1` menjadi `x3`:

| Pengaturan | Total eksekusi Action |
|---|---:|
| Repeat tidak aktif | 1x |
| Repeat aktif | 3x |

Untuk Action visual, interval efektif antar-eksekusi adalah `durasi visual + Repeat delay`; combo `x3` dengan durasi visual 2 detik dan delay awal 0,125 detik selesai dalam sekitar 6,375 detik. Nilai `0` tetap menunggu durasi visual agar output tidak bertumpuk, tetapi tidak menambahkan jeda pacing.

Perilaku tersebut dilindungi oleh pengujian otomatis dan harus tetap diuji setiap kali logika gift atau connector TikTok diperbarui.

### Prioritas Event berbasis gift

Satu update gift hanya memilih satu Event berbasis gift sebagai pemenang:

1. Event **Sending a specific gift** yang cocok selalu mengalahkan Event **Sending a gift with min. coins value**.
2. Jika beberapa Event Specific Gift cocok, Event dengan angka `priority` paling kecil menang. Jika nilainya sama, Event yang dibuat lebih dahulu menang.
3. Event Minimum coin hanya menjadi fallback ketika tidak ada Specific Gift yang cocok.
4. Jika beberapa Event Minimum coin cocok, aturan priority yang sama digunakan dan hanya satu Event dijalankan.
5. Event pemenang tetap dapat menjalankan beberapa Actions melalui **Trigger all of these actions** atau satu Action acak melalui **Trigger one of these actions (random)**.

Contoh: Rosa bernilai 10 coin cocok dengan Specific Rosa dan Minimum 10 coin. Hanya Event Specific Rosa yang dijalankan.

Efek yang dikirim ke Overlay Screen:

- Show Animation
- Show Picture / GIF
- Play Video File
- Play YouTube Video
- Show Alert (User + Text)

Efek yang berjalan langsung di PC antara lain:

- Play Audio
- Send a Webhook Request (HTTP `GET`)
- Minecraft command
- Keystroke
- Goal update

Keystroke Action menampilkan tautan unduh AutoIt langsung pada editor. Instal AutoIt sebelum menguji atau menjalankan keystroke saat LIVE. Test Action dan simulasi gift menunggu 5 detik sehingga fokus dapat dipindahkan ke aplikasi target sebelum Action dijalankan.

Placeholder **Available event variables** ditampilkan langsung di bawah input **WebHook URL** maupun **Minecraft Commands**. Token TikTok menggunakan `{username}`, `{nickname}`, dan `{comment}`; token Saweria menggunakan `{donator}`, `{amount}`, `{currency}`, dan `{message}`; MediaShare menggunakan `{mediatype}`, `{mediatitle}`, dan `{mediaurl}`; gift menggunakan `{giftname}` dan `{giftcount}`. Pada Webhook URL, nilai variabel di-encode otomatis sesuai path/query URL.

Tombol **Test Action** memakai nilai preview tetap agar semua placeholder dapat diuji tanpa menunggu event LIVE: `simulated_user`, `Simulated User`, `Test comment`, `Test Donator`, `10000`, `IDR`, `Test donation message`, `Rose`, gift count `1`, media type `yt`, judul `Simulated MediaShare`, dan URL video contoh YouTube. Nilai preview ini hanya berlaku pada Test Action dan tidak menggantikan data event LIVE atau simulasi Event.

## Overlay Screen, Goal Overlay, dan Overlay Gallery

Gunakan tombol **Copy URL** pada aplikasi untuk mendapatkan alamat Browser Source. Overlay ID dibuat sekali untuk setiap akun dan tidak berubah saat TikTok username diganti, sehingga URL tersebut tetap permanen.

Overlay Gallery menyediakan empat widget session realtime:

- `gift-feed`: gift terbaru;
- `chat`: komentar terbaru;
- `top-gifter`: ranking coin dari gifter selama sesi LIVE aktif;
- `top-liker`: ranking likes per pengguna selama sesi LIVE aktif.

Sidebar Overlays menampilkan **Overlay Gallery** dan **Goal Overlays** beserta daftar item agar pengguna dapat langsung menuju widget atau Goal yang dibutuhkan.

Setiap widget memiliki tombol Save, Copy URL, Test, dan Customize untuk warna, background, accent, serta jumlah item maksimum. Pengaturan disimpan per akun; isi feed dan ranking hanya tersedia selama sesi LIVE aktif dan direset ketika sesi baru dimulai.

Reconnect pada sesi LIVE yang sama mempertahankan progress Goal dan widget, sedangkan sesi LIVE baru memulai state yang baru tanpa menghapus konfigurasi, target, atau tampilan.

Notifikasi keberhasilan dan kegagalan menggunakan satu pola toast yang sama seperti Actions & Events dan otomatis hilang setelah 3 detik. Pesan validasi yang melekat pada form tetap ditampilkan di dekat input terkait agar penyebabnya mudah ditemukan.

URL yang disalin bersifat permanen dan tidak membawa pengaturan tampilan atau credential.

Tambahkan URL sebagai Browser Source di OBS atau TikTok LIVE Studio. Gunakan `?demo=1` hanya untuk preview dan `?debug=1` hanya saat troubleshooting.

Media lokal tetap berada di komputer pengguna dan dikirim sementara saat perlu ditampilkan. Karena itu aplikasi harus tetap terbuka, login, dan terhubung ke internet selama media digunakan.


## Penyimpanan data

Pengaturan, media, dan credential integrasi disimpan di komputer pengguna. Aktivitas TikTok LIVE, isi widget sesi, dan hasil eksekusi terbaru hanya tersedia sementara selama aplikasi berjalan.

Folder data utama:

```text
%LOCALAPPDATA%\LiveFlowStudio\
```

Tutup aplikasi sebelum membuat backup folder tersebut. Jangan membagikan folder data, file export, backup, atau credential kepada pihak yang tidak berhak.

## Menjalankan source untuk development

Kebutuhan developer:

- Go sesuai versi pada `go.mod`
- Node.js dan npm
- Windows dengan WebView2
- NSIS hanya diperlukan untuk membuat installer

Clone repository privat, lalu dari root project jalankan:

```powershell
cd "C:\path\to\LiveFlowStudio"
go mod download
cd frontend
npm ci
cd ..
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 dev
```

Frontend browser-only dapat dijalankan terpisah untuk pekerjaan visual:

```powershell
cd frontend
npm run dev
```

Fitur yang memerlukan Go, SQLite, file dialog, koneksi lokal, atau TikTok hanya bekerja penuh di Wails desktop app.

## Verifikasi dan build

Jalankan seluruh pengujian:

```powershell
go test ./...
go vet ./...
.\scripts\check-dead-code.ps1

cd frontend
npm ci
npm run check:unused
npm run build
cd ..

cd cloud-overlay
npm ci
npm test
npm run build
cd ..
```

Build seluruh aplikasi Windows dari root repository:

```powershell
.\build-portable.bat --no-pause
.\build-admin.bat --no-pause
.\build-installer.bat --no-pause
```

Output utama:

```text
build\bin\LiveFlowStudio-<version>-windows-x64.exe
admin-app\build\bin\LiveFlowAdmin.exe
release\LiveFlowStudio-<version>\LiveFlowStudio-Setup-<version>-x64.exe
release\LiveFlowStudio-<version>-windows-x64.zip
```

Build portable Windows x64:

```powershell
.\scripts\build-common.ps1 -Target Portable
```

Script build mem-pin Wails CLI `v2.13.0` agar generator binding dan dependency Go selalu memakai versi yang sama.

Output:

```text
build\bin\LiveFlowStudio-<version>-windows-x64.exe
```

Nama `amd64` pada Go berarti Windows x64 untuk prosesor Intel maupun AMD, bukan khusus komputer AMD.

## Membuat installer komersial

Install NSIS satu kali:

```powershell
winget install NSIS.NSIS --silent
```

Pastikan `info.productVersion` di `wails.json` sesuai versi rilis, lalu jalankan:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1
```

Script release akan:

- menjalankan Go test dan frontend production build;
- memverifikasi versi Wails dan frontend tetap sinkron sebelum portable atau installer dibangun;
- memindai source production untuk pola secret umum;
- membangun portable binary dan NSIS per-user installer;
- memverifikasi binary Windows x64;
- menandatangani EXE aplikasi dan installer dengan Authenticode jika sertifikat dikonfigurasi;
- membuat release manifest schema v1 yang mengikat nama, ukuran, dan SHA-256 installer serta ZIP portable, lalu menandatanganinya dengan Ed25519;
- membuat paket ZIP siap dikirim.

Secara default script dapat menghasilkan installer tanpa Authenticode dan manifest mencatat
`authenticodeSigned: false`. Windows dapat menampilkan `Unknown Publisher` atau peringatan
SmartScreen ketika installer dijalankan. Jika sertifikat code-signing tersedia,
import sertifikat beserta private key ke `Cert:\CurrentUser\My`, lalu isi
`LIVEFLOW_SIGNING_CERT_THUMBPRINT` dengan thumbprint sertifikat tersebut. Script
tidak menerima password PFX melalui command line. `LIVEFLOW_SIGNING_TIMESTAMP_URL`
bersifat opsional. Sertifikat dan private key tidak boleh dimasukkan ke repository.

Signature manifest Ed25519 berbeda dari Authenticode dan wajib untuk setiap release,
termasuk ketika installer belum memiliki sertifikat komersial. Bootstrap key lokal hanya
perlu dilakukan satu kali pada Windows owner:

```powershell
go run .\cmd\update-signing-key init
go run .\cmd\update-signing-key status
```

`init` membuat seed Ed25519 di Windows Credential Manager dengan target
`LiveFlowStudio/UpdateSigningKey/v1` dan menolak menimpa credential yang sudah ada.
Private key tidak pernah dicetak; `status` hanya menampilkan public key dan `keyId` yang
harus direview sebelum dimasukkan ke keyring produksi. Build lokal membaca credential
tersebut. CI membaca `LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY`, berupa base64 seed 32-byte
atau private key 64-byte, dan gagal tertutup jika secret tidak tersedia. Script segera
menghapus secret tersebut dari environment build dan hanya memberikannya kembali kepada
proses signer khusus, bukan kepada test, npm lifecycle, Wails, atau NSIS.
Setelah owner memberi persetujuan eksplisit untuk mengubah repository secret, key lokal
dapat dikirim langsung melalui stdin GitHub CLI tanpa dicetak atau disimpan di file:

```powershell
go run .\cmd\update-signing-key configure-ci
```

Perintah tersebut dikunci ke repository source `zufarrizal/LiveFlowStudio` dan secret
`LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY`; jangan jalankan saat hanya melakukan review lokal.

Build menjalankan `sign` dan `verify` secara otomatis. Untuk pemeriksaan owner tanpa
publikasi, kontrak command-nya adalah:

```powershell
go run .\cmd\update-signing-key sign --manifest <manifest-path> --output <signature-path>
go run .\cmd\update-signing-key sign --manifest <manifest-path> --output <signature-path> --append
go run .\cmd\update-signing-key verify --manifest <manifest-path> --signature <signature-path>
```

`sign` memprioritaskan environment secret dan hanya memakai credential lokal jika env
kosong. `verify` tidak membaca private key; verifikasi selalu memakai public keyring
produksi yang tertanam di source.

`--append` hanya untuk jendela rotasi: envelope yang sudah ada harus lebih dahulu
lulus verifikasi oleh keyring produksi, lalu signer menambahkan signature key baru secara
atomik. Dengan demikian klien lama dan baru dapat memverifikasi release transisi yang sama.

Backup key merupakan prosedur owner, bukan fitur aplikasi. Simpan seed CI hanya di
encrypted password manager atau secret manager saat key ceremony; jangan menyalinnya
ke file proyek, shell history, log, issue, atau chat. Key yang dibuat lokal oleh `init`
bergantung pada perlindungan Windows Credential Manager/DPAPI dan backup sistem Windows
yang terenkripsi; tool sengaja tidak menyediakan export private key. Kehilangan seluruh
salinan private key berarti harus melakukan rotasi, bukan mereset password pelanggan.

Untuk rotasi, buat key baru pada mesin/profile owner terisolasi, catat public key dan
`keyId`, tambahkan public key baru ke keyring produksi sambil mempertahankan key lama,
rilis versi transisi yang mengenali keduanya, lalu pindahkan signer dan secret CI ke key
baru. Hapus key lama dari keyring hanya setelah seluruh versi yang masih didukung telah
menerima key baru. Rotasi kunci update tidak mengubah password login, sesi pengguna, atau credential integrasi pelanggan.

> **Bootstrap wajib:** versi 1.2.1 lama belum memiliki verifier Ed25519. Release pertama
> yang memasang verifier harus memakai Authenticode yang valid, atau didistribusikan
> sebagai reinstall manual melalui kanal owner yang autentik dengan checksum terverifikasi.
> Jangan mengandalkan updater 1.2.1 untuk mengautentikasi transisi pertama. Setelah binary
> hardened terpasang, release berikutnya wajib melalui rantai Ed25519 ini.
> Publish stable 1.3.0 tanpa Authenticode memakai pengecualian owner satu kali
> `publish-github-release.ps1 -AllowUnsignedBootstrapLatest`. Pengecualian ini tidak berlaku
> untuk versi lain dan tidak mengubah rekomendasi instalasi manual bagi pengguna 1.2.1.

Output versi `1.5.1`:

```text
release\LiveFlowStudio-1.5.1\LiveFlowStudio-Setup-1.5.1-x64.exe
release\LiveFlowStudio-1.5.1\release-manifest.json
release\LiveFlowStudio-1.5.1\release-manifest-signatures.json
release\LiveFlowStudio-1.5.1-windows-x64.zip
```

Baca [RELEASE_CHECKLIST.md](RELEASE_CHECKLIST.md) sebelum mengirim aplikasi kepada pembeli. Verifikasi signature manifest, checksum, ukuran installer, dan status `authenticodeSigned` sebelum distribusi.

## Troubleshooting

### Aplikasi tidak dapat dibuka

- Pastikan Windows 10/11 64-bit dan WebView2 Runtime tersedia.
- Jalankan hanya satu instance LiveFlow Studio.
- Coba portable build terbaru untuk membedakan masalah installer dan aplikasi.

### Login atau username ditolak

- Pastikan email akun sudah terdaftar dan aksesnya masih aktif.
- Pastikan TikTok username belum digunakan akun lain dan ditulis tanpa tambahan `@`.
- Jika pesan menyatakan login digantikan sesi yang lebih baru, tutup sesi lama atau login kembali untuk menjadikan perangkat ini sesi aktif.

### Watcher TikTok LIVE tidak tersambung

- Pastikan akun benar-benar sedang LIVE dan dapat dibuka publik.
- Pastikan username Setup sama dengan username aktif pada **Account access**.
- Periksa koneksi internet dan firewall.
- Periksa status **Backoff**; aplikasi akan mencoba lagi otomatis setelah jeda perlindungan selesai.
- Klik **Check LIVE now** untuk meminta pemeriksaan langsung.
- TikTok dapat mengubah koneksi layanannya dan aplikasi mungkin memerlukan pembaruan.

### Gift atau ikon tidak muncul

- Klik refresh gift setelah username tersimpan.
- Tunggu proses cache icon selesai.
- Pastikan folder `%LOCALAPPDATA%\LiveFlowStudio\media\gifts` dapat ditulis.

### Overlay kosong

- Pastikan aplikasi sedang terbuka dan login.
- Pastikan Browser Source menggunakan username dan nomor screen yang benar.
- Pastikan Action memakai salah satu efek visual yang didukung overlay.
- Gunakan `?demo=1` untuk memeriksa renderer dan `?debug=1` untuk diagnosis sementara.

### Picture/GIF atau video tidak tampil

- Jangan memindahkan file lokal setelah Action disimpan.
- Pastikan aplikasi tetap berjalan dan terhubung ke internet.
- Periksa bahwa file masih berada di folder media lokal.

### Audio Action tidak dapat diputar

- Format native yang didukung adalah MP3, WAV PCM, dan Ogg Vorbis. Ogg Opus serta WAV terkompresi/float belum didukung.
- M4A memakai komponen media bawaan Windows. Pada edisi Windows N/KN, pasang [Media Feature Pack](https://support.microsoft.com/windows/media-feature-pack-for-windows-10-11-n-february-2023-2aaf89b8-f9d3-4322-98d0-612c9bea9c01) melalui **Optional Features** jika komponen tersebut belum tersedia.
- Periksa Live Execution Log jika file rusak, codec tidak didukung, perangkat audio tidak tersedia, atau playback gagal dimulai.

### Minecraft gagal connect

- Periksa address, port, password/key, dan plugin/server yang digunakan.
- Pastikan layanan target sedang berjalan di komputer/jaringan yang sama.
- Klik **Test Connection**, kemudian **Save settings** setelah berhasil.

## Keamanan dan privasi

- Event TikTok dan hasil eksekusi terbaru tidak disimpan sebagai riwayat permanen.
- Media pengguna tetap berada di komputer dan hanya digunakan ketika diperlukan.
- Credential sensitif disimpan menggunakan perlindungan Windows.
- Gangguan jaringan sementara tidak membatalkan sesi yang sebelumnya sudah terverifikasi.
- URL Browser Source tidak membawa credential rahasia.

Lihat [SECURITY.md](SECURITY.md), [SYARAT_DAN_KETENTUAN.md](SYARAT_DAN_KETENTUAN.md), dan [build/windows/installer/resources/PRIVACY.txt](build/windows/installer/resources/PRIVACY.txt) untuk kebijakan lebih lanjut.

## Batasan

- Integrasi TikTok menggunakan endpoint yang tidak dijamin stabil oleh TikTok dan dapat membutuhkan penyesuaian di masa depan.
- Fitur online bergantung pada koneksi internet dan ketersediaan layanan pihak ketiga.
- Batas atau perubahan kebijakan layanan pihak ketiga dapat memengaruhi fitur terkait.
- Media lokal hanya dapat ditampilkan ketika aplikasi aktif dan terhubung.
- Build resmi saat ini ditargetkan untuk Windows x64.

## Dukungan

Untuk aktivasi akun, masalah installer, atau bantuan penggunaan, hubungi kanal resmi Zufar Rizal.

Developer/owner contact: `zufarrizal24@gmail.com` · [GitHub](https://github.com/zufarrizal) · [Instagram](https://www.instagram.com/zufarrizal) · [Threads](https://www.threads.com/@zufarrizal) · [Website](https://zufarrizal.github.io/zufarrizal/)

---

Copyright © 2026 Zufar Rizal. All rights reserved.
