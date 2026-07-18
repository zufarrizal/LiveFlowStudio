# Product Requirements Document — Actions & Events untuk TikTok LIVE

**Status:** Draft siap implementasi  
**Versi:** 1.4 — Go Desktop, TikPirate Connector, Supabase Cloud Overlay

> Amendemen v1.4: ketentuan "Supabase Auth Only" pada bagian lama digantikan khusus untuk fitur Overlay. Visual Action jobs boleh dikirim secara transient melalui Supabase Realtime Broadcast ke `https://liveflow-overlay.liveflowstudio.workers.dev/<username>/screen/<screen>`. Event tidak disimpan dalam tabel Supabase. Versi awal memakai public channel dengan publishable key; private channel dan kepemilikan topic diterapkan setelah login Supabase Auth tersedia. Picture/GIF dan video cloud memerlukan Supabase Storage pada tahap berikutnya. Semua perintah PC dan audio tetap lokal.
**Tanggal riset:** 17 Juli 2026  
**Halaman referensi:** <https://tikfinity.zerody.one/tiktok/actionsandevents>  
**Sumber connector:** snapshot repository `third_party/live-go`, module `github.com/PirateTok/live-go`, berbasis commit `6697c56ac4809c581d075b2d0aeb70a6fb55e108`  
**Metode:** observasi langsung terhadap UI referensi serta audit source lokal TikPirate terhadap room resolution, TTWID, WebSocket, protobuf decoder, event router, channel, reconnect, like accumulator, gift streak, dan lifecycle koneksi.

## 1. Ringkasan

Produk yang akan dibuat adalah rule engine untuk TikTok LIVE yang mengubah event penonton menjadi satu atau lebih respons otomatis. Respons dapat berupa media di overlay OBS/LIVE Studio, suara dan TTS, pesan chatbot, kontrol OBS, webhook, perintah aplikasi eksternal, perubahan goal, hingga kontrol timer.

Model mental utamanya:

```text
TikTok LIVE event
  -> normalisasi event
  -> pencocokan Event Rule
  -> pemeriksaan audiens, kondisi, cooldown, dan points
  -> pemilihan Action
  -> eksekusi efek lokal/eksternal dan/atau antrean overlay
  -> status, log, serta acknowledgement
```

Sistem terdiri dari lima modul yang terlihat dalam satu halaman:

1. **Actions** — mendefinisikan apa yang terjadi.
2. **Events** — mendefinisikan siapa dan event apa yang memicu Action.
3. **Overlay Screen Settings** — menyediakan delapan browser-source dengan antrean independen.
4. **Timer** — menjalankan Action secara periodik selama streamer live.
5. **Event Simulator** — mengirim event sintetis untuk pengujian.

Dokumen ini mendeskripsikan implementasi mandiri dengan kesetaraan fungsi. Nama, merek, source code, aset media, dan pustaka animasi milik produk referensi tidak boleh disalin tanpa izin.

## 2. Tujuan Produk

### 2.1 Tujuan

- Streamer dapat membuat automasi interaktif tanpa menulis kode.
- Satu Action dapat menjadi macro berisi beberapa efek yang berjalan dari satu pemicu.
- Event dapat dibatasi berdasarkan jenis pengguna dan detail event.
- Efek visual dapat diarahkan ke salah satu dari delapan layar overlay.
- Lonjakan event dapat ditangani dengan antrean yang terukur dan dapat dipantau.
- Integrasi berisiko tinggi dapat dijalankan melalui local companion yang eksplisit dan aman.
- Semua konfigurasi dapat diuji sebelum sesi live.

### 2.2 Non-goals

- Menyalin identitas visual, nama produk, teks pemasaran, atau aset proprietary dari referensi.
- Menggantikan OBS, TikTok LIVE Studio, Voicemod, Streamer.bot, atau server Minecraft.
- Menjamin fitur yang tidak tersedia pada API/stream TikTok yang digunakan.
- Menjalankan keystroke, command, atau request jaringan di perangkat pengguna tanpa persetujuan dan local companion.

## 3. Persona

### Streamer

Membuat Action, Event, Timer, mengatur overlay, dan memantau sesi live.

### Moderator/Operator

Menguji event, mengaktifkan atau menonaktifkan rule, mengatasi antrean, dan memantau kegagalan saat live.

### Viewer

Memicu pengalaman melalui follow, share, subscribe, like, komentar, gift, emote/sticker, atau pembelian produk.

## 4. Terminologi

| Istilah | Definisi |
|---|---|
| Action | Macro yang berisi satu atau lebih efek. |
| Effect | Satu unit kerja di dalam Action, misalnya memainkan audio atau memanggil webhook. |
| Event Rule | Aturan yang mencocokkan event LIVE dan memilih Action. |
| Trigger | Tipe aktivitas TikTok yang dievaluasi oleh Event Rule. |
| Overlay Screen | Browser-source tujuan untuk efek visual/media. |
| Execution Job | Instans Action yang sudah lolos rule dan siap dieksekusi. |
| Gift combo | Rangkaian pengiriman gift yang sama dari pengguna yang sama. |
| Global cooldown | Jeda minimum Action untuk semua pengguna. |
| User cooldown | Jeda minimum Action untuk pengguna yang sama. |

## 4.1 Keputusan Teknis Tetap

Keputusan berikut bersifat mengikat untuk implementasi pertama:

| Area | Keputusan |
|---|---|
| Bentuk aplikasi | Native desktop app, Windows sebagai target utama. |
| Desktop framework | **Wails v2**. Lifecycle, native window, menu, dialog, dan binding frontend dikelola Wails. |
| Backend/runtime | **Go 1.23+**. Seluruh koneksi TikTok, rule engine, queue, timer, points, integrasi lokal, dan persistence adapter berada di Go. |
| Frontend | React + TypeScript + Vite di dalam Wails WebView2. Frontend hanya presentation layer dan memanggil Go bindings. |
| TikTok connector | Snapshot Go TikPirate di `third_party/live-go` (`github.com/PirateTok/live-go`), dibungkus adapter internal dan dipin ke commit yang sudah diuji. |
| Authentication | **Supabase Auth saja**. Tidak memakai Supabase Database, Storage, Realtime, atau Edge Functions. |
| Local database | **SQLite lokal** sebagai persistence konfigurasi Actions, Rules, Timer, settings, dan points balance. |
| Media | File lokal di application data directory; SQLite hanya menyimpan metadata dan relative path. |
| Runtime event bus | Go channels internal dengan bounded queues dan backpressure terukur. |
| Event retention | **Tidak ada.** Event TikTok hanya berada di memori selama receive, normalize, match, dan execute, lalu dibuang. |
| Overlay | HTTP + WebSocket server lokal Go di `127.0.0.1`. |
| Secrets | Supabase refresh token tetap memakai Windows Credential Manager/OS keychain. Untuk build lokal ini, password OBS, password Streamer.bot, dan ServerTap Key sengaja disimpan plaintext di record `setup_settings` SQLite setelah pengguna menekan **Save settings**. |

Alasan Wails dipilih: UI konfigurasi membutuhkan data grid, modal, preview media, dan browser-source web, sementara koneksi serta automasi lokal perlu tetap native Go. Wails mempertahankan backend Go dan menghasilkan aplikasi desktop tanpa runtime Electron.

### 4.1.1 Batas tanggung jawab Supabase dan runtime lokal

```text
Supabase Auth
  login + refresh session + user identity only
                         |
                         v
Wails desktop / Go runtime
  TikPirate live-go -> transient event -> rules -> execute -> discard event
                         |
        SQLite config + local media + in-memory queue
                         |
                         v
OBS/LIVE Studio browser source on 127.0.0.1
```

- Supabase hanya menerima request autentikasi dan refresh session.
- Tidak ada raw event, normalized event, execution result, points, Action, Event Rule, Timer, media, atau overlay status yang dikirim ke Supabase.
- Event tidak ditulis ke SQLite, file log, analytics payload, crash report, atau storage lain.
- Setelah Action selesai dijadwalkan/dieksekusi, object event dan context turunannya dilepas dari memori.
- Event deduplication, first activity, top gifter, role cache, cooldown, dan gift-combo state adalah state memori per live session dan hilang ketika sesi/app berakhir.
- Antrean overlay berada di memori. Pending job boleh hilang saat app crash/restart; ini merupakan perilaku yang disengaja agar event tidak dipersistenkan.
- SQLite adalah source of truth lokal untuk konfigurasi dan derived state yang diizinkan, bukan untuk event history.
- Setiap akun Supabase memakai namespace lokal berbeda: `%LOCALAPPDATA%/{AppName}/users/{auth_user_id}/app.db`.
- Jika Auth tidak valid, pengguna tidak dapat Connect Live atau membuka konfigurasi akun tersebut. Runtime yang sedang live harus meminta re-auth tanpa membocorkan event.

