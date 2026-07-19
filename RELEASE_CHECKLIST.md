# LiveFlow Studio Release Checklist

## Sebelum build

- Naikkan `info.productVersion` di `wails.json` mengikuti Semantic Versioning.
- Pastikan Supabase production hanya mengekspos RPC pemeriksaan username dan RLS aktif.
- Jalankan versi terbaru `supabase/auth.sql`; uji akun aktif, dinonaktifkan, dan kedaluwarsa.
- Pastikan tidak ada `service_role`, database password, cookie TikTok, atau credential test di source.
- Jalankan seluruh test pada Windows 10/11 x64.
- Uji Connect TikTok LIVE, gift combo, Event Simulator, OBS, Streamer.bot, Minecraft, audio lokal, media overlay, dan uninstall.
- Pastikan media dari pengujian tidak ikut dalam installer.

## Build

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1
```

Sebelum menjalankan build production, isi `LIVEFLOW_SIGNING_PFX` dan
`LIVEFLOW_SIGNING_PFX_PASSWORD` di environment proses yang aman. Script
menghasilkan installer dan ZIP di folder `release`, menandatangani aplikasi,
uninstaller, dan installer, lalu memverifikasi Authenticode serta checksum
SHA-256. Opsi `-AllowUnsigned` hanya boleh digunakan untuk build internal.

## Aktivasi pembeli

- Catat nama pembeli, email, tanggal pembelian, TikTok username, versi, dan status pembayaran.
- Normalisasi username menjadi huruf kecil tanpa `@`.
- Aktifkan username pada allowlist Supabase melalui dashboard Admin.
- Jangan pernah membagikan Supabase `service_role` key kepada pembeli.
- Login menggunakan akun uji dan pastikan RPC `get_my_tiktok_username` hanya mengembalikan mapping aktif yang belum kedaluwarsa.
- Kirim installer/ZIP dan checksum SHA-256 melalui kanal resmi.

## Code signing

Rilis komersial final wajib ditandatangani menggunakan sertifikat code-signing milik Walet Agensi. Sertifikat, password, dan private key tidak boleh disimpan di repository. Script release menandatangani executable sebelum dikemas, uninstaller saat dibuat oleh NSIS, lalu installer final menggunakan SHA-256 dan timestamp server tepercaya. Pastikan `release-manifest.json` mencatat `signed: true` sebelum distribusi.

## Setelah rilis

- Simpan salinan installer, checksum, source commit, dan database daftar pembeli untuk setiap versi.
- Jangan mengganti file installer setelah checksum dikirim.
- Untuk update, buat nomor versi baru dan installer baru.
- Dokumentasikan bug yang diketahui dan batas dukungan layanan pihak ketiga.
