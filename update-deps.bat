@echo off
setlocal EnableExtensions

set "ROOT=%~dp0"
set "PAUSE_ON_EXIT=1"
set "PS_ARGS="
:parse_args
if "%~1"=="" goto :args_done
if /I "%~1"=="--no-pause" (
    set "PAUSE_ON_EXIT=0"
) else if /I "%~1"=="--audit-only" (
    set "PS_ARGS=%PS_ARGS% -AuditOnly"
) else if /I "%~1"=="--skip-go" (
    set "PS_ARGS=%PS_ARGS% -SkipGo"
) else if /I "%~1"=="--skip-tests" (
    set "PS_ARGS=%PS_ARGS% -SkipTests"
) else if /I "%~1"=="--no-git" (
    set "PS_ARGS=%PS_ARGS% -NoGit"
) else if /I "%~1"=="--auto-push" (
    set "PS_ARGS=%PS_ARGS% -AutoPush"
) else (
    echo Unknown option: %~1
    echo Usage: update-deps.bat [--no-pause] [--audit-only] [--skip-go] [--skip-tests] [--no-git] [--auto-push]
    exit /b 1
)
shift /1
goto :parse_args

:args_done
title LiveFlow Studio - Update ^& Audit Dependencies
cd /d "%ROOT%" || goto :failed

echo ============================================================
echo   LIVEFLOW STUDIO - UPDATE ^& AUDIT DEPENDENCIES
echo ============================================================
echo.

powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%scripts\run-bat-logged.ps1" -LogName "update-deps" -ScriptPath "%ROOT%scripts\update-deps.ps1"%PS_ARGS%
if errorlevel 1 goto :failed

echo.
echo [OK] Semua proses selesai.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b 0

:failed
set "EXIT_CODE=%ERRORLEVEL%"
if "%EXIT_CODE%"=="0" set "EXIT_CODE=1"
echo.
echo [FAILED] Update atau audit dependensi gagal. Periksa pesan error di atas.
echo.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b %EXIT_CODE%