### 4.1.2 Kebijakan dependency TikPirate

- Sumber pengambilan data TikTok yang menjadi acuan implementasi adalah submodule Go lokal `TikPirate\collector`, bukan dashboard React, `controller.mjs`, executable `collector.exe`, atau alur JSONL milik project TikPirate.
- Package yang diintegrasikan langsung adalah `github.com/PirateTok/live-go`; `go.mod` memakai `replace github.com/PirateTok/live-go => ./third_party/live-go` agar clone GitHub dapat dibuild tanpa dependency di luar repository.
- Build release harus reproducible: source harus dipin ke commit `6697c56ac4809c581d075b2d0aeb70a6fb55e108` atau disalin ke vendor/third-party tree beserta provenance. Release tidak boleh bergantung pada absolute path mesin developer.
- TikPirate memakai WebCast internal yang bukan API resmi TikTok. Perubahan endpoint, protobuf, device blocking, atau kebijakan TikTok dapat memutus koneksi.
- Adapter aplikasi memanggil `golive.NewClient(username).Connect(ctx)` langsung dalam proses Wails Go. Event tidak boleh melewati file `data/events.jsonl`, `public/events.jsonl`, SSE controller port `8788`, atau proses collector terpisah.
- Username TikTok wajib diisi dan disimpan secara eksplisit di halaman Setup sebelum metadata TikTok dapat dimuat. Pola lookup mengikuti `steampoweredtaco/gotiktoklive`: username di-resolve menjadi current/most-recent room ID, kemudian metadata room diminta dari endpoint WebCast.
- Status offline tidak menggagalkan pemuatan katalog gift. Jika TikTok masih mengembalikan most-recent room ID untuk username tersebut, aplikasi mengambil `webcast/gift/list` memakai room ID itu; jika akun valid belum memiliki room ID, aplikasi boleh memakai generic gift list setelah validasi username. Jalur ini hanya memuat metadata konfigurasi dan tidak membuka koneksi event.
- Subscriber emote dan fan-club sticker tetap berasal dari payload event yang teramati pada sesi LIVE; keduanya tidak boleh direkayasa sebagai katalog offline jika TikTok tidak menyediakan endpoint sumber yang tervalidasi.
- Buat interface `TikTokConnector` agar TikPirate tetap merupakan implementation detail dan dapat diperbarui tanpa mengubah rule engine.
- Pertahankan patch/fork internal untuk metadata provider, backpressure, protobuf update, dan bug kritis; setiap perubahan harus lulus replay fixture serta integration test sebelum dipakai.
- Sertakan attribution dan salinan lisensi **0BSD** dari TikPirate/live-go pada distribusi aplikasi.
- Fitur opsional TikPirate seperti cookie TikTok, proxy, custom CDN, locale, dan region harus disabled secara default serta dikonfigurasi melalui adapter yang aman.
- Pengguna harus diberi pemberitahuan bahwa connector unofficial dapat berubah atau berhenti bekerja ketika TikTok mengubah endpoint/protokol.

Konfigurasi development yang diharapkan:

```go
require github.com/PirateTok/live-go v0.0.0

replace github.com/PirateTok/live-go => ./third_party/live-go
```

Directive `replace` lokal tidak boleh menjadi satu-satunya cara release dibangun; CI/release harus memakai source vendored atau commit upstream yang sama dan terverifikasi.

## 5. Ruang Lingkup Fitur

## 5.1 Actions

### 5.1.1 Daftar Actions

Halaman harus menyediakan:

- Toggle global **Enabled** untuk menghentikan/mengaktifkan engine Actions tanpa menghapus konfigurasi.
- Tombol **Create new Action**.
- Pencarian Actions.
- Tabel dengan kolom: Name, Screen, Duration, Points +/-, Animation, Picture, Sound, Video, Description, serta kontrol edit/hapus.
- Empty state ketika belum ada Action.
- Konfirmasi sebelum penghapusan.
- Peringatan referensi jika Action masih dipakai Event atau Timer.

### 5.1.2 Editor Action

Field dasar:

| Field | Tipe | Default | Aturan |
|---|---|---:|---|
| Name | Text | kosong | Wajib dan unik per workspace, 1–100 karakter. |
| Effects | Multi-select | tidak ada | Minimal satu efek harus dipilih. |
| Display duration | Number, detik | 10 | Harus lebih dari 0 untuk efek visual. |
| Add points | Checkbox + number | off, 0 | Menambahkan points kepada pemicu. |
| Remove points | Checkbox + number | off, 0 | Mengurangi points pemicu; kebijakan saldo negatif dapat dikonfigurasi. |

Satu Action boleh memilih beberapa jenis efek berikut secara bersamaan:

| Effect | Konfigurasi yang dibutuhkan |
|---|---|
| Show Animation | Pilih animasi dari library. |
| Show Picture / GIF | Upload gambar atau GIF. |
| Play Audio | Upload audio atau pilih dari Sound Library. |
| Play Video File | Upload video. |
| Play YouTube Video | URL YouTube yang valid. |
| Show Alert (User + Text) | Template teks, warna teks, dan akses ke global overlay settings. Contoh token: `{username}`, `{giftname}`. |
| Read Text (TTS) | Template teks, voice, dua parameter suara, opsi random voice, dan tombol Test. Nama pasti dua parameter suara perlu ditetapkan saat desain integrasi TTS. |
| Send Chatbot Message | Template pesan yang akan dikirim ke chat. |
| Switch OBS Scene | Pilih scene dan buka pengaturan koneksi OBS. |
| Activate OBS Source | Pilih source OBS. Mode show/hide/toggle perlu ditetapkan pada fase integrasi. |
| Trigger WebHook | URL HTTPS dan payload/template opsional. |
| Exec Minecraft Command | Satu atau beberapa command tanpa awalan slash; dapat diimpor dari template. |
| Simulate Keystrokes | Tombol untuk merekam/memilih shortcut. |
| Third-Party Action | Pilih category, action, dan tombol Test. Daftar provider bersifat adapter-driven. |
| Control Custom Goal | Pilih salah satu custom goal, operasi, dan nilai. Nilai awal yang teramati: Custom Goal 1, Increase Progress by, 1. |
| Set Voicemod Voice | Pilih voice, durasi penggunaan voice, dan Test. |
| Streamer.bot Action | Pilih Action yang tersedia dari Streamer.bot. |
| Control Timer | Pilih operasi timer dan nilai durasi. Detail operasi harus mengikuti kemampuan modul timer lokal. |

Catatan implementasi: pilihan efek adalah **multi-select**, bukan satu dropdown eksklusif. Semua efek yang dipilih merupakan satu macro dan menerima event context yang sama.

### 5.1.3 Additional settings

| Field | Default teramati | Perilaku |
|---|---:|---|
| Media sound volume | 100% | Berlaku pada media yang mengandung audio. |
| Overlay Screen | Screen 1 | Menentukan antrean overlay tujuan. |
| Global Cooldown | 0 detik | Memblokir pemicu Action dari semua pengguna sampai waktu habis. |
| User Cooldown | 0 detik | Memblokir pengguna yang sama sampai waktu habis. |
| Enable Fade-In/Out | aktif | Transisi visual masuk dan keluar. |
| Repeat with gift combos | nonaktif | Jika aktif, setiap repeat/update combo dapat menghasilkan eksekusi sesuai kebijakan deduplikasi. |
| Skip on next action | nonaktif | Jika aktif, Action visual boleh dilewati/diakhiri saat job berikutnya mulai. |

### 5.1.4 Animation Library

- Modal pemilih animasi terpisah.
- Tab **General Animations** dan **Gift Animations**.
- Pencarian berdasarkan nama.
- Daftar menampilkan Name dan Preview.
- Snapshot riset menunjukkan 163 general animations dan 175 gift animations. Angka ini hanya observasi katalog referensi, bukan requirement jumlah aset.
- Implementasi baru harus memakai aset berlisensi sendiri dan menyimpan metadata preview, durasi, format, serta kategori.

## 5.2 Events

### 5.2.1 Daftar Events

- Tombol **Create new Event**.
- Pencarian Events.
- Tabel: Active, User, Trigger, Action(s), kontrol edit/hapus.
- Setiap Event dapat diaktifkan atau dinonaktifkan tanpa dihapus.
- Ringkasan harus menjelaskan audience, trigger condition, dan Action yang dijalankan.

