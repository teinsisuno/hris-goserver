<#
.SYNOPSIS
  Build rilis HRIS Go: frontend, hris.exe berversi, zip update, dan installer Inno Setup.

.DESCRIPTION
  Hasil:
    dist\release-bundle\            -> isi yang dipasang installer (hris.exe, web\dist, start/stop, scripts)
    dist\hris-windows-<versi>.zip   -> paket update untuk diunggah ke server update (aplikasi "hris", platform "windows")
    dist\HRIS-Setup-<versi>.exe     -> installer Windows (Inno Setup 6)

  Versi wajib format major.minor.patch, sama dengan versi rilis di server update.
  Lihat docs/sistem-update.md.
#>
param(
    [Parameter(Mandatory = $true)]
    [string]$Version,
    [switch]$SkipFrontend,
    [switch]$SkipInstaller
)

$ErrorActionPreference = 'Stop'

if ($Version -notmatch '^\d+\.\d+\.\d+$') {
    throw "Versi '$Version' tidak valid. Gunakan format major.minor.patch, mis. 1.2.3."
}

$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

$DistDir = Join-Path $Root 'dist'
$BundleDir = Join-Path $DistDir 'release-bundle'
$ZipPath = Join-Path $DistDir "hris-windows-$Version.zip"

Write-Host "== HRIS Go release $Version ==" -ForegroundColor Cyan

# 1. Frontend
if (-not $SkipFrontend) {
    Write-Host "[1/5] Build frontend (web)..."
    Push-Location (Join-Path $Root 'web')
    try {
        & npm run build
        if ($LASTEXITCODE -ne 0) { throw "npm run build gagal (exit $LASTEXITCODE)" }
    } finally {
        Pop-Location
    }
}
if (-not (Test-Path (Join-Path $Root 'web\dist\index.html'))) {
    throw "web\dist\index.html tidak ada. Jalankan build frontend dulu."
}

# 2. Siapkan folder bundle
Write-Host "[2/5] Build hris.exe versi $Version..."
if (Test-Path $BundleDir) { Remove-Item -LiteralPath $BundleDir -Recurse -Force }
New-Item -ItemType Directory -Force -Path $BundleDir | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $BundleDir 'web\dist') | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $BundleDir 'scripts') | Out-Null

& go build -ldflags "-X hris/internal/buildinfo.Version=$Version" -o (Join-Path $BundleDir 'hris.exe') ./cmd/hris
if ($LASTEXITCODE -ne 0) { throw "go build gagal (exit $LASTEXITCODE)" }

# 3. Salin aset runtime ke bundle
Write-Host "[3/5] Menyalin aset runtime..."
Copy-Item -Path (Join-Path $Root 'web\dist\*') -Destination (Join-Path $BundleDir 'web\dist') -Recurse -Force
Copy-Item -LiteralPath (Join-Path $Root 'start.bat') -Destination $BundleDir -Force
Copy-Item -LiteralPath (Join-Path $Root 'stop.bat') -Destination $BundleDir -Force
Copy-Item -LiteralPath (Join-Path $Root 'scripts\_appport.bat') -Destination (Join-Path $BundleDir 'scripts') -Force
Copy-Item -LiteralPath (Join-Path $Root 'scripts\start-boot.bat') -Destination (Join-Path $BundleDir 'scripts') -Force

# 4. Zip update: hanya hris.exe + web/dist (dibaca internal/updater)
Write-Host "[4/5] Membuat zip update $ZipPath..."
if (Test-Path $ZipPath) { Remove-Item -LiteralPath $ZipPath -Force }
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem

$zipStream = [System.IO.File]::Open($ZipPath, [System.IO.FileMode]::Create)
$archive = New-Object System.IO.Compression.ZipArchive($zipStream, [System.IO.Compression.ZipArchiveMode]::Create)
try {
    [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile(
        $archive,
        (Join-Path $BundleDir 'hris.exe'),
        'hris.exe',
        [System.IO.Compression.CompressionLevel]::Optimal
    ) | Out-Null

    $webRoot = Join-Path $BundleDir 'web\dist'
    Get-ChildItem -LiteralPath $webRoot -Recurse -File | ForEach-Object {
        $rel = $_.FullName.Substring($webRoot.Length + 1).Replace('\', '/')
        [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile(
            $archive,
            $_.FullName,
            "web/dist/$rel",
            [System.IO.Compression.CompressionLevel]::Optimal
        ) | Out-Null
    }
} finally {
    $archive.Dispose()
    $zipStream.Dispose()
}

# 5. Installer Inno Setup
if (-not $SkipInstaller) {
    Write-Host "[5/5] Build installer Inno Setup..."
    $iscc = @(
        'C:\Program Files (x86)\Inno Setup 6\ISCC.exe',
        'C:\Program Files\Inno Setup 6\ISCC.exe'
    ) | Where-Object { Test-Path $_ } | Select-Object -First 1
    if (-not $iscc) { throw "ISCC.exe (Inno Setup 6) tidak ditemukan. Pasang Inno Setup 6 atau jalankan dengan -SkipInstaller." }

    $iss = Join-Path $Root 'installer\hris.iss'
    & $iscc "/DMyAppVersion=$Version" $iss
    if ($LASTEXITCODE -ne 0) { throw "ISCC gagal (exit $LASTEXITCODE)" }
    $installer = Join-Path $DistDir "HRIS-Setup-$Version.exe"
    if (-not (Test-Path $installer)) { throw "Installer tidak ditemukan di $installer" }
    Write-Host "Installer: $installer" -ForegroundColor Green
}

Write-Host ""
Write-Host "Selesai. Artefak:" -ForegroundColor Green
Write-Host "  Bundle installer : $BundleDir"
Write-Host "  Zip update       : $ZipPath"
if (-not $SkipInstaller) {
    Write-Host "  Installer        : $(Join-Path $DistDir "HRIS-Setup-$Version.exe")"
}
Write-Host ""
Write-Host "Langkah rilis: unggah zip update ke server update (aplikasi 'hris', platform 'windows', versi $Version)."
