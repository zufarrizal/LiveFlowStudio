# LiveFlow Studio 1.3.2

Versi 1.3.2 memberi kontrol pacing global Repeat Gift Combo per preset dan merapikan output build portable.

## Repeat Gift Combo

- **Repeat by Gift Combo** aktif secara default pada Action baru.
- Satu checkbox **Add 0.5 delay** tersedia di atas tabel Actions dan nonaktif secara default.
- Checkbox tersebut berlaku untuk seluruh Action Repeat Gift Combo pada preset aktif.
- Ketika delay nonaktif, seluruh Action combo tidak menerima jeda tambahan 0,5 detik.
- Ketika delay aktif, setiap eksekusi combo pada preset tersebut diberi pacing tambahan 0,5 detik.
- Action visual tetap menunggu durasi tampilnya agar output pada Overlay Screen yang sama tidak bertumpuk.
- Cooldown tetap melindungi combo baru, sedangkan combo yang sudah diterima tetap menyelesaikan seluruh delta gift.
- Export konfigurasi memakai format v3 agar pengaturan global tetap tersimpan pada preset kosong; arsip v1 dan v2 tetap dapat diimpor.

## Build portable

- `build-portable.bat` sekarang hanya menghasilkan satu executable dengan nama versi di `build/bin`.
- File executable tanpa versi tidak lagi disisakan sebagai duplikat hasil build.

## Distribusi

- Release memuat installer Windows x64, ZIP portable, `release-manifest.json`, `release-manifest-signatures.json`, dan `SHA256SUMS.txt`.
- Manifest Ed25519 mengikat nama, ukuran, dan SHA-256 installer serta ZIP portable.
- Paket 1.3.2 belum memiliki Authenticode komersial. Owner telah menyetujui publikasi unsigned sebagai stable Latest; Windows dapat menampilkan `Unknown Publisher`.

Source code tetap berada di repository privat. Repository release publik hanya memuat artefak Windows dan dokumentasi distribusi.
