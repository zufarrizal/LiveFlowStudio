# LiveFlow Studio 1.1.2

Versi 1.1.2 meningkatkan ketepatan pemrosesan event LIVE, kestabilan overlay, dan ketahanan aplikasi ketika koneksi internet atau TikTok terputus sementara.

## Perbaikan event LIVE

- Like dari setiap viewer sekarang diakumulasi menggunakan TikTok user ID, bukan nama yang dapat berubah.
- Paket Like berfrekuensi tinggi digabung dalam interval singkat agar SQLite dan Cloudflare tidak menerima penulisan berlebihan.
- Event numerik divalidasi lebih ketat sebelum Action dijalankan.
- Cooldown dikembalikan dengan benar ketika Action gagal dimasukkan ke antrean.
- Batas pemrosesan burst mencegah satu sumber event membebani aplikasi secara berlebihan.
- Beberapa Event berbeda tetap dapat menjalankan Action yang sama tanpa dianggap duplikat.

## Overlay dan koneksi

- Pesan realtime Cloudflare dikirim melalui antrean berurutan agar Goal dan widget tidak tampil terbalik.
- Top Liker dan Top Gifter memakai identitas viewer yang konsisten di aplikasi lokal dan Cloudflare.
- Snapshot ranking dikirim ulang setelah koneksi Cloudflare pulih.
- Like Goal diperbarui secara efisien tanpa kehilangan nilai total.
- Gangguan Supabase sementara tidak langsung memutus LIVE; otorisasi terakhir yang sah diberi grace maksimal 15 menit.
- Disable akun, masa aktif habis, dan perubahan resmi oleh Admin tetap diterapkan segera.

## Timer, import, dan update

- Timer mempertahankan sisa waktunya ketika LIVE reconnect dan tidak dimulai ulang oleh status koneksi yang sama.
- File konfigurasi yang memakai effect belum tersedia sekarang ditolak saat import dengan pesan yang jelas.
- Aplikasi memeriksa release baru secara berkala setiap enam jam selama pengguna sudah login.

## Catatan pemasangan

Installer belum ditandatangani menggunakan sertifikat code-signing komersial. Windows SmartScreen dapat menampilkan peringatan `Unknown Publisher`; pastikan installer berasal dari repository release resmi dan cocok dengan `SHA256SUMS.txt`.
