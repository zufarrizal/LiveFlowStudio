# Cloud Overlay LiveFlow Studio

Status: publisher Go, Durable Object, dan subscriber browser Cloudflare sudah diterapkan serta dideploy ke production.

## URL production

```text
https://liveflow-overlay.liveflowstudio.workers.dev/<overlay-id-8-digit>/screen/<1-8>
```

Contoh:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/48372615/screen/1
```

Goal Overlay memakai Worker yang sama dengan URL per Overlay ID dan metric:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/<overlay-id-8-digit>/goal/<metric>
```

Metric yang tersedia: `likes`, `shares`, `follows`, `viewers`, `coins`, `subscribers`, `custom1`, `custom2`, dan `custom3`.

Contoh:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/48372615/goal/likes
```

Overlay Gallery memakai URL per Overlay ID dan jenis Widget:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/<overlay-id-8-digit>/widget/<nama-overlay>
```

Jenis Widget yang tersedia: `gift-feed`, `chat`, `top-gifter`, dan `top-liker`.

URL Widget production tidak memakai query parameter. Warna, background, accent, jumlah item, dan status aktif dikirim oleh aplikasi melalui publisher realtime sehingga URL Browser Source tetap permanen. Font dan ukuran teks dibuat tetap agar konsisten.

Tambahkan `?demo=1` hanya untuk pengujian visual mandiri. URL permanen di TikTok LIVE Studio tidak menggunakan parameter demo atau debug.

## Alur runtime

```text
TikTok LIVE / Event Simulator
    -> Backend Go desktop
    -> Action Engine
       -> efek PC dijalankan lokal
       -> efek visual dikirim melalui WebSocket publisher Cloudflare
       -> progres Goal disimpan di SQLite lalu sync/delta dikirim ke Cloudflare
    -> Durable Object per Overlay ID
    -> WebSocket subscriber Screen / Goal / Widget
    -> TikTok LIVE Studio / OBS
```

Efek visual yang masuk cloud overlay:

- Show Animation
- Show Picture / GIF
- Play Video File
- Play YouTube Video
- Show Alert (User + Text)

Audio, Minecraft, keystroke, OBS command, Streamer.bot, dan integrasi PC lainnya tetap berjalan di aplikasi lokal.

## Event dan database

- Payload Action dikirim sementara melalui WebSocket publisher Cloudflare.
- Overlay menerima payload melalui WebSocket subscriber Cloudflare.
- Raw event TikTok dan execution history tidak dimasukkan ke SQLite maupun tabel event Supabase.
- Koneksi dipisahkan berdasarkan Overlay ID dan screen: `/ws/overlays/<overlay-id>/screens/<1-8>`.
- Koneksi Goal dipisahkan berdasarkan Overlay ID dan metric: `/ws/overlays/<overlay-id>/goals/<metric>`.
- Koneksi Widget dipisahkan berdasarkan Overlay ID dan jenis: `/ws/overlays/<overlay-id>/widgets/<kind>`.
- Konfigurasi dan nilai Goal disimpan di SQLite lokal; raw event TikTok tetap tidak disimpan.
- Konfigurasi Widget disimpan di SQLite lokal per Supabase `user_id`; daftar Gift Feed, Chat, Top Gifter, dan Top Liker hanya menjadi state sesi sementara.
- Initial Goal sync dikirim ketika publisher terhubung. Durable Object menyimpan state Goal terakhir dan langsung memberikannya kepada browser source yang baru dibuka.
- Antrean overlay hanya hidup di memori halaman browser.

## Mode akses saat ini

Aplikasi desktop memakai Supabase Auth email/password. JWT `session_id` menentukan satu sesi aktif per akun; login yang lebih baru menggantikan sesi sebelumnya. Worker memverifikasi access token, sesi aktif, dan Overlay ID melalui RPC owner-scoped. Overlay ID adalah identifier routing publik 8 digit yang stabil dan tidak berubah saat TikTok username diganti. Browser Screen, Goal, dan Widget hanya menjadi subscriber WebSocket publik dan tidak menerima token publisher.
Secret key atau `service_role` tidak dimasukkan ke repository, frontend, Worker, ataupun executable desktop. `SUPABASE_URL` dan publishable key pada `wrangler.jsonc` hanya menjadi konfigurasi koneksi Worker untuk memverifikasi publisher; data akun tetap berada di Supabase.

