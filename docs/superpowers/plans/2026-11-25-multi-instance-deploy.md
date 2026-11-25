# Multi-Instance Deploy (Boyolali & Karangjati) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Run two new HRIS instances (Boyolali on 8091, Karangjati on 8092) from the same origin repo as Majalengka, each with its own `.env`, database, build, and auto-start Scheduled Task.

**Architecture:** Make the existing Windows batch scripts port-aware by reading `APP_PORT` from each instance's `.env` (default 8090, so Majalengka is unchanged), push that single change to `origin/master`, then clone the repo twice and give each clone its own `.env`, database (schema + auth baseline copied from `hris_go`), build artifacts, and boot task cloned from the existing task XML.

**Tech Stack:** Go 1.27, Vue/Vite frontend, MariaDB (XAMPP, port 3306), Windows batch + PowerShell + Task Scheduler.

**Spec:** `docs/superpowers/specs/2026-11-25-multi-instance-deploy-design.md`

## Global Constraints

- Origin/branch: `https://github.com/teinsisuno/hris-goserver.git`, `master`.
- Ports: Majalengka `8090` (unchanged), Boyolali `8091`, Karangjati `8092`.
- Databases: `hris_go` (untouched), `hris-byl` (create), `hris-krj` (exists, empty — reuse).
- MySQL: `D:\xampp\mysql\bin\mysql.exe`, user `root`, password `<password-root-mysql>`, host `127.0.0.1:3306`.
- DB names contain hyphens: always backtick them in SQL; plain in DSN/CLI args.
- Do **not** stop/restart the process listening on 8090, and do not write to `hris_go`.
- No Cloudflare Tunnel or DNS changes.
- Task run-as: Administrator with `LogonType S4U` (copied from the existing task XML — no password needed).
- Commit messages end with: `Co-Authored-By: Claude Code <noreply@anthropic.com>`.
- Kredensial superadmin di dokumen ini ditulis sebagai `<superadmin-password>`; gunakan nilai yang berlaku di instalasi.
- Work happens in `D:\aplikasi-hris\<instance>`; PowerShell is primary, Bash tool available for POSIX scripts.

## Review Focus

- `.env` parsing must handle CRLF/trailing spaces and default to 8090; a broken parse silently points every instance at the wrong port.
- Batch `%VAR%` inside a parenthesized block is expanded before the block runs — the parse must sit outside parentheses (label flow) or use delayed expansion.
- Hyphenated DB names: backticks in SQL, correct DB in each `DATABASE_DSN`.
- Fresh DB with auth-only baseline: login must succeed and the dashboard must not 500 while employee/company/branch tables are empty.
- `node_modules` copied from another clone may not match the lockfile — fall back to `npm install` if `npm run build` fails.
- Task XML import must preserve S4U + Administrator; otherwise the task never runs at boot.
- Port checks must target the exact port (`":8091"`), so stopping/updating one instance never kills another.

---

### Task 1: Make batch scripts port-aware, add runbook, commit

**Files:**
- Modify: `start.bat`
- Modify: `stop.bat`
- Modify: `update.bat`
- Modify: `scripts/start-boot.bat`
- Modify: `README.md`
- Create: `docs/multi-instance.md`
- Commit already-created: `docs/superpowers/specs/2026-11-25-multi-instance-deploy-design.md`

**Interfaces:**
- Produces: every batch script resolves `APP_PORT` from `<instance>\.env` with default `8090`; `scripts/start-boot.bat` writes `%WINDIR%\Temp\hris-boot-<port>.log`.

- [x] **Step 1: Add the parse block to `start.bat`**

Insert after `cd /d "%~dp0"` (before the banner):

```bat
rem ---- Baca APP_PORT dari .env (default 8090) ----
set "APP_PORT=8090"
if not exist ".env" goto :portready
for /f "usebackq tokens=1,* delims==" %%A in (`findstr /b /c:"APP_PORT=" ".env"`) do set "APP_PORT=%%B"
set "APP_PORT=%APP_PORT: =%"
:portready
```

Then replace every hard-coded `8090` in `start.bat` with `%APP_PORT%`:
- `findstr ":8090"` → `findstr ":%APP_PORT%"`
- both `http://127.0.0.1:8090` URLs
- both `start "HRIS Go Server"` → `start "HRIS Go Server %APP_PORT%"`

