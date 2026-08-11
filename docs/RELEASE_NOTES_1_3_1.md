# LiveFlow Studio 1.3.1

Versi 1.3.1 memperbaiki konsistensi Repeat Gift Combo, menambahkan pengujian berulang yang lebih realistis, dan menjaga eksekusi Action tetap dapat dipantau ketika jendela aplikasi diminimize.

## Gift combo dan pacing Action

- Repeat Gift Combo yang sudah diterima menyelesaikan seluruh delta gift walaupun Action pertama mengaktifkan global cooldown atau user cooldown.
- Cooldown tetap berlaku untuk combo baru dan Event lain; pengecualian hanya hidup selama combo yang sama masih aktif.
- Setiap Action hasil Repeat Gift Combo memakai jeda output tetap 0,5 detik.
- Action visual menunggu durasi tampilnya selesai, kemudian menambahkan jeda 0,5 detik sebelum Action combo berikutnya dimulai.
- Action visual pada Overlay Screen yang sama tetap diproses berurutan agar burst combo tidak menumpuk atau hilang ketika antrean lokal penuh.

## Pengujian Action dan Gift

- Kontrol **Test runs** menjalankan Action yang dipilih sebanyak 1-100 kali dalam satu batch setelah countdown lima detik.
- Setiap run Test Action mengisi `{giftcount}` dengan nilai `1`, sehingga command preview tidak lagi menerima nilai default `0`.
- Kontrol **Gift count** mengirim 1-100 gift sebagai satu combo dari viewer simulasi yang sama.
- Jarak input antar-gift diacak antara 0,2 dan 1,0 detik agar simulasi menyerupai tap manusia.
- Interval input Gift yang acak terpisah dari pacing output Action: Action hasil combo tetap memakai jeda tetap 0,5 detik.
- Action tanpa Repeat Gift Combo tetap berjalan satu kali untuk satu combo, sedangkan Action dengan Repeat Gift Combo berjalan sesuai jumlah gift.

## Audio dan Live Execution Log

- Audio lokal diputar melalui player Windows di backend sehingga playback tidak bergantung pada timer WebView dan tetap dimulai ketika jendela aplikasi diminimize.
- Format lokal yang didukung mencakup MP3, WAV PCM, dan Ogg Vorbis. M4A memakai komponen media Windows dan memberikan petunjuk Media Feature Pack jika komponen tidak tersedia.
- Backend menyimpan riwayat berbatas untuk Action aktif dan hasil terminal terbaru hanya di memori.
- Live Execution Log melakukan resync setelah login dan ketika jendela kembali aktif, sehingga lifecycle yang terlewat saat minimize dapat direkonstruksi tanpa menyimpan histori ke disk.

## Distribusi

- Release memuat installer Windows x64, ZIP portable, `release-manifest.json`, `release-manifest-signatures.json`, dan `SHA256SUMS.txt`.
- Manifest ditandatangani dengan Ed25519 dan mengikat nama, ukuran, serta SHA-256 installer dan ZIP portable.
- Paket 1.3.1 belum memiliki Authenticode komersial. Dengan persetujuan eksplisit owner, release unsigned ini dipromosikan menjadi stable Latest setelah manifest Ed25519, checksum, build, smoke test, dan aset publik diverifikasi; updater versi 1.3.0 dan sesudahnya dapat menawarkannya secara otomatis.
- EULA, Privacy Notice, Quick Start, Third-Party Notices, README publik, checklist, dan changelog telah disinkronkan untuk versi 1.3.1.

Source code dan riwayat pengembangan tetap berada di repository privat. Repository release publik hanya memuat artefak Windows dan dokumentasi distribusi.
