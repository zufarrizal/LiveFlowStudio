# LiveFlow Studio 1.2.0

Versi 1.2.0 menambahkan katalog produk Zal Digital, kontrol Action yang lebih cepat, refresh gift catalog dari header, serta alur import konfigurasi yang lebih aman dan portabel.

## Shop dan Store Support

- Halaman **Shop** menampilkan produk aktif, harga, status stok, badge, dan detail dari katalog Zal Digital.
- Seluruh area kartu produk dapat membuka detail produk.
- **Buy on Telegram** membuka bot resmi langsung pada produk yang dipilih.
- **Store Support** tersedia pada header Shop dan modal detail untuk membuka bot resmi tanpa memilih produk.
- LiveFlow Studio tidak memproses transaksi, pembayaran, atau pengiriman produk; seluruh proses tersebut tetap berlangsung melalui bot Telegram Zal Digital.

## Kontrol Action dari tabel

- Durasi Action dapat diubah langsung dari tabel tanpa membuka modal edit.
- Action dapat diaktifkan atau dinonaktifkan per baris.
- Efek Animation, Picture/GIF, Sound, Video, dan YouTube yang sudah dikonfigurasi dapat diaktifkan atau dinonaktifkan tanpa menghapus pengaturannya.
- Status efek tersimpan di SQLite dan ikut dalam export/import JSON. Minimal satu efek harus tetap aktif pada setiap Action.

## Export dan import konfigurasi

- Export tetap berupa file JSON dan tidak menyertakan file audio.
- Import menampilkan preflight jumlah Action, Event, Timer, audio yang perlu diunduh, audio yang dapat digunakan kembali, dan media lokal yang hilang sebelum mengubah data.
- Audio MyInstants yang belum tersedia diunduh otomatis dari sumber resmi, dengan validasi domain, ukuran maksimal 12 MB per file, maksimal 100 audio unik, dan batas total 256 MB per import.
- File konfigurasi dan audio dapat diverifikasi dengan SHA-256. Download memakai staging dan rollback agar konfigurasi lama tetap aman jika proses gagal atau dibatalkan.
- Backup JSON otomatis dibuat sebelum import mengganti konfigurasi preset aktif.
- Import mematikan Actions global dan membatalkan job aktif/menunggu. Action dengan Picture/GIF atau Video lokal yang tidak tersedia pada komputer tujuan otomatis dinonaktifkan.
- Identitas akun, TikTok username, credential, URL privat, dan progress sesi tidak ikut dipindahkan.

## Gift catalog dan antarmuka

- Tombol **Refresh gifts** tersedia pada header dari seluruh halaman aplikasi.
- Gift catalog otomatis diperbarui setelah import konfigurasi berhasil.
- Posisi ikon dan teks pada tombol pemeriksaan LIVE telah diselaraskan.
- Konfirmasi hapus preset memakai modal aplikasi yang konsisten.

## Catatan upgrade

- Tinjau kembali setiap Action setelah import sebelum mengaktifkan Actions global.
- Koneksi internet diperlukan ketika import harus memulihkan audio dari MyInstants.
- Installer belum menggunakan sertifikat code-signing komersial. Windows dapat menampilkan **Unknown Publisher** atau peringatan SmartScreen; unduh hanya dari repository resmi dan cocokkan SHA-256.

## Dokumen distribusi

- EULA, Privacy Notice, Quick Start, dan Third-Party Notices telah diperbarui khusus untuk versi 1.2.0.
- Dokumen menjelaskan Shop melalui Telegram, pemulihan audio MyInstants saat import, penyimpanan credential, layanan jaringan, update otomatis, dan batas tanggung jawab layanan pihak ketiga.
- Keempat dokumen tersedia di dalam installer dan portable ZIP.

Source code dan riwayat pengembangan disimpan di repository privat. Repository release publik hanya memuat binary Windows, manifest, checksum, README, dan catatan versi ini.
