# Audit Pengulangan Kode LiveFlow Studio

Tanggal audit: 21 Juli 2026

## Tujuan dan ruang lingkup

Audit ini mencari logika, komponen, dan pola kode yang ditulis berulang sehingga sebaiknya dipanggil dari satu helper, hook, komponen, atau package bersama. Audit bersifat statis dan tidak mengubah kode aplikasi.

Ruang lingkup yang diperiksa mencakup aplikasi utama Go/Wails, frontend React, aplikasi admin, SQLite, integrasi Supabase, Cloudflare overlay, pengujian, serta skrip build. Terdapat sekitar 123 file kode first-party dengan 21.960 baris. File hasil generator, dependency pihak ketiga, dan hasil build tidak dihitung sebagai kode yang perlu dirapikan.

## Ringkasan prioritas

| Prioritas | Kandidat | Dampak utama | Bentuk pemakaian ulang |
| --- | --- | --- | --- |
| Tinggi | Katalog TikTok frontend | Mencegah katalog, status loading, dan event listener berbeda hasil | `useTikTokCatalog()` |
| Tinggi | HTTP client Supabase | Menyamakan header, batas response, dan error handling | package `internal/supabasehttp` |
| Tinggi | Windows Credential Manager | Menyamakan penyimpanan credential aplikasi utama dan admin | package `internal/wincredstore` |
| Tinggi | Definisi Trigger/Audience Event | Label, ikon, editor, simulator, dan tabel memakai sumber yang sama | `eventDefinitions.ts` |
| Tinggi | Registry konfigurasi Action Effect | Mengurangi switch 18 jenis effect dan validasi yang tersebar | registry + komponen per effect |
| Sedang | Kontrol kartu Goal/Widget | Menjaga tombol Save, Reset, Copy, Test, dan Customize konsisten | komponen overlay bersama |
| Sedang | Lifecycle operasi async frontend | Mengurangi pola busy/try/catch/finally berulang | `useAsyncAction()` |
| Sedang | Scanner row SQLite | Mengurangi Scan, konversi bool, JSON, dan waktu berulang | helper scanner per model |
| Sedang | Validasi route Cloudflare | Satu aturan screen, goal metric, widget, dan username | `route-validation.ts` |
| Rendah | Helper test runtime | Mengurangi setup service/database/otorisasi berulang | test factory |
| Rendah | Pemeriksaan tool pada skrip build | Tetap punya tiga `.bat`, tetapi validasi environment dipusatkan | `build-common.ps1` |

## Temuan terverifikasi

### 1. Katalog TikTok dimuat oleh dua implementasi frontend

Lokasi:

- `frontend/src/App.tsx:33-38` mendefinisikan `hasWailsRuntime` dan `normaliseCatalog`.
- `frontend/src/App.tsx:278-321` memuat, refresh, dan mendengarkan event `tiktok.catalog` untuk Event Simulator.
- `frontend/src/components/EventEditorModal.tsx:32-38` mendefinisikan ulang helper yang sama.
- `frontend/src/components/EventEditorModal.tsx:44-84` mengelola loading, error, fetch, refresh, dan listener katalog lagi.

Risiko saat ini: Event Simulator dan modal Event dapat memiliki status loading, fallback, normalisasi, atau penanganan error berbeda. Perubahan bug fix harus dilakukan dua kali.

Saran:

- Buat `frontend/src/hooks/useTikTokCatalog.ts` untuk state, initial load, refresh, error, dan subscription.
- Pindahkan normalisasi murni ke `frontend/src/domain/tiktokCatalog.ts`.
- Pastikan hanya hook yang memasang dan membersihkan listener `tiktok.catalog`.

Target API:

```ts
const {catalog, loading, error, refresh} = useTikTokCatalog();
```

### 2. Definisi Trigger dan Audience Event tersebar

Lokasi:

- `frontend/src/App.tsx:79-116` berisi `triggerLabels`, `triggerIcons`, dan `audienceLabels`.
- `frontend/src/components/EventEditorModal.tsx:12-30` berisi daftar `audiences` dan `triggers` dengan ID yang sama tetapi sebagian teks berbeda.

Risiko saat ini: label pada tabel, modal, simulator, audit log, pengurutan, dan ikon dapat tidak konsisten.

Saran: buat `frontend/src/domain/eventDefinitions.ts` sebagai sumber tunggal:

```ts
type TriggerDefinition = {id: TriggerType; label: string; icon?: IconDefinition};
export const triggerDefinitions: TriggerDefinition[] = [];
export const audienceDefinitions = [];
export const triggerLabel = (id: TriggerType) => /* ... */;
```

Label khusus Audit Log boleh menjadi extension dari definisi tersebut, bukan daftar penuh yang berdiri sendiri.

