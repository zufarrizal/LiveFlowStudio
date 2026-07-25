# LiveFlow Studio 1.1.5

Versi 1.1.5 membawa optimasi pemrosesan Goal dan Overlay Gallery serta memperbarui dependency utama aplikasi dan Cloud Overlay.

## Optimasi Goal dan Overlay

- Pembaruan Goal yang datang beruntun digabung dalam interval singkat agar frontend tidak menerima broadcast berlebihan.
- Top Gifter dan Top Liker diperbarui secara incremental tanpa mengurutkan ulang seluruh data viewer pada setiap event.
- State runtime Goal dan widget dipisahkan ke komponen internal yang lebih terstruktur dan terlindungi oleh regression test.
- Perilaku `roomId`, reset sesi, dan data realtime tetap sama; optimasi tidak mengubah konfigurasi yang sudah tersimpan.

## Pembaruan dependency

- Frontend menggunakan Vite 8, TypeScript 7, dan React plugin yang kompatibel.
- Font Awesome React, Lucide React, Go `x/sys`, Wrangler, dan Sharp diperbarui.
- Konfigurasi TypeScript dipindahkan ke module resolution `Bundler` agar sesuai dengan toolchain terbaru.
- Dependency demo Saweria juga diperbarui untuk menutup alert keamanan Sharp.

## Paket release

- Arsip `windows-x64.zip` sekarang benar-benar berisi `LiveFlowStudio.exe` portable, bukan salinan installer.
- `SHA256SUMS.txt` publik mencantumkan checksum installer dan ZIP.
- Panduan mulai, EULA, dan pemberitahuan privasi di dalam paket telah diselaraskan dengan fitur serta penyimpanan credential saat ini.

## Tetap termasuk dari 1.1.4

- Saweria Donation Alert dan MediaShare realtime melalui satu stream key.
- Reconnect Saweria otomatis dengan handshake TLS yang kompatibel.
- Follow Action hanya dipicu satu kali untuk setiap viewer dalam satu sesi LIVE.

## Catatan pemasangan

Installer belum ditandatangani menggunakan sertifikat code-signing komersial. Windows SmartScreen dapat menampilkan peringatan `Unknown Publisher`; unduh hanya dari repository release resmi dan cocokkan file dengan `SHA256SUMS.txt`.
