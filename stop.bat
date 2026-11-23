@echo off
setlocal enabledelayedexpansion
cd /d "%~dp0"

echo ============================================
echo   HRIS Go - Stop
echo ============================================

set FOUND=0
set LASTPID=
for /f "tokens=5" %%a in ('netstat -ano ^| findstr ":8090" ^| findstr "LISTENING"') do (
    if not "%%a"=="!LASTPID!" (
        echo Menghentikan server - PID %%a ...
        taskkill /PID %%a /F >nul 2>nul
        set LASTPID=%%a
        set FOUND=1
    )
)

if "!FOUND!"=="0" (
    echo Server tidak sedang berjalan di port 8090.
) else (
    echo Server berhasil dihentikan.
)

echo.
pause
endlocal
