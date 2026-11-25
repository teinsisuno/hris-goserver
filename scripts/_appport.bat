@echo off
rem ============================================================
rem  scripts\_appport.bat
rem  Menentukan APP_PORT untuk script pemanggil.
rem  Aturan mengikuti internal/config/config.go (loadDotEnv):
rem   - APP_PORT dari environment menang.
rem   - .env: baris pertama "APP_PORT = nilai" (spasi diabaikan,
rem     kutip tunggal/ganda di sekitar nilai dibuang).
rem   - Tidak ada .env / nilai kosong -> 8090.
rem   - Nilai bukan angka 1..65535 -> gagal (exit /b 1), supaya
rem     script tidak pernah menebak port yang sudah dipakai
rem     instance lain.
rem  Pemanggil wajib sudah cd ke folder instance.
rem ============================================================
setlocal enabledelayedexpansion

set "VAL=%APP_PORT%"
if defined VAL goto :validate

set "VAL="
if not exist ".env" goto :notfound
set "SEEN="
for /f "usebackq tokens=* delims=" %%L in (".env") do (
    if not defined SEEN (
        set "LINE=%%L"
        set "LINE=!LINE: =!"
        if /i "!LINE:~0,9!"=="APP_PORT=" (
            set "VAL=!LINE:~9!"
            if defined VAL set VAL=!VAL:"=!
            if defined VAL set VAL=!VAL:'=!
            set "SEEN=1"
        )
    )
)
if not defined SEEN goto :notfound
goto :validate

:notfound
set "VAL=8090"

:validate
if not defined VAL set "VAL=8090"
if "!VAL!"=="" set "VAL=8090"
if not "!VAL:~5!"=="" goto :bad
echo(!VAL!|findstr /r /c:"^[1-9][0-9]*$" >nul
if errorlevel 1 goto :bad
set /a PORTNUM=1!VAL!
if !PORTNUM! GTR 165535 goto :bad
endlocal & set "APP_PORT=%VAL%"
exit /b 0

:bad
echo ERROR: APP_PORT tidak valid di .env: "!VAL!" - harus angka 1-65535 1>&2
endlocal & set "APP_PORT="
exit /b 1