### 3. Deteksi runtime Wails berulang

Lokasi:

- `frontend/src/App.tsx:33`
- `frontend/src/components/EventEditorModal.tsx:32`
- `frontend/src/pages/SetupPage.tsx:50`

Saran: pindahkan ke `frontend/src/lib/wailsRuntime.ts` sebagai `hasWailsRuntime()`. Ini refactor kecil dan aman.

### 4. Request HTTP Supabase memiliki tiga implementasi

Lokasi:

- `internal/accesscontrol/supabase.go:75-105`
- `internal/auth/client.go:272-311`
- `admin-app/client.go:191-240`

Ketiganya mengulang serialisasi JSON, `http.NewRequestWithContext`, header `apikey`/Authorization/Accept/User-Agent, `client.Do`, pembatasan pembacaan response, pemeriksaan HTTP 2xx, dan ekstraksi detail error.

Risiko saat ini:

- Batas response berbeda: 64 KiB, 256 KiB, dan 512 KiB.
- Perbaikan keamanan atau format error bisa hanya diterapkan di salah satu client.
- Perbedaan header sulit diaudit.

Saran: buat package `internal/supabasehttp` dengan executor dasar. Caller tetap menentukan credential, User-Agent, endpoint, dan limit agar aturan aplikasi user dan admin tidak tercampur.

```go
type RequestOptions struct {
    AccessToken string
    Headers     http.Header
    MaxResponse int64
}

func (c *Client) DoJSON(ctx context.Context, method, path string, payload, output any, options RequestOptions) error
```

Gunakan satu tipe error terstruktur agar status HTTP dan pesan Supabase dapat ditampilkan konsisten.

### 5. Windows Credential Manager diakses dengan pola yang sama

Lokasi:

- `internal/auth/vault_windows.go:17-45`
- `internal/localsecrets/vault_windows.go:28-82`
- `admin-app/vault_windows.go:18-54`

Ketiganya mengulang `GetGenericCredential`, penanganan credential yang belum ada, `NewGenericCredential`, pengisian username/blob/persistence/comment, penulisan, dan penghapusan.

Saran: buat package Windows-only `internal/wincredstore`:

```go
func Load(target string) (username string, value []byte, err error)
func Save(target, username, comment string, value []byte) error
func Delete(target string) error
```

Serialisasi session auth, integration credentials, dan admin config tetap berada pada package masing-masing. Migrasi legacy credential pada `localsecrets` juga tetap menjadi tanggung jawab caller.

### 6. Editor Action Effect sudah terlalu besar untuk satu switch

Lokasi:

- `frontend/src/components/ActionEditorModal.tsx:44-63` mendefinisikan daftar effect.
- `frontend/src/components/ActionEditorModal.tsx:165-186` memiliki 18 cabang konfigurasi effect.
- `frontend/src/components/ActionEditorModal.tsx:189-205` melakukan validasi khusus effect di tempat lain.

Risiko saat ini: penambahan satu effect membutuhkan perubahan di daftar, renderer, default, validasi, dan kadang sanitasi save pada lokasi berbeda.

Saran:

- Buat registry `frontend/src/action-effects/registry.tsx`.
- Pecah konfigurasi media, keystroke, Minecraft, goal, dan integrasi menjadi komponen kecil.
- Setiap definition memiliki `id`, `label`, `renderConfig`, `validate`, dan bila diperlukan `normalizeSettings`.
- Production feature flag tetap menentukan apakah effect ditampilkan.

Jangan membuat satu komponen form yang menerima puluhan opsi. Registry harus menyatukan metadata dan lifecycle, sedangkan UI yang memang berbeda tetap berada pada komponen effect masing-masing.

### 7. Kontrol Goal Overlay dan Overlay Gallery mengulang pola visual

Lokasi:

- `frontend/src/components/GoalsPage.tsx:251-266` memiliki Active, Reset, Save, URL, Copy, Test, dan Customize.
- `frontend/src/components/OverlayGallery.tsx:114-128` memiliki Active, Save, URL, Copy, Test, dan Customize.
- `frontend/src/components/GoalsPage.tsx:285-300` dan `frontend/src/components/OverlayGallery.tsx:170-185` mengulang field warna serta footer modal.

Saran komponen bersama:

- `OverlayCardHeader` untuk judul, toggle Active, dan action utama.
- `OverlayURLControls` untuk input read-only, Copy, Test, dan Customize.
- `ColorInputField` untuk color picker + input teks.
- `DirtyModalFooter` untuk Cancel/Save serta status disabled/loading.

Preview Goal dan Widget, aturan Reset, dan isi Customize sebaiknya tetap terpisah karena domainnya berbeda.

### 8. Pola operasi async frontend berulang

