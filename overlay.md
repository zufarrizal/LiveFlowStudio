# Rencana Supabase Overlay

Status: **rencana untuk implementasi berikutnya — belum diterapkan**.

## Tujuan

Menyediakan URL Overlay berbasis domain Supabase yang dapat digunakan sebagai Browser Source di OBS atau LIVE Studio, tanpa memindahkan koneksi TikTok LIVE dari aplikasi desktop.

Contoh URL yang dituju:

```text
https://aarxesjnparsdpzrjbpt.supabase.co/functions/v1/overlay?screen=1
```

## Arsitektur

```text
TikTok LIVE
    ↓
Backend Go desktop (TikPirate/live-go)
    ↓
Action Engine
    ├── Efek PC lokal: Audio, Minecraft, keystroke, dan integrasi lokal
    └── Efek visual: Animation, Picture/GIF, Video, YouTube, dan Alert
            ↓
       Supabase Realtime Broadcast
            ↓
       Halaman Overlay
            ↓
       OBS / LIVE Studio
```

## Pembagian tanggung jawab

### Aplikasi desktop Go

- Menjaga koneksi jangka panjang ke TikTok LIVE.
- Menerima dan menormalisasi event TikTok.
- Mencocokkan event dengan Event Rules dan Actions.
- Menjalankan efek lokal langsung di PC.
- Mengirim hanya efek visual ke Supabase Realtime Broadcast.
- Tidak menyimpan event TikTok ke database.

Koneksi TikTok tidak dipindahkan ke Supabase Edge Functions karena proses tersebut harus hidup terus-menerus, sedangkan Edge Functions memiliki batas waktu worker.

### Supabase Realtime

- Menjadi jalur pengiriman Action visual dari aplikasi desktop ke Overlay.
- Mengirim pesan menggunakan Broadcast melalui WebSocket atau REST.
- Tidak digunakan sebagai penyimpanan histori event.
- Menggunakan private channel, bukan public channel.
- Topik dipisahkan berdasarkan installation ID dan nomor screen.

Contoh topik:

```text
overlay:<installation-id>:screen:1
```

Contoh payload:

```json
{
  "jobId": "uuid",
  "screen": 1,
  "duration": 5,
  "effects": ["alert", "animation"],
  "settings": {
    "alertText": "Thanks {username}!",
    "animation": "hearts"
  },
  "context": {
    "username": "viewer_name",
    "giftname": "Rose",
    "giftcount": "1"
  }
}
```

### Halaman Overlay

- Dapat dikirim sebagai HTML dari Supabase Edge Function.
- Menghubungkan JavaScript ke Supabase Realtime.
- Berlangganan pada channel sesuai installation ID dan screen.
- Menyimpan antrean Action hanya di memori browser.
- Mengatur durasi, pergantian job, dan pembersihan efek setelah selesai.
- Tidak menampilkan judul Action secara otomatis.
- Hanya merender:
  - Show Animation
  - Show Picture / GIF
  - Play Video File
  - Play YouTube Video
  - Show Alert (User + Text)

Audio tetap dimainkan langsung oleh aplikasi desktop dan tidak masuk Overlay.

### Supabase Storage

- Menyimpan Picture/GIF dan video yang harus diakses oleh Overlay HTTPS.
- Aplikasi desktop mengunggah media saat Action disimpan.
- Action menyimpan object path atau public/signed URL, bukan path file Windows.
- Aturan bucket dan masa berlaku signed URL perlu ditentukan sebelum implementasi.

Media lokal dari `127.0.0.1` tidak digunakan oleh Overlay Supabase karena halaman HTTPS tidak seharusnya bergantung pada server HTTP lokal.

## Keamanan

- Publishable key boleh berada di aplikasi desktop dan halaman Overlay.
- Secret key dan service-role key tidak boleh dimasukkan ke frontend atau EXE.
- Gunakan Supabase Auth/JWT untuk private Realtime channel.
- Gunakan installation ID acak agar setiap instalasi memiliki ruang terpisah.
- Terapkan Realtime Authorization/RLS agar pengguna hanya dapat bergabung ke channel miliknya.
- Backend desktop hanya boleh mengirim payload Overlay setelah username disetujui Admin.
- Jangan memakai channel publik karena pengguna lain dapat menebak channel atau mengirim payload palsu.

## Keterbatasan domain Supabase

Custom domain Supabase ditujukan terutama untuk API, bukan hosting frontend umum. Edge Function secara teknis dapat mengembalikan HTML Overlay, tetapi fungsi tersebut hanya digunakan untuk menyajikan halaman. Koneksi realtime dilakukan langsung dari JavaScript Overlay ke Supabase Realtime, bukan dengan mempertahankan WebSocket di dalam Edge Function.

Jika hosting melalui Edge Function kurang stabil atau sulit dikelola, alternatif yang direkomendasikan adalah hosting halaman Overlay di Cloudflare Pages/Vercel dan tetap memakai Supabase Realtime serta Storage.

## Tahapan implementasi nanti

1. Tambahkan Supabase Auth atau token instalasi untuk Overlay.
2. Buat kebijakan private Realtime channel per installation ID.
3. Buat publisher Broadcast di backend Go.
4. Buat Edge Function yang mengirim HTML/JavaScript Overlay.
5. Pindahkan antrean Overlay dari server Go ke JavaScript halaman Overlay.
6. Buat bucket Storage untuk gambar dan video.
7. Tambahkan upload media dari aplikasi desktop ke Storage.
8. Ubah URL pada Overlay Screen Settings menjadi URL Supabase.
9. Uji delapan screen secara terpisah.
10. Uji reconnect, duplicate job, queue limit, media gagal, dan Action campuran lokal/Overlay.
11. Pertahankan fallback Overlay lokal `127.0.0.1:18080` selama migrasi.

## Referensi resmi

- [Supabase Realtime Broadcast](https://supabase.com/docs/guides/realtime/broadcast)
- [Supabase Realtime Limits](https://supabase.com/docs/guides/realtime/limits)
- [Supabase Edge Functions](https://supabase.com/docs/guides/functions)
- [Edge Functions WebSocket timeouts](https://supabase.com/docs/guides/troubleshooting/edge-functions-worker-timeouts-and-websocket-drops)
- [Supabase Custom Domains](https://supabase.com/docs/guides/platform/custom-domains)
