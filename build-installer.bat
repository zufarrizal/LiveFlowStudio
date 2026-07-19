@echo off
setlocal EnableExtensions

set "PAUSE_ON_EXIT=1"
if /I "%~1"=="--no-pause" set "PAUSE_ON_EXIT=0"
set "ROOT=%~dp0"
if exist "%ProgramFiles%\Go\bin\go.exe" set "PATH=%ProgramFiles%\Go\bin;%PATH%"

title Build LiveFlow Studio Installer
cd /d "%ROOT%" || goto :failed

echo ============================================================
echo   LIVEFLOW STUDIO - INSTALLER RELEASE BUILD
echo ============================================================
echo.

where go.exe >nul 2>&1 || (
    echo [ERROR] Go tidak ditemukan di PATH.
    goto :failed
)
where npm.cmd >nul 2>&1 || (
    echo [ERROR] Node.js dan npm tidak ditemukan di PATH.
    goto :failed
)

set "VERSION="
for /f "delims=" %%V in ('powershell -NoProfile -Command "$config = ConvertFrom-Json (Get-Content -Raw -LiteralPath wails.json); $config.info.productVersion"') do set "VERSION=%%V"
if not defined VERSION (
    echo [ERROR] Versi tidak dapat dibaca dari wails.json.
    goto :failed
)

set "INSTALLER=%ROOT%release\LiveFlowStudio-%VERSION%\LiveFlowStudio-Setup-%VERSION%-x64.exe"
set "ZIP=%ROOT%release\LiveFlowStudio-%VERSION%-windows-x64.zip"
set "CHECKSUM=%ROOT%release\LiveFlowStudio-%VERSION%\SHA256SUMS.txt"

echo Version: %VERSION%
echo.
echo [1/1] Running tests, secret scan, NSIS build, and packaging...
powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%scripts\build-release.ps1" -Version "%VERSION%"
if errorlevel 1 goto :failed

if not exist "%INSTALLER%" (
    echo [ERROR] Installer tidak ditemukan setelah release build.
    goto :failed
)
if not exist "%ZIP%" (
    echo [ERROR] Paket ZIP tidak ditemukan setelah release build.
    goto :failed
)

echo.
echo [SUCCESS] Installer release siap:
echo %INSTALLER%
echo %ZIP%
if exist "%CHECKSUM%" (
    echo.
    echo SHA-256:
    type "%CHECKSUM%"
)
echo.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b 0

:failed
set "BUILD_EXIT=%ERRORLEVEL%"
if "%BUILD_EXIT%"=="0" set "BUILD_EXIT=1"
echo.
echo [FAILED] Installer build gagal. Pastikan NSIS sudah terpasang dan periksa pesan error di atas.
echo Install NSIS: winget install NSIS.NSIS --silent
echo.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b %BUILD_EXIT%
