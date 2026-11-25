@echo off
setlocal enabledelayedexpansion
cd /d "%~dp0"

rem ---- Baca APP_PORT dari .env (default 8090) ----
set "APP_PORT=8090"
if not exist ".env" goto :portready
for /f "usebackq tokens=1,* delims==" %%A in (`findstr /b /c:"APP_PORT=" ".env"`) do set "APP_PORT=%%B"
set "APP_PORT=%APP_PORT: =%"
:portready

echo ============================================
echo   HRIS Go - Stop
echo ============================================

set FOUND=0
set LASTPID=
for /f "tokens=5" %%a in ('netstat -ano ^| findstr ":!APP_PORT!" ^| findstr "LISTENING"') do (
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
