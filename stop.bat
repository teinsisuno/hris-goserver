@echo off
setlocal enabledelayedexpansion
cd /d "%~dp0"

rem ---- APP_PORT dari .env (lihat scripts\_appport.bat) ----
call "%~dp0scripts\_appport.bat"
if errorlevel 1 (
    echo GAGAL: APP_PORT tidak valid di .env.
    pause
    exit /b 1
)

echo ============================================
echo   HRIS Go - Stop
echo ============================================

set FOUND=0
set LASTPID=
for /f "tokens=5" %%a in ('netstat -ano ^| findstr /c:":!APP_PORT!" ^| findstr "LISTENING"') do (
    if not "%%a"=="!LASTPID!" (
        echo Menghentikan server - PID %%a ...
        taskkill /PID %%a /F >nul 2>nul
        set LASTPID=%%a
        set FOUND=1
    )
)

if "!FOUND!"=="0" (
    echo Server tidak sedang berjalan di port !APP_PORT!.
) else (
    echo Server berhasil dihentikan.
)

echo.
pause
endlocal