## Rancangan runtime Cloudflare

Jalur data Goal dan Screen telah dipindahkan ke Cloudflare Worker + Durable Object. Supabase digunakan untuk autentikasi, sesi aktif, dan mapping Overlay ID publisher, bukan untuk menyimpan raw event TikTok.

```text
Aplikasi lokal
    -> hanya mengirim state atau job yang berubah
    -> Cloudflare Worker
    -> Durable Object per Overlay ID
       -> state Goal terbaru
       -> WebSocket per Goal metric
        -> WebSocket per nomor Screen
        -> WebSocket per jenis Widget
    -> halaman overlay di OBS / TikTok LIVE Studio
```

### Prinsip sinkronisasi

- Jangan mengambil atau mengirim seluruh data pada setiap perubahan.
- Lakukan initial sync satu kali ketika aplikasi desktop mulai terhubung.
- Setelah initial sync, kirim hanya delta atau item yang berubah.
- Ketika WebSocket reconnect, kirim state terbaru yang relevan satu kali.
- Heartbeat WebSocket hanya menjaga koneksi dan tidak membawa seluruh payload.
- `publisherSessionId`/`sessionId` dan `sequence` dipakai untuk urutan pesan dari satu instance aplikasi.
- `roomId` TikTok dipakai sebagai batas sesi LIVE. Reconnect ke room yang sama mempertahankan state; aktivasi room baru mereset progres transient dan menolak update terlambat dari room sebelumnya.
- URL subscriber tetap berdasarkan username agar alamat OBS dan TikTok LIVE Studio tidak berubah ketika `roomId` berganti.
- Raw event TikTok dan riwayat eksekusi tetap tidak disimpan di cloud.

### Goal Overlay

Goal merupakan state yang harus tersedia ketika browser source baru dibuka.

- Saat aplikasi desktop terhubung, kirim satu snapshot seluruh Goal sebagai `goals.sync`.
- Setelah itu kirim hanya Goal yang berubah sebagai `goal.update`.
- URL `/username/goal/likes` hanya menerima state untuk metric `likes`, bukan seluruh Goal.
- Halaman editor Goal Overlays lokal membaca seluruh Goal dari SQLite satu kali ketika halaman dibuka, lalu menerima delta real-time.
- Ketika overlay reconnect, Durable Object langsung mengirim state metric terbaru.
- Tidak perlu polling snapshot seluruh Goal setiap 15 detik setelah jalur Cloudflare ini aktif.
- Durable Object cukup menyimpan state Goal terakhir, bukan histori. State utama tetap berada di SQLite lokal.

Contoh delta Goal:

```json
{
  "type": "goal.update",
  "username": "waletagensi",
  "metric": "likes",
  "current": 65,
  "target": 100,
  "roomId": "tiktok-room-id",
  "sessionId": "publisher-session-id",
  "sequence": 42
}
```

### Overlay Screen

Screen berisi job visual sementara dan tidak memerlukan initial state seluruh Screen.

- Action untuk Screen 1 hanya dikirim ke channel Screen 1.
- Screen lain tidak menerima atau mengambil job tersebut.
- Browser source yang baru dibuka mulai dari keadaan kosong dengan status `Ready`.
- Action lama tidak dimainkan ulang ketika browser source reconnect.
- Antrean pemutaran tetap berada di memori browser source.
- Durable Object hanya meneruskan job baru ke WebSocket Screen yang sesuai.
- Jika reliabilitas tambahan diperlukan, job dapat memakai ID dan acknowledgment tanpa menyimpan histori event.

Status Screen pada aplikasi desktop berasal dari koneksi realtime Cloudflare:

- `Offline`: publisher aplikasi tidak terhubung ke Worker.
- `Waiting`: publisher terhubung, tetapi belum ada browser source untuk Screen tersebut.
- `Ready`: minimal satu browser source terhubung dan antrean kosong.
- `Queued`: browser source memiliki Action yang menunggu.
- `Playing`: browser source sedang menjalankan Action; jumlah antrean tetap ditampilkan bila ada.

