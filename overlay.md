# Cloud Overlay LiveFlow Studio

Status: frontend Cloudflare Workers dan publisher Go sudah diterapkan.

## URL production

```text
https://liveflow-overlay.liveflowstudio.workers.dev/<username>/screen/<1-8>
```

Contoh:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/waletagensi/screen/1
```

Goal Overlay memakai Worker yang sama dengan URL per username dan metric:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/<username>/goal/<metric>
```

Metric yang tersedia: `likes`, `shares`, `follows`, `viewers`, `coins`, `points`, `subscribers`, `custom1`, `custom2`, dan `custom3`.

Contoh:

```text
https://liveflow-overlay.liveflowstudio.workers.dev/waletagensi/goal/likes
```

Tambahkan `?demo=1` hanya untuk pengujian visual mandiri. URL permanen di TikTok LIVE Studio tidak menggunakan parameter demo atau debug.

## Alur runtime

```text
TikTok LIVE / Event Simulator
    -> Backend Go desktop
    -> Action Engine
       -> efek PC dijalankan lokal
       -> efek visual dikirim ke Supabase Realtime Broadcast
       -> progres Goal disimpan di SQLite dan snapshot-nya dikirim ke Realtime
    -> Cloudflare Worker overlay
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

- Payload Action dikirim secara sementara melalui endpoint REST Broadcast Supabase.
- Overlay menerima payload melalui WebSocket Realtime.
- Raw event TikTok dan execution history tidak dimasukkan ke SQLite maupun tabel event Supabase.
- Topic dipisahkan berdasarkan username dan screen: `overlay:<username>:screen:<1-8>`.
- Seluruh Goal milik satu username dikirim sebagai snapshot pada topic `goals:<username>` dengan event `goals.state`.
- Konfigurasi dan nilai Goal disimpan di SQLite lokal; raw event TikTok tetap tidak disimpan.
- Snapshot Goal dikirim segera setelah perubahan dan diulang setiap 15 detik agar browser source yang baru dibuka menerima state terbaru.
- Antrean overlay hanya hidup di memori halaman browser.

## Mode akses saat ini

Versi awal memakai public Realtime channel karena aplikasi desktop belum memiliki login Supabase Auth dan hanya mempunyai publishable key. Ini memungkinkan integrasi langsung tanpa secret key di EXE.

Tahap hardening berikutnya adalah Supabase Auth dan private Realtime channel dengan otorisasi publisher per akun. Secret key atau `service_role` tidak boleh dimasukkan ke repository, frontend, ataupun executable desktop.

## Rancangan target yang lebih efisien

Cloudflare yang terpasang saat ini hanya menyediakan halaman/domain overlay. Halaman tersebut masih terhubung langsung ke Supabase Realtime untuk menerima data. Target berikutnya adalah memindahkan jalur data Goal dan Screen ke Cloudflare Worker + Durable Object sehingga Supabase hanya digunakan untuk allowlist atau autentikasi username.

```text
Aplikasi lokal
    -> hanya mengirim state atau job yang berubah
    -> Cloudflare Worker
    -> Durable Object per username
       -> state Goal terbaru
       -> WebSocket per Goal metric
       -> WebSocket per nomor Screen
    -> halaman overlay di OBS / TikTok LIVE Studio
```

### Prinsip sinkronisasi

- Jangan mengambil atau mengirim seluruh data pada setiap perubahan.
- Lakukan initial sync satu kali ketika aplikasi desktop mulai terhubung.
- Setelah initial sync, kirim hanya delta atau item yang berubah.
- Ketika WebSocket reconnect, kirim state terbaru yang relevan satu kali.
- Heartbeat WebSocket hanya menjaga koneksi dan tidak membawa seluruh payload.
- Setiap update memakai `sessionId` dan `sequence` agar pesan lama tidak menimpa state terbaru.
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
  "sessionId": "live-session-id",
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

Contoh job Screen:

```json
{
  "type": "screen.job",
  "username": "waletagensi",
  "screen": 1,
  "jobId": "execution-job-id",
  "duration": 5,
  "effects": ["alert"],
  "sessionId": "live-session-id",
  "sequence": 108
}
```

### Endpoint dan channel target

```text
POST /api/users/<username>/goals/sync
POST /api/users/<username>/goals/<metric>
POST /api/users/<username>/screens/<1-8>/jobs
WS   /ws/users/<username>/goals/<metric>
WS   /ws/users/<username>/screens/<1-8>
```

Request dari aplikasi desktop harus memakai token publisher per username. Token tidak ditaruh di URL overlay dan tidak boleh dicatat di log.

### Urutan migrasi dari Supabase Realtime

1. Tambahkan Durable Object dan endpoint publisher pada Worker.
2. Tambahkan autentikasi publisher per username.
3. Buat WebSocket Goal dan Screen pada Worker.
4. Ubah aplikasi desktop agar melakukan `goals.sync` sekali dan mengirim delta berikutnya.
5. Ubah halaman cloud overlay agar berlangganan WebSocket Cloudflare.
6. Tambahkan reconnect, initial state, `sessionId`, `sequence`, dan deduplikasi `jobId`.
7. Setelah jalur Cloudflare terverifikasi, hapus publisher dan subscriber Supabase Realtime dari overlay.
8. Pertahankan Supabase hanya untuk allowlist atau autentikasi username.

## Media cloud

Animation, YouTube, dan Alert sudah dapat dikirim sepenuhnya. Picture/GIF dan video lokal masih memerlukan upload ke Supabase Storage agar dapat dibaca dari halaman HTTPS. File lokal `127.0.0.1` tidak dapat digunakan oleh overlay cloud.

## Verifikasi

- Unit test Go publisher menggunakan server mock.
- Unit test TypeScript memvalidasi route, payload, visual effect filtering, dan queue limit.
- Integration test opsional mengirim Broadcast nyata ke Supabase.
- Browser test telah membuktikan alert dan animasi diterima pada topic `waletagensi/screen/1`.
