@echo off
setlocal
cd /d "%~dp0"
set "TASKNAME=Cloudflared HRIS Go (megakomsel)"

schtasks /query /tn "%TASKNAME%" >nul 2>&1
if errorlevel 1 (
    echo Task "%TASKNAME%" belum terpasang. Lihat docs\tunnel.md
    timeout /t 5 >nul
    exit /b 1
)

schtasks /run /tn "%TASKNAME%" >nul 2>&1
exit /b 0