Browser source mengirim `screen.state` setiap kali kondisi antrean berubah. Durable Object menggabungkan status bila Screen yang sama dibuka pada lebih dari satu browser source, lalu mengirim `screen.status` kembali ke publisher desktop.

Contoh job Screen:

```json
{
  "type": "screen.job",
  "username": "waletagensi",
  "screen": 1,
  "jobId": "execution-job-id",
  "duration": 5,
  "effects": ["alert"],
  "roomId": "tiktok-room-id",
  "sessionId": "publisher-session-id",
  "sequence": 108
}
```

### Overlay Gallery Widgets

Widget menampilkan data sesi LIVE tanpa menyimpan raw event sebagai histori:

- Gift Feed menyimpan daftar gift terbaru sampai batas `maxItems`.
- Chat menyimpan komentar terbaru sampai batas `maxItems`.
- Top Gifter mengakumulasi coin per pengguna selama sesi aktif.
- Top Liker mengakumulasi likes per pengguna selama sesi aktif.
- `widgets.reset` menghapus state ketika sesi LIVE baru dimulai.
- `widgets.config` dan `widget.config` mengirim status aktif serta konfigurasi warna, background, accent, dan jumlah item; setting utama tetap berada di SQLite lokal.
- Browser baru menerima snapshot state Widget yang relevan dari Durable Object, bukan seluruh data aplikasi.

### Endpoint dan channel target

```text
WS   /ws/overlays/<overlay-id>/publisher
WS   /ws/overlays/<overlay-id>/goals/<metric>
WS   /ws/overlays/<overlay-id>/screens/<1-8>
WS   /ws/overlays/<overlay-id>/widgets/<gift-feed|chat|top-gifter|top-liker>
HTTP /<overlay-id>/media/video/<asset-id>
HTTP /<overlay-id>/media/picture/<asset-id>
```

Aplikasi desktop mengirim `goals.sync`, `goal.update`, `overlay.job`, `overlay.clear`, `widgets.config`, `widget.config`, `widget.event`, `widget.snapshot`, `widget.test`, `widgets.reset`, dan respons media melalui WebSocket publisher. Koneksi publisher memakai access token Supabase dari sesi pengguna; token tidak ditaruh di URL overlay dan tidak boleh dicatat di log.

### Urutan migrasi dari Supabase Realtime

1. Tambahkan Durable Object dan endpoint publisher pada Worker.
2. Tambahkan autentikasi publisher per Overlay ID dan sesi Supabase aktif.
3. Buat WebSocket Goal dan Screen pada Worker.
4. Ubah aplikasi desktop agar melakukan `goals.sync` sekali dan mengirim delta berikutnya.
5. Ubah halaman cloud overlay agar berlangganan WebSocket Cloudflare. Selesai di kode.
6. Tambahkan reconnect, initial state, `sessionId`, `sequence`, dan deduplikasi `jobId`. Selesai di kode.
7. Setelah deployment production terverifikasi, hapus publisher Supabase Realtime lama dari aplikasi. Selesai di kode; publisher dan subscriber overlay tidak lagi memakai Supabase Realtime.
8. Pertahankan Supabase hanya untuk Auth dan satu tabel `liveflow_accounts` sebagai otorisasi sesi, username, dan Overlay ID.

### Status implementasi

