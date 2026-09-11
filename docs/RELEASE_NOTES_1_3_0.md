# LiveFlow Studio 1.3.0

Versi 1.3.0 memusatkan peningkatan keamanan distribusi dan autentikasi, sekaligus memperbaiki penyimpanan Goal Overlay agar benar-benar mengikuti preset Actions & Events yang aktif.

## Goal Overlay per preset

- Setiap preset menyimpan Goal Overlay, Goal Settings, progress, dan binding Action secara terpisah.
- Preset baru memperoleh konfigurasi Goal default tanpa mewarisi perubahan preset lain.
- Pergantian preset memuat Goal dan Action dalam satu snapshot agar respons lama tidak menimpa preset baru.
- Penyimpanan dari tampilan preset lama ditolak oleh aplikasi.
- Sesi LIVE baru mereset seluruh preset sesuai pengaturan masing-masing.
- Migrasi data mempertahankan konfigurasi Goal lama dan membersihkan binding Action yang tidak tersedia pada preset tujuan.
- Export tetap membawa konfigurasi preset aktif tanpa identitas internal preset atau progress sesi; import memasukkannya ke preset tujuan yang sedang aktif dan me-remap referensi Action.
- Export dan import menahan pergantian preset/account selama snapshot atau apply; import ditolak jika preset berubah setelah layar preflight dikonfirmasi.

## Penyederhanaan Actions & Events

- Timer Rules dan effect `Control Timer` dihapus karena tidak memiliki alur produk yang digunakan secara lengkap.
- Migrasi menghapus tabel Timer lama, mempertahankan Action yang masih memiliki effect lain, dan membersihkan referensi Event/Goal ke Action khusus Timer.
- Arsip konfigurasi lama dengan field `timers` tetap dapat dibaca; data Timer diabaikan tanpa menggagalkan import.
- Import sekarang menyinkronkan ulang pengaturan dan state Overlay Gallery setelah konfigurasi diganti.
- Pemeriksaan otomatis diperketat untuk menolak kode dan dependency yang tidak digunakan.

## Keamanan autentikasi dan data sensitif

- Pesan login tidak lagi menampilkan alamat layanan internal.
- URL, token, cookie, authorization header, credential assignment, dan path diagnostik disanitasi sebelum mencapai UI atau monitor aplikasi.
- Data publik aplikasi tidak lagi mengirim identitas internal, path penyimpanan, alamat overlay lokal, atau ID sesi yang tidak dibutuhkan antarmuka.
- Credential integrasi tetap tersembunyi setelah disimpan.
- LiveFlow Admin tidak lagi memiliki password default bersama. Pembuatan dan reset akun memerlukan password unik yang dimasukkan secara eksplisit.
- Koneksi Overlay memiliki masa berlaku terbatas dan memerlukan verifikasi ulang setelah reconnect.

## Keamanan update dan supply chain

- Manifest release diverifikasi menggunakan signature Ed25519 sebelum metadata atau checksum dipercaya.
- Manifest bertandatangan mengikat nama, ukuran, dan SHA-256 installer serta ZIP portable.
- High-water mark mencegah rollback ke release yang lebih lama dan diperbarui secara atomik.
- Tool signing mendukung dual signature untuk rotasi key tanpa memutus klien lama dan baru.
- Secret scan mencakup source, test, executable, installer, dan staging final.
- Dependency aplikasi, Admin, Online Overlay, dan demo Saweria telah diperbarui; CI menjalankan audit pada seluruh workspace.
- GitHub Actions dan tool build utama dipin ke versi atau commit yang ditinjau.

## Upgrade bootstrap dari 1.2.1

Versi 1.2.1 belum memiliki verifier Ed25519. Walaupun 1.3.0 dipublikasikan sebagai Latest atas persetujuan owner, paket ini belum memiliki Authenticode dari sertifikat komersial; tombol update otomatis 1.2.1 tidak dapat mengautentikasi transisi pertama dengan Ed25519.

1. Unduh 1.3.0 hanya dari repository resmi `zufarrizal/LiveFlowStudio-Releases`.
2. Cocokkan SHA-256 installer atau ZIP dengan `SHA256SUMS.txt` melalui kanal resmi owner.
3. Tutup LiveFlow Studio 1.2.1 dan jalankan installer 1.3.0 secara manual, atau gunakan paket portable baru.
4. Setelah 1.3.0 terpasang, release berikutnya akan diverifikasi melalui Ed25519 oleh updater yang sudah diperkuat.

Windows dapat menampilkan **Unknown Publisher** atau peringatan SmartScreen. Jangan memasang file dari mirror, pesan pribadi, atau URL selain halaman release resmi.

## Dokumen distribusi

- Release memuat installer Windows x64, ZIP portable, `release-manifest.json`, `release-manifest-signatures.json`, dan `SHA256SUMS.txt`.
- EULA, Privacy Notice, Quick Start, Third-Party Notices, README publik, dan changelog telah disinkronkan untuk versi 1.3.0.

Source code dan riwayat pengembangan tetap berada di repository privat. Repository release publik hanya memuat artefak Windows dan dokumentasi distribusi.
