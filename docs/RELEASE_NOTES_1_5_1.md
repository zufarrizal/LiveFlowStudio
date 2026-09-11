# LiveFlow Studio 1.5.1

Versi 1.5.1 menambahkan kontrol Repeat Gift Combo yang lebih fleksibel, menjaga sesi tetap aktif saat jaringan sementara terganggu, menyederhanakan tombol Save, menghapus Shop, dan meningkatkan tampilan LiveFlow Admin pada jendela kecil.

## Yang berubah

- Repeat Gift Combo memakai input delay berbasis detik untuk setiap preset, dengan nilai awal `0.125` detik dan rentang 0–60 detik.
- Delay yang dipilih berlaku pada eksekusi combo serta pengujian Action berulang dan ikut dalam export/import konfigurasi format v5.
- Reconnect dari aplikasi yang sama tidak lagi dianggap sebagai login baru.
- Gangguan jaringan sementara tidak menghapus sesi yang sebelumnya sudah terverifikasi; login dari sesi lain tetap menggantikan sesi lama.
- Tombol Save menggunakan teks tanpa ikon agar tampil lebih sederhana dan konsisten.
- LiveFlow Admin menyesuaikan toolbar, ringkasan, daftar akun, formulir, dan dialog sampai lebar jendela 360 piksel tanpa pemotongan horizontal.

## Yang dihapus

- Halaman dan navigasi Shop.
- Katalog Zal Digital serta koneksi pembelian dari aplikasi.
- Endpoint dan data model Shop yang tidak lagi digunakan.

## Backup dan load konfigurasi

- Export menggunakan `formatVersion: 5` dan menyimpan Repeat Gift Combo delay dari preset aktif.
- Actions, Events, Overlay Screens, Goal, Goal Settings, Overlay Gallery, dan Event List Box tetap dipulihkan.
- Identitas akun, credential, sesi login, progress LIVE, dan file media tidak ikut dipindahkan.
- Import membuat backup otomatis sebelum menerapkan perubahan dan membiarkan Actions nonaktif sampai ditinjau pengguna.
- Arsip format versi 1–4 tetap dapat dimuat dan pengaturan delay lama dimigrasikan dengan aman.

## Instalasi

- Installer: `LiveFlowStudio-Setup-1.5.1-x64.exe`
- Portable: `LiveFlowStudio-1.5.1-windows-x64.zip`
- Cocokkan SHA-256 dengan `SHA256SUMS.txt` sebelum menjalankan paket.
- Windows dapat menampilkan `Unknown Publisher` karena paket belum menggunakan sertifikat code-signing komersial.

## Verifikasi release

- Source, installer, paket portable, README publik, website rilis, dan tampilan Support menggunakan versi 1.5.1.
- Manifest release ditandatangani dengan keyring produksi.
- Checksum, nama file, ukuran installer, dan ukuran portable diverifikasi sebelum publikasi.
- GitHub Release 1.5.1 dipublikasikan sebagai Stable Latest setelah persetujuan eksplisit owner.
