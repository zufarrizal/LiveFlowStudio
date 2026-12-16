@echo off
setlocal EnableExtensions

set "ROOT=%~dp0"
set "PAUSE_ON_EXIT=1"
set "PS_ARGS="
:parse_args
if "%~1"=="" goto :args_done
if /I "%~1"=="--no-pause" (
    set "PAUSE_ON_EXIT=0"
) else if /I "%~1"=="--check" (
    set "PS_ARGS=%PS_ARGS% -CheckOnly"
) else if /I "%~1"=="--force" (
    set "PS_ARGS=%PS_ARGS% -Force"
) else if /I "%~1"=="--publish" (
    set "PS_ARGS=%PS_ARGS% -Publish"
) else if /I "%~1"=="--allow-unsigned" (
    set "PS_ARGS=%PS_ARGS% -AllowUnsignedStableLatest"
) else if /I "%~1"=="--version" (
    shift /1
    if "%~1"=="" (
        echo Missing value for --version
        exit /b 1
    )
    set "PS_ARGS=%PS_ARGS% -Version %~1"
) else (
    echo Unknown option: %~1
    echo Usage: release-if-needed.bat [--no-pause] [--check] [--force] [--publish] [--allow-unsigned] [--version X.Y.Z]
    exit /b 1
)
shift /1
goto :parse_args

:args_done
title LiveFlow Studio - Check ^& Build Release
cd /d "%ROOT%" || goto :failed

echo ============================================================
echo   LIVEFLOW STUDIO - RELEASE CHECK ^& BUILD
echo ============================================================
echo.

powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%scripts\run-bat-logged.ps1" -LogName "release-if-needed" -ScriptPath "%ROOT%scripts\release-if-needed.ps1"%PS_ARGS%
if errorlevel 1 goto :failed

echo.
echo [OK] Proses release selesai.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b 0

:failed
set "EXIT_CODE=%ERRORLEVEL%"
if "%EXIT_CODE%"=="0" set "EXIT_CODE=1"
echo.
echo [FAILED] Proses release gagal. Periksa pesan error di atas.
echo.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b %EXIT_CODE%
