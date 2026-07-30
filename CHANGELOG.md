# Changelog

Perubahan penting LiveFlow Studio dicatat di file ini. Repository bersifat privat; changelog tidak menggantikan release manifest dan checksum yang dihasilkan oleh build release.

## Unreleased

### Added

- Supervisor TikTok LIVE selalu aktif setelah login dengan status Watching, Checking, Backoff, dan Connected.
- Circuit breaker 5/15/30 menit untuk respons TikTok HTTP 403/429, termasuk dukungan header `Retry-After`.
- Pemeriksaan update otomatis melalui kanal GitHub Release binary-only, termasuk verifikasi SHA-256 dan konfirmasi pengguna sebelum installer dijalankan.
- Bounded Action dispatcher dan Live Execution Log untuk 15 job terbaru, termasuk lifecycle job serta hasil setiap efek.
- Klasifikasi error configuration, temporary, permanent, dan cancelled pada eksekusi Action.
- Automated test end-to-end untuk alur Event Simulator, Event Rule, dispatcher, Goal effect, dan execution lifecycle.
- Overlay Gallery dengan Gift Feed, Chat, Top Gifter, dan Top Liker realtime.
- Setting widget per akun untuk warna, background, accent, jumlah item, status aktif, URL permanen, preview lokal, dan test Cloudflare.
- Durable Object route dan WebSocket subscriber khusus Widget.
- Tombol Reset All untuk Goal Overlay dan sinkronisasi Goal berbasis nilai total TikTok ketika tersedia.
- Pengujian lintas akun untuk import/export dan pengujian Widget pada Go serta Cloud Overlay.

### Changed

- Deteksi LIVE memakai fast probe JSON sekitar setiap 10 detik dengan jitter, validasi `roomId` dan status LIVE, serta perlambatan progresif saat terjadi error; probing berhenti saat listener WebSocket aktif dan dimulai kembali 15 detik setelah LIVE berakhir.
- Tombol Connect/Disconnect TikTok diganti menjadi pemeriksaan atau reconnect manual karena watcher berjalan otomatis.
- Seluruh deskripsi dan microcopy produksi ditulis ulang dengan suara LiveFlow Studio; frasa referensi lama pada Actions, Events, Setup, Overlays, Goals, modal, dan empty state telah dihapus.
- Ikon Font Awesome pada sidebar diperbesar tanpa mengubah lebar navigasi atau susunan konten.
- Seluruh Action non-keystroke dapat dimulai bersamaan tanpa lock Minecraft, audio, Goal, atau screen pada dispatcher. Action yang mengandung keystroke tetap memakai satu antrean global sampai seluruh Action selesai.
- Efek lokal dan overlay di dalam satu Action dijalankan secara paralel, sehingga audio tidak menunggu respons Minecraft. Kegagalan satu efek tidak menghentikan efek lain dalam Action yang sama.
- Hanya pengiriman overlay Cloudflare yang di-retry maksimal tiga kali karena job visual dideduplikasi berdasarkan ID.
- Context sesi diteruskan sampai pengiriman overlay sehingga retry berhenti saat room LIVE berubah.
- Navigasi Overlays produksi kini hanya menampilkan Overlay Gallery dan Goal Overlays; setiap kategori memiliki daftar item yang langsung menuju widget atau Goal terkait.
- Tombol Save pada setiap Goal Overlay mengikuti pola Overlay Gallery: posisi, warna, ukuran, dan status nonaktif tetap konsisten serta hanya aktif ketika konfigurasi berubah.
- Notifikasi Setup, koneksi TikTok LIVE, Actions & Events, Overlay Gallery, dan Goal Overlays menggunakan toast global yang konsisten dan otomatis hilang setelah 3 detik.
- URL Overlay Gallery disederhanakan menjadi `/<username>/widget/<nama-overlay>` tanpa parameter tampilan; konfigurasi non-font dikirim lewat state realtime Cloudflare.
- Seluruh kontrol font di modal Customize Overlay Gallery dan Goal Overlay dihapus untuk menjaga tampilan konsisten.
- Specific Gift menjadi pemenang utama; Minimum coin hanya menjadi fallback. Satu update gift hanya menjalankan satu Event berbasis gift.
- Import/export konfigurasi menjadi portabel lintas akun: identitas tujuan dipertahankan dan ID Action, Event, serta Timer dibuat ulang bersama referensinya.
- Goal dan Widget tetap account-scoped menggunakan Supabase `user_id`, sedangkan state realtime sesi tidak disimpan sebagai histori event.

### Security

- Raw event dan execution history hanya berada di memori dan tidak disimpan ke SQLite maupun Supabase.
- Export tidak membawa TikTok username, public overlay URL, password integrasi, atau sesi login akun asal.
- Action Minecraft dan keystroke hasil import tetap nonaktif sampai ditinjau pengguna tujuan.