### 5.2.2 Audience selector

Event Rule harus mendukung tepat satu audience mode:

- Everyone — default.
- Any Follower.
- Any Subscriber.
- Any Moderator.
- Top Gifter.
- A specific User — menampilkan pencarian/pemilih username.

Definisi **Top Gifter** harus memakai jendela sesi live saat ini. Ranking dan akumulasi gift hanya disimpan di memori dan dihapus saat live selesai; tidak ada fallback ke sesi sebelumnya karena event tidak dipersistenkan.

### 5.2.3 Trigger selector dan dukungan connector

Event Rule harus mendukung tepat satu trigger:

| Trigger | Kondisi tambahan |
|---|---|
| Join | Optional minimum team/fan level jika data tersedia. |
| First user activity | Hanya event pertama user pada satu sesi live. |
| Share | Tidak ada. |
| Follow | Tidak ada. |
| Subscribe | Tidak ada. |
| Sending likes (taps) | Jumlah likes; default teramati 15. |
| Chat (any comment) | Tidak ada. |
| Commenting a command | Command wajib diawali `!` atau `/`; minimum TikTok team member level, default 0; minimum points-system level, default 0. Nilai 0 berarti tanpa batasan. |
| Sending a gift with min. coins value | Minimum coin value; default teramati 1. |
| Sending a specific gift | Gift selector berbasis username Setup; tetap dapat dimuat dari most-recent room ketika username offline. |
| Sending a subscriber emote | Subscriber-emote selector. |
| Sending a fan club sticker | Fan-club-sticker selector. |

Capability matrix untuk TikPirate/live-go pada commit yang diaudit:

| Trigger produk | Sumber Go | Status implementasi |
|---|---|---|
| Join | `events.EventJoin` dari `WebcastMemberMessage` dengan `Action == 1` | Didukung. |
| First user activity | Diturunkan dari event pertama per `session_id + user_id` | Didukung oleh aplikasi. |
| Share | `events.EventShare` dari `WebcastSocialMessage` action 2–5 | Didukung. |
| Follow | `events.EventFollow` dari `WebcastSocialMessage` action 1 | Didukung. |
| Subscribe | `events.EventSubNotify` / `WebcastSubNotifyMessage` | Didukung setelah fixture memverifikasi notifikasi subscribe baru vs resubscribe. |
| Sending likes | `events.EventLike` / `WebcastLikeMessage.Count` | Didukung; gunakan `helpers.LikeAccumulator` untuk total monotonik in-memory. |
| Chat / command | `events.EventChat` / `WebcastChatMessage.Content` | Didukung. |
| Gift minimum/specific | `events.EventGift` / `WebcastGiftMessage` | Didukung; gunakan `helpers.GiftStreakTracker`. |
| Subscriber emote | `events.EventEmoteChat` / `WebcastEmoteChatMessage` | Didukung jika `MsgFilter.IsSubscribedToAnchor` atau `UserIdentity.IsSubscriberOfAnchor` true. |
| Fan club sticker | `events.EventEmoteChat` membawa metadata `Emote`, tetapi discriminator fan-club belum tervalidasi fixture | **Eksperimental; capability-gated sampai fixture tersedia.** |
| TikTok Shop purchase | `events.EventOecLiveShopping` hanya membuktikan shopping/product message, bukan transaksi pembelian | **Belum didukung; capability-gated.** |

UI tetap memiliki definisi seluruh trigger untuk parity akhir, tetapi trigger unsupported harus disabled dengan label **Connector belum mendukung**. Event Rule yang sudah tersimpan tidak boleh dianggap aktif jika capability runtime hilang.

Audience role memiliki batas serupa. TikPirate menyediakan `UserIdentity` pada Chat, Gift, dan Emote Chat, serta flag/profile pada `User`, tetapi kelengkapan field bergantung pada jenis message. Rule engine harus:

- memakai TikTok user ID sebagai identity utama;
- memelihara session role cache dari event yang membawa `UserIdentity`;
- menandai hasil `role_unknown` jika data role belum pernah terlihat;
- tidak menganggap `role_unknown` sebagai false permanen;
- menampilkan keterbatasan ini saat audience Follower/Subscriber/Moderator dipilih untuk trigger yang tidak membawa identity.

### 5.2.4 Action selection

Editor Event menyediakan dua kelompok multi-select yang dapat dipakai bersamaan:

- **Trigger all of these actions** — semua Action terpilih dijalankan.
- **Trigger one of these actions (random)** — tepat satu Action dipilih secara acak.

Aturan:

- Minimal satu Action harus dipilih pada salah satu kelompok.
- Jika kedua kelompok terisi, sistem menjalankan seluruh Action pada kelompok pertama, lalu memilih satu Action dari kelompok random.
- Pemilihan random harus uniform secara default. Bobot dapat menjadi fitur lanjutan, bukan MVP.
- Action yang disabled/tidak valid dilewati dengan log yang jelas; rule lainnya tetap diproses.

## 5.3 Overlay Screen Settings

- Sediakan tepat **8 overlay screens** pada versi parity pertama.
- Setiap screen memiliki browser-source lokal unik, contoh bentuk: `http://127.0.0.1:18080/overlay/{sessionToken}/screen/{1..8}`.
- Setiap screen memiliki antrean FIFO independen.
- Field **Max. queue length** memiliki rentang teramati 0–1000, step 1, default 1000.
- Nilai 0 harus didefinisikan sebagai “jangan mengantre; hanya jalankan jika idle”, bukan unlimited.
- Tabel menampilkan Screen Name, URL, Max. queue length, dan Status.
- URL dapat disalin dan session token dapat dirotasi. Server hanya bind ke loopback secara default.
- Status minimal:
  - **Offline** — browser-source tidak terhubung.
  - **Ready** — browser-source terhubung dan siap menerima job.
  - **Playing** — sedang mengeksekusi job.
  - **Error/Stale** — koneksi ada tetapi heartbeat/renderer bermasalah.
- Browser-source berkomunikasi ke Go runtime melalui WebSocket lokal dan mengirim heartbeat, `job_started`, `job_completed`, dan `job_failed`.
- Jika queue penuh, kebijakan default adalah menolak job terbaru dan mencatat `queue_full`; UI menyediakan opsi lanjutan “drop oldest”.
- Queue overlay hanya berada di memori proses desktop.
- Media dibaca dari folder data aplikasi lokal dan diverifikasi checksum-nya sebelum sesi live atau sebelum job masuk kepala queue.

### 5.3.1 Goal Overlays

- Menu **Overlays > Goal Overlays** menyediakan Likes, Shares, Follows, Viewer Count, Coins Earned, Channel Points Earned, New Subscribers, dan tiga Custom Goals.
- Setiap Goal memiliki target, judul, perilaku saat target tercapai, Action opsional, tujuh style, pengaturan tampilan, tombol Save, Copy URL, Test, dan Customize.
- Perilaku saat target tercapai: pertahankan target, tambah target, gandakan target, atau sembunyikan overlay.
- Custom Goal dapat diubah manual atau melalui effect **Control Custom Goal** pada Action. Opsi Poll Mode mereset ketiga Custom Goal ketika salah satunya tercapai.
- Konfigurasi dan current value Goal disimpan di SQLite. Raw event TikTok tetap hanya masuk, diproses, lalu dibuang.
- Backend Go memperbarui Goal dari event Like, Share, Follow, Subscriber, gift coin final, viewer count, serta channel points yang benar-benar diberikan.
- URL publik berbentuk `https://liveflow-overlay.liveflowstudio.workers.dev/<username>/goal/<metric>` dan dapat dipakai sebagai Browser Source TikTok LIVE Studio atau OBS.
- Desktop mengirim satu snapshot seluruh Goal melalui Supabase Realtime topic `goals:<username>` dengan event `goals.state`, segera setelah perubahan dan sebagai heartbeat setiap 15 detik.
- Cloudflare Worker hanya merender metric yang terdapat pada URL. Supabase tidak menyimpan event maupun riwayat progres Goal.

## 5.4 Timer

- Tombol **Create new Timer** membuat row inline yang dapat diedit.
- Field: Active, Interval (minutes), dan Action to execute.
- Default teramati: Active = true, Interval = 5 menit, Action = belum dipilih.
- Timer mulai ketika status sesi berubah menjadi live.
- Timer berhenti ketika sesi live berakhir dan direset untuk sesi berikutnya.
- Hanya satu Action dipilih untuk setiap Timer.
- Interval wajib lebih dari 0.
- Timer tidak boleh tersimpan tanpa Action.
- Saat koneksi terputus sementara, timer tidak melakukan catch-up burst. Jadwal berikutnya dihitung setelah koneksi pulih.

