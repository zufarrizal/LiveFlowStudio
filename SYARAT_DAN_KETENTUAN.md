# Syarat dan Ketentuan LiveFlow Studio

Terakhir diperbarui: 3 Agustus 2026

## 1. Ketergantungan pada layanan pihak ketiga

LiveFlow Studio menggunakan layanan pihak ketiga untuk menyediakan sebagian fiturnya, termasuk TikTok, Supabase, Cloudflare Workers, Telegram, GitHub, Saweria, OBS, Streamer.bot, Minecraft, MyInstants, dan Microsoft WebView2. Zufar Rizal tidak mengendalikan ketersediaan, batas penggunaan, kebijakan, API, harga, kuota, maupun perubahan teknis layanan tersebut.

Gangguan, pembatasan, penangguhan, penghentian, atau perubahan layanan pihak ketiga dapat menyebabkan sebagian atau seluruh fitur LiveFlow Studio tidak tersedia. Ketersediaan layanan tersebut tidak termasuk dalam jaminan uptime LiveFlow Studio.

## 2. Supabase

Supabase digunakan untuk autentikasi, pemeriksaan akun, dan layanan realtime tertentu. Project pada Free Plan yang menunjukkan aktivitas rendah dalam periode tujuh hari dapat dipause sesuai kebijakan Supabase. Project berbayar, kuota, backup, dan kebijakan restore mengikuti plan serta dokumentasi Supabase yang berlaku saat itu.

Jika Supabase dipause atau mengalami gangguan, login, pemeriksaan izin akun, RPC, dan fitur realtime yang bergantung padanya dapat berhenti berfungsi sampai layanan pulih.

Referensi resmi:

- [Supabase billing and plans](https://supabase.com/docs/guides/platform/billing-on-supabase)
- [Supabase production checklist](https://supabase.com/docs/guides/deployment/going-into-prod)

## 3. Cloudflare Workers

Cloudflare digunakan untuk overlay dan komunikasi realtime tertentu. Batas request, CPU, koneksi, build, dan resource lain mengikuti plan serta dokumentasi Cloudflare yang berlaku. Jika kuota tercapai atau deployment mengalami gangguan, overlay dapat gagal dimuat atau menerima pembaruan.

Referensi resmi:

- [Cloudflare Workers limits](https://developers.cloudflare.com/workers/platform/limits/)
- [Cloudflare Static Assets billing and limitations](https://developers.cloudflare.com/workers/static-assets/billing-and-limitations/)

## 4. Shop dan Telegram

Shop di LiveFlow Studio hanya menampilkan katalog Zal Digital. Pemesanan, pembayaran, refund, dukungan pelanggan, dan pengiriman produk berlangsung melalui bot Telegram atau kanal resmi Zal Digital. LiveFlow Studio tidak menyimpan detail pembayaran dan tidak menjamin ketersediaan Telegram.

Harga, stok, isi produk, lisensi produk, serta ketentuan refund mengikuti informasi yang diberikan pada proses transaksi terkait.

## 5. MyInstants dan konten pengguna

Sound Library dan import konfigurasi dapat menghubungi MyInstants untuk mencari, preview, atau mengunduh audio. Pengguna bertanggung jawab memastikan penggunaan audio, gambar, video, komentar, dan media lain mematuhi hak cipta, aturan platform, serta izin yang diperlukan.

## 6. Tanggung jawab operasional

Pemilik atau administrator layanan bertanggung jawab untuk:

- memantau status project Supabase dan Cloudflare;
- memantau penggunaan dan batas kuota plan;
- melakukan upgrade plan jika membutuhkan kapasitas atau ketersediaan lebih tinggi;
- menjaga credential deployment dan signing di luar repository;
- memperbarui informasi pengguna ketika kebijakan pihak ketiga berubah; dan
- menguji integrasi penting sebelum mendistribusikan versi aplikasi baru.

Penggunaan paket gratis untuk produksi merupakan keputusan pemilik layanan. Zufar Rizal tidak menjamin paket gratis akan tersedia selamanya, mempertahankan batas yang sama, atau sesuai untuk seluruh jumlah pengguna.

## 7. Perubahan ketentuan

Syarat dan ketentuan ini dapat diperbarui untuk mengikuti perubahan fitur, arsitektur, peraturan, atau kebijakan penyedia pihak ketiga. Versi terbaru yang disediakan bersama aplikasi atau melalui kanal resmi menggantikan versi sebelumnya.
