# Kembalikan database hris_go ke salinan bersih dari produksi (kusmajalengka).
# Jalankan saat server berhenti, atau restart server setelahnya.
$ErrorActionPreference = "Stop"
$mysqlBin = "C:\laragon\bin\mysql\mysql-8.4.9-winx64\bin"
$env:Path = "$mysqlBin;$env:Path"

Write-Host "Menyalin kusmajalengka -> hris_go..."
mysql -u root -e "DROP DATABASE IF EXISTS hris_go; CREATE DATABASE hris_go CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
if ($LASTEXITCODE -ne 0) { throw "Gagal membuat database." }

mysqldump -u root --single-transaction --quick --routines --triggers kusmajalengka | mysql -u root hris_go
if ($LASTEXITCODE -ne 0) { throw "Gagal menyalin data." }

mysql -u root -N -e "SELECT CONCAT('tabel: ', COUNT(*)) FROM information_schema.tables WHERE table_schema='hris_go';"
Write-Host "Selesai. Restart server jika sedang berjalan."
