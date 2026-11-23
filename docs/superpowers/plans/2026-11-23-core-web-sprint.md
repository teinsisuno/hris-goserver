# Core Web Sprint — Implementation Plan

> **For agentic workers:** Plan ini dieksekusi dalam sprint ~22 jam. Gunakan subagen paralel per modul; setiap agen hanya menyentuh paketnya sendiri. Langkah memakai checkbox.

**Goal:** Backend Go untuk seluruh Core HRIS yang menyajikan frontend Vue lama dengan kontrak API identik, berjalan di data MySQL asli.

**Architecture:** Satu binary Go (chi + GORM + MySQL) menyajikan `/api/*` dan SPA; Vue tidak diubah. Modul terpisah di `internal/modules/<domain>`, registrasi route terpusat.

**Tech Stack:** Go 1.27, chi v5, GORM, MySQL 8, bcrypt, excelize.

**Spec:** `docs/superpowers/specs/2026-11-23-hris-go-rewrite-design.md`

## Global Constraints

- Skema DB tidak diubah; AutoMigrate mati.
- Balasan API harus sama bentuknya dengan Laravel (snake_case, ID numerik, boolean asli, envelope per endpoint).
- Token: `id|plaintext`, hash SHA-256 di `personal_access_tokens`, TTL 12/168 jam.
- Permission string persis seperti seeder (188 permission).
- Waktu: `Asia/Jakarta`; tanggal `YYYY-MM-DD`.
- Route statis sebelum wildcard.
- Tidak ada CSRF.

## File Structure

- `cmd/hris/main.go` — entrypoint, config, graceful shutdown.
- `internal/config` — env.
- `internal/db` — koneksi GORM + sql.DB.
- `internal/auth` — token, password, permission, middleware.
- `internal/httpx` — JSON, pagination, error.
- `internal/router` — registrasi semua route + SPA fallback.
- `internal/modules/auth` — login, logout, user.
- `internal/modules/platform` — company, notifications, dashboard, statistik.
- `internal/modules/org`, `employees`, `schedule`, `attendance`, `leave`, `payroll`, `pph`, `reports`, `settings`, `kasbon`, `misc`.
- `web/` — sumber Vue, `web/dist` hasil build.
- `scripts/contract-sweep.mjs` — pemanggil endpoint frontend.
- `docs/api-contract.md` — inventaris kontrak (hasil audit).

## Tasks

### Task 0: Workspace & frontend build
**Files:** `web/index.html`, `web/vite.config.js`, `web/package.json`, `web/src/app.js`, `web/src_css/app.css`
- [ ] Sesuaikan Vite standar (tanpa laravel-vite-plugin), import CSS dari `app.js`, `@source` Tailwind ke `../src/**/*.{vue,js}`.
- [ ] `npm install && npm run build` di `web/` menghasilkan `dist/index.html` + assets.
- [ ] Commit.

### Task 1: Fondasi Go
**Files:** `go.mod`, `internal/config/config.go`, `internal/db/db.go`, `internal/httpx/*.go`, `internal/auth/*.go`, `internal/router/router.go`, `internal/modules/auth/*.go`, `internal/modules/platform/company.go`, `cmd/hris/main.go`, `.env`
**Interfaces (dipakai semua modul):**
- `httpx.JSON(w, status, v any)`, `httpx.Err(w, status, msg)`, `httpx.Validation(w, errors map[string][]string)`, `httpx.Paginate(q, page, perPage)`.
- `auth.RequireAuth`, `auth.RequirePermission("name")`, `auth.UserFrom(ctx) *auth.User`.
- `router.Router(deps) http.Handler`; setiap modul mengekspor `Mount(r chi.Router, d *deps.Deps)`.
- [ ] `go build ./...` lulus; `GET /api/health` → 200.
- [ ] Login nyata (`superadmin@uranop.com`) mengembalikan `{token,user}`; `GET /api/user` dengan token mengembalikan `{data:{...}}`; 401 tanpa token; 403 permission salah.
- [ ] SPA fallback: `GET /login` → `index.html`; `/assets/*` tersaji.
- [ ] Commit.

### Task 2: Organisasi, pengaturan dasar, dashboard, statistik
**Files:** `internal/modules/org/*`, `internal/modules/platform/{dashboard,statistik,notifications}.go`, `internal/modules/settings/*` (bagian yang dipakai dashboard).
- [ ] Endpoint: work-bases (+options, points), departments, positions, company-profile, salary-grades (path `/api/organization/salary-grades` DAN `/api/v1/settings/salary-grades`), notifications, dashboard, statistik kehadiran/payroll/komposisi.
- [ ] Verifikasi tiap GET terhadap DB asli; bandingkan bentuk dengan Laravel.
- [ ] Commit.

