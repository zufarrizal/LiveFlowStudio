@echo off
setlocal EnableExtensions

set "PAUSE_ON_EXIT=1"
if /I "%~1"=="--no-pause" set "PAUSE_ON_EXIT=0"
set "ROOT=%~dp0"
title Build LiveFlow Admin
cd /d "%ROOT%" || goto :failed

echo ============================================================
echo   LIVEFLOW ADMIN - PORTABLE BUILD
echo ============================================================
echo.

echo [1/1] Building Windows x64 Admin application...
powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%scripts\run-bat-logged.ps1" -LogName "build-admin" -ScriptPath "%ROOT%scripts\build-common.ps1" -Target Admin
if errorlevel 1 goto :failed
echo.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b 0

:failed
set "BUILD_EXIT=%ERRORLEVEL%"
if "%BUILD_EXIT%"=="0" set "BUILD_EXIT=1"
echo.
echo [FAILED] Admin build gagal. Periksa pesan error di atas.
echo.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b %BUILD_EXIT%
