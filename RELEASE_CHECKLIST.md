# LiveFlow Studio Release Checklist

## GitHub update channel

- Source repository tetap private; hanya installer, ZIP, manifest, checksum, dan release notes yang boleh masuk ke repository publik `zufarrizal/LiveFlowStudio-Releases`.
- Setelah `build-installer.bat` berhasil, publikasikan dengan `powershell -ExecutionPolicy Bypass -File .\scripts\publish-github-release.ps1`.
- Jangan mengganti aset release lama. Setiap update wajib memakai versi dan tag baru agar updater dapat membandingkan versi dengan aman.

## Sebelum build

- Naikkan `info.productVersion` di `wails.json` dan `version` di `frontend/package.json` mengikuti Semantic Versioning; build harus gagal jika nilainya berbeda.
- Pastikan Supabase production hanya mengekspos RPC pemeriksaan username dan RLS aktif.
- Jalankan versi terbaru `supabase/auth.sql`; uji akun aktif, dinonaktifkan, dan kedaluwarsa.
- Pastikan tidak ada `service_role`, database password, cookie TikTok, atau credential test di source.
- Jalankan seluruh test pada Windows 10/11 x64.
- Uji Connect TikTok LIVE, gift combo, Event Simulator, OBS, Streamer.bot, Minecraft, audio lokal, media overlay, Overlay Gallery, dan uninstall.
- Pastikan Event Simulator menghasilkan `Queued`, `Running`, dan `Success/Failed/Cancelled` di Live Execution Log tanpa masuk ke Raw Audit Log.
- Uji Action dengan lebih dari satu efek: kegagalan satu efek harus terlihat jelas dan tidak boleh menghentikan efek lain.
- Putuskan Cloudflare sementara untuk memastikan retry overlay dibatasi tiga kali; pastikan pergantian room membatalkan retry sesi lama.
- Uji bahwa Specific Gift mengalahkan Minimum coin, hanya satu Event gift menang, dan priority memilih satu rule dalam kategori yang sama.
- Export dari akun A lalu import ke akun B; pastikan `appVersion` sesuai versi build, format arsip terbaru dipakai, username/URL/credential akun B tidak berubah, dan referensi Action/Event/Timer/Goal/Event List Box tetap valid.
- Pastikan Goal, Goal Settings, Overlay Gallery, dan Event List Box dipulihkan, tetapi progress Goal sesi tidak ikut. Uji juga satu file lama `formatVersion: 1` agar tetap dapat diimpor tanpa menimpa konfigurasi overlay baru.
- Uji Gift Feed, Chat, Top Gifter, dan Top Liker melalui tombol Test serta event LIVE nyata; pastikan state session direset saat LIVE baru dimulai.
- Pastikan media dari pengujian tidak ikut dalam installer.

## Build

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1
```

Untuk memverifikasi seluruh target lokal sebelum distribusi:

```powershell
.\build-portable.bat --no-pause
.\build-admin.bat --no-pause
.\build-installer.bat --no-pause
```

Script menghasilkan installer dan ZIP portable di folder `release`, memverifikasi
binary, dan membuat checksum SHA-256. Sebelum publish, buka arsip dan pastikan
`LiveFlowStudio.exe` berada langsung di dalam ZIP; ZIP tidak boleh hanya berisi
installer. Tanpa konfigurasi sertifikat, release dibuat
unsigned dan `release-manifest.json` mencatat `signed: false`. Jika
`LIVEFLOW_SIGNING_CERT_THUMBPRINT` menunjuk sertifikat code-signing dengan private
key di `Cert:\CurrentUser\My`, script akan menandatangani release secara otomatis
dan memverifikasi Authenticode tanpa menaruh password PFX pada command line.

## Aktivasi pembeli

- Catat nama pembeli, email, tanggal pembelian, TikTok username, versi, dan status pembayaran.
- Normalisasi username menjadi huruf kecil tanpa `@`.
- Buat atau aktifkan mapping username pada `liveflow_accounts` melalui aplikasi Admin.
- Jangan pernah membagikan Supabase `service_role` key kepada pembeli.
- Login menggunakan akun uji dan pastikan RPC `get_my_tiktok_username` hanya mengembalikan mapping aktif yang belum kedaluwarsa.
- Kirim installer/ZIP dan checksum SHA-256 melalui kanal resmi.

## Code signing (opsional)

Code signing dapat ditambahkan ketika sertifikat tersedia. Sertifikat, password,
dan private key tidak boleh disimpan di repository. Untuk release unsigned,
informasikan bahwa Windows mungkin menampilkan `Unknown Publisher` atau
SmartScreen. Selalu cocokkan installer dengan `SHA256SUMS.txt` dan periksa nilai
`signed` di `release-manifest.json` sebelum distribusi.

## Setelah rilis

- Simpan salinan installer, checksum, source commit, dan database daftar pembeli untuk setiap versi.
- Jangan mengganti file installer setelah checksum dikirim.
- Untuk update, buat nomor versi baru dan installer baru.
- Dokumentasikan bug yang diketahui dan batas dukungan layanan pihak ketiga.
