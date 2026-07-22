# LiveFlow Studio 1.1.1

Versi 1.1.1 menambahkan Event List Box lokal dan memperbaiki konsistensi hasil gambar yang digunakan streamer sebagai panduan interaksi.

## Yang baru

- Event List Box dibangun otomatis dari Event dan Action pada preset aktif.
- Setiap event dapat ditampilkan atau disembunyikan tanpa mengubah aturan event aslinya.
- Daftar diurutkan berdasarkan nilai koin gift, lalu nama action.
- Pilihan 4 sampai 8 item per baris dengan ukuran dan jarak yang menyesuaikan secara proporsional.
- Gift image dan ikon event disematkan langsung ke PNG agar tetap muncul setelah diekspor.
- Caption menggunakan Luckiest Guy dengan dukungan judul satu atau dua baris.
- Hasil dapat diunduh sebagai PNG 1920 x 1080 dan disimpan hanya di komputer pengguna.

## Perbaikan

- Preview sekarang memakai PNG final dari renderer ekspor yang sama, bukan layout HTML terpisah.
- Tombol Download menyimpan data gambar yang sama persis dengan yang terlihat di preview.
- Perbaikan ukuran gambar, ikon Font Awesome, caption, jarak horizontal, dan jarak vertikal.
- Perbaikan pemuatan gift image dari cache lokal aplikasi pada build portable dan installer.

## Catatan pemasangan

Installer belum ditandatangani menggunakan sertifikat code-signing komersial. Windows SmartScreen dapat menampilkan peringatan `Unknown Publisher`; pastikan installer berasal dari repository release resmi dan cocok dengan `SHA256SUMS.txt`.
