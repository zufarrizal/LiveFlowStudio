# LiveFlow Studio Release Checklist

## Sebelum build

- Naikkan `info.productVersion` di `wails.json` mengikuti Semantic Versioning.
- Pastikan Supabase production hanya mengekspos RPC pemeriksaan username dan RLS aktif.
- Pastikan tidak ada `service_role`, database password, cookie TikTok, atau credential test di source.
- Jalankan seluruh test pada Windows 10/11 x64.
- Uji Connect TikTok LIVE, gift combo, Event Simulator, OBS, Streamer.bot, Minecraft, audio lokal, media overlay, dan uninstall.
- Pastikan media dari pengujian tidak ikut dalam installer.

## Build

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1
```

Script menghasilkan installer dan ZIP di folder `release` serta memverifikasi binary Windows x64 dan checksum SHA-256.

## Aktivasi pembeli

- Catat nama pembeli, email, tanggal pembelian, TikTok username, versi, dan status pembayaran.
- Normalisasi username menjadi huruf kecil tanpa `@`.
- Aktifkan username pada allowlist Supabase melalui dashboard Admin.
- Jangan pernah membagikan Supabase `service_role` key kepada pembeli.
- Uji RPC `is_tiktok_username_allowed` dengan publishable key sebelum mengirim installer.
- Kirim installer/ZIP dan checksum SHA-256 melalui kanal resmi.

## Code signing

Rilis komersial final sebaiknya ditandatangani menggunakan sertifikat code-signing milik Walet Agensi. Sertifikat dan private key tidak boleh disimpan di repository. Setelah sertifikat tersedia, tandatangani executable sebelum dimasukkan ke installer, lalu tandatangani installer dan gunakan timestamp server tepercaya.

Sampai code signing diterapkan, manifest rilis mencatat `signed: false` dan Windows SmartScreen masih dapat menampilkan peringatan.

## Setelah rilis

- Simpan salinan installer, checksum, source commit, dan database daftar pembeli untuk setiap versi.
- Jangan mengganti file installer setelah checksum dikirim.
- Untuk update, buat nomor versi baru dan installer baru.
- Dokumentasikan bug yang diketahui dan batas dukungan layanan pihak ketiga.
