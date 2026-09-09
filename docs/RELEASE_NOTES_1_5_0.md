# LiveFlow Studio 1.5.0

Versi 1.5.0 menyederhanakan akses akun menjadi satu sesi login aktif dan mengganti identitas URL overlay dari TikTok username menjadi Overlay ID 8 digit yang stabil.

## Yang berubah

- Setiap akun hanya memiliki satu sesi login aktif. Login terbaru otomatis menggantikan sesi aplikasi serta publisher cloud overlay sebelumnya.
- Setiap akun memperoleh Overlay ID unik 8 digit untuk Screen, Goal, Widget, media, dan koneksi publisher.
- TikTok username tetap dapat diganti dari Account access tanpa mengubah Overlay ID, URL Browser Source, email, atau konfigurasi lokal akun.
- LiveFlow Admin menampilkan Overlay ID sebagai nilai read-only saat membuat, melihat, atau mengubah akun.
- Binding device, hash IP publik, token instalasi, dan tindakan reset device dihapus dari aplikasi, database, cloud overlay, serta Admin.

## Tindakan setelah pembaruan

- Sesi yang dibuat sebelum migrasi harus login kembali satu kali.
- URL Browser Source lama yang masih memakai TikTok username harus diganti dengan URL Overlay ID 8 digit yang ditampilkan aplikasi.
- Setelah URL baru dipasang, perubahan TikTok username berikutnya tidak memerlukan perubahan Browser Source.

## Instalasi

- Installer: `LiveFlowStudio-Setup-1.5.0-x64.exe`
- Portable: `LiveFlowStudio-1.5.0-windows-x64.zip`
- Cocokkan SHA-256 dengan `SHA256SUMS.txt` sebelum menjalankan paket.
- Windows dapat menampilkan `Unknown Publisher` karena paket belum menggunakan sertifikat code-signing komersial.

## Verifikasi release

- Source, installer, paket portable, dan tampilan Support menggunakan versi 1.5.0.
- Manifest release ditandatangani dengan keyring Ed25519 produksi.
- Checksum, nama file, ukuran installer, dan ukuran portable diverifikasi sebelum publikasi.
- GitHub Release 1.5.0 dipublikasikan sebagai Stable Latest setelah persetujuan eksplisit owner.
