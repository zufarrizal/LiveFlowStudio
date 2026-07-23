# LiveFlow Studio 1.1.3

Versi 1.1.3 membersihkan installer update lama secara otomatis setelah versi baru terbukti dapat berjalan dan akun berhasil diotorisasi.

## Perbaikan updater

- Pada login authorized pertama setelah versi baru dipasang, seluruh installer lama di cache update dihapus.
- Cleanup hanya dilakukan setelah konfigurasi cloud aplikasi berhasil.
- Marker versi disimpan di luar folder update agar folder installer dapat dikosongkan sepenuhnya.
- Versi aplikasi yang sama tidak memindai folder update untuk kedua kalinya.
- Cleanup diaktifkan kembali secara otomatis ketika versi aplikasi berikutnya terpasang.
- Jika penghapusan gagal, marker tidak disimpan sehingga aplikasi mencoba lagi setelah login berhasil berikutnya.
- File unduhan sementara tetap dibersihkan setelah proses download selesai atau gagal.

## Lokasi cache

Installer update disimpan sementara di `%LOCALAPPDATA%\LiveFlow Studio\updates\<versi>`. Marker cleanup disimpan di `%LOCALAPPDATA%\LiveFlow Studio\update-cleanup-version`.

## Catatan pemasangan

Installer belum ditandatangani menggunakan sertifikat code-signing komersial. Windows SmartScreen dapat menampilkan peringatan `Unknown Publisher`; pastikan installer berasal dari repository release resmi dan cocok dengan `SHA256SUMS.txt`.