## 5.5 Event Simulator

Simulator harus menyediakan:

- Simulate Follow.
- Simulate Share.
- Simulate Subscribe / Super Fan.
- Simulate 15 Likes.
- Gift selector + Simulate Gift.

Event sintetis harus melewati pipeline normal agar menguji Event Rule, Action, cooldown, queue, template token, dan integrasi. Payload diberi `is_simulated=true`. Secara default simulator tidak boleh:

- mengirim chatbot message ke TikTok publik,
- menjalankan webhook produksi,
- menjalankan keystroke/command berprivilege,
- mengubah points permanen.

UI menyediakan toggle **Allow external side effects in simulation** dengan warning dan konfirmasi eksplisit.

## 6. Alur Utama

### 6.1 Membuat automasi gift-to-video

1. Streamer membuat Action.
2. Streamer memilih Play Video File, mengunggah video, mengatur durasi, volume, dan Screen.
3. Streamer menyimpan Action.
4. Streamer membuat Event dengan audience Everyone.
5. Streamer memilih Sending a specific gift dan memilih gift.
6. Streamer memilih Action pada kelompok “all”.
7. Streamer menyimpan dan mengaktifkan Event.
8. Streamer memasang URL overlay screen di OBS/LIVE Studio.
9. Status screen menjadi Ready.
10. Streamer menguji dengan Event Simulator.

### 6.2 Evaluasi event runtime

1. Channel hasil `golive.NewClient(username).Connect(ctx)` diterima oleh goroutine drain khusus.
2. Event dengan metadata provider `IsHistory == true` tidak boleh memicu automasi live.
3. Adapter mengubah `events.Event` dan concrete protobuf pada `Event.Data` menjadi `NormalizedEvent` internal.
4. Event diberi `event_id`, `session_id`, timestamp, user, dan payload trigger.
5. Deduplikator menolak provider `MsgID`/event ID yang sudah diproses.
6. Engine mengambil Event Rules aktif untuk trigger tersebut dari snapshot lokal.
7. Engine mengevaluasi audience dan kondisi trigger.
8. Engine membentuk daftar Action: seluruh `all_action_ids` + satu dari `random_action_ids`.
9. Untuk setiap Action, engine memeriksa global enable, cooldown, dan validitas konfigurasi.
10. Perubahan points balance dibuat sebagai transaksi atomik SQLite tanpa menyimpan payload event atau ledger event.
11. Action menjadi Execution Job dengan snapshot konfigurasi dan event context.
12. Efek overlay masuk queue screen; efek lokal diteruskan ke adapter terkait.
13. Hasil efek dikirim ke in-memory live monitor tanpa menyimpan event payload.
14. Setelah pipeline selesai, event context dibuang dari memori.

## 7. Aturan Bisnis

### 7.1 Prioritas dan konkurensi

- Event Rules diproses menurut `priority` lalu waktu pembuatan. UI parity dapat menyembunyikan priority dan memakai urutan pembuatan.
- Action berbeda boleh berjalan paralel jika memakai overlay screen berbeda.
- Dalam satu screen, job visual berjalan FIFO dan satu per satu.
- Efek non-visual dalam satu Action mulai bersamaan dengan awal job visual, kecuali effect memiliki delay eksplisit.
- Action tanpa efek overlay tidak perlu menunggu queue screen.

### 7.2 Cooldown

- Cooldown dicek saat Action akan dijadwalkan, bukan ketika visual mulai diputar.
- Global cooldown memakai key `(workspace_id, action_id)`.
- User cooldown memakai key `(workspace_id, action_id, user_id)`.
- Action yang ditolak cooldown tidak mengubah points.
- Simulator menampilkan alasan `global_cooldown` atau `user_cooldown`.

### 7.3 Points

- Add/remove points terjadi sekali per Execution Job, bukan per Effect.
- Jika saldo negatif tidak diizinkan dan saldo tidak cukup, Action ditolak sebelum masuk queue.
- SQLite hanya menyimpan current balance dan level per TikTok user; tidak menyimpan event, komentar, gift payload, atau ledger riwayat.
- Deduplikasi perubahan points memakai in-memory provider `MsgID` cache selama live session.
- Update balance dilakukan dalam satu transaksi SQLite dengan optimistic version agar event concurrent tidak lost update.
- Karena event tidak dipersistenkan, exactly-once lintas crash tidak dijamin. Event history dari connector tetap difilter agar restart tidak mengeksekusi historical messages.

### 7.4 Gift combo

- Default: Action dijalankan sekali ketika combo selesai/settled.
- Jika Repeat with gift combos aktif: Action dapat dijalankan pada setiap repeat increment yang belum pernah diproses.
- Mapping TikPirate: `WebcastGiftMessage.GiftId` = gift, `Gift.DiamondCount` = nilai per gift, `RepeatCount` = jumlah berjalan, `GroupId` = identitas streak, `Gift.Type == 1` = combo, dan `RepeatEnd == 1` = combo selesai.
- Nilai total untuk rule minimum coin/diamond adalah `Diamonds * RepeatCount` pada event final.
- Untuk combo gift dan opsi repeat nonaktif, proses hanya ketika `RepeatEnd == true`.
- Untuk gift non-combo, event boleh diproses langsung walaupun `RepeatEnd` false.
- Key deduplikasi: `(session_id, user_id, gift_id, group_id, repeat_count)`.

### 7.6 Proteksi channel connector

TikPirate/live-go membuat channel `events.Event` berbuffer 256. `connection.processFrame` mengirim dengan `select { case eventCh <- evt: default: }`, sehingga event baru dibuang diam-diam ketika channel penuh. Channel tersebut tidak boleh dipakai sebagai business queue.

- Satu goroutine dedicated harus terus menguras channel hasil `Connect` tanpa melakukan I/O, database call, atau rule evaluation di loop tersebut.
- Event segera dipindahkan ke internal ingest queue yang lebih besar dan terinstrumentasi.
- Default ingest queue aplikasi: 10.000 event, configurable berdasarkan load test.
- Fork lokal TikPirate harus menambahkan dropped-event counter/callback pada jalur `default` agar kehilangan event terlihat. Production build ditolak jika drop tetap tidak dapat diobservasi.
- Jika ingest queue penuh, catat dropped count, trigger warning kritis, dan prioritaskan lifecycle/Control/Gift di atas viewer-count telemetry.
- TikPirate melakukan stale detection dan reconnect internal dengan exponential backoff hingga `MaxRetries`; `DeviceBlockedError` merotasi TTWID dan User-Agent dengan jeda pendek.
- Ketika channel ditutup setelah retry habis, supervisor aplikasi membuat `golive.Client` baru memakai exponential backoff + full jitter dan session generation baru.
- `events.EventLiveEnded` menghentikan timer, menutup live session, membatalkan reconnect, dan membersihkan gift/like/role state dari memori.

### 7.5 Template variables

Minimal token yang didukung:

`{username}`, `{nickname}`, `{comment}`, `{giftname}`, `{giftcount}`, `{coins}`, `{likes}`, `{productname}`, `{teamlevel}`, `{points}`, `{eventtype}`.

- Token yang tidak tersedia menjadi string kosong dan menghasilkan warning di log.
- Text output harus di-escape sesuai target: HTML untuk overlay, chat-safe untuk chatbot, dan shell/command-safe untuk adapter command.
- UI menyediakan preview menggunakan sample event context.

## 8. Model Data

Model konfigurasi berikut dipersistenkan pada SQLite lokal. `NormalizedEvent` hanya merupakan kontrak runtime Go dan secara eksplisit tidak pernah dipersistenkan.

### 8.1 Action

```json
{
  "id": "act_uuid",
  "workspace_id": "ws_uuid",
  "name": "Gift Video",
  "enabled": true,
  "effects": [],
  "display_duration_ms": 10000,
  "points_add": 0,
  "points_remove": 0,
  "media_volume": 100,
  "overlay_screen": 1,
  "global_cooldown_ms": 0,
  "user_cooldown_ms": 0,
  "fade_enabled": true,
  "repeat_gift_combo": false,
  "skip_on_next_action": false,
  "version": 1,
  "created_at": "ISO-8601",
  "updated_at": "ISO-8601"
}
```

### 8.2 Effect

Effect menggunakan tagged union:

```json
{
  "id": "eff_uuid",
  "type": "show_alert",
  "order": 1,
  "config": {
    "text_template": "Thanks for {giftname}!",
    "color": "#DFDFDF"
  }
}
```

