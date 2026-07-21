# Refactor yang Masih Tersisa

Terakhir diverifikasi: 22 Juli 2026

Dokumen ini hanya menyimpan pekerjaan yang belum selesai. Temuan yang sudah diterapkan dihapus agar tidak memenuhi konteks pengembangan berikutnya.

## Ringkasan

| Prioritas | Pekerjaan tersisa | Ruang lingkup |
| --- | --- | --- |
| Sedang | Pindahkan adapter model Wails dari `App.tsx` | Frontend utama |
| Sedang | Satukan default konfigurasi frontend | Setup, Goals, Overlay Gallery |
| Sedang | Perluas pemakaian `useAsyncAction` | `App.tsx`, Setup, dan modal sederhana |
| Rendah | Selesaikan helper scanner SQLite | Events, Timers, dan Presets |
| Rendah | Evaluasi helper mutasi + refresh engine | Runtime service |

## 1. Adapter model Wails masih berada di App.tsx

`frontend/src/App.tsx` masih mendefinisikan `fromBackendAction`, `fromBackendPreset`, `fromBackendEvent`, dan `fromBackendScreen`.

Pindahkan fungsi tersebut ke `frontend/src/domain/adapters.ts`. Jangan mengedit file di `frontend/wailsjs/**` karena merupakan hasil generator.

Selesai ketika `App.tsx` hanya mengimpor adapter dan tidak lagi mengetahui detail konversi model generated.

## 2. Default konfigurasi frontend masih tersebar

Default yang masih berdiri sendiri terdapat pada:

- `frontend/src/pages/SetupPage.tsx` untuk `SetupSettings`.
- `frontend/src/components/GoalsPage.tsx` untuk `GoalSettings` kosong.
- `frontend/src/components/OverlayGallery.tsx` untuk widget dan state preview kosong.

Backend tetap menjadi sumber utama nilai yang dipersistenkan. Frontend hanya membutuhkan fallback sebelum data backend selesai dimuat atau ketika berjalan sebagai web preview.

Pindahkan fallback frontend ke `frontend/src/domain/defaults.ts` dan pertahankan perbedaan yang memang hanya dibutuhkan preview.

## 3. useAsyncAction belum dipakai di seluruh operasi sederhana

`useAsyncAction()` sudah digunakan oleh Goal Overlays dan Overlay Gallery. Pola `setBusy`, `try`, dan `finally` masih berulang di `App.tsx`, `SetupPage.tsx`, `ActionEditorModal.tsx`, dan beberapa modal lain.

Gunakan hook tersebut hanya untuk lifecycle busy yang mekanis. Update state domain, rollback, serta teks notifikasi harus tetap eksplisit di masing-masing caller.

Jangan memaksa operasi auth, koneksi LIVE, atau media upload ke helper jika lifecycle dan pemulihannya berbeda.

## 4. Helper scanner SQLite baru diterapkan sebagian

Scanner bersama sudah tersedia untuk Actions, Goals, dan Overlay Widgets. Pembacaan Events, Timers, dan Action Presets masih melakukan `Scan`, konversi boolean, dan parsing waktu langsung di loop.

Tambahkan helper sempit:

- `scanEventRule`
- `scanTimer`
- `scanActionPreset`

Hindari generic repository berbasis reflection. Struktur query dan pesan error SQL harus tetap mudah dibaca.

## 5. Mutasi runtime dan refresh engine masih berulang

Beberapa operasi preset, action, event, dan setup menjalankan mutasi store lalu `refreshEngine()` dengan pola serupa.

Evaluasi helper kecil hanya untuk operasi yang benar-benar identik. `SaveAction` dan operasi media tidak boleh dimasukkan karena memiliki normalisasi, pemindahan file, dan rollback tersendiri.

Jika helper justru menyembunyikan aturan bisnis atau hanya dipakai satu caller, pertahankan implementasi eksplisit dan tutup item ini tanpa refactor.

## Batas aman

- Jangan edit manual `frontend/wailsjs/**` atau `admin-app/frontend/wailsjs/**`.
- Jangan refactor `third_party/live-go/proto/**` karena merupakan generated/vendor code.
- Jangan gabungkan frontend, persistence, auth, dan Cloudflare dalam satu commit refactor.
- Setiap tahap harus lulus frontend build dan `go test ./...`.
