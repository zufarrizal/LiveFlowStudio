# Changelog

Perubahan penting LiveFlow Studio dicatat di file ini. Repository bersifat privat; changelog tidak menggantikan release manifest dan checksum yang dihasilkan oleh build release.

## Unreleased

### Added

- Overlay Gallery dengan Gift Feed, Chat, Top Gifter, dan Top Liker realtime.
- Setting widget per akun untuk warna, background, accent, jumlah item, status aktif, URL permanen, preview lokal, dan test Cloudflare.
- Durable Object route dan WebSocket subscriber khusus Widget.
- Tombol Reset All untuk Goal Overlay dan sinkronisasi Goal berbasis nilai total TikTok ketika tersedia.
- Pengujian lintas akun untuk import/export dan pengujian Widget pada Go serta Cloud Overlay.

### Changed

- URL Overlay Gallery disederhanakan menjadi `/<username>/widget/<nama-overlay>` tanpa parameter tampilan; konfigurasi non-font dikirim lewat state realtime Cloudflare.
- Seluruh kontrol font di modal Customize Overlay Gallery dan Goal Overlay dihapus untuk menjaga tampilan konsisten.
- Specific Gift menjadi pemenang utama; Minimum coin hanya menjadi fallback. Satu update gift hanya menjalankan satu Event berbasis gift.
- Import/export konfigurasi menjadi portabel lintas akun: identitas tujuan dipertahankan dan ID Action, Event, serta Timer dibuat ulang bersama referensinya.
- Goal dan Widget tetap account-scoped menggunakan Supabase `user_id`, sedangkan state realtime sesi tidak disimpan sebagai histori event.

### Security

- Export tidak membawa TikTok username, public overlay URL, password integrasi, atau sesi login akun asal.
- Action Minecraft dan keystroke hasil import tetap nonaktif sampai ditinjau pengguna tujuan.
