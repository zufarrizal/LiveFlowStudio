# LiveFlow Studio 1.1.4

Versi 1.1.4 memperbaiki koneksi realtime Saweria agar Alert dan MediaShare dapat diterima dengan stabil oleh aplikasi.

## Perbaikan Saweria

- Koneksi realtime Saweria sekarang memakai handshake TLS yang kompatibel dengan proteksi Cloudflare Saweria.
- Saweria Alert dan MediaShare diterima melalui satu koneksi dan satu stream key.
- Status koneksi menampilkan kode HTTP yang sebenarnya ketika handshake ditolak.
- Retry otomatis tetap berjalan saat koneksi terputus tanpa bergantung pada tombol Connect to TikTok LIVE.
- Event Saweria diproses langsung di memori tanpa menyimpan riwayat aktivitas ke SQLite atau Supabase.

## Catatan pemasangan

Installer belum ditandatangani menggunakan sertifikat code-signing komersial. Windows SmartScreen dapat menampilkan peringatan `Unknown Publisher`; pastikan installer berasal dari repository release resmi dan cocok dengan `SHA256SUMS.txt`.
