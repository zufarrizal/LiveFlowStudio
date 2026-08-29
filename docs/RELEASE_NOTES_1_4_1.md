# LiveFlow Studio 1.4.1

Versi 1.4.1 memperbaiki kemandirian Action effect, membuat binding akun tetap sah saat device yang sama berpindah IP, dan membuka updater langsung dari layar login.

## Action effect mandiri

- Setiap effect produksi dapat menjadi satu-satunya effect aktif dalam sebuah Action.
- **Play a Local Sound** dapat disimpan, diuji, dan dijalankan tanpa Overlay Screen atau effect pendamping.
- Effect yang dinonaktifkan sementara tidak lagi memblokir penyimpanan effect aktif karena konfigurasi atau asetnya belum tersedia.
- Editor hanya menampilkan durasi visual, screen, dan volume ketika effect aktif memang membutuhkannya.

## Device dan jaringan

- Satu email tetap terikat ke satu identitas instalasi LiveFlow Studio.
- Device yang sama dapat berpindah Wi-Fi, ISP, atau VPN tanpa reset Admin.
- Perubahan jaringan tetap aman selama aplikasi berjalan pada instalasi yang sudah diverifikasi.
- Device berbeda tetap ditolak sampai Admin menjalankan **Reset device binding**.

## Update tanpa login

- Pemeriksaan update otomatis berjalan sebelum login.
- Dialog download dan pemasangan update tersedia dari layar login, termasuk untuk akun yang belum aktif atau sudah kedaluwarsa.
- Pembersihan cache installer lama berjalan saat startup dan tidak lagi menunggu login berhasil.
- Informasi rilis bertanda tangan, perlindungan rollback, sumber download, ukuran file, dan checksum tetap diverifikasi.

## Status layanan

- Layanan akun produksi sudah menerapkan kebijakan perubahan jaringan untuk device yang sama.
- Layanan online produksi sudah menggunakan pesan verifikasi device yang sesuai.

## Catatan distribusi

- Source, installer, dan paket portable menggunakan versi 1.4.1.
- GitHub Release 1.4.1 disiapkan sebagai Stable Latest setelah persetujuan eksplisit owner.
- Paket belum memiliki Authenticode komersial; Windows dapat menampilkan `Unknown Publisher`.
