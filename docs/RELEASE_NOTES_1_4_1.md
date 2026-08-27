# LiveFlow Studio 1.4.1

Versi 1.4.1 memperbaiki kemandirian Action effect, membuat binding akun tetap sah saat device yang sama berpindah IP, dan membuka updater langsung dari layar login.

## Action effect mandiri

- Setiap effect produksi dapat menjadi satu-satunya effect aktif dalam sebuah Action.
- **Play a Local Sound** dapat disimpan, diuji, dan dijalankan tanpa Overlay Screen atau effect pendamping.
- Effect yang dinonaktifkan sementara tidak lagi memblokir penyimpanan effect aktif karena konfigurasi atau asetnya belum tersedia.
- Editor hanya menampilkan durasi visual, screen, dan volume ketika effect aktif memang membutuhkannya.

## Device dan IP

- Satu email tetap terikat ke satu identitas instalasi LiveFlow Studio.
- Device yang sama dapat berpindah Wi-Fi, ISP, IP publik, atau VPN tanpa reset Admin.
- Hash IP terbaru diperbarui hanya setelah token device yang terikat berhasil diverifikasi.
- Device berbeda tetap ditolak sampai Admin menjalankan **Reset device binding**; berada pada IP yang sama tidak memberi akses ke device kedua.

## Update tanpa login

- Pemeriksaan update otomatis berjalan sebelum login Supabase.
- Dialog download dan pemasangan update tersedia dari layar login, termasuk untuk akun yang belum aktif atau sudah kedaluwarsa.
- Pembersihan cache installer lama berjalan saat startup dan tidak lagi menunggu login berhasil.
- Manifest Ed25519, high-water mark rilis, pembatasan host download, ukuran file, dan checksum SHA-256 tetap diverifikasi.

## Status server

- Schema Supabase produksi sudah menerapkan kebijakan device yang sama boleh berubah IP.
- Cloudflare Worker produksi sudah dideploy dengan pesan binding device yang sesuai.

## Catatan distribusi

- Source, installer, dan paket portable menggunakan versi 1.4.1.
- GitHub Release 1.4.1 disiapkan sebagai Stable Latest setelah persetujuan eksplisit owner.
- Paket belum memiliki Authenticode komersial; Windows dapat menampilkan `Unknown Publisher`.