Expected end state: `findstr /n "8090" start.bat` shows only the default assignment line and comments.

- [x] **Step 2: Add the same parse block to `stop.bat` and `update.bat`**

Insert the identical block after `cd /d "%~dp0"` in both files. Both already use `setlocal enabledelayedexpansion`, so the trim line and following code work unchanged.

Replace hard-coded ports with `!APP_PORT!`:
- `stop.bat`: `findstr ":8090"` and the two user-facing messages.
- `update.bat`: both `findstr ":8090"`, the "port 8090 masih dipakai" message, and the final "Server berjalan di http://127.0.0.1:8090" message.
- In `update.bat` also change the SQL warning from "Terapkan manual ke database hris_go" to "Terapkan manual ke database aplikasi ini (lihat DATABASE_DSN di .env)".

- [x] **Step 3: Make `scripts/start-boot.bat` log per instance**

Replace the fixed `LOGFILE` line with:

```bat
pushd "%~dp0.."
set "APP_PORT=8090"
if not exist ".env" goto :portready
for /f "usebackq tokens=1,* delims==" %%A in (`findstr /b /c:"APP_PORT=" ".env"`) do set "APP_PORT=%%B"
set "APP_PORT=%APP_PORT: =%"
:portready
set "LOGFILE=%WINDIR%\Temp\hris-boot-%APP_PORT%.log"
popd
```

Update the header comment (`Log: %WINDIR%\Temp\hris-boot-<port>.log`). Keep the MySQL wait loop and the final `call "%~dp0..\start.bat"` unchanged.

- [x] **Step 4: Update `README.md`**

- "mematikan server yang berjalan di port 8090" → "…di port dari `APP_PORT` di `.env` (default 8090)".
- Boot log path `%WINDIR%\Temp\hris-boot.log` → `%WINDIR%\Temp\hris-boot-<port>.log`.
- Add one line: each clone reads its own `.env`; see `docs/multi-instance.md`.

- [x] **Step 5: Create `docs/multi-instance.md`**

Runbook with:
- Instance table (folder, port, DB, task name) from `docs/superpowers/specs/2026-11-25-multi-instance-deploy-design.md`.
- "Menambah instance baru": clone origin → copy `.env` and set `APP_PORT`/`DATABASE_DSN` → create DB + import schema (`mysqldump --no-data --routines --triggers hris_go`) + auth baseline (`users roles permissions model_has_roles role_has_permissions model_has_permissions`) → `npm run build` + `go build -o hris.exe ./cmd/hris` → import task XML copy with new name/path → `start.bat`.
- Note: no tunnel; logs at `%WINDIR%\Temp\hris-boot-<port>.log`.

- [x] **Step 6: Verify Majalengka behavior is unchanged**

Run from `D:\aplikasi-hris\hris-majalengka`:

```powershell
$env:HRIS_NO_BROWSER=1; cmd /c start.bat
```

Expected: `Server sudah berjalan di http://127.0.0.1:8090` (the running server is detected; nothing is restarted). Then confirm the process on 8090 is still the same PID:

```powershell
(Get-NetTCPConnection -LocalPort 8090 -State Listen).OwningProcess
```

Expected: same PID as before the edit (record it first).

- [x] **Step 7: Commit**

```bash
git add start.bat stop.bat update.bat scripts/start-boot.bat README.md docs/multi-instance.md docs/superpowers/specs/2026-11-25-multi-instance-deploy-design.md
git commit -m "feat: multi-instance port config from .env; docs: deployment runbook"
```

(with the attribution line)

---

### Task 2: Push the change to origin/master

**Interfaces:**
- Produces: `origin/master` contains the port-aware scripts, so the clones in Task 3 receive them.

- [x] **Step 1: Push**

```bash
git push origin master
```

- [x] **Step 2: Verify remote head matches local**

```bash
git ls-remote --heads origin master
git rev-parse HEAD
```

Expected: the remote hash equals local HEAD.

---

### Task 3: Clone two instances and write their `.env`

**Files:**
- Create: `D:\aplikasi-hris\hris-boyolali\.env`
- Create: `D:\aplikasi-hris\hris-karangjati\.env`

