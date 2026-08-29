# LiveFlow Studio

![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-1674CE?logo=windows11&logoColor=white)
![Go](https://img.shields.io/badge/Go-Desktop%20Backend-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v2-CB3837)
![React](https://img.shields.io/badge/React-TypeScript-149ECA?logo=react&logoColor=white)
![Repository](https://img.shields.io/badge/Repository-Private-24292F?logo=github)
![Version](https://img.shields.io/badge/Source-1.4.2-38C8ED)

LiveFlow Studio adalah aplikasi desktop Windows untuk mengubah interaksi TikTok LIVE menjadi Action otomatis. Gift, follow, share, subscribe, komentar, dan event lain dapat menjalankan media overlay, audio lokal, perintah Minecraft, keystroke, dan Goal update.

Konfigurasi automasi disimpan secara lokal di SQLite. Event TikTok hanya diterima dan diproses; maksimal 15 event terbaru ditampilkan sementara di Audit Log lalu dibuang tanpa disimpan sebagai riwayat persisten.

> Repository ini bersifat privat dan proprietary. Jangan membagikan source code, aplikasi Admin, credential, atau database pelanggan.

Versi source dan stable Latest terbaru adalah **LiveFlow Studio 1.4.2**. Paket belum memiliki Authenticode sehingga Windows dapat menampilkan `Unknown Publisher`, tetapi manifest dan checksum release tetap diverifikasi melalui Ed25519 oleh updater versi 1.3.0 dan sesudahnya.

## Ringkasan fitur

- Login invite-only menggunakan Supabase Auth dengan sesi aman di Windows Credential Manager.
- Dashboard Start untuk melihat kesiapan backend, Actions, Events, Overlay Screens, dan aktivitas LIVE terbaru.
- Shop read-only untuk melihat katalog Zal Digital, menghubungi Store Support, dan meneruskan pembelian ke bot Telegram; aplikasi tidak memproses pembayaran atau pengiriman produk.
- Setiap email memiliki satu username aktif yang dapat diganti sendiri dari LiveFlow Studio serta satu binding device yang hanya dapat di-reset oleh Admin. Device yang sama boleh berpindah IP/jaringan tanpa reset; IP Cloudflare terbaru hanya dicatat ulang setelah device terverifikasi.
- Koneksi TikTok LIVE langsung melalui snapshot TikPirate `live-go` yang sudah dipin.
- Auto-connect opsional memakai pemeriksaan status ringan dengan interval adaptif; polling berhenti sepenuhnya selama koneksi LIVE aktif dan dimulai kembali setelah LIVE berakhir.
- Gift catalog beserta ikon, nama, dan diamond value; daftar diurutkan dari nilai terkecil.
- Saweria Donation Alert dan MediaShare realtime menggunakan satu stream key, satu koneksi ringan, serta reconnect otomatis yang tidak bergantung pada koneksi TikTok LIVE.
- Actions & Events tersimpan di SQLite dan langsung digunakan oleh rule engine Go.
- Setiap Action dapat berisi satu effect saja. Effect aktif divalidasi dan dijalankan secara mandiri; effect lain yang dinonaktifkan sementara tidak menghalangi penyimpanan atau eksekusinya.
- Maksimal 10 preset Actions, Events, dan Goal Overlay untuk setiap akun Supabase.
- Event List Box membuat gambar referensi PNG 1920 × 1080 dari Event pada preset aktif, sepenuhnya lokal tanpa cloud upload.
- Setup, Goals, Screens, Overlay Gallery, preset, dan credential integrasi dipisahkan berdasarkan Supabase `user_id`.
- Event Simulator menggunakan jalur backend yang sama dengan event TikTok asli.
- Test Action dan simulasi gift memiliki jeda 5 detik dengan countdown agar pengguna sempat memindahkan fokus ke aplikasi target. Test Action mendukung batch 1-100 pengulangan, sedangkan Gift Simulator membentuk satu combo 1-100 gift dengan interval input acak 0,2-1,0 detik.
- Audit Log realtime menampilkan 15 event TikTok terbaru hanya di memori, tanpa menyimpannya ke database atau file.
- Live Execution Log menampilkan status 15 Action job terbaru beserta hasil setiap efeknya (`Queued`, `Running`, `Success`, `Failed`, atau `Cancelled`). Backend menyimpan maksimal 100 hasil terminal terbaru beserta seluruh Action yang masih aktif hanya di memori, lalu UI melakukan snapshot/resync saat login dan ketika jendela kembali aktif.
- Action tanpa target bersama dapat dimulai bersamaan. Action visual pada Overlay Screen yang sama mengikuti durasi playback secara berurutan, sedangkan Action yang mengandung keystroke memakai satu antrean global sampai seluruh Action selesai.
- Error eksekusi dibedakan menjadi configuration, temporary, permanent, atau cancelled. Hanya pengiriman overlay Cloudflare yang di-retry otomatis secara terbatas karena job ID-nya dideduplikasi oleh layar.
- Repeat gift combo aktif secara default pada Action baru. Satu checkbox **Add 0.5 delay** di atas tabel Actions mengatur pacing seluruh Repeat Gift Combo pada preset aktif dan default-nya tidak aktif. Cooldown global/per-user, random Action, dan multiple Actions tetap didukung.
- Follow hanya memicu Action satu kali untuk setiap viewer dalam satu sesi LIVE; unfollow lalu follow kembali pada `roomId` yang sama tidak menghasilkan eksekusi tambahan.
- Delapan Overlay Screen, Goal Overlay, serta Overlay Gallery realtime melalui URL HTTPS Cloudflare Workers.
- Picture/GIF dan video tetap lokal, kemudian direlay sementara ke cloud overlay saat dibutuhkan.
- Audio dapat menjadi satu-satunya effect dalam Action, tersimpan dan diputar oleh player Windows di backend aplikasi desktop, serta tetap berjalan ketika jendela diminimize tanpa memerlukan Overlay Screen atau effect visual.
- Integrasi lokal yang aktif pada rilis awal: Minecraft command dan keystroke.
- Goal realtime untuk likes, followers, subscribers, shares, diamonds, gifts, dan nilai custom.
- MyInstants Sound Library dengan preview, pencarian, dan penyimpanan audio lokal.
- Tombol **Refresh gifts** pada header untuk memperbarui katalog TikTok yang dipakai bersama oleh Event Editor dan Event Simulator; refresh juga berjalan otomatis setelah import konfigurasi berhasil.
- Import/export konfigurasi JSON portabel lintas akun untuk Setup, preset aktif, Action, Event, Screen, Goal, Overlay Gallery, dan Event List Box tanpa membawa identitas, credential, progress sesi, atau file audio akun asal; audio MyInstants yang belum tersedia dipulihkan otomatis saat import.
- Aplikasi Admin terpisah untuk registrasi, edit akun, reset password, dan pengelolaan akses.
- Pemeriksaan update otomatis melalui repository GitHub Release publik khusus binary. Metadata release diverifikasi dengan signature Ed25519, installer diverifikasi dengan SHA-256, dan pemasangan tetap memerlukan persetujuan pengguna.
- Pemeriksaan, download, dan pemasangan update tersedia langsung dari layar login; akun Supabase tidak diperlukan untuk memperbarui aplikasi.

## Update aplikasi

Source code tetap berada di repository privat. Pembeli menerima installer dari kanal publik binary-only di [LiveFlowStudio-Releases](https://github.com/zufarrizal/LiveFlowStudio-Releases/releases).

Rilis saat ini:

- **Versi stable:** 1.4.2
- **Halaman versi 1.4.2:** [v1.4.2](https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/tag/v1.4.2)
- **Catatan versi:** [LiveFlow Studio 1.4.2](docs/RELEASE_NOTES_1_4_2.md)
- **Stable Latest:** [LiveFlow Studio 1.4.2](https://github.com/zufarrizal/LiveFlowStudio-Releases/releases/latest)
- **Platform:** Windows 10/11 x64
- **Verifikasi rilis 1.4.2:** `release-manifest.json`, `release-manifest-signatures.json`, dan `SHA256SUMS.txt` wajib tersedia bersama
- **Rilis 1.2.1 lama:** manifest belum memiliki signature Ed25519; upgrade bootstrap ke 1.3.0 wajib mengikuti catatan manual di bawah
- **Catatan:** installer saat ini belum memakai sertifikat code-signing komersial sehingga Windows dapat menampilkan `Unknown Publisher`

Sejak startup, termasuk saat masih berada di layar login, aplikasi memeriksa release stabil terbaru dan mengulang pemeriksaan setiap enam jam. Jika versi baru tersedia, pengguna dapat mengunduhnya dari modal aplikasi tanpa akun Supabase. Backend hanya menerima URL aset dari repository release resmi, memverifikasi exact-byte manifest dengan keyring Ed25519 produksi, menolak urutan versi yang rollback, menyimpan installer di cache lokal, memverifikasi checksum manifest, lalu meminta persetujuan sebelum membuka installer.

Pada startup pertama setelah versi baru dipasang, aplikasi menghapus seluruh installer lama di cache update dan mencatat versi yang sudah dibersihkan. Versi aplikasi yang sama tidak memeriksa folder itu lagi. Cleanup baru dijalankan kembali setelah versi aplikasi berikutnya terpasang; jika penghapusan gagal, aplikasi tidak menulis marker dan akan mencoba lagi pada startup berikutnya.

Untuk menerbitkan versi baru:

1. Naikkan `info.productVersion` di `wails.json` dan versi frontend. Script build akan berhenti jika kedua versi tidak sama.
2. Tambahkan release notes di `docs/RELEASE_NOTES_<versi>.md` dengan titik diganti underscore.
3. Perbarui `docs/PUBLIC_RELEASE_README.md` dengan versi dan ringkasan terbaru.
4. Pastikan update signing key produksi tersedia melalui Windows Credential Manager atau environment variable yang aman, lalu jalankan `build-installer.bat`.
5. Jalankan `powershell -ExecutionPolicy Bypass -File .\scripts\publish-github-release.ps1`. Untuk versi unsigned yang telah disetujui owner dan tercantum eksplisit pada publisher, tambahkan `-AllowUnsignedStableLatest`; publisher menolak versi unsigned lain. Script juga menyinkronkan README ke repository release publik.

Release yang sudah dipublikasikan tidak boleh ditimpa. Gunakan nomor versi baru agar checksum dan update pelanggan tetap deterministik.

## Upcoming Features

Fitur berikut masih disembunyikan pada rilis produksi awal. Struktur frontend, model data, atau fondasi backend-nya dapat tetap berada di repository, tetapi fitur belum ditampilkan kepada pengguna sampai jalur prosesnya selesai dan sudah diuji menyeluruh.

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
- Trigger WebHook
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

## Cara kerja

```mermaid
flowchart LR
    TikTok["TikTok LIVE"] --> Connector["Go TikTok connector"]
    Connector --> Engine["In-memory rule engine"]
    Engine --> Queue["Bounded Action dispatcher"]
    SQLite[("SQLite lokal")] --> Engine
    Queue --> Local["Audio dan integrasi PC"]
    Queue --> Publisher["Authenticated cloud publisher"]
    Publisher --> Worker["Cloudflare Worker + Durable Object"]
    Worker --> Overlay["OBS / TikTok LIVE Studio overlay"]
    Supabase["Supabase Auth + account mapping"] --> Publisher
```

1. Pengguna login memakai akun yang dibuat oleh Admin.
2. Login pertama mengikat email ke satu identitas perangkat dan satu IP publik; aplikasi kemudian mengambil TikTok username aktif milik akun tersebut.
3. Connector menerima event LIVE dan menormalkannya di memori.
4. Rule engine mencocokkan event dengan Event aktif pada preset terpilih.
5. Action masuk ke antrean memori terbatas. Target independen dapat dimulai bersamaan, sedangkan visual pada Overlay Screen yang sama mengikuti durasi playback secara berurutan dan Action keystroke memakai satu antrean global sampai seluruh Action selesai.
6. Efek di dalam satu Action juga dijalankan secara paralel. Audio lokal, Minecraft, Goal, dan pengiriman visual dapat mulai bersamaan; gangguan sementara pada pengiriman overlay dicoba ulang maksimal tiga kali, sedangkan efek lokal tidak diulang otomatis untuk mencegah efek ganda. Antrean sesi lama dibatalkan ketika room LIVE berganti atau berakhir.
7. Status job dan hasil masing-masing efek tersedia sementara di Live Execution Log. Kegagalan satu efek tidak menghentikan efek lain dalam Action yang sama; seluruh execution history dibuang tanpa penyimpanan persisten.

Jaminan pipeline yang diperiksa oleh automated test:

- event LIVE hanya diterima jika `roomId` sama dengan sesi aktif;
- event historis hanya boleh membangun snapshot widget dan tidak menjalankan Action atau mengubah Goal;
- Event Simulator melewati rule engine, dispatcher, dan executor efek yang sama dengan event LIVE;
- Action dengan target independen dapat berjalan serentak; visual pada Overlay Screen yang sama dan Action keystroke tetap berurutan pada targetnya masing-masing;
- pergantian room membatalkan job lama yang masih aktif atau menunggu;
- Raw Audit Log dan Live Execution Log tidak memiliki tabel penyimpanan di SQLite.

## Persyaratan pengguna

- Windows 10 atau Windows 11 64-bit (x64).
- Microsoft Edge WebView2 Runtime; installer dapat memasangnya jika belum tersedia.
- Koneksi internet untuk login, TikTok LIVE, gift catalog, Shop, cloud overlay, dan Sound Library.
- Akun LiveFlow yang sudah dibuat dan diaktifkan oleh Admin.
- Satu perangkat dan satu IP publik tetap untuk setiap email; perpindahan perangkat, jaringan, atau penggunaan VPN memerlukan reset binding oleh Admin.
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

Masukkan email dan password yang diberikan Admin. Login pertama mengikat email tersebut ke identitas instalasi LiveFlow Studio dan mencatat hash IP publik saat ini. Identitas instalasi yang sama tetap dapat login setelah berpindah Wi-Fi, ISP, IP publik, atau VPN; hash IP terbarunya diperbarui setelah device terverifikasi. Login dari identitas instalasi lain ditolak sampai Admin menjalankan **Reset device binding**. Reset mencabut token instalasi lama sebelum binding dikosongkan, sehingga aplikasi lama tidak dapat merebut binding kembali. Jika masa aktif trial telah habis, login ditolak dan modal kedaluwarsa menampilkan waktu berakhirnya akses.

Sesi login dipulihkan otomatis saat aplikasi dibuka kembali. Gunakan tombol **Logout** pada header untuk keluar.

### 3. Periksa Setup

Pada halaman **Setup**:

- pastikan Your TikTok Name sesuai akun;
- gunakan **Account access -> Change username** untuk mengganti username tanpa mengganti email atau device;
- periksa status watcher TikTok LIVE; watcher mulai otomatis setelah login;
- masukkan Saweria stream key jika Donation Alert atau MediaShare akan dipakai;
- konfigurasi Minecraft jika dibutuhkan;
- klik **Test Connection** untuk memeriksa koneksi;
- klik **Save settings** untuk menyimpan konfigurasi non-rahasia ke SQLite dan credential integrasi ke Windows Credential Manager.

Semua pengaturan Setup memakai penyimpanan eksplisit. Credential yang sudah tersimpan tidak pernah dikirim kembali ke WebView: kolom password/key tetap kosong dan hanya menampilkan status tersimpan. Biarkan kolom kosong untuk mempertahankan nilai lama, masukkan nilai baru untuk menggantinya, atau gunakan **Remove saved credential/key** lalu **Save settings** untuk menghapusnya.

Data lokal mengikuti akun Supabase yang sedang login. Pergantian TikTok username dari LiveFlow Studio tidak membuat konfigurasi baru karena kepemilikan menggunakan `user_id` yang stabil. URL overlay berbasis username ikut berubah dan watcher LIVE otomatis berpindah ke username baru. Jika akun Supabase lain login pada Windows profile yang sama, akun tersebut mendapatkan Setup, Goal, Screen, Actions, Events, dan credential integrasinya sendiri.

### 4. Lihat produk di Shop

Halaman **Shop** mengambil katalog aktif dari `https://teleflow.liveflowstudio.workers.dev/api/store/catalog`. Pilih produk untuk melihat detail, harga, dan status stok. Klik **Buy on Telegram** untuk membuka bot checkout pada produk yang dipilih. Tombol **Store Support** di header Shop dan modal detail membuka bot yang sama tanpa memilih produk, sehingga pengguna dapat meminta bantuan sebelum melakukan pembelian.

Shop hanya menampilkan katalog. LiveFlow Studio tidak menerima pembayaran, menyimpan data transaksi, atau mengirim file produk. Pemesanan, pembayaran, dan pengiriman tetap ditangani sepenuhnya oleh bot Telegram Zal Digital. Jika katalog tidak dapat dimuat, gunakan tombol **Retry** atau **Refresh products**; cache katalog terakhir yang valid dapat dipakai saat refresh sementara gagal.

### 5. Buat preset, Action, dan Event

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

Ikon Animation, Picture/GIF, Sound, Video, dan YouTube pada tabel Action adalah toggle untuk efek yang sudah dikonfigurasi. Efek yang dinonaktifkan tetap menyimpan file serta pengaturannya dan dapat diaktifkan kembali tanpa membuka modal Edit. Efek baru tetap harus ditambahkan melalui modal Edit, dan minimal satu efek harus aktif; gunakan checkbox Action jika seluruh Action ingin dihentikan. Setiap perubahan inline disimpan ke SQLite per baris, dengan indikator loading dan rollback otomatis jika penyimpanan gagal.

Pengaturan Event List Box juga mengikuti preset aktif. Tombol **Save settings** menyimpan daftar Event yang disembunyikan, jumlah kolom, pilihan background, serta opsi **Hide boxes** dan **Hide text** ke SQLite. **Hide boxes** menghapus background dan border pada visual serta caption tanpa menghilangkan isinya; **Hide text** menghilangkan caption Action dan memusatkan visual pada barisnya. Gambar yang diunduh berukuran 1920 × 1080, memuat empat baris per halaman, dan tidak dikirim ke Cloudflare, Supabase Storage, atau layanan lain.

File konfigurasi dapat dipindahkan ke akun lain melalui **Export Settings** dan **Import Settings from file**. Format arsip v4 mencatat versi aplikasi dan mencakup Setup, preset aktif, Action, Event, Screen, konfigurasi serta nilai awal Goal, Goal Settings, Overlay Gallery, dan Event List Box. Progress Goal sesi, isi feed/ranking realtime, TikTok username, URL overlay akun, password integrasi, sesi login, dan file audio tidak ikut diekspor. File lama yang masih memiliki field `timers` tetap dapat diimpor; data Timer lama diabaikan dan Action khusus Timer dibersihkan karena fitur tersebut telah dihentikan.

Saat file dipilih, modal preflight memvalidasi seluruh arsip dan menampilkan jumlah Action, Event, audio yang perlu diunduh, audio lokal yang dapat digunakan kembali, serta media Picture/GIF/Video yang hilang. Tahap ini belum mengubah database dan belum mengunduh audio. SHA-256 file dicatat agar file yang berubah setelah preflight ditolak.

Setelah pengguna mengonfirmasi, identitas akun tujuan tetap dipertahankan dan ID Action serta Event dibuat ulang beserta seluruh referensinya agar tidak bentrok dengan akun lain pada database lokal yang sama. Aplikasi membuat backup JSON otomatis di folder data `backups\automatic`, mematikan Actions global, serta membatalkan job Action aktif dan menunggu. Actions tetap nonaktif setelah import sampai pengguna meninjaunya dan mengaktifkannya kembali.

Audio Action yang masih tersedia di folder lokal digunakan kembali; audio yang hilang diunduh otomatis dari `audioSourceURL` MyInstants sebelum konfigurasi diterapkan. URL di luar domain dan jalur media resmi MyInstants ditolak, SHA-256 audio diverifikasi jika tersedia dari export, setiap file dibatasi 12 MB, maksimal 100 audio unik dan 256 MB total per import, serta audio yang sama hanya diunduh sekali. Import dapat dibatalkan selama pemulihan audio; kegagalan validasi, download, checksum, atau pembatalan sebelum commit mempertahankan konfigurasi lama dan melakukan rollback file staged. Import JSON dibatasi maksimal 16 MB.

File Picture/GIF dan Video tidak disertakan ke JSON. Jalur file dari komputer asal selalu dibuang; Action terkait otomatis dinonaktifkan jika aset content-addressed yang sama tidak tersedia pada komputer tujuan. Action Minecraft dan keystroke hasil import juga otomatis dinonaktifkan. Jika database sudah berhasil di-commit tetapi komponen runtime gagal dimuat ulang, modal melaporkannya sebagai peringatan bahwa konfigurasi telah tersimpan, bukan sebagai kegagalan import. Export baru memakai `formatVersion: 4` agar pengaturan delay global dan style Event List Box tersimpan dengan kontrak versi yang jelas. File lama dengan `formatVersion: 1`, `formatVersion: 2`, dan `formatVersion: 3` tetap dapat diimpor; opsi Event List Box yang belum tersedia pada format lama memakai default box dan teks tetap terlihat. Audio yang tidak memiliki file lokal maupun URL sumber MyInstants tidak dapat dipulihkan, sedangkan bagian Goal, Overlay Gallery, dan Event List Box milik akun tujuan dipertahankan ketika belum tersedia dalam format lama.

### 6. Watcher TikTok LIVE otomatis

Setelah login berhasil, aplikasi langsung mengawasi username aktif akun. Tombol Connect tidak diperlukan. Status header menampilkan **Watching**, **Checking**, **Backoff**, atau **Connected**.

Watcher memakai satu pemeriksaan HTTP JSON ringan sekitar setiap 10 detik dengan jitter kecil. Respons harus membawa `roomId` yang valid sekaligus status LIVE aktif; `roomId` sesi lama yang masih tersedia saat akun offline tidak dianggap LIVE. Pemeriksaan tidak saling tumpang tindih, bukan watcher halaman browser, dan tidak memuat ulang halaman LIVE penuh. Saat LIVE ditemukan, pemeriksaan berhenti dan event berikutnya diterima melalui WebSocket.

Ketika LIVE berakhir, watcher mulai kembali setelah 15 detik. Error jaringan biasa memperlambat pemeriksaan menjadi 30 detik, 1 menit, 2 menit, lalu 5 menit. Respons TikTok HTTP 403 atau 429 mengaktifkan circuit breaker 5, 15, lalu 30 menit, atau lebih lama jika TikTok mengirim header `Retry-After`. Sebelum koneksi otomatis dibuat, mapping akun selalu diverifikasi ulang ke Supabase.

Tombol **Check LIVE now** memulai ulang watcher dan menjalankan pemeriksaan langsung. Saat listener sudah tersambung, tombol berubah menjadi **Reconnect LIVE listener**. Tombol ini berguna untuk pemulihan manual, bukan syarat agar deteksi otomatis berjalan.

Gift catalog dimuat saat aplikasi dibuka atau ketika pengguna meminta refresh. Username yang sedang offline tetap dapat memakai metadata gift yang berhasil ditemukan oleh connector, tetapi event realtime hanya masuk saat LIVE.

### Bridge Host Coins Counter

LiveFlow Studio menyediakan bridge accounting lokal pada `127.0.0.1:18081` untuk aplikasi Host Coins Counter and Duration. Bridge ini memakai watcher dan `NormalizedEvent` yang sama; tidak ada koneksi TikTok kedua.

Bridge hanya mengirim lifecycle room, TikTok username pemilik LIVE, timestamp, provider event ID, dan total coin gift final. Historical event, simulasi, update combo sementara, identitas gifter, komentar, serta raw payload tidak diteruskan. Endpoint snapshot dan WebSocket hanya bind ke loopback dan meminta bearer token acak yang disimpan sebagai `LiveFlowStudio/HostCounterIntegration` di Windows Credential Manager.

Host Counter harus dibuka dan host dipilih sebelum LIVE agar seluruh sesi tercatat. Reconnect dalam proses LiveFlow yang sama memakai sequence/replay; restart LiveFlow membuat source segment baru agar total lama di SQLite Host Counter tidak dihapus atau dihitung ulang.

Endpoint bridge bukan API publik dan tidak boleh diekspos melalui firewall, reverse proxy, atau jaringan lokal.

## Actions dan efek

### Event Saweria

- Satu stream key Saweria dipakai untuk menerima Donation Alert dan MediaShare.
- Stream key diambil dari nilai setelah `streamKey=` pada URL overlay Alert atau MediaShare milik streamer.
- Stream key disimpan per akun di Windows Credential Manager, tidak ditulis ke SQLite, dan tidak ikut saat export konfigurasi.
- Koneksi Saweria mulai otomatis setelah key disimpan dan pengguna login; gunakan **Remove saved key** lalu **Save settings** untuk menonaktifkannya.
- Event dapat memilih **Saweria Alert**, **Saweria MediaShare**, atau keduanya, kemudian difilter berdasarkan nominal bebas, minimum, tepat, atau rentang.
- Satu data Saweria hanya memilih satu rule Saweria pemenang agar Action tidak dieksekusi dua kali.
- Data Saweria dapat diteruskan ke Action **Minecraft Commands** memakai `{donator}` untuk nama donatur, `{amount}` untuk nominal, `{currency}` untuk kode mata uang, dan `{message}` untuk pesan, misalnya `say {donator} donasi {currency} {amount}: {message}`. Token TikTok `{username}`, `{nickname}`, dan `{comment}` tetap terpisah serta kosong pada event Saweria. Semua placeholder dapat dipakai di mana pun dalam template, termasuk nama command, argumen `execute`/`tellraw`, dan command plugin. Pesan kosong menghasilkan teks kosong; line break/control character tetap ditolak agar satu event tidak menambahkan baris command baru, dan panjang teks maksimum 256 karakter.
- Event Saweria MediaShare juga menyediakan `{mediatype}`, `{mediatitle}`, dan `{mediaurl}`. `{mediaurl}` memakai URL video dari payload Saweria; jika Saweria hanya mengirim `media.type=yt` dan `media.id`, LiveFlow membentuk URL YouTube kanonis setelah memvalidasi ID tersebut. Action yang memakai `{mediaurl}` akan gagal dengan pesan yang jelas dan tidak mengirim command Minecraft apabila URL tetap tidak tersedia. Ketiga placeholder kosong pada event yang tidak membawa media.
- Data yang diterima hanya diproses di memori dan dapat dilihat sementara melalui Audit Log.

### Logika Repeat with gift combos

Rule engine menerapkan perilaku gift combo berikut:

- Jika **Repeat with gift combos tidak aktif**, Action dijalankan tepat satu kali saat gift pertama dalam suatu combo diterima. Pembaruan berikutnya untuk combo yang sama tidak menjalankan Action lagi. Pembatasan ini berakhir ketika TikTok mengirim laporan final/total combo; combo baru dari gifter yang sama dapat menjalankan Action lagi.
- Jika **Repeat with gift combos aktif**, Action dijalankan berdasarkan jumlah gift baru atau delta pada setiap pembaruan combo. Total combo kumulatif dari TikTok harus dikurangi total sebelumnya agar urutan `1 -> 2 -> 3` menghasilkan tiga eksekusi keseluruhan, bukan `1 + 2 + 3` eksekusi.
- Setelah satu combo diterima, seluruh delta berikutnya dari combo yang sama tetap dijalankan walaupun eksekusi pertama mengaktifkan cooldown Action. Cooldown tetap berlaku untuk combo baru dan Event lain.
- Satu checkbox **Add 0.5 delay** di atas tabel Actions mengatur seluruh Action **Repeat with gift combos** pada preset aktif. Saat diaktifkan, semuanya memakai satu target pacing bersama dan diberi jeda tetap `0,5 detik` setelah eksekusi sebelumnya. Checkbox ini tidak aktif secara default; Event biasa tidak ikut diperlambat pada kedua mode.
- Action visual untuk Overlay Screen yang sama ditahan di dispatcher dan diteruskan mengikuti durasi playback. Jika antrean overlay lokal penuh, pengiriman menunggu kapasitas dan dibatalkan secara aman saat sesi LIVE berubah; job tidak dibuang hanya karena burst combo.
- Laporan final combo dengan delta `0` hanya menutup status combo dan tidak menghasilkan eksekusi tambahan.
- Gift non-combo yang langsung berstatus final tetap menghasilkan satu eksekusi.
- Identitas combo harus dibedakan menggunakan sesi LIVE, `GiftGroupID`, pengguna, dan gift. Username tidak boleh diblokir permanen; hanya combo aktif yang sama yang ditahan.
- Nilai diamond kumulatif untuk tampilan atau Goal tidak boleh digunakan sebagai jumlah pengulangan Action.

Contoh saat combo berkembang dari `x1` menjadi `x3`:

| Pengaturan | Total eksekusi Action |
|---|---:|
| Repeat tidak aktif | 1x |
| Repeat aktif | 3x |

Untuk Action visual saat checkbox global delay aktif, interval efektif antar-eksekusi adalah `durasi visual + 0,5 detik`; combo `x3` dengan durasi visual 2 detik selesai dalam sekitar 7,5 detik. Jika checkbox dimatikan, Overlay Screen tetap menunggu durasi visual agar output tidak bertumpuk, tetapi tanpa tambahan 0,5 detik, sehingga contoh yang sama selesai dalam sekitar 6 detik.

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
- Minecraft command
- Keystroke
- Goal update

Keystroke Action menampilkan tautan unduh AutoIt langsung pada editor. Instal AutoIt sebelum menguji atau menjalankan keystroke saat LIVE. Test Action dan simulasi gift menunggu 5 detik sehingga fokus dapat dipindahkan ke aplikasi target sebelum Action dijalankan.

Placeholder Minecraft yang tersedia ditampilkan langsung di bawah input command. Token TikTok menggunakan `{username}`, `{nickname}`, dan `{comment}`; token Saweria menggunakan `{donator}`, `{amount}`, `{currency}`, dan `{message}`; MediaShare menggunakan `{mediatype}`, `{mediatitle}`, dan `{mediaurl}`; gift menggunakan `{giftname}` dan `{giftcount}`.

Tombol **Test Action** memakai nilai preview tetap agar semua placeholder dapat diuji tanpa menunggu event LIVE: `simulated_user`, `Simulated User`, `Test comment`, `Test Donator`, `10000`, `IDR`, `Test donation message`, `Rose`, gift count `1`, media type `yt`, judul `Simulated MediaShare`, dan URL video contoh YouTube. Nilai preview ini hanya berlaku pada Test Action dan tidak menggantikan data event LIVE atau simulasi Event.

## Overlay Screen, Goal Overlay, dan Overlay Gallery

URL production menggunakan domain gratis `workers.dev`:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/<username>/screen/<1-8>
https://liveflow-overlay.liveflowstudio.workers.dev/<username>/goal/<metric>
https://liveflow-overlay.liveflowstudio.workers.dev/<username>/widget/<nama-overlay>
```

Contoh:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/waletagensi/screen/1
https://liveflow-overlay.liveflowstudio.workers.dev/waletagensi/goal/likes
https://liveflow-overlay.liveflowstudio.workers.dev/waletagensi/widget/gift-feed
```

Overlay Gallery menyediakan empat widget session realtime:

- `gift-feed`: gift terbaru;
- `chat`: komentar terbaru;
- `top-gifter`: ranking coin dari gifter selama sesi LIVE aktif;
- `top-liker`: ranking likes per pengguna selama sesi LIVE aktif.

Sidebar Overlays pada versi produksi awal hanya menampilkan **Overlay Gallery** dan **Goal Overlays**. Kedua kategori memiliki daftar item di bawahnya agar pengguna dapat langsung menuju widget atau Goal yang dibutuhkan; kategori Overlay lain tetap disembunyikan sampai implementasi backend-nya selesai.

Setiap widget memiliki tombol Save, Copy URL, Test, dan Customize untuk warna, background, accent, serta jumlah item maksimum. Tombol Save pada Overlay Gallery dan Goal Overlays menggunakan tampilan yang sama dan hanya aktif setelah ada perubahan yang belum disimpan. Font dan ukuran teks menggunakan tampilan tetap agar konsisten. Setting disimpan di SQLite per Supabase `user_id`; isi feed/ranking hanya disimpan sementara untuk sesi LIVE aktif dan direset ketika sesi baru dimulai.

URL publik memakai TikTok username dan tetap sama selama username akun tidak berubah. Setelah mengganti username dari Setup, salin ulang URL Overlay yang terdampak ke OBS atau TikTok LIVE Studio. Di balik URL tersebut, `roomId` TikTok menjadi batas sesi untuk Goal, Overlay Gallery, dan antrean Screen: reconnect ke room yang sama mempertahankan progres, sedangkan room baru mereset state transient tanpa menghapus konfigurasi, target, atau tampilan. Event terlambat dari room sebelumnya ditolak sebelum diproses oleh Goal, Overlay, maupun Actions & Events.

Notifikasi keberhasilan dan kegagalan menggunakan satu pola toast yang sama seperti Actions & Events dan otomatis hilang setelah 3 detik. Pesan validasi yang melekat pada form tetap ditampilkan di dekat input terkait agar penyebabnya mudah ditemukan.

URL yang disalin selalu pendek dan permanen dalam format `/<username>/widget/<nama-overlay>`, tanpa parameter font, warna, token, atau pengaturan lain. Aplikasi mengirim setting tampilan ke Cloudflare melalui koneksi publisher realtime.

Tambahkan URL sebagai Browser Source di OBS atau TikTok LIVE Studio. Gunakan `?demo=1` hanya untuk preview dan `?debug=1` hanya saat troubleshooting.

Cloud overlay tidak menyimpan event atau media ke Supabase Storage. Picture/GIF dan video dibaca dari komputer pengguna melalui publisher yang sudah diautentikasi, lalu direlay sementara oleh Worker. Karena itu aplikasi harus tetap terbuka, login, dan terhubung ke internet saat media lokal ditampilkan.

Server lokal tetap berjalan pada `127.0.0.1:18080` untuk audio, gift icon, dan fallback media lokal. Port tersebut hanya menerima koneksi loopback.

Dokumentasi implementasi overlay selengkapnya tersedia di [overlay.md](overlay.md) dan [cloud-overlay/README.md](cloud-overlay/README.md).

## Penyimpanan data

| Data | Lokasi | Persisten |
|---|---|---:|
| Login session | Windows Credential Manager | Ya |
| Password OBS/Streamer.bot dan Minecraft ServerTap key | Windows Credential Manager | Ya |
| Setup, Actions, Events, preset, goal, dan widget settings | SQLite lokal | Ya |
| Audio, Picture/GIF, video, dan gift icon | Folder media lokal | Ya |
| Supabase user dan mapping TikTok username | Supabase Auth/database | Ya |
| Audit Log event TikTok terbaru (maks. 15) | Memori aplikasi | Tidak |
| Gift Feed, Chat, Top Gifter, dan Top Liker aktif | Memori sesi + relay Durable Object | Tidak sebagai histori |
| Live Execution Log dan hasil per efek (maks. 15 job) | Memori proses | Tidak |
| Job visual di Cloudflare | Relay/Durable Object sementara | Tidak sebagai histori |
| Media overlay | Komputer pengguna, direlay saat diminta | Tidak di Supabase Storage |

SQLite tetap menggunakan satu file `app.db`, tetapi konfigurasi operasional di dalamnya diberi scope Supabase `user_id`. Data instalasi lama otomatis diadopsi oleh akun terautentikasi pertama setelah upgrade; akun berikutnya menerima konfigurasi default yang terpisah. Credential OBS, Streamer.bot, dan Minecraft juga memakai target Windows Credential Manager yang berbeda untuk setiap `user_id`.

Folder data utama:

```text
%LOCALAPPDATA%\LiveFlowStudio\
├── app.db
└── media\
    ├── audio\
    ├── pictures\
    ├── videos\
    └── gifts\
```

Tutup aplikasi sebelum menyalin folder tersebut untuk backup. Jangan membagikan `app.db` karena tetap memuat konfigurasi operasional pengguna. Password integrasi dan Minecraft ServerTap key tidak disimpan di SQLite maupun dimasukkan ke file export konfigurasi. Khusus ServerTap Key, form Setup memakai default `change_me` dan menampilkan kembali nilai yang tersimpan; password integrasi lain tetap write-only.

## Arsitektur dan teknologi

| Lapisan | Teknologi |
|---|---|
| Desktop shell | Wails v2 |
| Backend | Go |
| Frontend | React 19, TypeScript, Vite |
| Database lokal | SQLite (`modernc.org/sqlite`) |
| TikTok connector | Pinned TikPirate `live-go` snapshot |
| Authentication | Supabase Auth |
| Session storage | Windows Credential Manager |
| Product catalog | Zal Digital HTTPS catalog API + Telegram bot deep link |
| Cloud overlay | Cloudflare Workers, Assets, Durable Objects, WebSocket |
| Ikon UI | Lucide React dan Font Awesome |

Struktur repository utama:

```text
admin-app/       Owner-only account management application
cloud-overlay/   Cloudflare Worker and browser overlay
frontend/        React/TypeScript desktop interface
internal/        Go backend, rule engine, storage, and integrations
scripts/         Release and verification scripts
supabase/        Auth schema, RPC, mapping, and RLS SQL
third_party/     Pinned TikTok connector source
build/           Wails resources and local build output
release/         Generated commercial release packages (ignored by Git)
```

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

Nama `amd64` pada Go berarti arsitektur Windows x64 untuk prosesor Intel maupun AMD, bukan khusus komputer AMD.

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
menerima key baru. Rotasi update-signing key tidak mengubah password login, password
Admin, sesi Supabase, atau credential integrasi pelanggan.

> **Bootstrap wajib:** versi 1.2.1 lama belum memiliki verifier Ed25519. Release pertama
> yang memasang verifier harus memakai Authenticode yang valid, atau didistribusikan
> sebagai reinstall manual melalui kanal owner yang autentik dengan checksum terverifikasi.
> Jangan mengandalkan updater 1.2.1 untuk mengautentikasi transisi pertama. Setelah binary
> hardened terpasang, release berikutnya wajib melalui rantai Ed25519 ini.
> Publish stable 1.3.0 tanpa Authenticode memakai pengecualian owner satu kali
> `publish-github-release.ps1 -AllowUnsignedBootstrapLatest`. Pengecualian ini tidak berlaku
> untuk versi lain dan tidak mengubah rekomendasi instalasi manual bagi pengguna 1.2.1.

Output versi `1.4.2`:

```text
release\LiveFlowStudio-1.4.2\LiveFlowStudio-Setup-1.4.2-x64.exe
release\LiveFlowStudio-1.4.2\release-manifest.json
release\LiveFlowStudio-1.4.2\release-manifest-signatures.json
release\LiveFlowStudio-1.4.2-windows-x64.zip
```

Baca [RELEASE_CHECKLIST.md](RELEASE_CHECKLIST.md) sebelum mengirim aplikasi kepada pembeli. Verifikasi signature manifest, checksum, ukuran installer, dan status `authenticodeSigned` sebelum distribusi.

## Supabase untuk owner

Jalankan atau jalankan ulang [supabase/auth.sql](supabase/auth.sql) melalui Supabase SQL Editor. Schema tersebut menggunakan satu tabel aplikasi, `liveflow_accounts`, untuk username aktif, status akses, masa aktif, hash device, hash IP, dan daftar hash device yang telah dicabut. Raw device token dan raw IP tidak disimpan di database. Supabase Auth tetap menyimpan kredensial secara internal di `auth.users`. Nilai `expires_at` `NULL` berarti permanen, sedangkan akun trial berisi waktu kedaluwarsa. Script juga memigrasikan instalasi dua tabel lama dan menghapus `allowed_tiktok_users` setelah datanya dipindahkan.

`admin-app` adalah aplikasi Wails terpisah untuk:

- membuat Supabase Auth user;
- menyinkronkan Supabase Auth user dengan satu record `liveflow_accounts`;
- membuat akun permanen atau trial berdasarkan jumlah hari;
- menampilkan, memperpanjang, atau menghapus masa aktif akun;
- mengubah email atau TikTok username sebagai operasi owner (pengguna juga dapat mengganti username miliknya dari LiveFlow Studio);
- mengaktifkan/menonaktifkan akses;
- mereset password;
- melihat status binding dan mereset device untuk perpindahan komputer atau instalasi yang sah;
- menghapus akun secara terkoordinasi.

Build aplikasi Admin:

```powershell
.\scripts\build-common.ps1 -Target Admin
```

Output berada di `admin-app\build\bin\LiveFlowAdmin.exe`. Supabase secret dimasukkan oleh owner saat pertama kali digunakan dan disimpan di Windows Credential Manager. Jangan pernah membagikan aplikasi Admin atau secret tersebut kepada pembeli.

## Cloudflare Worker untuk owner

Konfigurasi Git integration pada Workers & Pages:

```text
Production branch: main
Build command: npm run build
Deploy command: npx wrangler deploy
Root directory: cloud-overlay
Build non-production branches: disabled (disarankan)
```

Worker mengambil IP publik dari `CF-Connecting-IP`, memvalidasi access token Supabase, device token, dan mapping username sebelum menerima account request atau publisher WebSocket. IP terbaru dicatat sebagai hash hanya setelah device terikat berhasil diverifikasi; perubahan IP pada device yang sama tidak memerlukan reset. Tidak ada fallback publisher token; Supabase Auth adalah satu-satunya jalur autentikasi publisher. Koneksi publisher kedaluwarsa dari sisi Worker setelah lima menit dan harus melewati handshake lengkap lagi. Durable Object meneruskan Screen, Goal, dan Widget session realtime tanpa membuat tabel histori event.

Jangan menaruh Supabase `service_role`, database password, TikTok cookies, atau token pelanggan di Worker maupun source code.

Perubahan binding device adalah migrasi autentikasi yang fail-closed. Terapkan dalam satu maintenance window dengan urutan: jalankan `supabase/auth.sql`, deploy `cloud-overlay`, lalu distribusikan executable LiveFlow Studio baru. Client lama memang tidak dapat melewati RPC device-aware setelah migrasi selesai.

## Troubleshooting

### Aplikasi tidak dapat dibuka

- Pastikan Windows 10/11 64-bit dan WebView2 Runtime tersedia.
- Jalankan hanya satu instance LiveFlow Studio.
- Coba portable build terbaru untuk membedakan masalah installer dan aplikasi.

### Login atau username ditolak

- Pastikan email telah dibuat di Supabase Auth.
- Pastikan `liveflow_accounts` memiliki `user_id` Auth yang benar.
- Pastikan username aktif, belum kedaluwarsa, dan ejaannya sama tanpa tambahan `@`.
- Jika komputer, instalasi Windows, atau identitas device berubah, buka LiveFlow Admin lalu jalankan **Reset device binding**; token instalasi sebelumnya akan dicabut dan login berikutnya mengikat device baru. Perubahan Wi-Fi/ISP, IP publik, atau VPN pada device yang sama tidak memerlukan reset.
- Jalankan ulang [supabase/auth.sql](supabase/auth.sql) jika RPC belum tersedia atau muncul `PGRST202`.

### Watcher TikTok LIVE tidak tersambung

- Pastikan akun benar-benar sedang LIVE dan dapat dibuka publik.
- Pastikan username Setup sama dengan username aktif pada **Account access**.
- Periksa koneksi internet dan firewall.
- Periksa status **Backoff**; aplikasi akan mencoba lagi otomatis setelah jeda perlindungan selesai.
- Klik **Check LIVE now** untuk meminta pemeriksaan langsung.
- TikTok dapat mengubah endpoint internal; update connector mungkin diperlukan di masa depan.

### Gift atau ikon tidak muncul

- Klik refresh gift setelah username tersimpan.
- Tunggu proses cache icon selesai.
- Pastikan folder `%LOCALAPPDATA%\LiveFlowStudio\media\gifts` dapat ditulis.

### Overlay kosong

- Pastikan aplikasi sedang terbuka dan login.
- Pastikan Browser Source menggunakan username dan nomor screen yang benar.
- Pastikan Action memakai salah satu efek visual yang didukung overlay.
- Gunakan `?demo=1` untuk memeriksa renderer dan `?debug=1` untuk diagnosis sementara.

### Picture/GIF atau video cloud tidak tampil

- Jangan memindahkan file lokal setelah Action disimpan.
- Pastikan publisher cloud tersambung dan aplikasi tetap berjalan.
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

- Event TikTok dan execution history tidak disimpan ke disk.
- Supabase digunakan untuk Auth dan mapping akun, bukan sebagai database event aplikasi.
- Supabase Storage tidak digunakan untuk media overlay lokal.
- Cloud publisher memakai access token Supabase yang berumur pendek.
- Otorisasi desktop fail-closed tanpa grace period offline; kegagalan verifikasi menghentikan LIVE runtime dan publisher.
- Overlay URL tidak membawa token rahasia.
- Server media lokal hanya bind ke `127.0.0.1`.
- Source, executable, installer, dan staging ZIP dipindai untuk pola privileged key sebelum paket rilis dibuat.

Lihat [SECURITY.md](SECURITY.md), [SYARAT_DAN_KETENTUAN.md](SYARAT_DAN_KETENTUAN.md), dan [build/windows/installer/resources/PRIVACY.txt](build/windows/installer/resources/PRIVACY.txt) untuk kebijakan lebih lanjut.

## Batasan

- Integrasi TikTok menggunakan endpoint yang tidak dijamin stabil oleh TikTok dan dapat membutuhkan penyesuaian di masa depan.
- Cloud overlay bergantung pada ketersediaan Cloudflare dan Supabase.
- Supabase Free dapat pause setelah lama tidak aktif sesuai kebijakan Supabase saat itu.
- Cloudflare Free memiliki batas penggunaan sesuai kebijakan Cloudflare saat itu.
- Media lokal cloud hanya tersedia saat aplikasi publisher aktif.
- Build resmi saat ini ditargetkan untuk Windows x64.

## Dukungan

Untuk aktivasi akun, masalah installer, atau bantuan penggunaan, hubungi kanal resmi Zufar Rizal.

Developer/owner contact: `zufarrizal24@gmail.com` · [GitHub](https://github.com/zufarrizal) · [Instagram](https://www.instagram.com/zufarrizal) · [Threads](https://www.threads.com/@zufarrizal) · [Website](https://zufarrizal.github.io/zufarrizal/)

---

Copyright © 2026 Zufar Rizal. All rights reserved.
