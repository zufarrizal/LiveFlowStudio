# Changelog

Perubahan penting LiveFlow Studio dicatat di file ini. Repository bersifat privat; changelog tidak menggantikan release manifest dan checksum yang dihasilkan oleh build release.

## Unreleased

### Added

- Event List Box kini memiliki opsi per preset untuk menyembunyikan box visual/caption dan menyembunyikan teks caption pada preview serta PNG hasil unduhan.
- Minecraft Commands kini mendukung token Saweria terpisah: `{donator}`, `{amount}`, `{currency}`, dan `{message}`; token TikTok `{username}`, `{nickname}`, dan `{comment}` tidak lagi dipakai untuk data Saweria.

### Changed

- Export konfigurasi memakai `formatVersion: 4` untuk menyimpan style Event List Box; import format v1 sampai v3 tetap didukung dengan box dan teks terlihat sebagai default.

### Security

- `{comment}`, `{donator}`, dan `{message}` pada Minecraft Command dibatasi ke posisi isi command pesan dan replacement dilakukan satu kali, sehingga teks viewer/donatur tidak dapat mengubah struktur command atau memicu ekspansi token kedua.

## [1.3.2] - 2026-08-14

### Added

- Action baru mengaktifkan Repeat by Gift Combo secara default, sedangkan satu checkbox global **Add 0.5 delay** di atas tabel Actions mengatur seluruh Action combo pada preset aktif dan default-nya tidak aktif.

### Changed

- Build portable lokal sekarang hanya menyimpan satu executable bernama versi di `build/bin`, tanpa duplikat executable tanpa versi.
- Export konfigurasi memakai `formatVersion: 3` agar pengaturan delay global tetap tersimpan meskipun preset belum memiliki Action; import format v1 dan v2 tetap didukung.

## [1.3.1] - 2026-08-11

### Added

- Test Action sekarang dapat menjalankan 1-100 pengulangan dalam satu batch, sedangkan Gift Simulator dapat mengirim 1-100 gift sebagai satu combo dari viewer yang sama dengan interval input acak 0,2-1,0 detik.

### Fixed

- Placeholder `{giftcount}` pada Test Action sekarang selalu bernilai `1` untuk setiap run preview, sama seperti satu input gift normal, bukan nilai default `0`.
- Audio lokal Action sekarang diputar oleh player Windows di backend dan baru dianggap berhasil setelah playback benar-benar dimulai, sehingga suara tidak lagi tertahan sampai jendela dipulihkan setelah aplikasi diminimize.
- Dukungan native mencakup MP3, WAV PCM, dan Ogg Vorbis; M4A memakai komponen media Windows dan menampilkan petunjuk Media Feature Pack ketika komponen tersebut tidak tersedia.
- Live Execution Log sekarang memiliki riwayat backend berbatas dan melakukan resync saat login serta setelah jendela dipulihkan, sehingga lifecycle Action dan efek yang terlewat oleh WebView dapat direkonstruksi tanpa menyimpan riwayat ke disk.
- Repeat gift combo yang sudah diterima sekarang menyelesaikan seluruh delta combo walaupun eksekusi pertama mengaktifkan cooldown; cooldown tetap membatasi combo baru dan Event lain.
- Setiap Action hasil Repeat gift combo sekarang memakai pacing global dengan jeda tetap 0,5 detik; Action visual menambahkan jeda tersebut setelah durasi tampil agar hasil combo tidak bertumpuk.
- Action visual pada Overlay Screen yang sama sekarang dijadwalkan mengikuti durasi playback, dan antrean overlay lokal menunggu kapasitas secara cancellable agar burst combo tidak kehilangan job ketika queue penuh.

## [1.3.0] - 2026-08-09

### Changed

- Import konfigurasi sekarang menyinkronkan ulang pengaturan dan state Overlay Gallery ke runtime serta Cloud Overlay setelah database diganti.
- Credential integrasi menjadi write-only pada batas backend/WebView. Setup hanya menerima status tersimpan, mempertahankan nilai lama saat input kosong, dan menyediakan penghapusan eksplisit.
- LiveFlow Admin tidak lagi memakai atau menampilkan password default bersama; pembuatan dan reset akun mewajibkan password unik yang dimasukkan saat operasi.
- Secret scan build release mencakup source termasuk test serta executable, installer, dan staging paket final; hanya dependency/generated directory dan lockfile yang dikecualikan dari scan source.
- Build frontend memisahkan React, library ikon, dan dependency vendor umum menjadi chunk stabil; dokumentasi build memakai script yang mem-pin Wails CLI sesuai `go.mod`.
- Dependency rentan pada frontend, Admin, Cloud Overlay, dan demo Saweria diperbarui; Dependabot dan CI sekarang mencakup seluruh workspace.
- GitHub Actions dan tool installer build dipin ke versi/commit tetap untuk mengurangi risiko supply-chain.

### Security

