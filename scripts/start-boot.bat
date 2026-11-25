@echo off
setlocal
rem ============================================================
rem  Dipanggil oleh Scheduled Task "HRIS Go Server" saat Windows start.
rem  - Menunggu MySQL (port 3306) siap sebelum menjalankan server.
rem  - HRIS_NO_BROWSER: tidak membuka browser (saat boot belum ada sesi login).
rem  - HRIS_SKIP_BUILD: pakai hris.exe yang ada; build sebagai SYSTEM tidak
rem    punya GOMODCACHE milik user sehingga rawan gagal.
rem  Log: %WINDIR%\Temp\hris-boot-<port>.log
rem ============================================================

set "HRIS_NO_BROWSER=1"
set "HRIS_SKIP_BUILD=1"

rem ---- APP_PORT dari .env (lihat scripts\_appport.bat) ----
pushd "%~dp0.."
call "%~dp0_appport.bat"
if errorlevel 1 (
    echo [%DATE% %TIME%] start-boot: APP_PORT tidak valid, batal.>>"%WINDIR%\Temp\hris-boot-error.log"
    popd
    exit /b 1
)
set "LOGFILE=%WINDIR%\Temp\hris-boot-%APP_PORT%.log"
popd

echo [%DATE% %TIME%] start-boot: menunggu MySQL di port 3306...>>"%LOGFILE%"

set /a tries=0
:waitmysql
netstat -ano | findstr ":3306" | findstr "LISTENING" >nul
if not errorlevel 1 goto mysqlready
set /a tries+=1
if %tries% geq 90 (
    echo [%DATE% %TIME%] start-boot: MySQL belum siap setelah ~3 menit, lanjut.>>"%LOGFILE%"
    goto mysqlready
)
ping -n 3 127.0.0.1 >nul
goto waitmysql

:mysqlready
echo [%DATE% %TIME%] start-boot: MySQL siap, menjalankan start.bat.>>"%LOGFILE%"
call "%~dp0..\start.bat" >>"%LOGFILE%" 2>&1
echo [%DATE% %TIME%] start-boot: selesai (start.bat exit %ERRORLEVEL%).>>"%LOGFILE%"
endlocal
