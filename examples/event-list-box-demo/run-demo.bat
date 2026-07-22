@echo off
setlocal
cd /d "%~dp0"

where python >nul 2>nul
if errorlevel 1 (
  echo Python tidak ditemukan. Install Python atau jalankan folder ini dengan static HTTP server lain.
  pause
  exit /b 1
)

echo LiveFlow Event List Box Demo
echo http://127.0.0.1:4180
echo Tutup jendela ini untuk menghentikan demo.
start "" "http://127.0.0.1:4180"
python -m http.server 4180 --bind 127.0.0.1
