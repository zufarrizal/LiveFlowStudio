# LiveFlow Studio 1.4.2

Versi 1.4.2 menyederhanakan bahasa production agar berfokus pada kebutuhan pengguna, menyaring detail teknis dari pesan yang terlihat, dan menampilkan versi aplikasi langsung pada halaman Support.

## Yang berubah

- Halaman Start, Setup, Actions, Overlays, Support, dan dialog update kini menggunakan istilah yang menjelaskan fungsi serta tindakan pengguna tanpa mengungkap detail implementasi.
- Status koneksi overlay dan monitor runtime kini menggunakan bahasa umum yang konsisten dengan UI production.
- Error, tooltip, toast, detail eksekusi, dan pesan dinamis lain melewati sanitasi terpusat sebelum ditampilkan.
- Website rilis dan README publik telah diselaraskan dengan bahasa production yang baru.
- Halaman Support sekarang menampilkan `LiveFlow Studio · Versi 1.4.2` dari metadata build untuk mempermudah laporan kendala.
- ServerTap Key sekarang selalu terlihat, memakai default `change_me`, dan tetap terisi setelah Save agar konfigurasi Minecraft tidak membingungkan.

## Keamanan dan privasi tampilan

- URL, credential, token, path privat, dan detail diagnostik sensitif tetap disamarkan sebelum tampil di UI.
- Nama teknologi internal tidak lagi dipakai sebagai penjelasan fitur, status, atau error production.
- Dokumen hukum dan third-party notices tetap menyebut komponen atau layanan yang wajib diungkapkan.

## Instalasi

- Installer: `LiveFlowStudio-Setup-1.4.2-x64.exe`
- Portable: `LiveFlowStudio-1.4.2-windows-x64.zip`
- Cocokkan SHA-256 dengan `SHA256SUMS.txt` sebelum menjalankan paket.
- Windows dapat menampilkan `Unknown Publisher` karena paket belum menggunakan sertifikat code-signing komersial.

## Verifikasi release

- Source, installer, paket portable, dan tampilan Support menggunakan versi 1.4.2.
- Manifest release dan checksum installer/portable diverifikasi sebelum publikasi.
- GitHub Release 1.4.2 dipublikasikan sebagai Stable Latest setelah persetujuan eksplisit owner.