`type` yang wajib: `animation`, `picture_gif`, `audio`, `video_file`, `youtube`, `alert`, `tts`, `chatbot_message`, `obs_scene`, `obs_source`, `webhook`, `minecraft_command`, `keystrokes`, `third_party`, `custom_goal`, `voicemod_voice`, `streamerbot_action`, `timer_control`.

### 8.3 EventRule

```json
{
  "id": "evt_uuid",
  "workspace_id": "ws_uuid",
  "active": true,
  "audience": {
    "type": "everyone",
    "user_id": null
  },
  "trigger": {
    "type": "gift_specific",
    "conditions": { "gift_id": "gift_123" }
  },
  "all_action_ids": ["act_1"],
  "random_action_ids": ["act_2", "act_3"],
  "priority": 100,
  "version": 1
}
```

### 8.4 OverlayScreen

```json
{
  "workspace_id": "ws_uuid",
  "screen_number": 1,
  "max_queue_length": 1000,
  "overflow_policy": "reject_newest",
  "connection_status": "offline",
  "last_heartbeat_at": null,
  "token_version": 1
}
```

### 8.5 TimerRule

```json
{
  "id": "tmr_uuid",
  "workspace_id": "ws_uuid",
  "active": true,
  "interval_minutes": 5,
  "action_id": "act_uuid",
  "next_run_at": null
}
```

### 8.6 NormalizedEvent

**Lifetime:** transient/in-memory only. Object dibuat oleh normalizer, dipakai rule engine dan executor, lalu dibuang. Dilarang memasukkannya ke repository interface.

```json
{
  "event_id": "provider_or_generated_id",
  "workspace_id": "ws_uuid",
  "session_id": "live_uuid",
  "type": "gift",
  "occurred_at": "ISO-8601",
  "is_simulated": false,
  "user": {
    "id": "tiktok_user_id",
    "username": "viewer",
    "roles": ["follower"],
    "team_level": 0,
    "points_level": 0
  },
  "payload": {}
}
```

### 8.7 Schema SQLite lokal

Tabel yang boleh ada:

| Tabel | Fungsi dan kolom inti |
|---|---|
| `app_settings` | Schema version, global enabled, local server port, preferences. |
| `tiktok_channels` | Unique ID/username dan connection preferences; tanpa raw event/cookie plaintext. |
| `actions` | Metadata Action, duration, points, volume, screen, cooldown, flags, version. |
| `action_effects` | `action_id`, type, order, `config_json`, enabled. |
| `event_rules` | Audience type/config, trigger type/config, active, priority, version. Nama tabel adalah konfigurasi rule, bukan event history. |
| `event_rule_actions` | Join table dengan mode `all/random`. |
| `overlay_screens` | Screen 1–8, max queue, overflow policy. |
| `timer_rules` | Active, interval, action reference. |
| `media_assets` | Relative local path, MIME, size, checksum, duration, processing status. |
| `animation_assets` | Metadata katalog aset lokal berlisensi. |
| `points_accounts` | TikTok user ID, current balance, level, version, updated timestamp; tanpa riwayat event. |
| `schema_migrations` | Versi migration lokal. |

Tabel yang **dilarang**: `events`, `raw_events`, `normalized_events`, `event_payloads`, `event_history`, `points_ledger`, `execution_summaries`, `failed_events`, dan dead-letter event queue.

Constraint minimum:

- Unique `lower(name)` untuk Action dalam namespace user lokal.
- Unique `screen_number` dan check screen 1–8.
- Check queue length 0–1000, cooldown >= 0, duration > 0, interval > 0.
- `action_effects.config_json` selalu divalidasi kembali di Go berdasarkan effect type.
- `points_accounts` unique berdasarkan numeric TikTok user ID.
- Foreign key diaktifkan dan mutation konfigurasi memakai transaksi SQLite.
- SQLite memakai WAL mode, busy timeout, migration versioning, dan satu writer service.

### 8.8 Local data layout

```text
%LOCALAPPDATA%/{AppName}/
  users/{supabase_auth_user_id}/
    app.db
    media/{asset_id}/{filename}
    previews/{asset_id}/{filename}
  shared/
    animation-library/
```

- Relative path disimpan di SQLite; absolute path dibentuk dan divalidasi oleh Go.
- Import media menyalin file ke managed folder, melakukan MIME sniffing, menghitung SHA-256, dan membuat metadata secara atomik.
- Delete asset ditolak jika masih direferensikan Action.
- Export/backup hanya berisi konfigurasi serta media. Tidak ada event history atau execution history.
- File database dan media dipisahkan per Supabase Auth user ID agar logout/login akun lain tidak mencampur data.

### 8.9 Event non-persistence policy

- `NormalizedEvent`, connector event, template context, role snapshot, provider `MsgID`, gift combo, dan random-selection result hanya hidup di memori.
- Repository layer tidak memiliki method `SaveEvent`, `SaveExecution`, `AppendEventLog`, atau ekuivalennya.
- Integrasi TikPirate dilarang menjalankan `cmd/jsonl_capture`, menulis `events.jsonl`, menyalin event ke `public/`, atau mengekspos event melalui SSE controller. Data bergerak langsung dari channel Go ke in-memory ingest queue.
- In-memory live monitor boleh menampilkan maksimal 500 item ringkas dan menghapus item tertua; seluruhnya hilang saat app ditutup.
- Application log hanya boleh berisi lifecycle/error code teknis. Username, komentar, gift payload, profile data, dan event body harus di-redact.
- Crash report tidak boleh menyertakan heap dump, queue content, template context, atau payload TikTok.
- Metrics yang diizinkan hanya counter/histogram agregat tanpa user ID atau payload, misalnya event count, match count, latency, drop count, dan error code.
- Pending queue dan failed job tidak direstore setelah restart.

## 9. Arsitektur Teknis

### 9.1 Komponen

- **Wails App Shell** — lifecycle desktop, system tray, window, native dialogs, dan shutdown terkontrol.
- **React/TypeScript UI** — konfigurasi, simulator, status, dan logs melalui generated Wails bindings.
- **Application Service (Go)** — use cases dan transaksi domain; tidak bergantung langsung pada Wails, SQLite driver, atau Auth SDK.
- **TikTok Connector Adapter (Go)** — membungkus TikPirate/live-go, lifecycle koneksi, reconnect supervisor, provider metadata patch, dan capability report.
- **Event Normalizer (Go)** — type switch concrete events menjadi `NormalizedEvent` stabil.
- **Rule Engine (Go)** — audience/condition matching, cooldown, random selection, dan idempotency.
- **Execution Orchestrator (Go)** — membuat job dan mengoordinasikan Effects.
- **Local Queue Manager (Go)** — queue in-memory per screen dan retry selama proses masih hidup.
- **Local Overlay Server (Go)** — HTTP/WebSocket loopback untuk browser-source OBS/LIVE Studio.
- **Integration Adapters (Go)** — OBS WebSocket, Voicemod, Streamer.bot, webhook, keystrokes, dan Minecraft.
- **Supabase Auth Adapter (Go)** — login, refresh, logout, dan current-user identity saja.
- **SQLite Repository Adapter (Go)** — persistence konfigurasi dan current points balance; menolak event types pada compile-time/API boundary.
- **Local Media Store (Go)** — import, MIME validation, checksum, managed paths, dan local file serving.
- **In-Memory Live Monitor (Go)** — bounded status/error ringkas tanpa persistence payload.

Recommended Go package layout:

```text
cmd/desktop/                 Wails entrypoint
internal/app/                application services/use cases
internal/domain/             Action, EventRule, Effect, queue contracts
internal/tiktok/             TikPirate adapter + normalizer + supervisor
internal/rules/              matcher, cooldown, random selector
internal/execution/          orchestrator and effect registry
internal/overlay/            localhost HTTP/WebSocket server
internal/integrations/       obs, webhook, minecraft, voicemod, streamerbot
internal/auth/               Supabase Auth interface and adapter
internal/persistence/        repository interfaces
internal/persistence/sqlite/ local configuration and points balance
internal/media/              managed local media store
internal/monitor/            bounded in-memory runtime monitor
frontend/                    React + TypeScript + Vite
internal/persistence/sqlite/migrations/
```

Domain layer dilarang mengimpor Wails, SQLite driver, Supabase Auth client, atau TikPirate/live-go. Semuanya hanya implementation detail pada adapter boundary.

### 9.2 Event adapter contract

```go
type TikTokConnector interface {
    Connect(ctx context.Context, uniqueID string) (<-chan ConnectorEvent, error)
    Capabilities() CapabilitySet
    Close() error
}
```

