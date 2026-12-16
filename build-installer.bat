@echo off
setlocal EnableExtensions

set "PAUSE_ON_EXIT=1"
if /I "%~1"=="--no-pause" set "PAUSE_ON_EXIT=0"
set "ROOT=%~dp0"
title Build LiveFlow Studio Installer
cd /d "%ROOT%" || goto :failed

echo ============================================================
echo   LIVEFLOW STUDIO - INSTALLER RELEASE BUILD
echo ============================================================
echo.

echo [1/1] Running tests, secret scan, NSIS build, and packaging...
powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%scripts\run-bat-logged.ps1" -LogName "build-installer" -ScriptPath "%ROOT%scripts\build-common.ps1" -Target Installer
if errorlevel 1 goto :failed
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