- Tahap 1 selesai: binding SQLite Durable Object per Overlay ID, route health, WebSocket publisher, WebSocket Goal, WebSocket Screen, WebSocket Widget, autentikasi publisher, penyimpanan state Goal/Widget terbaru, dan broadcast job Screen.
- Tahap 2 selesai di kode: publisher WebSocket backend Go, reconnect dengan backoff, heartbeat, perubahan username tanpa perubahan Overlay ID, initial `goals.sync`, delta `goal.update`, `overlay.job`, dan `overlay.clear`.
- Subscriber browser Screen, Goal, dan Widget selesai dipindahkan ke WebSocket Cloudflare, termasuk reconnect, heartbeat, initial Goal/Widget state, `sessionId`, `sequence`, dan deduplikasi `jobId` pada antrean Screen.
- Supabase Auth selesai di kode: login email/password invite-only, pemulihan sesi otomatis, refresh token di Windows Credential Manager, satu sesi aktif per akun, serta username aktif yang dapat diubah pengguna tanpa mengganti Overlay ID.
- Worker memverifikasi access token Supabase lalu memanggil RPC menggunakan JWT user untuk memvalidasi `session_id` dan Overlay ID. `service_role` tidak digunakan.
- Aplikasi desktop memasok access token Supabase tersebut ke publisher secara otomatis. Tidak ada fallback publisher token atau secret pada URL overlay.
- Bundle browser production, publisher terautentikasi, WebSocket Screen/Goal/Widget, Goal, Widget test, dan Action Screen sudah diverifikasi oleh test otomatis. Publisher Supabase Realtime lama telah dihapus dari runtime desktop.

## Media cloud

### Target: media lokal tanpa Supabase Storage

Picture/GIF, audio, dan video tetap disimpan di komputer pengguna. File tidak diunggah permanen ke Supabase Storage. Cloudflare Worker + Durable Object bertindak sebagai relay sementara agar media lokal dapat dibuka melalui URL HTTPS `workers.dev`.

Contoh URL publik:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/<overlay-id>/media/<video|picture>/<asset-id>
```

URL hanya memakai `asset-id`; nama folder dan lokasi file asli pada komputer tidak boleh dikirim ke browser atau dicatat di log Cloudflare.

### Alur pengiriman media

```text
Cloud Overlay / TikTok Studio
    -> GET workers.dev/<overlay-id>/media/<asset-id>
    -> Worker meneruskan permintaan ke Durable Object Overlay ID
    -> Durable Object mengirim media.request melalui WebSocket publisher
    -> Aplikasi Go membaca file lokal berdasarkan asset-id
    -> Aplikasi mengirim metadata dan potongan base64 berukuran maksimal 1 MB melalui WebSocket
    -> Worker meneruskan range video atau menyatukan seluruh potongan Picture/GIF
    -> Worker mengirim response HTTPS ke overlay
```

Aplikasi desktop membuka satu koneksi publisher keluar melalui `wss://`. Karena koneksi berasal dari aplikasi menuju Cloudflare, pengguna tidak perlu membuka port router, memasang `cloudflared`, memiliki domain sendiri, atau menjalankan aplikasi tambahan.

### Kontrak publisher media

Pesan permintaan dari Durable Object ke aplikasi:

```json
{
  "type": "media.request",
  "requestId": "unique-request-id",
  "kind": "video",
  "assetId": "local-asset-id",
  "range": "bytes=0-1048575",
  "maxBytes": 1048576
}
```

Balasan metadata dari aplikasi:

```json
{
  "type": "media.response",
  "requestId": "unique-request-id",
  "status": 206,
  "contentType": "video/mp4",
  "contentRange": "bytes 0-1048575/7340032",
  "data": "base64-encoded-chunk"
}
```

Setiap respons dikaitkan ke `requestId`. Potongan video diteruskan sebagai response range; potongan Picture/GIF disatukan hingga maksimum 25 MB sebelum dikirim ke browser.

### Ketentuan video dan audio

- Worker harus mendukung header HTTP `Range` dan response `206 Partial Content` supaya video dapat diputar, dicari, dan dilanjutkan oleh browser.
- Response media harus mengirim `Content-Type`, `Content-Length`, `Accept-Ranges`, dan `Content-Range` yang benar.
- Terapkan ukuran chunk, batas jumlah stream bersamaan, timeout, pembatalan request, dan respons yang jelas ketika aplikasi sedang offline.
- Gunakan `Cache-Control: no-store` untuk tahap awal agar media tidak tersimpan permanen di edge cache.
- Audio yang memang dijalankan langsung oleh aplikasi desktop tidak perlu melewati overlay. Relay audio hanya digunakan jika audio harus terdengar dari browser overlay.

### Keamanan