**Interfaces:**
- Consumes: Task 2's pushed scripts, Task 1's `APP_PORT` parsing.
- Produces: two clean clones on `master` whose `.env` sets `APP_PORT` 8091/8092 and the matching `DATABASE_DSN`.

- [x] **Step 1: Clone into the existing empty folders**

```powershell
git clone https://github.com/teinsisuno/hris-goserver.git D:\aplikasi-hris\hris-boyolali
git clone https://github.com/teinsisuno/hris-goserver.git D:\aplikasi-hris\hris-karangjati
```

Expected: clones succeed into the empty directories; `git -C <dir> rev-parse --short HEAD` equals the Task 2 commit.

- [x] **Step 2: Write each `.env`**

`hris-boyolali\.env`:
```
APP_PORT=8091
APP_ENV=local
APP_TIMEZONE=Asia/Jakarta
DATABASE_DSN=root:<password-root-mysql>@tcp(127.0.0.1:3306)/hris-byl?charset=utf8mb4&parseTime=True&loc=Local
```

`hris-karangjati\.env`: same with `APP_PORT=8092` and `/hris-krj?`.

- [x] **Step 3: Verify the parse resolves the right port**

```powershell
cmd /v:on /c 'cd /d D:\aplikasi-hris\hris-boyolali && set "APP_PORT=8090" && for /f "usebackq tokens=1,* delims==" %A in (`findstr /b /c:"APP_PORT=" ".env"`) do @set "APP_PORT=%B" && set "APP_PORT=!APP_PORT: =!" && echo PORT=!APP_PORT!'
```

Expected: `PORT=8091`. Repeat with `hris-karangjati` → `PORT=8092`. (Delayed expansion is required because `%VAR%` in a single `cmd /c` line expands before the `for` runs.)

---

### Task 4: Create databases with schema + auth baseline

**Interfaces:**
- Produces: `hris-byl` and `hris-krj` each have the 102-table schema plus populated auth tables (`users` 7, `roles` 7, `permissions` 194, `model_has_roles` 7, `role_has_permissions` 576).

- [x] **Step 1: Create `hris-byl` (reuse empty `hris-krj`)**

```powershell
$mysql = "D:\xampp\mysql\bin\mysql.exe"
& $mysql -u root -p"<password-root-mysql>" -e 'CREATE DATABASE IF NOT EXISTS `hris-byl` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;'
& $mysql -u root -p"<password-root-mysql>" -e 'SHOW TABLES FROM `hris-krj`;'
```

Expected: no error; `hris-krj` lists zero tables.

- [x] **Step 2: Dump the schema from `hris_go` to a file**

```powershell
$dump = "D:\xampp\mysql\bin\mysqldump.exe"
& $dump -u root -p"<password-root-mysql>" --no-data --routines --triggers --single-transaction --result-file="$env:TEMP\hris_schema.sql" hris_go
```

Expected: exit 0 and `$env:TEMP\hris_schema.sql` exists (a few hundred KB). `--result-file` avoids PowerShell re-encoding.

- [x] **Step 3: Import the schema into both databases**

```powershell
cmd /c '"D:\xampp\mysql\bin\mysql.exe" -u root -p"<password-root-mysql>" hris-byl < "%TEMP%\hris_schema.sql"'
cmd /c '"D:\xampp\mysql\bin\mysql.exe" -u root -p"<password-root-mysql>" hris-krj < "%TEMP%\hris_schema.sql"'
```

Expected: exit 0 each.

- [x] **Step 4: Dump and import the auth baseline with data**

```powershell
& $dump -u root -p"<password-root-mysql>" --single-transaction --result-file="$env:TEMP\hris_auth.sql" hris_go users roles permissions model_has_roles role_has_permissions model_has_permissions
cmd /c '"D:\xampp\mysql\bin\mysql.exe" -u root -p"<password-root-mysql>" hris-byl < "%TEMP%\hris_auth.sql"'
cmd /c '"D:\xampp\mysql\bin\mysql.exe" -u root -p"<password-root-mysql>" hris-krj < "%TEMP%\hris_auth.sql"'
```

Expected: exit 0 each. (Dump includes `SET FOREIGN_KEY_CHECKS=0`, so order is safe.)

- [x] **Step 5: Verify counts in both databases**