`App.tsx`, `GoalsPage.tsx`, `OverlayGallery.tsx`, dan `SetupPage.tsx` berulang kali melakukan: set status busy, `try`, panggil backend, update state, notify, `catch`, lalu clear busy pada `finally`.

Saran: buat hook kecil `useAsyncAction()` atau helper `runWithBusy(key, task)`. Helper hanya mengelola lifecycle mekanis. Update domain, teks notifikasi, dan keputusan rollback tetap eksplisit di caller agar error bisnis tidak tersembunyi.

Pola copy URL juga dapat dipusatkan sebagai `copyToClipboard(value)`; saat ini terdapat implementasi pada `App.tsx:524`, `GoalsPage.tsx:163-165`, dan `OverlayGallery.tsx:91-94`.

### 9. Mapping tipe backend ke tipe UI berada di `App.tsx`

`frontend/src/App.tsx:41-69` memiliki beberapa adapter `fromBackend...`, sedangkan `frontend/src/types.ts` sengaja memodelkan bentuk UI yang berdekatan dengan model hasil generator Wails.

Saran: pindahkan adapter ke `frontend/src/domain/adapters.ts`. Jangan mengedit `frontend/wailsjs/go/models.ts` secara manual. Model generated tetap boundary backend; tipe UI boleh tetap terpisah jika lebih sempit atau lebih nyaman untuk React.

### 10. Default konfigurasi berada di backend dan beberapa halaman frontend

Lokasi backend:

- `internal/domain/models.go:400` — `DefaultOverlayWidgetSettings`
- `internal/domain/models.go:425` — `DefaultGoalSettings`
- `internal/domain/models.go:626` — `DefaultSetupSettings`

Lokasi frontend:

- `frontend/src/pages/SetupPage.tsx:28-47`
- `frontend/src/components/GoalsPage.tsx:10`
- `frontend/src/components/OverlayGallery.tsx:25-26`

Saran: backend menjadi sumber canonical untuk nilai yang dipersistenkan. Frontend cukup memiliki placeholder minimal untuk web preview, dan seluruh default frontend ditempatkan di `frontend/src/domain/defaults.ts`. Tambahkan test yang membandingkan field penting agar default preview tidak menyimpang dari hasil backend.

### 11. Pembacaan row SQLite mengulang mekanisme yang sama

Lokasi utama:

- Actions: `internal/store/sqlite.go:249-279`
- Events: `internal/store/sqlite.go:370-387`
- Timers: `internal/store/sqlite.go:443-452`
- Screens: `internal/store/sqlite.go:492-500`
- Goals: `internal/store/sqlite.go:517-548`
- Widgets: `internal/store/widgets.go:18-30`
- Presets: `internal/store/presets.go:222-236`

Saran: gunakan helper sempit seperti `scanAction`, `scanEventRule`, `scanGoal`, `parseStoredTime`, dan `storedBool`. Hindari generic repository berbasis reflection karena struktur tabel berbeda dan pesan error SQL akan menjadi lebih sulit dibaca.

### 12. Mutasi runtime sering diikuti refresh engine

Lokasi yang paling jelas:

- `internal/runtime/service.go:538-543` — delete preset.
- `internal/runtime/service.go:902-906` — delete action.
- `internal/runtime/service.go:938-952` — save/delete event.
- `internal/runtime/service.go:2186-2207` — save setup.

Saran: helper `mutateAndRefresh(ctx, mutation)` hanya untuk operasi sederhana yang benar-benar memiliki aturan sama. `SaveAction` tidak boleh dipaksa masuk helper tersebut karena memiliki pemrosesan media dan rollback yang lebih kompleks.

### 13. Validasi route Cloudflare diulang

Lokasi:

- `cloud-overlay/src/route.ts:8-29` memvalidasi URL publik.
- `cloud-overlay/src/worker/route.ts:20-42` memvalidasi URL WebSocket worker.
- `cloud-overlay/src/renderer.ts:52-63` mengurai kembali path screen untuk media lokal.
- `cloud-overlay/src/payload.ts:17-21` dan `cloud-overlay/src/worker/hub.ts:408-420` memvalidasi nomor screen lagi.

Saran: buat `cloud-overlay/src/route-validation.ts` berisi `normalizeUsername`, `parseScreenNumber`, `parseGoalMetric`, dan `parseWidgetKind`. Struktur URL publik dan WebSocket tetap memiliki parser masing-masing, tetapi memakai primitive validasi yang sama.

`cloud-overlay/src/worker/hub.ts` juga sudah besar dan memuat state goal, widget, screen, serta media relay. Pemisahan media relay ke modul sendiri layak dilakukan, tetapi itu perbaikan tanggung jawab file, bukan sekadar penghapusan duplikasi.

