# LiveFlow Studio 1.3.2

Versi 1.3.2 memberi kontrol pacing Repeat Gift Combo per Action dan merapikan output build portable.

## Repeat Gift Combo

- **Repeat by Gift Combo** aktif secara default pada Action baru.
- **Add 0.5 delay** tersedia tepat di bawahnya dan nonaktif secara default.
- Ketika delay nonaktif, Action combo tidak menerima jeda tambahan 0,5 detik.
- Ketika delay aktif, setiap eksekusi combo diberi pacing tambahan 0,5 detik.
- Action visual tetap menunggu durasi tampilnya agar output pada Overlay Screen yang sama tidak bertumpuk.
- Cooldown tetap melindungi combo baru, sedangkan combo yang sudah diterima tetap menyelesaikan seluruh delta gift.
- Konfigurasi lama dan arsip JSON tanpa field delay tetap kompatibel dengan default delay nonaktif.

## Build portable

- `build-portable.bat` sekarang hanya menghasilkan satu executable dengan nama versi di `build/bin`.
- File executable tanpa versi tidak lagi disisakan sebagai duplikat hasil build.

## Distribusi

- Release memuat installer Windows x64, ZIP portable, `release-manifest.json`, `release-manifest-signatures.json`, dan `SHA256SUMS.txt`.
- Manifest Ed25519 mengikat nama, ukuran, dan SHA-256 installer serta ZIP portable.
- Paket 1.3.2 belum memiliki Authenticode komersial. Owner telah menyetujui publikasi unsigned sebagai stable Latest; Windows dapat menampilkan `Unknown Publisher`.

Source code tetap berada di repository privat. Repository release publik hanya memuat artefak Windows dan dokumentasi distribusi.