```powershell
foreach ($db in @("hris-byl","hris-krj")) {
  & $mysql -u root -p"<password-root-mysql>" -e "SELECT '$db' db, (SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='$db') tables, (SELECT COUNT(*) FROM ``$db``.users) users, (SELECT COUNT(*) FROM ``$db``.roles) roles, (SELECT COUNT(*) FROM ``$db``.permissions) perms;"
}
# Note: `` `` `` is a literal backtick in a PowerShell double-quoted string; needed because DB names contain hyphens.
```

Expected per DB: `tables=102, users=7, roles=7, perms=194`.

---

### Task 5: Build frontend and Go binary for both instances

**Interfaces:**
- Consumes: clones from Task 3.
- Produces: `<instance>\web\dist\index.html` and `<instance>\hris.exe` in both.

- [x] **Step 1: Copy `node_modules` from Majalengka**

```powershell
foreach ($d in @("hris-boyolali","hris-karangjati")) {
  robocopy "D:\aplikasi-hris\hris-majalengka\web\node_modules" "D:\aplikasi-hris\$d\web\node_modules" /E /NFL /NDL /NJH /NJS /NP
  if ($LASTEXITCODE -ge 8) { throw "robocopy failed for $d ($LASTEXITCODE)" }
}
```

Expected: exit codes 0–7 (robocopy success codes; 8+ is failure).

- [x] **Step 2: Build the frontend in each clone**

```powershell
foreach ($d in @("hris-boyolali","hris-karangjati")) {
  Push-Location "D:\aplikasi-hris\$d\web"
  npm run build
  if ($LASTEXITCODE -ne 0) {
    npm install --no-audit --no-fund
    npm run build
    if ($LASTEXITCODE -ne 0) { Pop-Location; throw "frontend build failed for $d" }
  }
  Pop-Location
}
```

Expected: `vite build` completes; `<instance>\web\dist\index.html` exists.

- [x] **Step 3: Build `hris.exe` in each clone**

```powershell
foreach ($d in @("hris-boyolali","hris-karangjati")) {
  Push-Location "D:\aplikasi-hris\$d"
  go build -o hris.exe ./cmd/hris
  if ($LASTEXITCODE -ne 0) { Pop-Location; throw "go build failed for $d" }
  Pop-Location
}
```

Expected: both `hris.exe` files exist (~28 MB).

---

### Task 6: Create Scheduled Tasks from the Majalengka task XML

**Interfaces:**
- Consumes: Task 5's `hris.exe`, Task 1's `scripts/start-boot.bat` in each clone.
- Produces: tasks `HRIS Go Server (Boyolali)` and `HRIS Go Server (Karangjati)`, At startup, run as Administrator (S4U), action pointing at each clone.

- [x] **Step 1: Create both tasks by cloning the existing XML**

```powershell
function New-HrisTask([string]$name, [string]$dir) {
  $raw = (schtasks /query /tn "HRIS Go Server" /xml) -join "`r`n"
  $xml = [xml]$raw
  $xml.Task.RegistrationInfo.URI = "\$name"
  if ($xml.Task.RegistrationInfo.Description) { $xml.Task.RegistrationInfo.Description = "Menjalankan HRIS Go ($name) otomatis saat Windows start." }
  $xml.Task.Actions.Exec.Command = Join-Path $dir "scripts\start-boot.bat"
  $xml.Task.Actions.Exec.WorkingDirectory = $dir
  $path = Join-Path $env:TEMP ("hris-task-" + ($name -replace '[^A-Za-z0-9]','') + ".xml")
  $xml.Save($path)
  schtasks /create /tn $name /xml $path /f
}
New-HrisTask "HRIS Go Server (Boyolali)"   "D:\aplikasi-hris\hris-boyolali"
New-HrisTask "HRIS Go Server (Karangjati)" "D:\aplikasi-hris\hris-karangjati"
```

Expected: `SUCCESS: The scheduled task "..." has successfully been created.` for both.

- [x] **Step 2: Verify task definitions**

```powershell
foreach ($t in @("HRIS Go Server (Boyolali)","HRIS Go Server (Karangjati)")) {
  schtasks /query /tn $t /v /fo LIST | Select-String -Pattern "Task To Run|Run As User|Schedule Type|Status"
}
```

Expected: `Task To Run` = the clone's `scripts\start-boot.bat`; `Run As User` = `Administrator`; `Schedule Type` = `At system start up`; existing `HRIS Go Server` unchanged.

