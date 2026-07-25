# LiveFlow Studio 1.1.6

Versi 1.1.6 memperbaiki konsistensi dan keterbacaan form pada modal Action serta Event.

## Perbaikan modal Event

- Label pengaturan untuk Chat command dan trigger berkondisi lainnya tidak lagi terpotong oleh area animasi.
- Pergantian trigger tetap memakai animasi yang sama tanpa menumpuk atau menutupi teks.

## Perbaikan modal Action

- Input Picture/GIF, Audio, dan Video kini benar-benar berada pada satu baris lurus dengan tombolnya.
- Tombol Open Sound Library tidak lagi membungkus menjadi dua baris.
- Input Keystrokes dan tombol Select Keystroke memakai baris kontrol yang sama sehingga tinggi dan tepinya sejajar.
- Hold duration, Press count, serta Required foreground app tetap menggunakan susunan yang responsif dan konsisten.

## Perbaikan Event List Box

- Event Saweria menampilkan nominal di area visual, bukan ikon uang generik.
- Nominal diringkas menjadi format yang mudah dibaca seperti `Rp / 1.1K`, `Rp / 1.1M`, nilai minimum dengan tanda `+`, dan rentang nominal.
- Preview dan file PNG tetap memakai renderer yang sama.

## Tetap termasuk dari 1.1.5

- Backup konfigurasi v2 untuk Setup, preset aktif, Action, Event, Timer, Screen, Goal, Overlay Gallery, dan Event List Box.
- Import file konfigurasi lama dengan `formatVersion: 1`.
- Optimasi pembaruan Goal, Top Gifter, dan Top Liker.
- Paket ZIP portable berisi `LiveFlowStudio.exe` secara langsung.

## Catatan pemasangan

Installer belum ditandatangani menggunakan sertifikat code-signing komersial. Windows SmartScreen dapat menampilkan peringatan `Unknown Publisher`; unduh hanya dari repository release resmi dan cocokkan file dengan `SHA256SUMS.txt`.
