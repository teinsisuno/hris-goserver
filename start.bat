@echo off
setlocal
cd /d "%~dp0"

echo ============================================
echo   HRIS Go - Start
echo ============================================

netstat -ano | findstr ":8090" | findstr "LISTENING" >nul
if not errorlevel 1 (
    echo Server sudah berjalan di http://127.0.0.1:8090
    start "" http://127.0.0.1:8090
    goto :eof
)

if not exist "web\dist\index.html" (
    echo Frontend belum dibangun. Menjalankan npm install + build...
    pushd web
    call npm install --no-audit --no-fund
    call npm run build
    popd
)

where go >nul 2>nul
if %errorlevel%==0 (
    echo Membangun server Go...
    go build -o hris.exe ./cmd/hris
    if errorlevel 1 (
        echo GAGAL membangun server.
        pause
        exit /b 1
    )
) else (
    echo Go tidak ditemukan - memakai hris.exe yang sudah ada.
)

if not exist "hris.exe" (
    echo ERROR: hris.exe tidak ada dan Go tidak tersedia.
    pause
    exit /b 1
)

echo Menjalankan server di jendela terpisah...
start "HRIS Go Server" /D "%CD%" cmd /k "%CD%\hris.exe"
timeout /t 2 /nobreak >nul

start "" http://127.0.0.1:8090
echo.
echo Server berjalan: http://127.0.0.1:8090
echo Hentikan dengan menjalankan stop.bat
echo.
endlocal
