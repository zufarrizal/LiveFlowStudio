# LiveFlow Studio 1.2.1

Versi 1.2.1 memperjelas alur pengujian Action yang berinteraksi dengan aplikasi desktop lain. Test Action dan simulasi Specific Gift sekarang memberi waktu lima detik untuk memindahkan fokus, sementara editor Keystroke menampilkan kebutuhan AutoIt beserta tautan unduhan resminya.

## Delay pengujian 5 detik

- Tombol Test Action menunggu lima detik sebelum Action diteruskan ke engine.
- Simulasi Specific Gift menunggu lima detik sebelum event masuk ke matcher dan Action pipeline.
- Countdown ditampilkan langsung pada tombol dan tombol terkait dinonaktifkan selama proses agar pengujian tidak terkirim dua kali.
- Toast menjelaskan bahwa pengguna dapat memindahkan fokus ke aplikasi target sebelum pengujian berjalan.
- Simulasi Follow, Share, Subscribe, Likes, Saweria Donation, dan Saweria MediaShare tetap berjalan langsung tanpa delay baru.

## Persyaratan Keystroke

- AutoIt ditampilkan sebagai kebutuhan untuk workflow Keystroke Action.
- Tombol **Download AutoIt** pada editor Keystroke membuka halaman unduhan resmi:
  `https://www.autoitscript.com/site/autoit/downloads/`
- Notice tetap terbaca pada ukuran modal sempit dan tombol memiliki focus state untuk navigasi keyboard.
- AutoIt tidak dibundel atau dipasang otomatis oleh LiveFlow Studio. Pengguna harus mengunduh dan memasangnya dari situs resmi.

## Keamanan dan kompatibilitas

- Delay diterapkan oleh aplikasi sehingga tetap berjalan ketika antarmuka tidak aktif.
- Delay dapat dibatalkan ketika context aplikasi dihentikan.
- Emergency Stop, antrean global Keystroke, foreground-app restriction, serta batas maksimal keystroke per menit tetap berlaku.
- Tidak ada perubahan format penyimpanan atau format export/import konfigurasi pada versi ini.

## Catatan upgrade

- Pengguna yang memakai Keystroke Action harus memasang AutoIt sebelum melakukan pengujian atau memulai LIVE.
- Tinjau kembali nama aplikasi pada **Required foreground app** agar fokus pengujian sesuai target.
- Installer belum menggunakan sertifikat code-signing komersial. Windows dapat menampilkan **Unknown Publisher** atau peringatan SmartScreen; unduh hanya dari repository resmi dan cocokkan SHA-256.

## Dokumen distribusi

- EULA, Privacy Notice, Quick Start, Third-Party Notices, README publik, dan changelog telah diperbarui untuk versi 1.2.1.
- Installer dan portable ZIP menyertakan dokumen versi 1.2.1.

Source code dan riwayat pengembangan disimpan di repository privat. Repository release publik hanya memuat binary Windows, manifest, checksum, README, dan catatan versi ini.
