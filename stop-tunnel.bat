@echo off
setlocal
set "TASKNAME=Cloudflared HRIS Go (megakomsel)"

schtasks /end /tn "%TASKNAME%" >nul 2>&1
exit /b 0
