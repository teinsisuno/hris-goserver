@echo off
setlocal
cd /d "%~dp0"

rem ---- APP_PORT dari .env (lihat scripts\_appport.bat) ----
call "%~dp0scripts\_appport.bat"
if errorlevel 1 (
    echo GAGAL: APP_PORT tidak valid di .env.
    pause
    exit /b 1
)

echo ============================================
echo   HRIS Go - Start
echo ============================================

netstat -ano | findstr /c:":%APP_PORT%" | findstr "LISTENING" >nul
if not errorlevel 1 (
    echo Server sudah berjalan di http://127.0.0.1:%APP_PORT%
    if not defined HRIS_NO_BROWSER start "" http://127.0.0.1:%APP_PORT%
    goto :eof
)

if not exist "web\dist\index.html" (
    echo Frontend belum dibangun. Menjalankan npm install + build...
    pushd web
    call npm install --no-audit --no-fund
    call npm run build
    popd
)

rem Instalasi hasil installer tidak menyertakan source Go; pakai hris.exe bawaan.
if not exist "go.mod" set "HRIS_SKIP_BUILD=1"
if defined HRIS_SKIP_BUILD goto :afterbuild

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
:afterbuild

if not exist "hris.exe" (
    echo ERROR: hris.exe tidak ada dan Go tidak tersedia.
    pause
    exit /b 1
)

echo Menjalankan server di jendela terpisah...
if defined HRIS_NO_BROWSER (
    start "HRIS Go Server %APP_PORT%" /D "%CD%" cmd /c "%CD%\hris.exe"
) else (
    start "HRIS Go Server %APP_PORT%" /D "%CD%" cmd /k "%CD%\hris.exe"
    timeout /t 2 /nobreak >nul
    start "" http://127.0.0.1:%APP_PORT%
)
echo.
echo Server berjalan: http://127.0.0.1:%APP_PORT%
echo Hentikan dengan menjalankan stop.bat
echo.
endlocal