### 14. Setup berulang pada test runtime

`internal/runtime/service_test.go` memanggil `NewWithOptions` sekitar 39 kali. Helper `authorizeServiceForTest` sudah ada, tetapi pembuatan temporary database, alamat overlay, cleanup, dan otorisasi masih sering diulang.

Saran: buat test factory dengan options yang tetap dapat dioverride:

```go
func newTestService(t *testing.T, mutate func(*Options)) *Service
```

Jangan sembunyikan setup server HTTP khusus test di dalam factory global karena kebutuhan setiap skenario berbeda.

### 15. Skrip build mengulang pemeriksaan environment

`build-portable.bat`, `build-admin.bat`, dan `build-installer.bat` sama-sama mengatur root/PATH, memeriksa Go dan npm, menangani exit code, serta pause. Tiga entrypoint memang dibutuhkan pengguna dan sebaiknya tetap ada.

Saran: pindahkan pemeriksaan tool, versi Wails, dan format error ke `scripts/build-common.ps1`. File `.bat` tetap menjadi wrapper singkat untuk target portable, installer, atau admin. `scripts/build-release.ps1` tetap menangani packaging installer.

## Bagian yang sudah memakai template dengan baik

Bagian berikut tidak perlu dibuat ulang:

- `frontend/src/components/AppShell.tsx` sudah memusatkan header dan sidebar.
- `frontend/src/components/CatalogItemSelect.tsx` sudah dipakai ulang untuk dropdown katalog yang dapat dicari.
- `frontend/src/components/ToastStack.tsx` dan `frontend/src/hooks/useToasts.ts` sudah menjadi sistem notifikasi bersama.
- `ConnectionFields` pada `frontend/src/pages/SetupPage.tsx:56` sudah menyatukan layout OBS, Streamer.bot, dan Minecraft.
- `ColorField` pada Goal Customize sudah menjadi contoh field warna yang dapat dipindahkan menjadi komponen bersama.
- Worker sudah memiliki `broadcast`, `widgetMessage`, dan `broadcastWidgetStates`; tidak perlu membuat implementasi broadcast baru.
- Store sudah memiliki helper serialisasi JSON dan waktu; scanner baru sebaiknya memakai helper tersebut.

## Bagian yang tidak boleh ditemplate secara paksa

- `frontend/wailsjs/**` dan `admin-app/frontend/wailsjs/**` adalah hasil generator Wails. Perubahan manual akan tertimpa saat bindings dibuat ulang.
- `third_party/live-go/proto/**` adalah protobuf generated/vendor.
- `build/**`, `release/**`, `dist/**`, dan `node_modules/**` bukan sumber aplikasi.
- Sekitar 51 guard `service, err := a.service()` dalam `app.go` tampak berulang, tetapi method tersebut adalah facade publik Wails dengan return type berbeda-beda. Generic wrapper besar akan mengurangi keterbacaan dan menyulitkan binding. Pertahankan eksplisit; hanya buat helper kecil bila beberapa method memiliki signature dan aturan error yang benar-benar sama.
- CRUD SQL antar-entitas tidak perlu dijadikan satu generic repository. Yang layak dipakai ulang hanya scanner dan konversi primitive.
- UI aplikasi utama dan aplikasi admin tidak perlu berbagi paket React hanya karena bentuk input/modal serupa; keduanya memiliki build dan kebutuhan keamanan berbeda.

## Urutan pengerjaan yang disarankan

1. `hasWailsRuntime`, katalog TikTok hook, dan definisi Trigger/Audience.
2. Shared Supabase HTTP client beserta test error/status/header.
3. Shared Windows Credential Manager wrapper beserta test build Windows.
4. Komponen kontrol Goal/Widget serta field warna/footer Save.
5. Registry Action Effect secara bertahap, dimulai dari media dan keystroke.
6. Scanner SQLite dan helper test runtime.
7. Primitive validasi route Cloudflare.
8. Shared build preflight tanpa menghapus tiga file `.bat`.

Setiap tahap sebaiknya berupa commit terpisah. Jangan menggabungkan perubahan UI, persistence, auth, dan Cloudflare dalam satu refactor karena rollback serta verifikasinya akan sulit.

## Kriteria selesai untuk setiap refactor

- Perilaku dan format data tidak berubah.
- Tidak ada perubahan manual pada file generated.
- Frontend lulus type-check/build.
- Backend lulus `go test ./...`.
- Cloud overlay lulus test dan build miliknya.
- Import/export, auth, catalog gift, overlay URL, serta Action/Event lama tetap kompatibel.
- Helper baru benar-benar dipakai minimal oleh dua caller; jika hanya satu caller, pertahankan implementasi lokal.