- Update kini memverifikasi signature Ed25519 pada exact-byte release manifest sebelum mempercayai metadata dan checksum installer/ZIP portable; build dan publish gagal tertutup tanpa signature produksi yang valid.
- Tool signing mendukung envelope dual-signature untuk rotasi key, dan high-water anti-rollback diganti secara atomik agar tidak hilang pada crash di tengah replace.
- Tool owner baru menyimpan seed signing update lokal di Windows Credential Manager, menerima secret CI melalui environment variable tanpa mencetak private key, dan mendukung pemeriksaan key ID untuk bootstrap serta rotasi.
- Minimum Go toolchain dinaikkan ke `1.25.12` agar build dan CI memakai standard library yang telah menutup kerentanan yang terdeteksi `govulncheck`.
- Otorisasi desktop kini fail-closed tanpa toleransi offline; logout tetap membersihkan runtime walaupun penghapusan Credential Manager gagal.
- Publisher Cloud Overlay kedaluwarsa server-side setelah lima menit dan wajib melewati verifikasi Supabase lagi.
- URL, authorization header, cookie, bearer/JWT, Supabase key, assignment credential, dan path diagnostik disanitasi sebelum masuk ke UI, status realtime, Live Execution Log, atau monitor in-memory.
- DTO publik Wails tidak lagi mengirim Supabase user ID, path database, alamat overlay lokal, atau session ID runtime yang tidak diperlukan frontend.

### Fixed

- Pesan login saat offline tidak lagi menampilkan URL project/endpoint Supabase; error transport kini memakai pesan publik tanpa detail request internal.
- Goal Overlay, Goal Settings, progress, dan binding Action kini tersimpan terpisah untuk setiap preset Actions & Events; migrasi mempertahankan konfigurasi lama, switch cepat menolak write stale, export/import tidak dapat berpindah preset/account di tengah operasi, dan sesi LIVE baru mereset seluruh preset sesuai pengaturannya masing-masing.

### Removed

- Timer Rules, penyimpanan scheduler berulang, dan effect `Control Timer` dihapus karena tidak memiliki alur produk yang digunakan. Migrasi membersihkan tabel serta referensi lama, sedangkan arsip lama tetap dapat dibaca dengan mengabaikan data Timer.

### Maintenance

- CI sekarang menolak fungsi Go yang tidak terjangkau, file/export/dependency frontend yang tidak digunakan, serta variabel atau parameter TypeScript yang tidak digunakan.

## [1.2.1] - 2026-08-07

### Changed

- Test Action dan simulasi Specific Gift kini menunggu 5 detik sebelum masuk ke pipeline, disertai countdown agar pengguna sempat memindahkan fokus ke aplikasi target.
- Editor efek Keystroke kini menampilkan AutoIt sebagai kebutuhan wajib dan menyediakan tombol unduh langsung ke halaman resmi AutoIt.

## [1.2.0] - 2026-08-03

### Added

- Tombol `Refresh gifts` pada header untuk memperbarui katalog TikTok dari halaman mana pun, lengkap dengan status loading, error, dan jumlah gift pada tooltip.
- Inline editing pada tabel Actions untuk mengubah durasi, status Action, serta mengaktifkan atau menonaktifkan efek Animation, Picture/GIF, Sound, Video, dan YouTube yang sudah dikonfigurasi tanpa kehilangan pengaturan efek.
- Preflight import konfigurasi yang menampilkan jumlah Action, Event, Timer, kebutuhan download audio, audio lokal yang dapat digunakan kembali, dan Action yang akan dinonaktifkan karena media lokal tidak tersedia.
- Backup JSON otomatis sebelum import mengganti konfigurasi preset aktif, dukungan pembatalan import, serta verifikasi SHA-256 untuk file konfigurasi dan audio MyInstants.
- Modul Shop read-only untuk melihat katalog Zal Digital, membuka detail produk, dan melanjutkan pembelian melalui deep link bot Telegram tanpa memproses transaksi di aplikasi.
- Akses Store Support dari header Shop dan modal detail produk melalui bot Telegram resmi yang disediakan katalog.
- Supervisor TikTok LIVE selalu aktif setelah login dengan status Watching, Checking, Backoff, dan Connected.
- Circuit breaker 5/15/30 menit untuk respons TikTok HTTP 403/429, termasuk dukungan header `Retry-After`.
- Pemeriksaan update otomatis melalui kanal GitHub Release binary-only, termasuk verifikasi SHA-256 dan konfirmasi pengguna sebelum installer dijalankan.
- Bounded Action dispatcher dan Live Execution Log untuk 15 job terbaru, termasuk lifecycle job serta hasil setiap efek.
- Klasifikasi error configuration, temporary, permanent, dan cancelled pada eksekusi Action.
- Automated test end-to-end untuk alur Event Simulator, Event Rule, dispatcher, Goal effect, dan execution lifecycle.
- Overlay Gallery dengan Gift Feed, Chat, Top Gifter, dan Top Liker realtime.
- Setting widget per akun untuk warna, background, accent, jumlah item, status aktif, URL permanen, preview lokal, dan test Cloudflare.
- Durable Object route dan WebSocket subscriber khusus Widget.
- Tombol Reset All untuk Goal Overlay dan sinkronisasi Goal berbasis nilai total TikTok ketika tersedia.
- Pengujian lintas akun untuk import/export dan pengujian Widget pada Go serta Cloud Overlay.

