@echo off
setlocal enabledelayedexpansion
cd /d "%~dp0"

if not exist ".git" (
    echo Folder ini bukan clone git - gunakan tombol Update di aplikasi HRIS.
    pause
    exit /b 1
)

rem ---- APP_PORT dari .env (lihat scripts\_appport.bat) ----
call "%~dp0scripts\_appport.bat"
if errorlevel 1 (
    echo GAGAL: APP_PORT tidak valid di .env.
    pause
    exit /b 1
)

echo ============================================
echo   HRIS Go - Update dari repo
echo ============================================

rem ---- 1. Hentikan server (hris.exe terkunci saat go build) ----
set "FOUND=0"
set "LASTPID="
for /f "tokens=5" %%a in ('netstat -ano ^| findstr /c:":!APP_PORT!" ^| findstr "LISTENING"') do (
    if not "%%a"=="!LASTPID!" (
        echo Menghentikan server - PID %%a ...
        taskkill /PID %%a /F >nul 2>nul
        set "LASTPID=%%a"
        set "FOUND=1"
    )
)
if "!FOUND!"=="0" echo Server tidak sedang berjalan.

for /l %%i in (1,1,15) do (
    netstat -ano | findstr /c:":!APP_PORT!" | findstr "LISTENING" >nul
    if errorlevel 1 goto :stopped
    ping -n 2 127.0.0.1 >nul
)
echo ERROR: port !APP_PORT! masih dipakai. Hentikan server dulu lalu ulangi.
pause
exit /b 1

:stopped
rem ---- 2. Ambil update ----
set "OLDHEAD="
for /f "delims=" %%h in ('git rev-parse HEAD') do set "OLDHEAD=%%h"

echo Mengambil update dari origin/master...
git pull --rebase --autostash
if errorlevel 1 (
    echo.
    echo GAGAL: update tidak bisa diterapkan otomatis - konflik atau koneksi.
    echo Jika konflik: selesaikan lalu "git rebase --continue", atau
    echo "git rebase --abort" untuk membatalkan. Cek "git status".
    pause
    exit /b 1
)

set "NEWHEAD="
for /f "delims=" %%h in ('git rev-parse HEAD') do set "NEWHEAD=%%h"

if "!OLDHEAD!"=="!NEWHEAD!" (
    echo Tidak ada perubahan baru dari repo.
) else (
    echo Update: !OLDHEAD:~0,7! menjadi !NEWHEAD:~0,7!

    rem ---- 3. Build frontend hanya bila web/ berubah ----
    git diff --quiet !OLDHEAD! !NEWHEAD! -- web/
    if errorlevel 1 (
        echo Frontend berubah - npm install + build...
        pushd web
        call npm install --no-audit --no-fund
        if errorlevel 1 (
            popd
            echo GAGAL: npm install.
            pause
            exit /b 1
        )
        call npm run build
        if errorlevel 1 (
            popd
            echo GAGAL: npm run build.
            pause
            exit /b 1
        )
        popd
    )

    rem ---- 4. Ingatkan bila update membawa file SQL ----
    set "SQLCHANGES="
    for /f "delims=" %%f in ('git diff --name-only !OLDHEAD! !NEWHEAD! -- "*.sql"') do set "SQLCHANGES=!SQLCHANGES! %%f"
    if defined SQLCHANGES (
        echo.
        echo PERINGATAN: update ini membawa file SQL:!SQLCHANGES!
        echo Terapkan manual ke database aplikasi ini - lihat DATABASE_DSN di .env.
        echo.
    )
)

rem ---- 5. Build server Go ----
echo Membangun server Go...
go build -o hris.exe ./cmd/hris
if errorlevel 1 (
    echo GAGAL membangun server. Server tidak dijalankan.
    pause
    exit /b 1
)

rem ---- 6. Jalankan server (tanpa browser, tanpa build ulang) ----
set "HRIS_NO_BROWSER=1"
set "HRIS_SKIP_BUILD=1"
call "%~dp0start.bat"

echo.
echo Update selesai. Server berjalan di http://127.0.0.1:!APP_PORT!
pause
endlocal
