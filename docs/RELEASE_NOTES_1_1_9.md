# LiveFlow Studio 1.1.9

Versi 1.1.9 mempercepat respons Action ketika beberapa interaksi LIVE datang berdekatan, terutama Action yang menggabungkan Minecraft dan audio lokal.

## Deteksi TikTok LIVE

- Watcher LIVE mulai otomatis setelah login, tanpa tombol Connect atau toggle tambahan.
- Pemeriksaan JSON ringan berjalan sekitar setiap 10 detik dengan jitter dan hanya menganggap akun LIVE jika `roomId` valid serta status room aktif.
- Polling berhenti setelah LIVE ditemukan karena event diterima melalui koneksi realtime, kemudian watcher dimulai kembali 15 detik setelah room berakhir.
- Error jaringan memperlambat pemeriksaan secara progresif. Respons HTTP 403/429 memakai circuit breaker 5, 15, lalu 30 menit dan menghormati header `Retry-After`.
- Tombol manual sekarang hanya menjalankan **Check LIVE now** atau **Reconnect LIVE listener**.

## Eksekusi Action

- Seluruh Action non-keystroke dapat dimulai bersamaan tanpa menunggu Action Minecraft, audio, Goal, atau screen sebelumnya.
- Efek di dalam Action yang sama dijalankan secara paralel. Audio lokal tidak lagi menunggu command Minecraft selesai.
- Batas penerimaan 2.048 Action tetap dipertahankan sebagai perlindungan terhadap burst event yang tidak wajar.

## Keystroke

- Action yang mengandung keystroke tetap masuk ke satu antrean global.
- Keystroke berikutnya baru dimulai setelah seluruh Action keystroke sebelumnya selesai.
- Emergency stop dan batas maksimum keystroke per menit tetap berlaku.

## Pengujian

- Ditambahkan pengujian bahwa audio mulai ketika request Minecraft masih berjalan.
- Ditambahkan pengujian paralelisme efek overlay dan lokal.
- Ditambahkan pengujian bahwa Action keystroke tetap menggunakan antrean berurutan.
- Ditambahkan pengujian fast probe, watcher selalu aktif, berhenti saat listener tersambung, kembali setelah LIVE selesai, circuit breaker, dan `Retry-After`.

Source dan riwayat pengembangan dicatat di repository privat. Repository release publik hanya memuat binary Windows, manifest, checksum, dan catatan versi ini.