### Task 3: Karyawan
**Files:** `internal/modules/employees/*`
- [ ] List/stats/options/export, detail, CRUD, toggle-status, placement, work-histories, families, documents, contracts (+import/export/print/stats), salary-records (+import/catalog/entitlements), salary-grid, grouping/period, compensation, management/movements/terminations, working-groups, karyawan-titipan.
- [ ] Wajib: guard S15 `work_base_id` untuk endpoint berperiode; `WorkHistoryService` sebagai satu-satunya penulis riwayat kerja.
- [ ] Perbaiki bug lama: `POST` vs `PUT` detail, `bank_cabang` → `employee_profiles`, termination filter/stats, tanggal `end_date` kosong.
- [ ] Commit.

### Task 4: Jadwal
**Files:** `internal/modules/schedule/*`
- [ ] work-patterns (+details/groups), shifts (+families), calendars (+holidays), roster (list/generate/import/override/update-cuti/employees), assignments.
- [ ] Guard work base/Karyawan Periode pada jalur tulis; perbaiki `WorkPattern::where('company_id')` dan duplikasi roster.
- [ ] Commit.

### Task 5: Kehadiran
**Files:** `internal/modules/attendance/*`
- [ ] Import raw logs (xlsx/bin/CSV, 3 format), logs, manual-sync, prepare (list/stats/sync/lengkapi/manual-overtime/lock), hitung lembur tahap 1 & 2, audit (job + hasil + row), recap, consecutive, configs.
- [ ] Port aturan: duration rules, audit matrix, rounding, overnight, locked rows.
- [ ] Perbaiki bug: push-prepare locked, department_id, helper hari libur, LONGSHIFT Minggu.
- [ ] Commit.

### Task 6: Cuti & Kasbon
**Files:** `internal/modules/leave/*`, `internal/modules/kasbon/*`
- [ ] Types/policies/periods/requests (+approve/reject/cancel/import/print/PDF), balances/ledger/accrual/generate/calibrate/normalize/calendar, module-settings.
- [ ] Kasbon satu halaman per periode; 0 = hapus.
- [ ] Perbaiki bug: carry-forward, paidLeaveMap, partial roster, period move.
- [ ] Commit.

### Task 7: Payroll, BPJS, PPh, THR
**Files:** `internal/modules/payroll/*`, `internal/modules/pph/*`
- [ ] periods, gaji-karyawan (index/simpan/finalisasi/lock/unlock/sync-missing), payslips, THR, configs, BPJS keanggotaan/iuran/generate, PPh roster/annual/config.
- [ ] Satu sumber rumus; transaksi finalisasi; perbaiki THR `premi`, payslip hari tetap, extra employees.
- [ ] Commit.

### Task 8: Laporan & ekspor
**Files:** `internal/modules/reports/*`
- [ ] Semua laporan AGENTS + ekspor xlsx (excelize), PDF cuti, print HTML.
- [ ] Seragamkan rumus uang makan/BPJS lewat service tunggal.
- [ ] Commit.

### Task 9: Modul sisa
**Files:** `internal/modules/settings/*`, `misc/*`, `mobile/*`
- [ ] page-settings, extra-employees, salary-grades, payroll-configs, bpjs-configs, report-configs, cek-jadwal, file-manager, audit-logs, push-subscribe, mobile 3 endpoint, instance.
- [ ] Commit.

### Task 10: Contract sweep & freeze
- [ ] `scripts/contract-sweep.mjs` memanggil semua path frontend dengan token; laporkan 2xx/4xx/5xx + selisih bentuk.
- [ ] Perbaiki kegagalan P0 (login, dashboard, karyawan, kehadiran, payroll, laporan).
- [ ] Smoke test alur utama di browser terhadap data asli.
- [ ] Freeze, dokumentasi status, commit.

## Review Focus

- Token lama Sanctum harus tetap valid (hash & expires_at).
- Boolean `is_active` jangan menjadi 0/1 string (tab work base hilang).
- ID numerik jangan menjadi string (seleksi tabel rusak).
- Envelope 4 variasi jangan diseragamkan.
- Endpoint dengan `work_base_id` wajib harus 422, bukan diam-diam mengembalikan semua data.
- Locked rows tidak boleh ditimpa oleh sync/manual edit.