### Changed

- Dokumen EULA, Privacy, Quick Start, Third-Party Notices, dan syarat layanan diperbarui untuk fitur 1.2.0; release build kini menolak dokumen distribusi yang belum memuat versi aplikasi aktif.
- Import konfigurasi yang berhasil otomatis memperbarui gift catalog agar Event Editor dan Event Simulator langsung memakai data TikTok terbaru.
- Engine hanya merutekan efek Action yang sedang aktif. Status efek nonaktif disimpan di SQLite, ikut dalam export/import JSON, dan minimal satu efek harus tetap aktif pada setiap Action.
- Import konfigurasi JSON kini memvalidasi seluruh arsip sebelum akses jaringan, memulihkan audio MyInstants melalui staged rollback tanpa menyertakan file audio pada export, membatasi maksimal 100 download/256 MB total, dan membedakan konfigurasi yang sudah tersimpan dari kegagalan reload runtime.
- Import selalu mematikan Actions global serta membatalkan job aktif/menunggu. Action Picture/GIF atau Video dengan aset lokal yang tidak tersedia juga dinonaktifkan dan jalur file komputer asal dibuang.
- Konfirmasi hapus preset kini memakai modal aplikasi reusable, bukan dialog bawaan browser.
- Seluruh area kartu produk Shop kini dapat membuka modal detail, sementara tombol pembelian Telegram tetap menjadi aksi terpisah.
- Posisi ikon dan teks pada seluruh tombol pemeriksaan LIVE diselaraskan dengan tombol Logout dan label panjang tidak lagi membungkus di dalam tombol.
- Deteksi LIVE memakai fast probe JSON sekitar setiap 10 detik dengan jitter, validasi `roomId` dan status LIVE, serta perlambatan progresif saat terjadi error; probing berhenti saat listener WebSocket aktif dan dimulai kembali 15 detik setelah LIVE berakhir.
- Tombol Connect/Disconnect TikTok diganti menjadi pemeriksaan atau reconnect manual karena watcher berjalan otomatis.
- Seluruh deskripsi dan microcopy produksi ditulis ulang dengan suara LiveFlow Studio; frasa referensi lama pada Actions, Events, Setup, Overlays, Goals, modal, dan empty state telah dihapus.
- Ikon Font Awesome pada sidebar diperbesar tanpa mengubah lebar navigasi atau susunan konten.
- Seluruh Action non-keystroke dapat dimulai bersamaan tanpa lock Minecraft, audio, Goal, atau screen pada dispatcher. Action yang mengandung keystroke tetap memakai satu antrean global sampai seluruh Action selesai.
- Efek lokal dan overlay di dalam satu Action dijalankan secara paralel, sehingga audio tidak menunggu respons Minecraft. Kegagalan satu efek tidak menghentikan efek lain dalam Action yang sama.
- Hanya pengiriman overlay Cloudflare yang di-retry maksimal tiga kali karena job visual dideduplikasi berdasarkan ID.
- Context sesi diteruskan sampai pengiriman overlay sehingga retry berhenti saat room LIVE berubah.
- Navigasi Overlays produksi kini hanya menampilkan Overlay Gallery dan Goal Overlays; setiap kategori memiliki daftar item yang langsung menuju widget atau Goal terkait.
- Tombol Save pada setiap Goal Overlay mengikuti pola Overlay Gallery: posisi, warna, ukuran, dan status nonaktif tetap konsisten serta hanya aktif ketika konfigurasi berubah.
- Notifikasi Setup, koneksi TikTok LIVE, Actions & Events, Overlay Gallery, dan Goal Overlays menggunakan toast global yang konsisten dan otomatis hilang setelah 3 detik.
- URL Overlay Gallery disederhanakan menjadi `/<username>/widget/<nama-overlay>` tanpa parameter tampilan; konfigurasi non-font dikirim lewat state realtime Cloudflare.
- Seluruh kontrol font di modal Customize Overlay Gallery dan Goal Overlay dihapus untuk menjaga tampilan konsisten.
- Specific Gift menjadi pemenang utama; Minimum coin hanya menjadi fallback. Satu update gift hanya menjalankan satu Event berbasis gift.
- Import/export konfigurasi menjadi portabel lintas akun: identitas tujuan dipertahankan dan ID Action, Event, serta Timer dibuat ulang bersama referensinya.
- Goal dan Widget tetap account-scoped menggunakan Supabase `user_id`, sedangkan state realtime sesi tidak disimpan sebagai histori event.

### Security

- Raw event dan execution history hanya berada di memori dan tidak disimpan ke SQLite maupun Supabase.
- Export tidak membawa TikTok username, public overlay URL, password integrasi, atau sesi login akun asal.
- Action Minecraft dan keystroke hasil import tetap nonaktif sampai ditinjau pengguna tujuan.
