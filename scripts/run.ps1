# Jalankan aplikasi HRIS Go (server web).
# Pemakaian: klik kanan > Run with PowerShell, atau: powershell -ExecutionPolicy Bypass -File scripts\run.ps1
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not (Test-Path "web/dist/index.html")) {
    Write-Host "Frontend belum dibangun. Menjalankan npm install + build..."
    Push-Location web
    npm install --no-audit --no-fund
    npm run build
    Pop-Location
}

Write-Host "Membangun server Go..."
go build -o hris.exe ./cmd/hris
if ($LASTEXITCODE -ne 0) { throw "Build gagal." }

Write-Host "Server berjalan di http://127.0.0.1:8090 (Ctrl+C untuk berhenti)"
.\hris.exe
