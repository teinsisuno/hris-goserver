# Deploy Multi-Instance HRIS Go di Satu PC

Satu PC dapat menjalankan beberapa instance dari **repo yang sama**
(`https://github.com/teinsisuno/hris-goserver.git`). Tiap instance punya folder,
`.env`, database, `hris.exe`, dan Scheduled Task sendiri; script `start.bat` /
`stop.bat` / `update.bat` membaca `APP_PORT` dari `.env` instance-nya.

## Instance yang berjalan

| Folder | Port | Database | Scheduled Task |
|--------|------|----------|----------------|
| `D:\aplikasi-hris\hris-majalengka` | 8090 | `hris_go` | `HRIS Go Server` |
| `D:\aplikasi-hris\hris-boyolali` | 8091 | `hris-byl` | `HRIS Go Server (Boyolali)` |
| `D:\aplikasi-hris\hris-karangjati` | 8092 | `hris-krj` | `HRIS Go Server (Karangjati)` |

Log boot tiap instance: `%WINDIR%\Temp\hris-boot-<port>.log`.

## Menambah instance baru

1. Clone repo ke folder baru (folder boleh sudah ada asal kosong):

   ```powershell
   git clone https://github.com/teinsisuno/hris-goserver.git D:\aplikasi-hris\hris-<nama>
   ```

2. Buat `.env` di folder itu (`.env` tidak ikut git):

   ```
   APP_PORT=<port>
   APP_ENV=local
   APP_TIMEZONE=Asia/Jakarta
   DATABASE_DSN=root:<password-root-mysql>@tcp(127.0.0.1:3306)/hris-<nama>?charset=utf8mb4&parseTime=True&loc=Local
   ```

3. Buat database + skema (aplikasi tidak punya migrasi otomatis), lalu salin
   data dasar auth dari `hris_go` agar login langsung bisa. Ganti
   `<password-root-mysql>` dengan password root MySQL di PC ini — jangan
   di-commit:

   ```powershell
   $mysql = "D:\xampp\mysql\bin\mysql.exe"
   $dump  = "D:\xampp\mysql\bin\mysqldump.exe"
   & $mysql -u root -p"<password-root-mysql>" -e 'CREATE DATABASE IF NOT EXISTS `hris-<nama>` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;'
   & $dump -u root -p"<password-root-mysql>" --no-data --routines --triggers --single-transaction --result-file="$env:TEMP\hris_schema.sql" hris_go
   cmd /c '"D:\xampp\mysql\bin\mysql.exe" -u root -p"<password-root-mysql>" hris-<nama> < "%TEMP%\hris_schema.sql"'
   & $dump -u root -p"<password-root-mysql>" --single-transaction --result-file="$env:TEMP\hris_auth.sql" hris_go users roles permissions model_has_roles role_has_permissions model_has_permissions
   cmd /c '"D:\xampp\mysql\bin\mysql.exe" -u root -p"<password-root-mysql>" hris-<nama> < "%TEMP%\hris_auth.sql"'
   ```

4. Build frontend dan server:

   ```powershell
   cd D:\aplikasi-hris\hris-<nama>\web
   npm install --no-audit --no-fund   # atau salin node_modules dari instance lain
   npm run build
   cd ..
   go build -o hris.exe ./cmd/hris
   ```

5. Buat Scheduled Task auto-start dengan menyalin XML task `HRIS Go Server`
   (mempertahankan run-as Administrator + logon S4U), lalu ganti nama dan path:

   ```powershell
   $raw = (schtasks /query /tn "HRIS Go Server" /xml) -join "`r`n"
   $xml = [xml]$raw
   $xml.Task.RegistrationInfo.URI = "\HRIS Go Server (<Nama>)"
   $xml.Task.Actions.Exec.Command = "D:\aplikasi-hris\hris-<nama>\scripts\start-boot.bat"
   $xml.Task.Actions.Exec.WorkingDirectory = "D:\aplikasi-hris\hris-<nama>"
   $xml.Save("$env:TEMP\task-<nama>.xml")
   schtasks /create /tn "HRIS Go Server (<Nama>)" /xml "$env:TEMP\task-<nama>.xml" /f
   ```

6. Nyalakan dan uji:

   ```powershell
   schtasks /run /tn "HRIS Go Server (<Nama>)"
   Invoke-WebRequest "http://127.0.0.1:<port>/api/health" -UseBasicParsing
   ```

## Catatan

- `stop.bat` dan `update.bat` hanya menyentuh port instance-nya sendiri, jadi
  aman dijalankan sementara instance lain hidup.
- Database baru berisi skema + data dasar auth. Profil perusahaan, cabang,
  work base, dan karyawan diisi lewat UI masing-masing situs.
- Tidak ada Cloudflare Tunnel untuk instance tambahan; akses lokal/LAN saja.