`ConnectorEvent` minimal membawa `Type`, `Data`, `RoomID`, `Raw`, `ProviderMessageID`, `IsHistory`, dan `ReceivedAt`. Source TikPirate yang diaudit sudah membaca `WebcastResponse.Message.MsgId` serta `IsHistory`, dan sebagian protobuf juga memiliki `Common.MsgId`, tetapi `events.Event` saat ini tidak mempertahankan metadata envelope tersebut. Fork lokal wajib meneruskannya dari `connection.processFrame` ke adapter sebelum production; membuat ID acak tidak boleh menggantikan provider ID untuk dedupe/history filtering.

Normalizer wajib memakai `events.Event.Type` dan type assertion protobuf berikut:

- `events.EventChat` + `*proto.WebcastChatMessage` -> `chat`; deteksi command dilakukan setelah normalisasi.
- `events.EventJoin`, `events.EventShare`, dan `events.EventFollow` -> trigger convenience yang sudah di-sub-route TikPirate.
- `events.EventGift` + `*proto.WebcastGiftMessage` -> `gift`, termasuk diamond count, repeat count/end, group ID, user, dan `UserIdentity`; enrichment memakai `helpers.GiftStreakTracker` per live session.
- `events.EventLike` + `*proto.WebcastLikeMessage` -> `like`; delta memakai `Count`, sedangkan total telemetry memakai `helpers.LikeAccumulator`.
- `events.EventSubNotify` + `*proto.WebcastSubNotifyMessage` -> `subscribe` setelah status subscribe/resubscribe tervalidasi.
- `events.EventEmoteChat` + `*proto.WebcastEmoteChatMessage` -> `subscriber_emote` hanya jika identity/filter subscriber true.
- `events.EventLiveEnded` -> `stream_ended`; `events.EventReconnecting`, `EventConnected`, dan `EventDisconnected` adalah lifecycle signal, bukan user event.
- `events.EventOecLiveShopping` tidak boleh dinormalisasi sebagai `shop_purchase` tanpa bukti transaksi di fixture.
- Room user, question, battle, intro, banner, ranking, caption, goal, dan unknown event diabaikan atau diteruskan secara transient ke aggregate counters; tidak disimpan dan tidak memicu rule kecuali capability baru ditambahkan.

TikPirate menghasilkan pasangan raw + convenience untuk Social, Member, dan Control. Adapter hanya boleh memicu rule dari convenience event (`EventFollow`, `EventShare`, `EventJoin`, `EventLiveEnded`); `EventSocial`, `EventMember`, dan `EventControl` dipakai untuk diagnostic/capability transient agar satu provider message tidak mengeksekusi rule dua kali.

Gunakan provider `MsgID` sebagai event ID ketika tersedia. Jangan gunakan username sebagai primary identity; gunakan `User.Id`/`IdStr`. Nickname/username hanya dibawa dalam event context in-memory untuk template dan tidak disimpan sebagai event history.

### 9.3 Wails bindings minimum

```text
Auth.SignIn / SignOut / CurrentSession
Config.Load / Export / Import
Actions.List / Create / Update / Delete / Test
EventRules.List / Create / Update / Delete
OverlayScreens.List / UpdateQueueLimit / CopyURL / RotateToken
Timers.List / Create / Update / Delete
Simulator.Emit
Live.Connect / Disconnect / Status / Capabilities
Media.Upload / List / Delete / Preload
Integrations.List / Configure / Test
Runtime.LiveMonitor / Metrics
Runtime.DisableAll / QueueState / ClearQueue
```

Bindings memanggil application service Go. Frontend hanya memakai Supabase melalui `Auth.*`; seluruh konfigurasi disimpan melalui repository SQLite Go.

### 9.4 Local overlay protocol

Channel harus dipisah per workspace dan screen. Pesan minimum:

- `overlay.ready`
- `overlay.heartbeat`
- `job.queued`
- `job.start`
- `job.cancel`
- `job.started`
- `job.completed`
- `job.failed`
- `queue.state`
- `integration.status_changed`
- `live.status_changed`

Setiap pesan membawa `message_id`, `workspace_id`, timestamp, version, dan correlation ID.

Server bind ke `127.0.0.1` dan menolak Host/Origin yang tidak diizinkan. Remote/LAN overlay merupakan fitur terpisah yang disabled secara default dan membutuhkan TLS serta authentication.

### 9.5 Auth dan local runtime lifecycle

1. User login melalui Supabase Auth.
2. Go Auth adapter memperoleh user ID, access token, refresh token, dan expiry.
3. Refresh token disimpan di OS credential vault; token tidak disimpan di SQLite.
4. Aplikasi membuka database lokal yang di-namespace dengan Supabase Auth user ID.
5. Repository SQLite memuat konfigurasi dan validator membangun immutable `RuntimeSnapshot`.
6. Save dari UI divalidasi, ditulis dalam transaksi SQLite, lalu snapshot runtime diganti secara atomik.
7. Connect Live hanya dapat dimulai jika session Auth valid.
8. Event masuk langsung dari TikPirate/live-go, diproses dari memory queue, lalu dibuang setelah execute.
9. Logout menghentikan live connection, membersihkan seluruh event/queue/cooldown state dari memori, menutup SQLite, dan menghapus token dari credential vault.

Supabase tidak pernah mengetahui TikTok username yang sedang di-track, konfigurasi Action, Event Rule, points, media, maupun hasil eksekusi.

Gunakan OS single-instance mutex agar dua proses aplikasi pada mesin yang sama tidak membuka database user dan TikTok connection yang sama. Karena Supabase hanya Auth, pencegahan dua perangkat berbeda menjalankan channel yang sama berada di luar scope cloud dan harus dijelaskan kepada pengguna.

## 10. Validasi

### Action

- Name wajib; minimal satu effect.
- File type, ukuran, dan durasi divalidasi sebelum upload selesai.
- URL YouTube harus berasal dari host yang diizinkan.
- Webhook hanya HTTPS pada produksi.
- Scene/source/voice/action eksternal harus masih tersedia saat Save dan runtime.
- Cooldown dan points tidak boleh negatif.
- Overlay screen berada pada 1–8.
- Template dibatasi panjangnya dan divalidasi tokennya.

### Event

- Specific user membutuhkan user.
- Like count minimal 1.
- Command harus diawali `!` atau `/`.
- Minimum coins minimal 1.
- Specific gift/emote/sticker membutuhkan item.
- Team/points level minimal 0.
- Minimal satu Action pada kelompok all atau random.
- Referensi Action harus berada pada workspace yang sama.

### Overlay

- Queue length integer 0–1000.
- Screen number 1–8.
- Session token lokal cryptographically random, dapat dirotasi, dan berlaku hanya saat runtime desktop aktif.

### Auth dan local persistence

- Supabase hanya menerima Auth request; tidak ada domain mutation ke Supabase.
- Connect Live memerlukan access token yang valid atau refresh yang berhasil.
- Config JSON Effect harus lolos Go domain validation sebelum transaksi SQLite commit.
- Import media dianggap selesai hanya setelah file managed copy dan metadata SQLite memiliki checksum yang cocok.
- Event/domain runtime type tidak boleh diterima oleh repository SQLite API.
- Supabase Database URL, database password, dan `service_role` key pada environment/binary desktop merupakan build failure karena tidak dibutuhkan.

### Timer

- Interval > 0 dan dibatasi agar tidak menjadi flood. Rekomendasi minimum produksi: 0,1 menit atau 6 detik.
- Action wajib dan harus enabled.

## 11. Error Handling dan Recovery

- Form menampilkan error inline dan tidak menutup editor saat Save gagal.
- Unsaved changes memunculkan konfirmasi sebelum modal ditutup.
- Koneksi overlay melakukan reconnect dengan exponential backoff dan jitter.
- Job yang terputus sebelum `job_started` boleh di-retry; job yang sudah mulai memerlukan idempotency/ack khusus effect.
- Media yang gagal dimuat membuat job gagal secara terukur dan queue lanjut ke job berikutnya.
- Satu Effect gagal tidak otomatis membatalkan Effect lain, kecuali Action memakai mode `fail_fast` di masa depan.
- Integrasi offline ditampilkan sebelum live dan pada in-memory Live Monitor.
- Job yang gagal ditampilkan sementara pada in-memory live monitor lalu dibuang; tidak ada dead-letter event queue atau replay setelah restart.

## 12. Security dan Privacy

