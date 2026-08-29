# LiveFlow Studio Release Checklist

## GitHub update channel

- Source repository tetap private; hanya installer, ZIP, manifest, envelope signature, checksum, dan release notes yang boleh masuk ke repository publik `zufarrizal/LiveFlowStudio-Releases`.
- Setelah `build-installer.bat` berhasil, publikasikan dengan `powershell -ExecutionPolicy Bypass -File .\scripts\publish-github-release.ps1`.
- Jangan mengganti aset release lama. Setiap update wajib memakai versi dan tag baru agar updater dapat membandingkan versi dengan aman.

## Sebelum build

- Naikkan `info.productVersion` di `wails.json` dan `version` di `frontend/package.json` mengikuti Semantic Versioning; build harus gagal jika nilainya berbeda.
- Pastikan Supabase production hanya memberi client akses ke RPC owner-scoped untuk claim device, pencatatan hash IP, status akun, pembacaan username, dan perubahan username; direct table writes tetap ditolak dan RLS aktif.
- Jalankan versi terbaru `supabase/auth.sql`; uji akun aktif, dinonaktifkan, kedaluwarsa, first claim atomik, akses ulang pada device yang sama setelah IP berubah, penolakan device berbeda meskipun IP sama, username unik, perubahan username sendiri, serta reset atomik yang mencabut token instalasi lama.
- Pastikan tidak ada `service_role`, database password, cookie TikTok, atau credential test di source.
- Jalankan `go run .\cmd\update-signing-key status`; cocokkan public key dan `keyId` dengan keyring produksi yang telah direview. Jangan menjalankan `init` jika credential sudah ada.
- Pastikan backup terenkripsi tersedia sesuai key ceremony. Jangan mencetak, menyalin ke clipboard bersama, atau menyimpan seed/private key di workspace.
- Jalankan seluruh test pada Windows 10/11 x64.
- Uji Connect TikTok LIVE, gift combo, Event Simulator, OBS, Streamer.bot, Minecraft, audio lokal saat jendela aktif dan diminimize, media overlay, Overlay Gallery, dan uninstall.
- Uji pergantian TikTok username saat offline dan saat room aktif; pastikan room username lama menerima `stream.end`, konfigurasi `user_id` tetap sama, dan katalog/watcher berpindah ke username baru.
- Uji login pada instalasi lain ditolak, lalu jalankan Reset device binding dari LiveFlow Admin dan pastikan token instalasi lama tidak dapat mengklaim ulang akun. Pastikan perubahan Wi-Fi, ISP, IP publik, atau VPN pada instalasi yang sama tidak memerlukan reset.
- Uji bridge Host Coins Counter pada loopback: snapshot, replay setelah reconnect, lifecycle room, gift final, sequence/deduplikasi, serta penolakan request tanpa bearer token.
- Uji placeholder Minecraft untuk TikTok, Saweria, gift, dan MediaShare pada posisi command yang berbeda; pastikan line break/control character, URL media kosong, dan YouTube ID tidak valid ditolak.
- Uji gift combo `x1 -> x3`, satu update delta lebih dari satu, Action dengan cooldown aktif, dan combo yang lebih besar daripada Queue Limit Overlay; jumlah eksekusi harus tetap sama dengan delta combo tanpa melewati batas keselamatan dispatcher.
- Uji checkbox global **Add 0.5 delay** di atas tabel Actions pada setiap preset. Tanpa delay tambahan, seluruh Repeat Gift Combo tidak boleh menunggu 0,5 detik; saat aktif, seluruh Action combo memakai pacing 0,5 detik. Action visual tetap menunggu durasi visualnya agar tidak bertumpuk.
- Uji **Test runs** pada nilai 1, beberapa pengulangan, dan batas 100; satu batch yang sudah diterima harus tetap menyelesaikan seluruh jumlah tanpa dibatasi cooldown yang dibuat oleh run pertama.
- Uji **Gift count** pada nilai 1, 3, dan batas 100. Pastikan seluruh input memakai viewer serta combo group yang sama, interval antar-gift selalu acak dalam rentang 0,2-1,0 detik, Action Repeat Gift Combo berjalan sesuai count, dan Action biasa hanya sekali.
- Minimize aplikasi selama beberapa Action berjalan, pulihkan jendela, lalu pastikan Live Execution Log melakukan resync ke 15 job terbaru tanpa duplikasi atau penurunan status terminal.
- Pastikan Event Simulator menghasilkan `Queued`, `Running`, dan `Success/Failed/Cancelled` di Live Execution Log tanpa masuk ke Raw Audit Log.
- Uji Action dengan lebih dari satu efek: kegagalan satu efek harus terlihat jelas dan tidak boleh menghentikan efek lain.
- Putuskan Cloudflare sementara untuk memastikan retry overlay dibatasi tiga kali; pastikan pergantian room membatalkan retry sesi lama.
- Uji bahwa Specific Gift mengalahkan Minimum coin, hanya satu Event gift menang, dan priority memilih satu rule dalam kategori yang sama.
- Export dari akun A lalu import ke akun B; pastikan `appVersion` sesuai versi build, `formatVersion: 4` dipakai, username/URL/credential akun B tidak berubah, dan referensi Action/Event/Goal/Event List Box tetap valid. Uji juga satu arsip lama yang memiliki field `timers`; data tersebut harus diabaikan tanpa merusak referensi lain.
- Pastikan Goal, Goal Settings, Overlay Gallery, Event List Box termasuk opsi **Hide boxes**/**Hide text**, dan setting global Repeat Gift Combo Delay dipulihkan, tetapi progress Goal sesi tidak ikut. Uji juga file lama `formatVersion: 1`, `formatVersion: 2`, dan `formatVersion: 3` agar tetap dapat diimpor dengan aman; opsi Event List Box yang tidak tersedia harus memakai default terlihat.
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
binary, membuat manifest schema v1 beserta signature Ed25519, dan membuat checksum
SHA-256. Sebelum publish, buka arsip dan pastikan
`LiveFlowStudio.exe` berada langsung di dalam ZIP; ZIP tidak boleh hanya berisi
installer. Pastikan `release-manifest-signatures.json` tersedia dan perintah berikut
lulus sebelum publikasi:

```powershell
go run .\cmd\update-signing-key verify --manifest .\release\LiveFlowStudio-<version>\release-manifest.json --signature .\release\LiveFlowStudio-<version>\release-manifest-signatures.json
```

Tanpa konfigurasi sertifikat Authenticode, installer dibuat
unsigned dan `release-manifest.json` mencatat `authenticodeSigned: false`. Jika
`LIVEFLOW_SIGNING_CERT_THUMBPRINT` menunjuk sertifikat code-signing dengan private
key di `Cert:\CurrentUser\My`, script akan menandatangani release secara otomatis
dan memverifikasi Authenticode tanpa menaruh password PFX pada command line.

Manifest signing tetap wajib. Build lokal memakai credential
`LiveFlowStudio/UpdateSigningKey/v1`; workflow memakai encrypted secret
`LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY` dan harus gagal jika secret kosong. Pastikan
field manifest menggunakan schema v1 flat, `channel: stable`, sequence SemVer yang
benar, nama/ukuran/hash lowercase installer dan ZIP portable yang aktual, serta timestamp UTC.

Untuk release bootstrap pertama dari 1.2.1, Authenticode valid tetap menjadi pilihan
utama. Jika sertifikat belum tersedia, kirim reinstall manual lewat kanal owner yang
autentik dan verifikasi checksum di luar repository release. Mode aman default memakai
`-ManualBootstrapPrerelease`. Khusus 1.3.0, owner telah menyetujui pengecualian satu kali
`-AllowUnsignedBootstrapLatest`; script menolak switch tersebut untuk versi lain. Walaupun
1.3.0 menjadi Latest, pengguna 1.2.1 tetap diarahkan melakukan instalasi manual karena
updater lama belum dapat mengautentikasi signature Ed25519.

Khusus versi 1.3.2, 1.4.0, 1.4.1, dan 1.4.2, owner telah menyetujui release unsigned sebagai stable Latest
melalui switch `-AllowUnsignedStableLatest`; publisher menolak switch tersebut untuk versi
unsigned lain. Manifest Ed25519, checksum, build, smoke test, source `main` yang sudah sama
dengan `origin/main`, dan aset publik tetap wajib diverifikasi. Pengguna 1.2.1 tetap diarahkan
melakukan instalasi manual karena updater lama belum dapat mengautentikasi signature Ed25519.

## Aktivasi pembeli

- Catat nama pembeli, email, tanggal pembelian, TikTok username, versi, dan status pembayaran.
- Normalisasi username menjadi huruf kecil tanpa `@`.
- Buat atau aktifkan akun pada `liveflow_accounts` melalui aplikasi Admin, lalu pastikan username awal sudah dinormalisasi dan unik.
- Jangan pernah membagikan Supabase `service_role` key kepada pembeli.
- Login menggunakan akun uji pada instalasi yang disetujui; pastikan first claim berhasil dan akses ulang tetap berhasil ketika IP publik berubah pada device yang sama.
- Pastikan instalasi lain ditolak meskipun memakai IP yang sama. Setelah Reset device binding di LiveFlow Admin, pastikan token lama tetap dicabut dan instalasi baru dapat melakukan claim.
- Ubah username melalui Setup; pastikan username duplikat ditolak, username baru terbaca oleh account access, dan URL Overlay berbasis username diperbarui pada OBS/TikTok LIVE Studio.
- Kirim installer/ZIP dan checksum SHA-256 melalui kanal resmi.

## Authenticode signing (opsional)

Code signing dapat ditambahkan ketika sertifikat tersedia. Sertifikat, password,
dan private key tidak boleh disimpan di repository. Untuk release unsigned,
informasikan bahwa Windows mungkin menampilkan `Unknown Publisher` atau
SmartScreen. Selalu cocokkan installer dengan `SHA256SUMS.txt` dan periksa nilai
`authenticodeSigned` di `release-manifest.json` sebelum distribusi. Authenticode
tidak menggantikan signature Ed25519 pada manifest.

## Update manifest signing (wajib)

- `init` hanya untuk bootstrap baru dan wajib menolak overwrite credential lama.
- `status` hanya boleh menampilkan public key dan `keyId`; private key tidak boleh masuk terminal atau log.
- `configure-ci` hanya dijalankan setelah persetujuan eksplisit; seed dikirim ke secret repository source yang tetap melalui stdin GitHub CLI, bukan argumen atau file.
- `sign` harus membaca environment secret sebagai prioritas, lalu credential lokal, dan menandatangani exact bytes manifest UTF-8 tanpa BOM.
- `sign --append` hanya boleh menambah key rotasi setelah signature produksi lama diverifikasi; envelope ditulis ulang secara atomik.
- `verify` wajib lulus menggunakan embedded production keyring sebelum `gh release create`.
- Publish script wajib menghitung ulang ukuran/hash installer serta hash ZIP dan mencocokkannya dengan manifest serta `SHA256SUMS.txt`.
- Rotasi harus overlap: distribusikan public key baru terlebih dahulu, pertahankan key lama, buat release transisi dual-signature dengan `--append`, lalu pindahkan signer.
- Backup/rotasi signing key tidak mereset password atau sesi pelanggan.

## Setelah rilis

- Simpan salinan installer, manifest, envelope signature, checksum, source commit, public `keyId`, dan database daftar pembeli untuk setiap versi.
- Jangan mengganti file installer setelah checksum dikirim.
- Untuk update, buat nomor versi baru dan installer baru.
- Dokumentasikan bug yang diketahui dan batas dukungan layanan pihak ketiga.
