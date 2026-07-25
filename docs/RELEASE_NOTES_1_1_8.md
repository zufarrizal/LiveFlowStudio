# LiveFlow Studio 1.1.8

Versi 1.1.8 memperbaiki alur Events, Event Simulator, dan koneksi Saweria sekaligus membuat navigasi aplikasi terasa lebih halus.

## Events dan katalog gift

- Pencarian gift pada seluruh dropdown sekarang hanya menampilkan hasil yang benar-benar cocok dengan kata pencarian.
- Daftar dropdown gift tetap berada di atas konten modal dan tidak lagi terpotong di bagian bawah.
- Tata letak Event Simulator dirapikan dan validasi tombol simulasi dibuat konsisten.
- Label tombol pembuatan Event disederhanakan menjadi `New Event`.

## Saweria

- Test Donation dari dashboard Saweria dapat diterima berulang kali tanpa tertahan oleh deduplikasi payload lama.
- Saweria Alert dan MediaShare dapat menjalankan Action meskipun TikTok LIVE belum terhubung atau belum memiliki `roomId`.
- Payload gambar milik Donation Alert tidak lagi keliru diklasifikasikan sebagai MediaShare.

## Navigasi dan tampilan

- Indikator aktif pada sidebar disejajarkan dengan ukuran ikon.
- Indikator sidebar sekarang bergerak halus menuju menu yang dipilih.
- Konten halaman menggunakan transisi ringan saat berpindah melalui menu utama.

## Pemeliharaan

- Struktur JSX pada tabel Events dan Timer dirapikan tanpa mengubah perilaku.
- Logika pembaruan Timer dan ringkasan Action Event dipusatkan agar lebih mudah dirawat.
- Export konfigurasi mencatat versi aplikasi `1.1.8` dan tetap menggunakan format arsip terbaru.

## Catatan pemasangan

Installer belum ditandatangani menggunakan sertifikat code-signing komersial. Windows SmartScreen dapat menampilkan peringatan `Unknown Publisher`; unduh hanya dari repository release resmi dan cocokkan file dengan `SHA256SUMS.txt`.
