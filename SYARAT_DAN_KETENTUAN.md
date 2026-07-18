# Syarat dan Ketentuan LiveFlow Studio

Terakhir diperbarui: 18 Juli 2026

## 1. Ketergantungan pada layanan pihak ketiga

LiveFlow Studio menggunakan layanan pihak ketiga untuk menyediakan sebagian fiturnya, termasuk TikTok, Supabase, Cloudflare Workers & Pages, OBS, Streamer.bot, Minecraft, MyInstants, dan Microsoft WebView2. Walet Agensi tidak mengendalikan ketersediaan, batas penggunaan, kebijakan, API, harga, maupun perubahan teknis layanan-layanan tersebut.

Gangguan, pembatasan, penangguhan, penghentian, atau perubahan pada layanan pihak ketiga dapat menyebabkan sebagian atau seluruh fitur LiveFlow Studio tidak tersedia. Ketersediaan layanan pihak ketiga tidak termasuk dalam jaminan uptime LiveFlow Studio.

## 2. Supabase Free

Pada saat dokumen ini diperbarui, project pada paket Supabase Free dapat dipause setelah sekitar satu minggu tidak aktif. Ketika project dipause, pemeriksaan izin username, Supabase Auth, RPC, dan Supabase Realtime tidak dapat digunakan sampai pemilik project melakukan restore atau unpause melalui Supabase Dashboard.

Project Free yang telah dipause dapat direstorasi dalam jangka waktu yang ditentukan Supabase. Pada saat dokumen ini diperbarui, jangka waktu restore tersebut adalah 90 hari. Kebijakan dan jangka waktu ini dapat berubah sewaktu-waktu berdasarkan keputusan Supabase.

Jika Supabase dipause atau mengalami gangguan, halaman Cloudflare Overlay masih dapat dibuka, tetapi halaman tersebut mungkin tidak dapat terhubung ke Realtime atau menerima Action dari aplikasi.

Referensi kebijakan:

- [Supabase Pricing](https://supabase.com/pricing)
- [Supabase HTTP status codes](https://supabase.com/docs/guides/troubleshooting/http-status-codes)
- [Supabase Free project retention update](https://supabase.com/changelog?next=Y3Vyc29yOnYyOpK0MjAyNC0wOC0wOVQwMjowNjowM1rOAGs8uQ%3D%3D&restPage=2)

## 3. Cloudflare Workers & Pages Free

Pada saat dokumen ini diperbarui, Cloudflare tidak mencantumkan kebijakan yang mempause deployment Workers atau Pages Free hanya karena tidak aktif. Deployment dapat tetap tersedia selama project dan akun Cloudflare tetap aktif, tidak dihapus, tidak dinonaktifkan, serta tetap mematuhi ketentuan Cloudflare.

Permintaan yang hanya menyajikan Worker Static Assets dinyatakan gratis dan tidak dibatasi jumlah request. Jika sebuah request menjalankan kode Worker, batas paket Workers Free yang berlaku pada saat dokumen ini diperbarui adalah 100.000 request per hari dan 10 milidetik CPU per invocation. Kuota request direset setiap pukul 00:00 UTC. Jika batas tercapai, request Worker dapat gagal sampai kuota direset.

Cloudflare Pages Free memiliki batas build bulanan dan batas teknis lainnya. Batas tersebut dapat berubah dan tidak menjamin layanan selalu tersedia tanpa gangguan.

Referensi kebijakan:

- [Cloudflare Workers limits](https://developers.cloudflare.com/workers/platform/limits/)
- [Cloudflare Workers Static Assets billing and limitations](https://developers.cloudflare.com/workers/static-assets/billing-and-limitations/)
- [Cloudflare Pages limits](https://developers.cloudflare.com/pages/platform/limits/)

## 4. Tanggung jawab operasional

Pemilik atau administrator layanan bertanggung jawab untuk:

- memantau status project Supabase dan Cloudflare;
- melakukan restore atau unpause Supabase jika diperlukan;
- memantau penggunaan dan batas kuota paket Free;
- melakukan upgrade paket apabila kapasitas, stabilitas, atau jaminan ketersediaan yang lebih tinggi dibutuhkan; dan
- memperbarui informasi kepada pengguna apabila kebijakan layanan pihak ketiga berubah.

Penggunaan paket gratis untuk kebutuhan produksi merupakan keputusan dan tanggung jawab pemilik layanan. Walet Agensi tidak menjamin bahwa paket gratis dari penyedia pihak ketiga akan tersedia selamanya, mempertahankan batas yang sama, atau sesuai untuk seluruh jumlah pengguna.

## 5. Perubahan ketentuan

Syarat dan ketentuan ini dapat diperbarui untuk mengikuti perubahan fitur LiveFlow Studio, arsitektur layanan, peraturan, atau kebijakan penyedia pihak ketiga. Versi terbaru yang disediakan bersama aplikasi atau melalui kanal resmi Walet Agensi menggantikan versi sebelumnya.