---

### Task 7: Start both instances and verify end-to-end

**Interfaces:**
- Consumes: Tasks 3–6.
- Produces: both instances serving on 8091/8092 with working login, while 8090 stays healthy.

- [x] **Step 1: Record the Majalengka PID, then start both tasks**

```powershell
$pid8090 = (Get-NetTCPConnection -LocalPort 8090 -State Listen).OwningProcess
schtasks /run /tn "HRIS Go Server (Boyolali)"
schtasks /run /tn "HRIS Go Server (Karangjati)"
```

Fallback if a task fails to start a listener: from each clone run `cmd /c "set HRIS_NO_BROWSER=1&& set HRIS_SKIP_BUILD=1&& start.bat"`.

- [x] **Step 2: Wait for both ports and check health**

```powershell
foreach ($p in 8091,8092) {
  $ok = $false
  for ($i=0; $i -lt 60; $i++) {
    try { $r = Invoke-WebRequest "http://127.0.0.1:$p/api/health" -UseBasicParsing -TimeoutSec 2; if ($r.StatusCode -eq 200) { $ok = $true; break } } catch { Start-Sleep -Seconds 1 }
  }
  if (-not $ok) { throw "no healthy listener on $p" }
  "PORT $p OK"
}
```

Expected: `PORT 8091 OK`, `PORT 8092 OK`.

- [x] **Step 3: Verify login on both instances**

```powershell
foreach ($p in 8091,8092) {
  $body = '{"email":"superadmin@uranop.com","password":"<superadmin-password>"}'
  $res = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:$p/api/login" -ContentType "application/json" -Body $body
  if (-not $res.token) { throw "login failed on $p" }
  "LOGIN $p OK"
}
```

Expected: `LOGIN 8091 OK`, `LOGIN 8092 OK`.

- [x] **Step 4: Confirm each server is bound to its own database**

```powershell
& "D:\xampp\mysql\bin\mysql.exe" -u root -p"<password-root-mysql>" -e "SELECT db, COUNT(*) conns FROM information_schema.processlist WHERE db IN ('hris-byl','hris-krj','hris_go') GROUP BY db;"
```

Expected: rows for `hris-byl` (8091) and `hris-krj` (8092) appear (plus `hris_go` for Majalengka). If a row shows `NULL`, hit `/api/health` again and re-query.

- [x] **Step 5: Confirm Majalengka is untouched and all three listen**

```powershell
(Get-NetTCPConnection -LocalPort 8090 -State Listen).OwningProcess   # must equal $pid8090
Invoke-WebRequest "http://127.0.0.1:8090/api/health" -UseBasicParsing | Select-Object StatusCode
Get-NetTCPConnection -State Listen | Where-Object { $_.LocalPort -in 8090,8091,8092 } | Select-Object LocalPort, OwningProcess
```

Expected: 8090 PID unchanged and health 200; all three ports listening.

- [x] **Step 6: Report results**

No commit. Report to the user: URLs (`http://127.0.0.1:8091`, `:8092`), login credentials, DB names, task names, log paths (`%WINDIR%\Temp\hris-boot-8091.log` / `-8092.log`), and the remaining manual step (fill company/branch/work-base/employee master data in each site's UI).

---

## Catatan eksekusi (pasca-review)

Review independen menemukan dua cacat pada parse `APP_PORT` yang semula
diduplikasi di empat script:

1. Nilai `APP_PORT` kosong membuat filter port menjadi `":"` sehingga
   `stop.bat`/`update.bat` bisa menghentikan semua proses listening.
2. Format `.env` yang diterima server Go (`APP_PORT = 8091`, kutip) tidak
   dikenali script, sehingga instance bisa menargetkan port 8090.

Perbaikannya: satu helper `scripts\_appport.bat` dengan aturan yang sama
dengan `internal/config/config.go` (trim spasi, buang kutip, dukung nilai
kosong -> 8090) dan validasi angka 1–65535 (fail closed). Keempat script
memanggil helper itu; filter port memakai `findstr /c:`. Tes fixture ada di
`scripts/test-appport.ps1`. Dokumentasi ikut diperbaiki: README netral
instance, guard database di runbook, dan kredensial superadmin menjadi
placeholder.