- Gunakan Supabase Auth session yang aman dan isolasi database/folder lokal berdasarkan immutable Auth user ID.
- Overlay URL lokal memakai opaque session token; jangan hanya mengandalkan screen number.
- Anon/publishable key boleh berada di desktop untuk Supabase Auth. Tidak ada akses PostgREST, Storage, Realtime, atau database dari aplikasi.
- Refresh token, optional TikTok session cookie, dan proxy credential disimpan melalui OS credential vault. Sesuai keputusan build lokal, password OBS, password Streamer.bot, dan ServerTap Key disimpan plaintext di record `setup_settings` SQLite, tidak dikirim ke Supabase, dan tidak diteruskan ke overlay renderer.
- Upload diperiksa MIME sebenarnya, malware, batas ukuran, dan content policy.
- Webhook dilindungi dari SSRF: allow-list protokol, blok private/link-local ranges secara default, DNS re-resolution protection, timeout, dan batas response.
- Keystroke, Minecraft command, OBS, Voicemod, dan Streamer.bot hanya melalui local companion yang dipasangkan, menampilkan izin per capability, dan menyediakan emergency stop.
- Command templates tidak boleh dieksekusi melalui shell umum; gunakan adapter dan argument serialization.
- Tidak ada audit log eksekusi. Perubahan konfigurasi cukup dilindungi transaksi SQLite dan tidak membutuhkan event context.
- Terapkan rate limit per workspace, user, trigger, dan integration.
- Sediakan tombol **Disable all automations** yang tetap dapat digunakan ketika queue penuh.
- Raw WebSocket/protobuf trace dari TikPirate disabled pada production. Mode debug default tetap memory-only; penulisan fixture ke file hanya boleh melalui mode developer eksplisit, menampilkan redaction warning, dan tidak tersedia pada build pengguna.
- Event TikPirate yang belum memiliki normalizer production harus tetap capability-gated walaupun protobuf dan `events.EventType` sudah ada.
- Fork TikPirate harus mengganti penggunaan logger global dengan logger adapter yang dapat di-redact; username, cookie, proxy credential, WSS query, payload, dan protobuf tidak boleh masuk log production.
- Event payload tidak boleh masuk application log, telemetry, analytics, atau crash report. Error reporting memakai code dan component name tanpa event context.

## 13. Non-functional Requirements

### Performa

- Event diterima hingga keputusan rule: p95 < 250 ms.
- Event diterima hingga job masuk queue: p95 < 500 ms.
- Job dikirim ke overlay Ready: p95 < 250 ms setelah mencapai kepala queue.
- UI list mampu menangani minimal 1.000 Actions dan 1.000 Event Rules dengan pencarian terdebounce.

### Reliabilitas

- Idempotent terhadap duplikasi event provider.
- Konfigurasi persisten di SQLite; event queue tidak persisten.
- Target crash-free live session minimal 99,5% pada versi production.
- Heartbeat overlay 10 detik; status stale setelah 30 detik tanpa heartbeat.
- Tidak ada burst timer setelah reconnect.
- TikPirate menangani reconnect WSS internal sampai `MaxRetries`; supervisor aplikasi memakai exponential backoff + full jitter dan membuat `golive.Client` baru setelah channel ditutup.
- Event history (`ConnectorEvent.IsHistory`) tidak pernah menjalankan Action.
- Gangguan Supabase Auth tidak menghentikan Action yang sedang dieksekusi. Connect baru dan akses akun memerlukan session valid; refresh failure ditampilkan tanpa menyimpan event.

### Kompatibilitas

- Browser-source Chromium pada OBS dan TikTok LIVE Studio.
- Desktop app: Windows 10/11 x64 dengan WebView2 sebagai prioritas pertama; macOS/Linux setelah adapter integrasi lokal lolos uji.
- Layout control page responsif mulai lebar 1024 px; konfigurasi kompleks di mobile hanya best effort.

### Aksesibilitas

- Semua kontrol memiliki accessible name.
- Modal mengunci focus dan dapat ditutup dengan Escape setelah konfirmasi perubahan.
- Status tidak dibedakan melalui warna saja.
- Keyboard navigation tersedia untuk grid, selector, dan library.

## 14. Observability

Live Monitor in-memory harus menampilkan secara ringkas:

- event diterima, cocok/tidak cocok, dan alasan;
- Action dipilih dan hasil random selection;
- penolakan karena cooldown, points, disabled, atau queue penuh;
- panjang queue per screen dan umur job tertua;
- latency per tahap;
- status overlay/local companion/integration;
- hasil setiap Effect beserta ephemeral correlation ID;
- simulator versus event produksi.

Metrik inti: events/minute, rule matches, executions, success rate, queue rejects, p95 latency, integration failures, dan reconnect count.

- Seluruh baris Live Monitor disimpan hanya di bounded memory dan hilang saat app ditutup.
- Tampilan tidak menampilkan comment body penuh secara default; gunakan event type dan status.
- Metrics hanya agregat dan tidak memiliki label user ID, username, comment, gift payload, atau product name.
- Tidak ada export event log, replay event, execution history, atau sink telemetry berisi event.

## 15. Acceptance Criteria

### Actions

- Pengguna dapat membuat, mencari, mengedit, dan menghapus Action.
- Action tidak dapat disimpan tanpa nama dan Effect.
- Minimal dua Effect berbeda dapat disimpan dalam satu Action dan menerima context yang sama.
- Cooldown global dan per-user menghasilkan hasil yang berbeda dan dapat diuji.
- Action yang mengubah points memperbarui current balance tepat sekali selama event masih berada pada dedupe cache sesi; tidak membuat ledger.
- Preview/test tidak menghasilkan external side effects tanpa opt-in.

### Events

- Semua enam audience mode dapat dipilih dan kondisi specific user muncul hanya bila relevan.
- Semua 13 trigger terdaftar; trigger yang belum dipancarkan connector disabled dengan alasan capability yang jelas.
- Trigger Join, First Activity, Share, Follow, Subscribe, Likes, Chat, Command, Gift Minimum, Specific Gift, dan Subscriber Emote lolos end-to-end test melalui adapter TikPirate atau dinonaktifkan otomatis bila fixture/capability runtime tidak tersedia.
- Event dapat menjalankan seluruh Action pada kelompok all dan satu Action pada kelompok random.
- First user activity hanya cocok sekali per user per live session.
- Command matching membedakan command token dari komentar biasa dan mendukung `!` serta `/`.
- Product-name kosong cocok dengan semua produk; nilai terisi menggunakan pencocokan substring case-insensitive.

### Overlay

- Delapan URL screen berbeda dapat dibuka bersamaan.
- Job pada Screen 1 tidak memblokir Screen 2.
- Dua job pada screen yang sama berjalan FIFO.
- Max queue menerima 0–1000 dan menolak nilai di luar rentang.
- UI berubah Offline -> Ready ketika renderer terhubung dan kembali Offline/Stale setelah timeout.
- Rotasi token memutus URL lama dan URL baru dapat reconnect.
- Playback tetap berjalan dari snapshot dan media lokal ketika jaringan Auth sementara terganggu.

### Connector

- Channel hasil `golive.Client.Connect` selalu dikuras oleh goroutine khusus dan tidak pernah menjalankan I/O pada receive loop.
- Event history, duplicate provider `MsgID`, dan repeat gift yang sama tidak menggandakan Action.
- Disconnect menghasilkan status UI dan reconnect supervisor; stream-ended tidak memicu reconnect loop.
- Capability report sesuai event type yang benar-benar dihasilkan adapter, bukan hanya type yang ada di protobuf.
- Load test membuktikan burst di atas buffer library tidak diam-diam hilang pada beban target; dropped-event counter selalu terlihat jika overload tetap terjadi.
- Test memastikan aplikasi tidak menjalankan `jsonl_capture`, `controller.mjs`, SSE port `8788`, atau membuat file event JSONL.

### Auth dan local persistence

- Supabase network traffic hanya menuju endpoint Auth; integration test memastikan tidak ada request PostgREST, Storage, Realtime, atau Edge Functions.
- Desktop tidak berisi database password/`service_role` key dan refresh token tidak disimpan plaintext.
- Setelah login, konfigurasi dimuat dari SQLite milik Auth user ID tersebut.
- Logout menutup database, membersihkan queue/event/cooldown cache, dan menghapus token credential vault.
- Schema SQLite tidak memiliki tabel atau kolom untuk raw event, normalized event, event payload, execution history, atau failed event.
- Live Monitor kosong kembali setelah restart.
- Import media memakai managed local path dan checksum; tidak mengunggah file ke Supabase.
- Single-instance mutex mencegah dua proses lokal menjalankan database dan channel yang sama.

