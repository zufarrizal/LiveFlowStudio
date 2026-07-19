@echo off
setlocal EnableExtensions

set "PAUSE_ON_EXIT=1"
if /I "%~1"=="--no-pause" set "PAUSE_ON_EXIT=0"
set "ROOT=%~dp0"
set "OUTPUT=%ROOT%build\bin\LiveFlowStudio.exe"
if exist "%ProgramFiles%\Go\bin\go.exe" set "PATH=%ProgramFiles%\Go\bin;%PATH%"

title Build LiveFlow Studio Portable
cd /d "%ROOT%" || goto :failed

echo ============================================================
echo   LIVEFLOW STUDIO - PORTABLE BUILD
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

echo [1/1] Building Windows x64 portable application...
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build -platform windows/amd64 -trimpath -skipbindings
if errorlevel 1 goto :failed

if not exist "%OUTPUT%" (
    echo [ERROR] Build selesai tetapi executable tidak ditemukan.
    goto :failed
)

echo.
echo [SUCCESS] Portable build siap:
echo %OUTPUT%
echo.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b 0

:failed
set "BUILD_EXIT=%ERRORLEVEL%"
if "%BUILD_EXIT%"=="0" set "BUILD_EXIT=1"
echo.
echo [FAILED] Portable build gagal. Periksa pesan error di atas.
echo.
if "%PAUSE_ON_EXIT%"=="1" pause
exit /b %BUILD_EXIT%