- Koneksi publisher memakai access token Supabase dari sesi aplikasi dan token tidak diletakkan pada URL overlay. Supabase Auth adalah satu-satunya autentikasi publisher.
- Durable Object hanya menerima satu publisher aktif yang sah untuk username tersebut.
- Validasi `asset-id`, jenis media, ukuran file, range, origin, dan jumlah request.
- Jangan menerima path file dari browser. Pemetaan `asset-id` ke path hanya berada di SQLite/aplikasi lokal.
- Gunakan `requestId`, `sessionId`, sequence, dan masa berlaku permintaan untuk mencegah replay atau respons tertukar.

### Batasan operasional

- Aplikasi desktop harus tetap berjalan dan terhubung ke internet selama media digunakan.
- Kecepatan pemutaran bergantung pada kecepatan upload komputer pengguna.
- Media dikirim kembali setiap kali diminta dan tidak tersedia saat aplikasi offline.
- Cloudflare Workers dan Durable Objects tetap memiliki batas request, durasi, WebSocket, dan bandwidth sesuai paket Cloudflare yang dipakai.
- Untuk file besar atau penonton banyak, penyimpanan objek seperti R2 dapat menjadi opsi lanjutan, tetapi tidak diwajibkan untuk rancangan awal.

### Kebutuhan implementasi

Tidak ada aplikasi tambahan yang perlu dipasang oleh pembeli. Dukungan publisher WebSocket, pembacaan file, chunking, Range, reconnect, dan autentikasi dikompilasi langsung ke `LiveFlowStudio.exe`.

Pengembang tetap perlu:

1. Menambahkan Durable Object, route media, dan binding pada konfigurasi Worker.
2. Memakai access token Supabase milik sesi aplikasi sebagai autentikasi publisher; tidak diperlukan publisher secret manual di Cloudflare.
3. Menambahkan publisher WebSocket dan registry asset lokal pada backend Go.
4. Mengubah renderer cloud agar URL media menggunakan route HTTPS `workers.dev`.
5. Menguji Picture/GIF, video seek, reconnect, aplikasi offline, dan beberapa request bersamaan.

### Status relay video dan Picture/GIF

- Route `/<overlay-id>/media/video/<asset-id>` sudah diterapkan pada Worker.
- Durable Object meminta byte range video melalui koneksi publisher yang terautentikasi.
- Backend Go hanya membaca nama asset video hash yang valid dari direktori media lokal.
- Setiap response dibatasi maksimal 1 MB dan dikembalikan sebagai HTTP `206 Partial Content` dengan `Content-Range`.
- Video tidak diunggah atau disimpan permanen di Supabase maupun Cloudflare.
- Route `/<overlay-id>/media/picture/<asset-id>` sudah diterapkan untuk PNG, JPG/JPEG, GIF, dan WebP.
- Backend Go mengirim potongan Picture/GIF maksimal 1 MB; Worker menyatukannya hingga batas 25 MB sebelum mengirim file lengkap ke browser.
- Picture/GIF tidak diunggah atau disimpan permanen di Supabase maupun Cloudflare.

## Verifikasi

- Unit test Go publisher menggunakan server mock.
- Unit test TypeScript memvalidasi route, payload, visual effect filtering, queue limit, Widget state, reset sesi, konfigurasi, dan subscriber route.
- Pengujian runtime memastikan Action dikirim hanya melalui WebSocket Cloudflare dan tidak melakukan Broadcast Supabase Realtime lama.
- Bundle production telah terverifikasi memakai subscriber Cloudflare tanpa Supabase client.
- WebSocket production Screen 1 dan Goal Likes telah terverifikasi menerima heartbeat `pong`.
- Goal subscriber berhasil menerima state Durable Object dan publisher terautentikasi berhasil mengirim Goal serta Action Screen.
- Unit test media memverifikasi pembacaan chunk, HTTP Range video, perakitan Picture/GIF, tipe media, batas ukuran, respons aplikasi offline, dan timeout request.
- Relay production Picture/GIF dan video telah diverifikasi melalui URL HTTPS Worker; pengujian beberapa request bersamaan dan pembatalan langsung ketika browser ditutup masih termasuk tahap hardening.