### Event privacy

- Packet/event masuk hanya berada pada memory pipeline sampai Action selesai diputuskan/dijalankan.
- Event history dan duplicate provider `MsgID` ditolak dari in-memory cache tanpa database write.
- Event payload tidak muncul pada SQLite, file system, application log, analytics, atau crash report.
- Pending/failed events tidak dipulihkan setelah restart.
- Memory profiling test memastikan event context tidak disimpan oleh subscriber/listener setelah job selesai.

### Timer

- Timer default baru aktif dengan interval 5 menit.
- Timer mulai hanya ketika live dan berhenti ketika live selesai.
- Reconnect tidak mengeksekusi interval yang terlewat sebagai burst.
- Timer tidak dapat disimpan tanpa Action.

### Simulator

- Follow, Share, Subscribe/Super Fan, 15 Likes, dan selected Gift dapat disimulasikan.
- Event simulator melewati rule engine dan queue yang sama dengan event produksi.
- In-memory context dan Live Monitor menandai event sebagai simulated; penanda tidak dipersistenkan.
- Integrasi eksternal diblokir secara default.

## 16. Test Matrix Minimum

| Area | Kasus wajib |
|---|---|
| Audience | Setiap role cocok dan tidak cocok; specific user; perubahan role saat live. |
| Trigger | Happy path dan invalid condition untuk seluruh 13 trigger. |
| Random | 0/1/banyak Action, Action disabled, distribusi dalam sampel besar. |
| Cooldown | Global, per-user, keduanya aktif, boundary timestamp, restart service. |
| Points | Add, remove, saldo tidak cukup, in-session dedupe, concurrent SQLite balance update, restart semantics. |
| Gift combo | Non-combo, combo increment, duplicate repeat, combo settled. |
| Overlay | 8 koneksi, FIFO, parallel screen, queue 0, queue 1000, overflow, reconnect saat playing. |
| Media | Gambar, GIF, audio, video, YouTube invalid/removed, autoplay restriction. |
| Templates | Semua token, token hilang, Unicode/emoji, HTML injection, panjang maksimum. |
| Integrations | Online/offline, timeout, revoked permission, duplicate retry, emergency stop. |
| Timer | Start/stop live, reconnect, edit saat berjalan, delete, clock drift. |
| Simulator | Side-effect guard, normal rule path, logs, cooldown behavior. |
| Connector | History, provider MsgID duplicate, full channel, dropped counter, disconnect, reconnect exhausted, stream ended, device blocked, unknown protobuf. |
| Supabase Auth | Login, refresh, expiry, logout, credential vault, dan verifikasi tidak ada pemanggilan produk Supabase lain. |
| SQLite | Migration, transaction rollback, corruption handling, per-auth-user isolation, backup/export tanpa event. |
| Event privacy | Zero DB/file persistence, log redaction, bounded memory eviction, crash-report redaction, queue discarded on restart. |

## 17. Tahapan Implementasi

### Phase 1 — Core parity

- Actions CRUD dan composite Effects untuk animation, picture/GIF, audio, video, YouTube, alert, TTS.
- Events CRUD dengan capability-gated trigger; end-to-end untuk trigger yang didukung TikPirate/live-go.
- Rule engine, cooldown, points hook, gift-combo dedupe.
- Wails desktop shell, React/TypeScript UI, dan Go bindings.
- Supabase Auth-only adapter dan OS credential-vault session storage.
- SQLite migrations/repository untuk konfigurasi dan current points balance.
- Managed local media store, export/import konfigurasi, dan per-auth-user data isolation.
- In-memory event pipeline, queue, dedupe, cooldown, role cache, serta Live Monitor tanpa event persistence.
- Delapan overlay screens melalui localhost server, queue, session token, status realtime.
- Timer dan Event Simulator.
- In-memory Live Monitor dan emergency stop.

### Phase 2 — Integrations

- Chatbot, OBS scene/source, webhook.
- Local companion pairing dan permission model.
- Minecraft, keystrokes, Voicemod, Streamer.bot.
- Third-party adapter framework, custom goals, dan timer control.
- Stabilkan Subscribe dan subscriber emote dengan replay fixtures; lanjutkan riset discriminator fan-club sticker dan bukti transaksi Shop purchase jika data WebCast dapat diperoleh secara stabil dan legal.

### Phase 3 — Hardening

- Load test dan failure injection.
- Advanced queue policies, weighted random, effect ordering/delay.
- Templates/library management, import/export, dan version history.
- Aggregate runtime metrics serta backup/restore konfigurasi dan media; tidak ada event replay/history.

Seluruh phase merupakan ruang lingkup parity akhir; pembagian phase hanya urutan delivery.

## 18. Keputusan yang Masih Terbuka

Observasi tanpa akun LIVE/integrasi aktif tidak dapat membuka pilihan dinamis tertentu. Hal berikut harus diputuskan atau diverifikasi pada technical spike:

1. Provider dan daftar category pada Third-Party Action.
2. Arti dua slider TTS dan nilai/rentang persisnya.
3. Mode Activate OBS Source: show, hide, toggle, atau timed activation.
4. Daftar operasi Control Timer dan semantik dua nilai durasinya.
5. Durasi dan restore behavior Set Voicemod Voice.
6. Definisi waktu Top Gifter.
7. Semantik TikTok “First user activity”.
8. Fixture dan discriminator yang stabil untuk membedakan subscriber emote dari fan-club sticker; TikPirate sudah memancarkan `EventEmoteChat`, tetapi semantik fan sticker belum tervalidasi.
9. Batas file, codec, transcode, dan retensi media.
10. Apakah satu Action perlu urutan Effect eksplisit atau semua Effect berjalan bersamaan.
11. Apakah optional TikTok session cookie diperlukan untuk room terbatas/18+, serta UX penyimpanannya di OS credential vault tanpa pernah memasukkannya ke log.
12. Retensi media lokal dan kebijakan backup konfigurasi.
13. Kebijakan ketika akun yang sama menjalankan channel sama di dua perangkat, karena Supabase hanya Auth dan tidak dipakai untuk coordination.
14. Bukti payload transaksi untuk trigger TikTok Shop purchase; `EventOecLiveShopping` saat ini hanya berisi metadata product/shopping dan tidak boleh dianggap sebagai purchase.

Keputusan terbuka tidak boleh diisi dengan menebak perilaku proprietary. Gunakan spike integrasi, capability API aktual, dan uji pengguna.

## 19. Definition of Done

Fitur dianggap selesai ketika:

- seluruh acceptance criteria lulus pada automated test dan exploratory test;
- seluruh 18 Effect memiliki implementasi atau adapter production-ready;
- seluruh trigger dapat dinormalisasi dari connector atau diberi status capability-gated yang jelas; tidak ada trigger palsu yang tampil aktif;
- delapan overlay screens stabil dalam soak test minimal 4 jam;
- duplikasi event tidak menyebabkan pengulangan points atau efek berbahaya;
- security review untuk import media, webhook, local overlay token, dan local companion selesai;
- operator dapat memahami alasan setiap Action dieksekusi atau ditolak dari in-memory Live Monitor;
- dokumentasi setup OBS/LIVE Studio, local companion, simulator, dan emergency stop tersedia;
- tidak ada aset, merek, atau source code proprietary dari produk referensi yang digunakan tanpa lisensi;
- dependency TikPirate/live-go dipin ke commit teruji, lisensi 0BSD disertakan, provider metadata patch serta adapter contract memiliki replay/fixture tests;
- Supabase digunakan hanya untuk Auth dan network test membuktikan tidak ada domain data/event dikirim ke layanan Supabase lain;
- seluruh SQLite migration, transaction, per-auth-user isolation, dan backup/restore configuration tests lolos;
- schema SQLite dan repository API tidak menyediakan event/execution persistence;
- binary desktop tidak mengandung database password, `service_role`, TikTok cookie, proxy credential, refresh token, atau integration secret hard-coded;
- raw/normalized event, payload, execution result, dan failed event tidak ditemukan pada SQLite, file log, analytics, crash report, atau restart recovery;
- runtime live memproses event melalui memory-only pipeline dan membuangnya setelah execute.

## 20. Referensi Teknis

- TikTok connector snapshot: `third_party/live-go`
- TikPirate/live-go upstream: <https://github.com/PirateTok/live-go>
- TikPirate source commit yang diaudit: `6697c56ac4809c581d075b2d0aeb70a6fb55e108`
- Wails v2 documentation: <https://wails.io/docs/gettingstarted/development/>
- Supabase Auth architecture: <https://supabase.com/docs/guides/auth/architecture>
