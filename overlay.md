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

Tambahkan `?demo=1` hanya untuk pengujian visual mandiri. URL permanen di TikTok LIVE Studio tidak menggunakan parameter demo atau debug.

## Alur runtime

```text
TikTok LIVE / Event Simulator
    -> Backend Go desktop
    -> Action Engine
       -> efek PC dijalankan lokal
       -> efek visual dikirim ke Supabase Realtime Broadcast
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
- Antrean overlay hanya hidup di memori halaman browser.

## Mode akses saat ini

Versi awal memakai public Realtime channel karena aplikasi desktop belum memiliki login Supabase Auth dan hanya mempunyai publishable key. Ini memungkinkan integrasi langsung tanpa secret key di EXE.

Tahap hardening berikutnya adalah Supabase Auth dan private Realtime channel dengan otorisasi publisher per akun. Secret key atau `service_role` tidak boleh dimasukkan ke repository, frontend, ataupun executable desktop.

## Media cloud

Animation, YouTube, dan Alert sudah dapat dikirim sepenuhnya. Picture/GIF dan video lokal masih memerlukan upload ke Supabase Storage agar dapat dibaca dari halaman HTTPS. File lokal `127.0.0.1` tidak dapat digunakan oleh overlay cloud.

## Verifikasi

- Unit test Go publisher menggunakan server mock.
- Unit test TypeScript memvalidasi route, payload, visual effect filtering, dan queue limit.
- Integration test opsional mengirim Broadcast nyata ke Supabase.
- Browser test telah membuktikan alert dan animasi diterima pada topic `waletagensi/screen/1`.
