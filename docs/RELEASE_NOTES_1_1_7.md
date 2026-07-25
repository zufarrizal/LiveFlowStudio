# LiveFlow Studio 1.1.7

Versi 1.1.7 meningkatkan kejelasan visual Event List Box agar gambar referensi lebih cepat dibaca saat digunakan selama livestream.

## Event Likes

- Event Likes sekarang memakai ikon hati merah pada daftar pilihan dan hasil PNG.
- Nilai threshold Likes ditampilkan dengan teks putih di tengah hati pada preview dan hasil PNG.
- Daftar pilihan tetap ringkas: threshold juga tersedia pada subjudul tanpa memadatkan ikon kecil.

## Event Saweria

- Nominal Saweria seperti `Rp 1K` sekarang menggunakan teks putih agar kontras dengan kotak visual gelap.
- Warna nominal konsisten pada daftar Event, preview, dan file PNG.

## Keterbacaan label

- Ukuran nama Action di bawah setiap gambar Event diperbesar untuk seluruh pilihan 4 sampai 8 kolom.
- Posisi vertikal label diseimbangkan agar ruang bagian atas dan bawah kotak terlihat lebih rapi.
- Teks satu maupun dua baris tetap menggunakan renderer yang sama pada preview dan hasil unduhan.

## Export dan import konfigurasi

- Export tetap memakai format konfigurasi terbaru dan mencatat versi aplikasi `1.1.7`.
- Setup, preset aktif, Action, Event, Timer, Screen, Goal, Overlay Gallery, dan Event List Box tetap dapat dipindahkan tanpa membawa identitas akun, credential, data realtime, atau progress Goal sesi.
- Import format saat ini dan format lama tetap didukung dengan remapping referensi yang aman.

## Catatan pemasangan

Installer belum ditandatangani menggunakan sertifikat code-signing komersial. Windows SmartScreen dapat menampilkan peringatan `Unknown Publisher`; unduh hanya dari repository release resmi dan cocokkan file dengan `SHA256SUMS.txt`.
