# Rencana Teknis M12 — Report

**Tanggal:** 8 Desember 2026
**Prasyarat:** M1 Data Master sampai M11 Payroll selesai. Kontrak baca yang tersedia: `payroll/readservice`, `pph/readservice`, `bpjs.ReadService`, `attendance.ReadService`, `leave.ReadService`, `kasbon.Service`, `platform/konstanta`, `domain.PeriodMembers`/`InWorkBasePeriod`, serta helper Employee/Org yang sudah ada. Report menjadi konsumen terakhir dan **tidak boleh menulis tabel modul sumber**.
**Dasar:** `docs/inventaris-m12-report.md`, `docs/rencana_pengerjaan_upgrade_v2.md` §10A, `docs/catatanku.md`, `docs/rencana-modul-m11-payroll.md` §5–§6 dan §16–§17, `docs/inventaris-m11-payroll.md`, `docs/rencana-modul-m10-pph.md` §5–§6, `docs/rencana-modul-m9-non-employee.md`, `docs/rencana-modul-m8-bpjs.md`, `docs/rencana-modul-m7-attendance.md`, `docs/rencana-modul-m6-leave.md`, `docs/rencana-modul-m5-kasbon.md`, `docs/rencana-modul-m3-employee.md`, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`, dan `docs/inventaris-m1-data-master.md`.
**Sifat:** M12 menutup Core dengan menjadikan seluruh laporan, ekspor, print, dashboard, dan statistik **read-only**, memakai kontrak baca antar-modul, menerapkan RBAC V/C/U/D, memindahkan `report_configs` ke pemilik yang benar, memindahkan aksi tulis Payroll keluar dari halaman Report, serta membersihkan route/halaman/permission mati.
**Larangan:** jangan menyentuh engine/tabel/route Supervisor; jangan mengubah definisi karyawan aktif (SCH-01); jangan menambah DSN/pool kedua; jangan menulis tabel Employee/Attendance/Schedule/Leave/Kasbon/BPJS/PPh/Payroll/Org/Non-Employee; jangan mengubah nominal historis; jangan menghapus data produksi tanpa persetujuan; jangan memindahkan rumus ke `shared` jika masih butuh DB.

---

## 0. Ringkasan Keputusan (usulan)

| # | Keputusan | Usulan |
|---|-----------|--------|
| K-1 | Sifat Report | Read-only terhadap seluruh tabel sumber. Satu-satunya tabel yang boleh ditulis Report adalah `report_configs` (konfigurasi milik sendiri). |
| K-2 | Resource RBAC M12 | **4 resource**: `reports` (V), `payroll_reports` (V), `report_export` (V), `report_configs` (V+C+U) |
| K-3 | Permission lama | `view reports` → `reports` V; `export reports`/`print reports` → `report_export` V; `view payroll reports` → `payroll_reports` V; `manage report configs` → `report_configs` V+C+U; `view leave`/`export leave` untuk laporan Cuti → `reports`/`report_export` V |
| K-4 | Guard route | Semua route Report/Dashboard memakai `RequireScope`/`RequireAnyResourceScope` + `RequireManagementReadOnly`; tidak ada lagi `RequirePermission("<string laporan>")` |
| K-5 | `report_configs` | Pindah kepemilikan dari `settingsdata` ke `reports`; route `/api/v1/reports/configs/{report_type}`; tambah rule `dbpolicy` `OwnerReport`; hapus route settings lama |
| K-6 | Kontrak baca | Tambah read service yang kurang di Attendance, Schedule, Leave, Employee, Org, Payroll, Misc; Report/Dashboard tidak boleh query tabel sumber langsung |
| K-7 | Endpoint opsi | Tambah `GET /api/v1/reports/options` (work base, periode payroll, periode cuti, grup) agar halaman Report tidak bergantung izin modul lain |
| K-8 | Aksi tulis di UI Report | Pindahkan aksi tulis **data** Payroll (transfer, `bulk-update-cabang`, `tanggal_penggajian`) ke modul Payroll; editor **section** tetap di halaman sebagai konfigurasi pemilik |
| K-9 | Legacy & dead code | Hapus route/halaman legacy lembur & uang makan, `kirim-audit`, `supervisor_breakdowns`, `Reports/Index` mock, duplikat `Reports/KaryawanTitipan`, dan redirect mati |
| K-10 | Dashboard/Statistik | Tetap di paket `internal/modules/dashboard`, tetapi dimiliki M12; migrasi query ke read service; `Statistik` masuk menu Laporan |
| K-11 | Konfigurasi laporan | Instance-wide (satu cabang satu kebijakan); kolom `scope_type/scope_id/effective_date/end_date/version` tidak dipakai |
| K-12 | Ekspor/print | Ekspor tetap endpoint server (Excel); print legacy dihapus, print kanonik memakai print browser; tombol UI mengikuti `report_export` V |
| K-13 | Grant role | Pertahankan akses lama lewat migrasi scope; tidak ada grant baru di luar pemetaan |
| K-14 | Gate & pembersihan | G-M12 digabung ke **G-CORE**; setiap penghapusan route/halaman/permission dicatat dan diuji regresi |
| K-15 | Section per laporan | Setiap laporan yang punya section grup mendapat editor section di **halaman laporan masing-masing**: HR membuat nama section, menggabungkan grup, dan mengurutkan section. Laporan Payroll memakai `payroll_configs` (Payroll), laporan lain memakai `report_configs` (Report). |

Keputusan yang masih perlu persetujuan ada di §14.

---

## 1. Tujuan M12

1. Menjadikan Report, Dashboard, dan Statistik **read-only terhadap data seluruh modul sumber**; write hanya ke konfigurasi milik pemilik (section laporan).
2. Menerapkan **RBAC V/C/U/D** dan **management view-only** pada seluruh route M12.
3. Menjadikan **`report_configs` milik Report** dan memindahkan handler konfigurasi dari `settingsdata`.
4. Memakai **kontrak baca antar-modul** untuk semua angka; menghapus query langsung ke tabel Attendance, Schedule, Leave, Employee, Org, Payroll, PPh, BPJS, dan Non-Employee.
5. Memastikan **setiap angka dapat dilacak** ke modul sumber (rekonsiliasi dan tes integrasi).
6. Menegakkan **work_base + periode** pada semua laporan; endpoint opsi menghapus ketergantungan izin modul lain.
7. Memisahkan **aksi tulis Payroll** dari halaman Report agar UI konsisten dengan gate read-only.
8. Membersihkan **route, halaman, komponen, permission, helper, dan config mati** tanpa meninggalkan duplikat.
9. Menyediakan **dashboard/statistik** yang memakai kontrak baca yang sama, bukan query agregasi langsung.
10. Menutup Core dengan tes route, RBAC, integritas, rekonsiliasi, smoke, sweep, dan dokumentasi; menyiapkan laporan Core sebagai sumber engine Supervisor.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Cakupan |
|------|---------|
| Laporan operasional | Lembur & Uang Makan, Rekap Uang Makan, Kehadiran, Rekap Kerja |
| Laporan payroll | Laporan Payroll (Payroll, Resume, Kirim ALL), Rekap Gaji, Rekap PPh & Kompensasi |
| Laporan BPJS | Laporan BPJS + ekspor |
| Laporan cuti | Rekap, Saldo, Tren + ekspor |
| Ekspor & print | Ekspor Excel semua laporan kanonik; print browser; hapus print legacy |
| Dashboard | Kartu ringkasan, cuti pending, kontrak berakhir, audit terbaru, ulang tahun, grafik payroll |
| Statistik | Kehadiran harian/bulanan/semester, payroll bulanan/semester, komposisi |
| Konfigurasi laporan | `report_configs` (lembur/uang makan, rekap kerja), modal pengaturan |
| RBAC/ownership | Katalog resource, mapping permission, `dbpolicy`, route guard, UI guard |
| Kontrak baca | Read service Attendance, Schedule, Leave, Employee, Org, Payroll, Misc |
| Frontend | Route/menu/tombol, pemindahan aksi Payroll, hapus halaman mati |
| Dokumentasi | Inventaris, rencana, hasil implementasi, skrip integritas, catatan operasional |

### 2.2 Out of scope

| Area | Alasan |
|------|--------|
| Backend/halaman Supervisor (`/api/v1/supervisor/**`, `Pages/Supervisor/Reports`) | Fase Supervisor setelah G-CORE |
| `supervisor_breakdowns`, `supervisor_*` | Tabel engine Supervisor; Report Core tidak boleh membacanya |
| Perubahan definisi karyawan aktif | SCH-01 |
| Self-service laporan untuk karyawan | Modul back-office |
| Perhitungan ulang nominal payroll/BPJS/PPh | Milik M11/M10/M8; Report hanya membaca snapshot |
| Penyimpanan laporan (report run/snapshot) | Belum ada kebutuhan; `report_configs` hanya konfigurasi |
| Desain ulang tampilan laporan | Fokus kontrak, RBAC, read-only, dan cleanup; perbaikan visual terbatas pada konsistensi tombol/menu |
| Perubahan skema sumber | Tidak ada DDL ke tabel modul lain; hanya rule `dbpolicy` dan resource katalog |

---

## 3. Inventaris dan Koreksi

Angka baseline lengkap ada di `docs/inventaris-m12-report.md`. Ringkasan koreksi:

| Temuan baseline | Koreksi M12 |
|-----------------|-------------|
| 60 route Report + 4 Dashboard/Statistik, guard `RequirePermission` lama | Semua route memakai resource V/C/U/D + `RequireManagementReadOnly` |
| 0 resource Report di katalog; 0 baris `permission_scopes` Report | 4 resource baru + migrasi scope dari grant lama |
| `report_configs` ditulis `settingsdata` | Pindah ke `reports`, route baru, rule `dbpolicy` |
| Halaman Report menulis data Payroll (`transfer-info`, `bulk-update-cabang`, `tanggal_penggajian`) | Pindahkan aksi data ke Payroll; editor section tetap di halaman sebagai config pemilik |
| Label grup laporan hardcode `MANAJEMEN GAJI` | Pakai `PayrollGroupLabel`/`base_group_karyawan` lewat read service |
| 7 laporan selain Laporan Payroll tidak punya editor section | Section config per `report_type` + editor di tiap halaman (K-15) |
| 27 tabel sumber dibaca langsung | Migrasi ke read service; query langsung dihapus |
| Dropdown periode/work base/leave period memakai endpoint modul lain | Endpoint `reports/options` |
| 9 route legacy lembur + 15 route legacy uang makan + 8 print | Hapus; kanonik `lembur-uang-makan` dan `rekap-uang-makan` |
| `kirim-audit` membaca `supervisor_breakdowns` (0 baris) | Hapus route/handler/ekspor; laporan Supervisor ditunda |
| `Reports/Index.vue` mock, `Reports/KaryawanTitipan` orphan, 2 redirect mati | Hapus |
| `rekap-kerja/export-combined` duplikat | Hapus atau beri perilaku yang berbeda |
| Dashboard/Statistik query langsung 13+ tabel | Migrasi ke read service |
| Tidak ada route/RBAC/integrasi test | Tambah route matrix, RBAC matrix, rekonsiliasi, smoke |
| `attendance_overtime_setting` default di `report_configs` | Hapus (M7 memakai `page_settings`) |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Read-only

1. Paket `reports` dan `dashboard` **tidak boleh** menjalankan `INSERT`, `UPDATE`, `DELETE`, atau `Exec` terhadap tabel modul lain.
2. Write **konfigurasi** diizinkan hanya ke tabel konfigurasi pemilik: `report_configs` (Report) dan section `payroll_configs` (Payroll, lewat endpoint Payroll). Tidak ada write ke tabel data sumber.
3. Aksi yang mengubah data (transfer, komponen gaji, tanggal penggajian) **tidak boleh** berada di halaman Report; pindahkan ke modul Payroll atau hapus dari UI Report. Pengaturan section adalah konfigurasi tampilan/peserta, bukan data transaksi.
4. Ekspor dan print hanya membaca; tidak boleh memicu generate/sync/calculate.
5. Tes regresi wajib memindai paket `reports`/`dashboard` dari pola write dan memastikan hanya repository config yang menulis `report_configs`; section payroll ditulis lewat endpoint Payroll.

### 4.2 Traceability

Setiap angka laporan harus berasal dari kontrak baca modul sumber:

| Laporan | Sumber angka | Kontrak |
|---------|--------------|---------|
| Kehadiran | `att_prepares` | `attendance.ReadService.PreparesRange` |
| Lembur & Uang Makan | `employee_overtime` + `att_prepares` + `employee_salaries` | `attendance.ReadService`, `employees.ReadService`, `payroll.ReadService` |
| Rekap Kerja | kehadiran + lembur + uang makan | kontrak yang sama |
| Rekap Gaji | `pay_records` + `employee_salaries` + `employee_overtime` + BPJS | `payroll.ReadService`, `employees.ReadService`, `attendance.ReadService`, `bpjs.ReadService` |
| Laporan Payroll | `pay_records` + config + grup | `payroll.ReadService` |
| Rekap PPh & Kompensasi | `employee_pph` + `employee_compensations` | `pph/readservice`, `employees.ReadService` |
| BPJS | `employee_bpjs`/iuran | `bpjs.ReadService` |
| Cuti | `leave_requests`, `leave_request_days`, saldo | `leave.ReadService` |
| Dashboard/Statistik | gabungan kontrak di atas | semua read service |

**Aturan:** jika sebuah angka tidak dapat dilacak ke kontrak, laporan tersebut belum selesai. Jangan menyalin rumus modul sumber ke Report; panggil kontrak atau minta modul sumber mengekspos agregat.

### 4.3 Work base dan periode

1. Laporan yang berbasis payroll wajib menerima `work_base_id` dan `period_id`; tanpa keduanya `422` (sudah berlaku di `parseFilters`).
2. Work base harus aktif dan milik cabang; gunakan resolver/`payroll.ReadService.WorkBase`.
3. Anggota laporan = `employee_period_members` ∩ work base; gunakan `domain.PeriodMembers`.
4. Laporan Cuti memakai `leave_period_id` dan `work_base_id` opsional (lintas buku), dengan work base tetap divalidasi bila dipilih.
5. Laporan legacy yang tidak memakai work base dihapus, bukan dipertahankan dengan query lintas buku.
6. `only_with_data` dan filter grup dipertahankan; filter grup tidak boleh mengubah total karyawan tanpa mencatatnya di respons.

### 4.4 Konfigurasi laporan

1. `report_configs` adalah konfigurasi instance-wide (satu cabang satu kebijakan).
2. `report_type` yang didukung: `lembur_uang_makan`, `rekap-kerja`. Tipe lain ditolak `422` (kecuali dibutuhkan halaman lain).
3. `employee_groups` berisi daftar kode grup; `config` divalidasi sebagai objek JSON.
4. Upsert memakai `updated_by` dari user aktif dan `updated_at` server.
5. Kolom `scope_type`, `scope_id`, `effective_date`, `end_date`, `version` tidak dipakai; dokumentasikan sebagai legacy.
6. `attendance_overtime_setting` dihapus dari default; kebijakan lembur tetap di `page_settings` M7.

### 4.5 Ekspor dan print

1. Ekspor Excel tetap endpoint server (`*_export`) dengan guard `report_export` V.
2. Print legacy server-side (`print reports`) dihapus; halaman kanonik memakai print browser dan CSS print.
3. Nama file, periode, dan work base harus tercantum di respons/ekspor.
4. Ekspor tidak boleh memuat data di luar work base/periode yang diminta.
5. Ekspor BPJS tetap memakai resource `bpjs_export` V (milik M8) untuk menjaga akses.

### 4.6 Dashboard dan statistik

1. Dashboard Core hanya menampilkan data Core; tidak membaca tabel Supervisor.
2. Kartu "total payroll" mengikuti aturan M11: periode berjalan = estimasi on-the-fly, periode selesai = `pay_records`.
3. Statistik kehadiran/payroll memakai kontrak baca; tidak ada query langsung.
4. Switch dashboard tidak diubah (privilege superadmin/management, view-only).
5. Management hanya GET; seluruh route M12 diberi `RequireManagementReadOnly`.

### 4.7 Section per laporan

1. **Semua laporan yang menampilkan tabel per grup** wajib punya pengaturan section di halaman laporan masing-masing: Laporan Payroll, Lembur & Uang Makan, Rekap Uang Makan, Kehadiran, Rekap Kerja, Rekap Gaji, BPJS, dan Rekap PPh & Kompensasi.
2. HR dapat:
   - membuat section dengan nama bebas;
   - menggabungkan beberapa grup ke satu section;
   - memindahkan grup antar-section;
   - menghapus section (grup di dalamnya menjadi “belum ditempatkan”);
   - mengurutkan section sesuai urutan array.
3. **Satu grup hanya boleh berada di satu section.** Server menolak duplikasi dengan `422`; UI mencegah sebelum simpan.
4. Section boleh dibuat **tanpa grup** (buat nama dulu, link grup kemudian), tetapi total config wajib punya minimal satu section. Untuk `payroll_configs`, minimal satu grup harus ditempatkan agar payroll tidak kosong.
5. Grup yang belum ditempatkan tetap tampil di laporan sebagai section **“BELUM DITEMPATKAN”** agar tidak ada karyawan yang hilang tanpa penjelasan. Untuk Laporan Payroll, grup yang belum ditempatkan tetap **tidak ikut payroll** (aturan M11).
6. Label section memakai nama yang diisi HR; kode section (`A`, `B`, `C`, …) dibuat otomatis dan stabil untuk ekspor.
7. Urutan section mengikuti urutan array config, bukan urutan abjad kode.
8. Jika config section belum ada, laporan memakai fallback **satu section per grup** dengan label `A. NAMA GRUP` (perilaku sekarang) agar tidak ada regresi.
9. Laporan Payroll memakai `payroll_configs.gaji_karyawan` karena section juga menentukan keikutsertaan payroll dan berkas transfer. Laporan lain memakai `report_configs` per `report_type`.
10. Section config dibaca oleh laporan dan ekspor; perubahan section langsung memengaruhi tampilan dan file ekspor berikutnya, bukan snapshot historis.
11. **Bug label grup wajib diperbaiki lebih dulu:** `reports/shared.go` tidak boleh lagi memakai `group_label = 'MANAJEMEN GAJI'`; gunakan resolver payroll aktif (`base_group_karyawan`/`PayrollGroupLabel`) atau `employees.ReadService`.


---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Status M12 |
|-------|---------|------------|
| `report_configs` | **Report (M12)** | pindahkan handler dari `settingsdata`; tambah `dbpolicy` |
| `att_prepares`, `employee_overtime` | Attendance (M7) | baca lewat `attendance.ReadService` |
| `sch_holidays`, `sch_employee_shift_rosters` | Schedule (M4) | baca lewat `schedule.ReadService` (baru, hanya yang dipakai) |
| `leave_requests`, `leave_request_days`, `leave_types`, `leave_periods`, `leave_policies`, `employee_leaves` | Leave (M6) | baca lewat `leave.ReadService` |
| `employees`, `employee_profiles`, `employee_work_histories`, `employee_contracts`, `employee_salaries`, `employee_group_masters`, `employee_group_members`, `employee_period_members`, `employee_compensations` | Employee (M3) | baca lewat `employees.ReadService` (baru) + `domain` |
| `pay_periods`, `pay_records` | Payroll (M11) | baca lewat `payroll/readservice` |
| `departments`, `positions`, `work_bases` | Org (M2) | baca lewat `org.ReadService` (baru) |
| `konstanta` | Data Master (M1) | `platform/konstanta` |
| `users`, `audit_logs` | Platform/Misc | baca lewat helper Misc/Platform |
| `supervisor_breakdowns` | Supervisor | **dihapus dari Report**; tidak dibaca Core |

### 5.2 Struktur modul

```
internal/modules/reports/
├── module.go              # route /api/v1/reports
├── configs.go             # report_configs (pindahan dari settingsdata)
├── options.go             # endpoint opsi work base/periode/grup
├── shared.go              # filter, periode, helper yang memakai readservice
├── service.go             # agregasi lembur/uang makan
├── handlers_*.go          # per laporan
├── exports.go             # Excel
└── prints.go              # print browser (bukan server-side legacy)
```

- Paket `reports` tetap tidak mengimpor paket modul sumber selain subpackage `readservice` yang disediakan.
- `dashboard` tetap paket terpisah; impor read service yang sama.
- Read service baru ditempatkan di modul pemilik, bukan di `reports`.

### 5.3 Service kontrak baca

#### Attendance (M7) — `internal/modules/attendance/read_service.go`

| Method baru | Keterangan |
|-------------|------------|
| `PreparesRange(employeeIDs []int64, start, end string) ([]PrepareRow, error)` | bulk `att_prepares` untuk laporan/statistik |
| `OvertimeRange(periodID int64, employeeIDs []int64, start, end string) ([]OvertimeRow, error)` | bulk `employee_overtime`; status dari `komponen` |
| `SummaryRange(start, end string) (AttendanceSummary, error)` | agregat statistik kehadiran |

`PrepareRow` minimal: employee_id, date, status, lm, overtime, late_minutes. `OvertimeRow` minimal: employee_id, date, lembur, um_code, nominal, insentif, status.

#### Schedule (M4) — `internal/modules/schedule/read_service.go` (baru)

| Method | Keterangan |
|--------|------------|
| `HolidaysBetween(start, end string) ([]Holiday, error)` | `sch_holidays` untuk kehadiran/cuti |
| `RosterForEmployees(employeeIDs []int64, start, end string)` | hanya bila masih dipakai; legacy dihapus sehingga kemungkinan tidak diperlukan |

#### Leave (M6) — `internal/modules/leave/read_service.go`

| Method baru | Keterangan |
|-------------|------------|
| `RequestsForPeriod(leavePeriodID int64, employeeIDs []int64, filter RequestFilter) ([]Request, error)` | daftar pengajuan + jenis + status + hari |
| `RequestDays(requestIDs []int64) ([]RequestDay, error)` | rincian hari bila dibutuhkan tren |
| `BalancesForPeriod` | sudah ada; dipakai laporan saldo |
| `Types`, `PeriodByID`, `ActivePeriod` | sudah ada |

#### Employee (M3) — `internal/modules/employees/read_service.go` (baru)

| Method | Keterangan |
|--------|------------|
| `Details(employeeIDs []int64, whStart, whEnd string) ([]EmployeeDetail, error)` | identitas, rekening, KPJ, PTKP, penempatan, departemen, jabatan, tanggal masuk |
| `EffectiveSalaries(employeeIDs []int64, onDate string) (map[int64]Salary, error)` | gaji efektif per tanggal |
| `GroupMasters(label string) ([]GroupMaster, error)` | katalog grup payroll |
| `GroupCodes(employeeIDs []int64) (map[int64][]string, error)` | grup per karyawan (bila `payroll.ReadService` belum cukup) |
| `Compensations(employeeIDs []int64, start, end string) ([]Compensation, error)` | laporan PPh & kompensasi |
| `ContractsExpiring(start, end string) ([]Contract, error)` | dashboard |
| `Birthdays(month int) ([]Birthday, error)` | dashboard |
| `ExtraEmployees() ([]ExtraEmployee, error)` | laporan payroll (display-only) |

Catatan: method yang sudah tersedia di `domain` (`PeriodMembers`, `InWorkBasePeriod`, `ActivePlacements`, `Profiles`) tetap dipakai; read service Employee menjadi pintu untuk data yang lebih kaya.

#### Org (M2) — `internal/modules/org/read_service.go` (baru)

| Method | Keterangan |
|--------|------------|
| `ActiveWorkBases() ([]WorkBase, error)` | endpoint opsi Report |
| `WorkBaseByID(id int64) (*WorkBase, error)` | validasi |

#### Payroll (M11) — `internal/modules/payroll/readservice/read_service.go`

| Method baru | Keterangan |
|-------------|------------|
| `SummaryByPeriods(periodIDs []int64) (map[int64]Summary, error)` | grafik dashboard/statistik tanpa loop N+1 |
| `Records`/`Summary`/`Period`/`WorkBase`/`Config`/`GroupCodes`/`SalaryValuesBatch` | sudah ada |

#### Misc/Platform — audit log

| Method | Keterangan |
|--------|------------|
| `misc.ReadAuditLogs(limit int)` atau helper serupa | dashboard "audit terbaru" tanpa query langsung |

#### Report (M12) — internal

| Komponen | Keterangan |
|----------|------------|
| `reportconfig.Store` | baca/tulis `report_configs`, validasi tipe, upsert `updated_by` |
| `reports/options` | agregasi work base, periode payroll, periode cuti, grup, extra employee |

### 5.4 Migrasi pembaca

| Berkas | Query langsung sekarang | Diganti dengan |
|--------|-------------------------|----------------|
| `reports/shared.go` | `work_bases`, `employees`, `employee_profiles`, `employee_work_histories`, `departments`, `positions`, `employee_group_masters`, `employee_salaries`, `employee_contracts` | `payroll.ReadService`, `org.ReadService`, `employees.ReadService` |
| `reports/shared.go` | `report_configs` | `reportconfig.Store` |
| `reports/service.go` | `employee_overtime`, `employee_salaries`, `leave_requests`, `leave_types` | `attendance.ReadService`, `employees.ReadService`, `leave.ReadService` |
| `reports/handlers_kehadiran.go` | `att_prepares`, `sch_holidays` | `attendance.ReadService`, `schedule.ReadService` |
| `reports/handlers_leave.go` | `leave_periods`, `leave_requests`, `leave_types`, `employee_work_histories`, `departments`, `work_bases`, `leave_request_days`, `employee_leaves`, `leave_policies` | `leave.ReadService`, `employees.ReadService` |
| `reports/handlers_rekap_gaji.go` | `employee_overtime`, `employee_group_masters` | `attendance.ReadService`, `employees.ReadService` |
| `reports/handlers_pph.go` | `employee_compensations` | `employees.ReadService` |
| `reports/handlers_payroll.go` | `supervisor_breakdowns`, `employees` | route dihapus; `employees.ReadService` |
| `reports/handlers_bpjs.go` | sudah `bpjs.ReadService` | pertahankan |
| `reports/handlers_uang_makan.go`, `legacy.go`, `prints.go` | query langsung legacy | **hapus** |
| `dashboard/module.go` | `employees`, `leave_*`, `employee_contracts`, `audit_logs`, `konstanta`, `employee_profiles`, `employee_work_histories`, `departments`, `pay_*`, `employee_salaries`, `att_prepares`, `sch_holidays` | read service terkait + `misc.ReadAuditLogs` |
| `dashboard/statistik.go` | `att_prepares`, `pay_*`, `employee_group_*` | `attendance.ReadService`, `payroll.ReadService`, `employees.ReadService` |

### 5.5 Endpoint opsi Report

```
GET /api/v1/reports/options?scope=payroll|leave|attendance
Guard: RequireAnyResourceScope(reports V, payroll_reports V)
```

Respons:

```json
{
  "work_bases": [{ "id": 1, "code": "MJL", "name": "..." }],
  "payroll_periods": [{ "id": 11, "name": "...", "start_date": "...", "end_date": "...", "is_split": 0 }],
  "leave_periods": [{ "id": 3, "name": "...", "start_date": "...", "end_date": "...", "status": "active" }],
  "groups": [{ "code": "ALL IN", "name": "...", "label": "...", "order": 1 }],
  "extra_employees": []
}
```

- `scope` menyaring bagian yang dikembalikan; default semua.
- Endpoint ini menggantikan panggilan `/api/v1/payroll/periods`, `/api/v1/leave/periods`, `/api/organization/work-bases`, `/api/v1/settings/employee-data/groups`, dan `/api/v1/employees/karyawan-extra` dari halaman Report.
- Data difilter berdasarkan akses work base user (resolver) dan hanya work base aktif.

### 5.6 Aturan impor

- `reports` boleh mengimpor: `payroll/readservice`, `pph/readservice`, `bpjs`, `attendance`, `schedule`, `leave`, `employees`, `org`, `platform/konstanta`, `internal/domain`.
- `reports` **tidak boleh** mengimpor `internal/modules/*` penuh selain untuk tipe read service; jangan mengimpor handler/module.
- Modul sumber **tidak boleh** mengimpor `reports` atau `dashboard`.
- `dashboard` mengikuti aturan yang sama.

### 5.7 Konfigurasi section per laporan

#### Model config

`report_configs.config` untuk laporan non-payroll memakai bentuk:

```json
{
  "sections": [
    { "key": "A", "label": "A. KARYAWAN ALL IN", "groups": ["ALL IN", "AUTO SPV"] },
    { "key": "B", "label": "B. KARYAWAN BULANAN", "groups": ["JAKARTA", "PRODUKSI"] },
    { "key": "C", "label": "C. KARYAWAN KONTRAK", "groups": [] }
  ]
}
```

- `key` dibuat server/UI otomatis (`A`, `B`, `C`, …) dan stabil.
- `label` nama section yang diisi HR; bila kosong, jatuh ke key.
- `groups` daftar kode grup; satu grup hanya boleh muncul di satu section.
- Urutan array = urutan tampil.
- Section dengan `groups: []` tetap disimpan (nama section siap diisi nanti).

`payroll_configs.gaji_karyawan.config` tetap memakai bentuk lama agar kompatibel:

```json
{
  "sections": { "A": ["ALL IN", "AUTO SPV"], "B": ["JAKARTA"] },
  "section_labels": { "A": "A. KARYAWAN ALL IN", "B": "B. KARYAWAN BULANAN" }
}
```

- `sections` sebagai peta menjaga pembaca lama (`sections.A`, `sections.B`) tetap bekerja.
- `section_labels` menyimpan nama section.
- Urutan section mengikuti kunci terurut (`sort.Strings`) atau urutan array bila config baru. Untuk urutan bebas, tambahkan `section_order: ["B","A","C"]`; bila tidak ada, urutan kunci.

#### `report_type` dan sumber config

| Laporan | `report_type` | Tabel config | Permission edit |
|---------|---------------|--------------|-----------------|
| Laporan Payroll | `gaji_karyawan` (payroll) | `payroll_configs` | `payroll_configs` U |
| Lembur & Uang Makan | `lembur_uang_makan` | `report_configs` | `report_configs` U |
| Rekap Uang Makan | `lembur_uang_makan` (dipakai bersama) | `report_configs` | `report_configs` U |
| Kehadiran | `kehadiran` | `report_configs` | `report_configs` U |
| Rekap Kerja | `rekap-kerja` | `report_configs` | `report_configs` U |
| Rekap Gaji | `rekap-gaji` | `report_configs` | `report_configs` U |
| BPJS | `bpjs` | `report_configs` | `report_configs` U |
| Rekap PPh & Kompensasi | `rekap-pph-kompensasi` | `report_configs` | `report_configs` U |
| Cuti | — | — | bukan section grup |

#### Endpoint

| Method | Path | Guard | Keterangan |
|--------|------|-------|------------|
| GET | `/api/v1/reports/configs/{report_type}` | `reports` V | muat config section + pilihan grup |
| PUT | `/api/v1/reports/configs/{report_type}` | `report_configs` U + `RequireManagementReadOnly` | simpan section config report-owned |
| GET | `/api/v1/payroll/configs/gaji_karyawan` | `payroll_configs` V | muat section payroll (sudah ada) |
| PUT | `/api/v1/payroll/configs/gaji_karyawan` | `payroll_configs` U | simpan section payroll (sudah ada; validasi diperbaiki) |

Respons GET memuat:

```json
{
  "report_type": "kehadiran",
  "sections": [ { "key": "A", "label": "...", "groups": ["ALL IN"] } ],
  "group_options": [ { "code": "ALL IN", "name": "GROUP ALL IN" } ],
  "updated_by": "...",
  "updated_at": "..."
}
```

#### Validasi

1. `sections` harus array; setiap item punya `key`, `label`, `groups`.
2. `key` unik dan tidak kosong.
3. `label` maksimal 60 karakter.
4. `groups` harus array string; kode grup harus ada di master label payroll aktif. Kode legacy yang sudah tersimpan boleh dipertahankan, tetapi UI menandainya “tidak ada di master”.
5. Satu kode grup maksimal di satu section; duplikasi ditolak `422` dengan nama grup.
6. Section kosong diizinkan; total `sections` minimal 1.
7. Untuk `payroll_configs`: minimal satu section punya minimal satu grup; jika tidak, tolak `422` dengan pesan “minimal satu grup harus ditempatkan agar payroll tidak kosong”.
8. Config disimpan apa adanya setelah normalisasi (key/label trim, groups unik).

#### Perbaikan bug label grup

- `reports/shared.go` `groupMasters()` dan `loadEmployeeDetails()` **wajib** memakai label payroll aktif:
  - `payroll.ReadService.PayrollGroupLabel()` → `base_group_karyawan` (fallback aman), lalu query `employee_group_masters` dengan label tersebut; atau
  - `employees.ReadService.GroupMasters()`/`GroupCodes()`.
- Jangan hardcode `MANAJEMEN GAJI` di mana pun.
- Tambah tes regresi: dengan data `base_group_karyawan`, `groupMasters()` mengembalikan 7 grup dan `GroupCode` karyawan terisi.
- Filter `group_codes` harus kembali bekerja setelah label diperbaiki.

#### Fallback dan tampilan

- Jika config belum ada/`sections` kosong: satu section per grup, label `A. NAMA GRUP`, urutan `employee_group_masters.id`.
- Grup tanpa penempatan: section **“BELUM DITEMPATKAN”** di akhir (kecuali Laporan Payroll yang tetap mengecualikan dari payroll dan menampilkan `excluded`).
- Karyawan tanpa grup: section **“TANPA GROUP KARYAWAN”** di akhir.
- Ekspor memakai label/urutan section yang sama.
- Section kosong tidak ditampilkan di tabel (tidak ada baris), tetapi tetap tersimpan untuk diisi nanti.

---

## 6. RBAC M12

### 6.1 Katalog resource

Tambahan di `internal/auth/catalog.go`:

| Key | Label | Module | V | C | U | D |
|-----|-------|--------|:-:|:-:|:-:|:-:|
| `reports` | Laporan Operasional | report | ✓ | — | — | — |
| `payroll_reports` | Laporan Payroll | report | ✓ | — | — | — |
| `report_export` | Ekspor & Cetak Laporan | report | ✓ | — | — | — |
| `report_configs` | Pengaturan Laporan | report | ✓ | ✓ | ✓ | — |

Catatan:
- `reports` dan `payroll_reports` sengaja dipisah agar akses laporan operasional dan laporan payroll dapat diberikan terpisah (sudah menjadi pemisahan lama).
- `report_export` V-only mengikuti pola `bpjs_export`, `payroll_export`, `pph_export`, `attendance_export`.
- `report_configs` tidak punya Delete karena konfigurasi di-upsert, bukan dihapus per baris. Jika dibutuhkan reset, gunakan update.

### 6.2 Pemetaan permission lama

Tambahan di `internal/auth/scope.go` (`explicitScopes`/`multiScopes`):

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view reports` | `reports` V |
| `export reports` | `report_export` V |
| `print reports` | `report_export` V |
| `view payroll reports` | `payroll_reports` V |
| `manage report configs` | `report_configs` V+C+U |
| `view leave` (hanya untuk grant laporan Cuti) | migrasi ke `reports` V; pemetaan global `view leave` → `leave` V **tidak diubah** |
| `export leave` (hanya untuk grant laporan Cuti) | migrasi ke `report_export` V; pemetaan global tidak diubah |
| `bpjs_export` | tetap `bpjs_export` V |

**Catatan penting:** `view leave` dan `export leave` tetap dipakai modul Leave; jangan mengubah pemetaan globalnya menjadi `reports`, karena itu akan memberi akses laporan kepada semua pemegang izin Leave. Sebagai gantinya, **D-3** memigrasikan grant role yang sudah ada ke `reports`/`report_export` melalui skrip §6.4, lalu route Cuti di Report memakai guard Report. Role set `view leave` dan `view reports` saat ini identik, sehingga tidak ada perubahan akses yang terlihat.

### 6.3 Guard per route

| Kelompok route | Guard |
|----------------|-------|
| Laporan operasional GET | `RequireView("reports")` |
| Laporan payroll GET (rekap gaji, PPh, laporan payroll, BPJS) | `RequireView("payroll_reports")` |
| Ekspor laporan operasional | `RequireView("report_export")` |
| Ekspor rekap gaji/PPh/laporan payroll | `RequireView("report_export")` |
| Ekspor BPJS | `RequireView("bpjs_export")` |
| Laporan Cuti GET | `RequireView("reports")` (D-3) |
| Ekspor Cuti | `RequireView("report_export")` (D-3) |
| Konfigurasi laporan GET | `RequireView("reports")` |
| Konfigurasi laporan PUT | `RequireUpdate("report_configs")` + `RequireManagementReadOnly` |
| Section laporan non-payroll GET | `RequireView("reports")` |
| Section laporan non-payroll PUT | `RequireUpdate("report_configs")` + `RequireManagementReadOnly` |
| Section Laporan Payroll GET/PUT | `payroll_configs` V/U (endpoint Payroll, bukan Report) |
| `reports/options` | `RequireAnyResourceScope(reports V, payroll_reports V)` |
| Dashboard index | `RequireView("admin.dashboard")` + `RequireManagementReadOnly` |
| Statistik kehadiran | `RequireView("reports")` |
| Statistik payroll/komposisi | `RequireView("payroll_reports")` |

Semua grup route Report/Dashboard juga memakai `RequireManagementReadOnly` di level group.

### 6.4 Migrasi scope

Skrip `scripts/2026-12-09-m12-rbac-report.sql` (idempoten, hanya `INSERT ... ON DUPLICATE KEY UPDATE`):

1. `reports` V untuk role yang punya `view reports` atau `view leave` (D-3).
2. `payroll_reports` V untuk role yang punya `view payroll reports`.
3. `report_export` V untuk role yang punya `export reports`, `print reports`, atau `export leave` (D-3).
4. `report_configs` V+C+U untuk role yang punya `manage report configs`.
5. Jangan menyentuh grant user langsung (`model_has_permissions`) selain memetakan yang sudah ada.
6. Laporkan role/resource yang belum terpetakan; jangan memberi grant default baru.

Setelah migrasi, `auth.CatalogAllScopes` dan `SanitizeScope` harus menerima keempat resource; tambahkan tes katalog.

### 6.5 Perilaku UI

- Menu Laporan dan Statistik hanya tampil bila resource V sesuai.
- Tombol Ekspor/Print **disabled** bila `report_export` V tidak ada; label tetap tampil agar user tahu fitur ada.
- Tombol "Pengaturan Laporan" disabled bila `report_configs` U tidak ada.
- Setiap halaman laporan yang punya section grup menampilkan tombol **Pengaturan Section**:
  - Laporan Payroll: tampil bila `payroll_configs` U;
  - laporan lain: tampil bila `report_configs` U.
- Management: semua tombol mutasi (config/section) disabled oleh `RequireManagementReadOnly` di backend dan `canUpdate` di UI.
- User tanpa V: route tidak dirender dan backend `403`.
- V-only: GET `200`; semua write `403` (hanya config yang punya write).

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

- Ubah permission map `web/src/router/index.js:363-374` dari `{ permission: 'view reports' }` menjadi `{ resource: 'reports', scope: 'view' }`, dan `view payroll reports` menjadi `{ resource: 'payroll_reports', scope: 'view' }`.
- Cuti mengikuti D-3: `{ resource: 'reports', scope: 'view' }`.
- Statistik: `{ resource: 'reports', scope: 'view' }`.
- Hapus route `reports` (mock), `reports/uang-makan`, `reports/lembur`, `reports/pph`, `reports/karyawan-titipan`.

### 7.2 Menu

- Pertahankan 9 item Laporan.
- Tambah **Statistik** ke grup Laporan (K-10) atau tautan Dashboard dipertahankan; pilih satu agar tidak duplikat.
- Pastikan setiap item memakai resource/scope baru.
- Menu "Laporan" tidak lagi menampilkan halaman legacy.

### 7.3 Perbaikan halaman

| Halaman | Perbaikan |
|---------|-----------|
| Semua halaman Report | Ganti dropdown periode/work base/leave period/group ke `/api/v1/reports/options` |
| Semua halaman Report yang punya section grup | Tambah tombol **Pengaturan Section** di header halaman; buka editor section (nama, grup, urutan); simpan ke report config sendiri |
| `TabPayroll.vue` | Pertahankan editor **section** (K-15) tetapi hanya bagian section; editor komponen/THR tetap di halaman Payroll. Hapus panggilan `karyawan-extra` (data dari options) |
| `TabKirimAll.vue` | Hapus edit transfer/bulk cabang/tanggal penggajian; pindahkan ke halaman Payroll; sisakan baca + ekspor |
| `LemburUangMakan/Index.vue` | Modal pengaturan memakai `/api/v1/reports/configs/{type}`; tambah editor section + group_rules; tombol mengikuti `report_configs` U |
| `Kehadiran/Index.vue` | Tambah editor section (`report_type=kehadiran`); periode dari options |
| `RekapKerja/Index.vue` | Tambah editor section (`report_type=rekap-kerja`); periode dari options |
| `RekapGaji/Index.vue` | Tambah editor section (`report_type=rekap-gaji`); periode dari options |
| `Bpjs/Index.vue` | Tambah editor section (`report_type=bpjs`); periode dari options |
| `RekapPphKompensasi/Index.vue` | Tambah editor section (`report_type=rekap-pph-kompensasi`); periode dari options |
| `RekapUangMakan/Index.vue` | Memakai section `lembur_uang_makan`; tautan ke editor yang sama |
| `Cuti/Index.vue` | Periode cuti dari options; permission resource `reports`; tidak ada section grup |
| `Statistik/Index.vue` | Tetap; tambahkan guard `reports`/`payroll_reports` |
| `Reports/Index.vue` | Hapus |
| `Reports/KaryawanTitipan/Index.vue` | Hapus (duplikat) |

### 7.4 Pola tombol

```
Ekspor/Print      : canView('report_export') ? aktif : disabled
Pengaturan Laporan: canUpdate('report_configs') ? aktif : disabled
Section Payroll   : canUpdate('payroll_configs') ? aktif : disabled
Menu/route        : canView('reports'|'payroll_reports') ? tampil : sembunyi
```

- Jangan memakai `can('export reports')` di kode baru; gunakan scope.
- Jika `report_export` belum ada di `/api/user`, pastikan `auth store` mengisi `scopes` dari `permission_scopes` dan fallback legacy tetap bekerja selama migrasi.

### 7.5 Pemisahan aksi tulis

| Aksi sekarang di Report | Tujuan |
|-------------------------|--------|
| Section Laporan Payroll (`TabPayroll`) | **Tetap di halaman** sebagai pengaturan section; simpan ke `payroll_configs` lewat endpoint Payroll (`payroll_configs` U) |
| Editor komponen/THR payroll | halaman `/admin/payroll/configs` |
| Edit `transfer-info` (`TabKirimAll`) | halaman Payroll Gaji Karyawan / tab transfer |
| `bulk-update-cabang` | halaman Payroll Gaji Karyawan |
| Update `tanggal_penggajian` | halaman Payroll Periode |
| Section laporan non-payroll | **Tetap di halaman masing-masing**; simpan ke `report_configs` (`report_configs` U) |
| Aksi Karyawan Titipan | sudah di modul Employee; hapus duplikat |

Report tetap **read-only untuk data**; satu-satunya write dari halaman Report adalah konfigurasi section ke tabel config pemilik (Report atau Payroll).

### 7.6 Halaman Supervisor

- `Pages/Supervisor/Reports` tetap deferred; jangan mengubah route/menu Supervisor.
- Hapus referensi `supervisor_breakdowns` dari Core Report.

---

## 8. Dead Code / Dead Route M12

| # | Yang dihapus | Syarat |
|---|--------------|--------|
| 1 | Route `/api/v1/reports/lembur/*` (9) dan handler `legacy*` | grep tidak ada pemakai selain halaman legacy |
| 2 | Route `/api/v1/reports/uang-makan/harian|bulanan|resume/*` (9) dan print/rekap legacy bila duplikat | halaman kanonik tetap ada |
| 3 | Route print legacy (8) + `prints.go` bagian legacy | print browser menggantikan |
| 4 | `/api/v1/laporan/payroll/kirim-audit*` (2) + `buildKirimAudit` + `supervisor_breakdowns` | UI sudah menyembunyikan tab; tabel 0 baris |
| 5 | `rekap-kerja/export-combined` | tidak ada pembeda perilaku |
| 6 | `Reports/Index.vue`, `Reports/Lembur/*`, `Reports/UangMakan/*`, `Reports/KaryawanTitipan/*` | tidak diimpor/dipakai |
| 7 | Redirect `reports/pph`, `reports/karyawan-titipan` | menu sudah tidak menunjuk |
| 8 | `settingsdata/reportconfigs.go` + route settings report-configs | dipindah ke `reports/configs.go` |
| 9 | `attendance_overtime_setting` default | M7 memakai `page_settings` |
| 10 | `GET /api/v1/settings/report-configs` (index) bila tidak dipakai | grep frontend kosong |
| 11 | Helper legacy `legacyDates`, `legacyEmployeeIDs`, `legacyEmployees`, `writeLegacy*`, `legacy*HTML` setelah route legacy dihapus | tidak ada pemakai |
| 12 | Import/permission `print reports` | route print hilang; grant dipetakan ke `report_export` |

Setiap penghapusan:
- dicatat di §16 hasil implementasi;
- disertai grep bukti;
- diuji regresi route matrix dan smoke;
- memiliki tanggal sunset bila sengaja dipertahankan.

---

## 9. Paket Kerja M12

### 9.1 Urutan dan dependency

```
M12-01 Inventaris baseline (selesai)
   ↓
M12-02 RBAC + table ownership + migrasi scope
   ↓
M12-03 Kepemilikan report_configs + endpoint + UI modal
   ↓
M12-04 Kontrak baca + endpoint opsi
   ↓
M12-05 Migrasi Report ke kontrak baca
   ↓
M12-06 Migrasi Dashboard & Statistik
   ↓
M12-06A Section per laporan + editor tiap halaman
   ↓
M12-07 Frontend read-only + RBAC + menu
   ↓
M12-08 Cleanup dead code/route/halaman
   ↓
M12-09 Tes, integritas, verifikasi, dokumentasi, G-M12
```

M12-02 harus selesai sebelum route guard diubah. M12-04 harus selesai sebelum M12-05/M12-06. M12-06A bergantung pada M12-03/M12-04 dan harus selesai sebelum M12-07. M12-07 boleh paralel dengan M12-05 setelah endpoint opsi tersedia. M12-08 dilakukan setelah M12-05/06/06A/07 agar tidak menghapus yang masih dipakai.

### M12-01 — Inventaris baseline

- Tulis `docs/inventaris-m12-report.md` (selesai).
- Catat 64 route, 29 tabel, 8 permission, 28 kandidat dead code, dan temuan label grup legacy.
- Verifikasi `go build`/`vet`/test baseline.

### M12-02 — RBAC dan table ownership

- Tambah 4 resource ke `auth/catalog.go`.
- Tambah pemetaan `auth/scope.go`.
- Tambah rule `dbpolicy` `report_configs` → `OwnerReport`.
- Tulis skrip migrasi `scripts/2026-12-09-m12-rbac-report.sql`.
- Ubah guard route Report/Dashboard ke V/C/U/D + `RequireManagementReadOnly`.
- Tambah tes katalog/scope (`internal/auth/m12_scopes_test.go`).
- Pastikan `permission_scopes` terisi sebelum guard diaktifkan (urutan deploy: migrasi → kode).

### M12-03 — Kepemilikan report_configs

- Pindahkan `settingsdata/reportconfigs.go` menjadi `reports/configs.go` (repository + handler).
- Route baru:
  - `GET /api/v1/reports/configs/{report_type}` → `reports` V
  - `PUT /api/v1/reports/configs/{report_type}` → `report_configs` U + `RequireManagementReadOnly`
  - Hapus `GET /api/v1/settings/report-configs` dan `GET/PUT /api/v1/settings/report-configs/{type}`.
- Validasi `report_type` yang didukung; tolak tipe tak dikenal.
- Hapus `attendance_overtime_setting` dari default.
- Ubah `ReportSettingsModal.vue` ke endpoint baru.
- Ubah `reports/shared.go` `groupRules` memakai store.
- Tambah rule `dbpolicy` dan tes.

### M12-04 — Kontrak baca dan endpoint opsi

- Tambah method read service sesuai §5.3.
- Tambah endpoint `GET /api/v1/reports/options`.
- Tambah tes unit read service (bulk query, filter work base, urutan).
- Pastikan tidak ada impor melingkar (`go list -deps`).

### M12-05 — Migrasi Report ke kontrak baca

- Ganti semua query langsung di `reports/shared.go`, `service.go`, `handlers_*.go` sesuai §5.4.
- Hapus `legacy.go`, `prints.go` legacy, `handlers_uang_makan.go` legacy setelah route dihapus.
- Hapus `buildKirimAudit`, `supervisor_breakdowns`, route kirim-audit.
- Pertahankan perilaku angka; jalankan rekonsiliasi sebelum/sesudah.
- Tambah tes rekonsiliasi Report vs read service.

### M12-06 — Migrasi Dashboard dan Statistik

- Ganti query langsung di `dashboard/module.go` dan `statistik.go`.
- Tambah `payroll.ReadService.SummaryByPeriods`.
- Tambah `misc.ReadAuditLogs` atau helper setara.
- Pastikan dashboard tetap menampilkan angka yang sama (bandingkan baseline).
- Tambah `RequireManagementReadOnly` dan tes route/RBAC.

### M12-06A — Section per laporan dan editor tiap halaman

**Tujuan:** HR dapat membuat nama section dan menghubungkan grup yang sesuai untuk setiap laporan yang punya section grup, langsung dari halaman laporan masing-masing.

**Backend:**

1. Perbaiki label grup di `reports/shared.go`:
   - hapus hardcode `MANAJEMEN GAJI`;
   - gunakan `payroll.ReadService.PayrollGroupLabel()` + query `employee_group_masters`, atau `employees.ReadService.GroupMasters()/GroupCodes()`.
2. Tambah model config section di `report_configs` (`sections: [{key,label,groups[]}]`).
3. Tambah `reports/sections.go`:
   - `LoadSections(reportType)` dengan fallback satu section per grup;
   - `GroupRowsBySection` (grup pertama yang cocok menang);
   - validasi: key unik, label ≤60, satu grup satu section, section kosong boleh, minimal satu section.
4. Tambah route:
   - `GET /api/v1/reports/configs/{report_type}` → `reports` V;
   - `PUT /api/v1/reports/configs/{report_type}` → `report_configs` U + `RequireManagementReadOnly`.
5. Perbaiki `validPayrollSections` dan `configUpdate` Payroll:
   - izinkan section kosong;
   - wajib minimal satu grup ditempatkan;
   - pesan `422` spesifik (section kosong, grup duplikat, grup tidak dikenal).
6. Terapkan section config ke handler:
   - `handlers_kehadiran.go`, `handlers_rekap_kerja.go`, `handlers_rekap_gaji.go`, `handlers_bpjs.go`, `handlers_pph.go`;
   - `service.go` untuk Lembur & Uang Makan dan Rekap Uang Makan;
   - Laporan Payroll tetap `payrollSections()`.
7. Pastikan ekspor memakai label/urutan section yang sama.

**Frontend:**

1. Buat `ReportSectionSettings.vue` (mirip `GajiKaryawanSettings.vue`):
   - tambah/rename/hapus section;
   - assign grup lewat select;
   - tampilkan grup belum ditempatkan dan grup tidak ada di master;
   - tampilkan pesan validasi server;
   - izinkan section kosong sementara.
2. Tambah tombol **Pengaturan Section** di header setiap halaman laporan:
   - Laporan Payroll → `GajiKaryawanSettings` (payroll_configs U);
   - laporan lain → `ReportSectionSettings` (report_configs U).
3. `ReportSettingsModal` Lembur/UM: tambah slot section + group_rules.
4. Muat `group_options` dari options endpoint.
5. Pastikan perubahan section langsung tercermin di tabel dan ekspor.

**Tes:**

- label grup aktif (bukan `MANAJEMEN GAJI`) → 7 grup, `GroupCode` terisi;
- fallback section per grup;
- section custom: gabung grup, urutan, label;
- section kosong tersimpan;
- grup duplikat ditolak;
- grup belum ditempatkan tampil sebagai section sendiri;
- payroll config: section kosong boleh, semua kosong ditolak;
- ekspor mengikuti label/urutan section.

### M12-07 — Frontend read-only, RBAC, dan menu

- Ubah permission map route.
- Ganti dropdown ke options.
- Hapus aksi tulis **data** dari halaman Report (transfer/bulk cabang/tanggal penggajian); pindahkan ke Payroll.
- Pertahankan tombol **Pengaturan Section** sesuai pemilik config (K-15).
- Gate tombol ekspor/print/settings.
- Tambah Statistik ke menu (K-10).
- Build frontend dan uji halaman dengan user V-only.

### M12-08 — Cleanup dead code/route/halaman

- Hapus route/halaman/helper/permission sesuai §8.
- Hapus import yang tidak terpakai.
- Perbarui `web/src/router/index.js` dan sidebar.
- Jalankan route matrix; pastikan jumlah route sesuai.

### M12-09 — Tes, integritas, verifikasi, dokumentasi

- Route matrix Report + Dashboard (64 route).
- RBAC matrix.
- Integrasi rekonsiliasi.
- Smoke semua laporan kanonik + ekspor.
- Sweep tidak ada 5xx.
- SQL integritas `scripts/2026-12-09-m12-report-integrity.sql`.
- Perbarui dokumentasi hasil dan operasional.
- Jalankan G-M12 dan gabungkan ke G-CORE.

---

## 10. Migrasi dan Skrip

### 10.1 Perubahan skema

Tidak ada DDL wajib. `report_configs` sudah ada. Jika D-5 disetujui, tidak ada kolom baru.

Opsional (hanya bila disetujui): tambah index `report_configs(report_type, deleted_at)` bila query melambat. Unique `report_type` sudah ada.

### 10.2 Integritas

`scripts/2026-12-09-m12-report-integrity.sql` (read-only):

| Check | Query |
|-------|-------|
| `report_configs.duplicate_type` | group by `report_type` having count > 1 |
| `report_configs.orphan_user` | left join `users` |
| `report_configs.invalid_json` | `json_valid` (jika constraint tidak berlaku) |
| `report_configs.unknown_type` | `report_type NOT IN ('lembur_uang_makan','rekap-kerja')` |
| `scopes.missing_reports` | role dengan `view reports` tetapi tanpa `reports` V |
| `scopes.missing_payroll_reports` | role dengan `view payroll reports` tetapi tanpa `payroll_reports` V |
| `scopes.missing_export` | role dengan `export reports`/`print reports` tetapi tanpa `report_export` V |
| `scopes.missing_configs` | role dengan `manage report configs` tetapi tanpa `report_configs` |
| `permission.legacy_remaining` | permission lama yang masih dipakai route (harus 0 setelah cleanup) |
| `supervisor_reads` | grep kode (bukan SQL) untuk `supervisor_breakdowns` di Core |
| `report_configs.section_duplicate_group` | satu kode grup muncul di lebih dari satu section |
| `report_configs.section_empty_label` | label section kosong |
| `report_configs.section_unknown_group` | kode grup section tidak ada di `employee_group_masters` aktif |
| `payroll_configs.empty_sections` | config `gaji_karyawan` tidak punya grup ditempatkan |
| `reports.group_label_legacy` | grep `MANAJEMEN GAJI` di paket `reports`/`dashboard` (harus 0) |

### 10.3 Migrasi permission

`scripts/2026-12-09-m12-rbac-report.sql`:

- Idempoten, hanya upsert `permission_scopes`.
- Sumber grant: `role_has_permissions` (role) dan `model_has_permissions` (user) untuk permission lama.
- Scope: V=1, C=2, U=4, D=8.
- `reports` V dari `view reports` + `view leave` (D-3).
- `payroll_reports` V dari `view payroll reports`.
- `report_export` V dari `export reports` + `print reports` + `export leave` (D-3).
- `report_configs` V+C+U (1+2+4=7) dari `manage report configs`.
- Laporkan jumlah baris sebelum/sesudah.

### 10.4 Data operasional

- Tidak ada backfill laporan.
- `report_configs` yang ada dipertahankan; `lembur_uang_makan` tetap berlaku.
- Jika `attendance_overtime_setting` ada di DB, biarkan (tidak dihapus) tetapi tidak dibaca; catat sebagai legacy.
- `supervisor_breakdowns` tidak disentuh (milik Supervisor).

### 10.5 Rollback

- Kode: revert commit M12; route lama kembali memakai `RequirePermission`.
- Scope: hapus baris `permission_scopes` resource baru bila rollback total (skrip rollback terpisah, hanya untuk lingkungan uji).
- `report_configs`: tidak ada perubahan data selain `updated_at` saat pengaturan disimpan.
- Tidak ada drop tabel/kolom.

---

## 11. Rencana Tes

### 11.1 Unit

| Area | Tes |
|------|-----|
| `reportconfig` | validasi tipe, parse group_rules, upsert, default |
| Section laporan | parse `sections[]`, fallback per grup, gabung grup, urutan, section kosong, grup duplikat |
| Label grup | resolver `PayrollGroupLabel`/`base_group_karyawan`, bukan `MANAJEMEN GAJI` |
| Filter | `parseFilters` work base/periode wajib, group filter, only_with_data |
| Agregasi | total rekap gaji, total BPJS, total PPh, total kehadiran |
| Status | mapping status kehadiran/lembur, cuti berbayar |
| Opsi | filter work base aktif, urutan periode, scope |
| Export | header/kolom, nama file, total baris |
| Auth | katalog 4 resource, mapping permission, sanitize scope |

### 11.2 Matriks route × role

| Route | reports V only | + report_export | payroll_reports V | no V | management |
|-------|----------------|-----------------|-------------------|------|------------|
| GET laporan operasional | 200 | 200 | 403 | 403 | 200 |
| GET ekspor operasional | 403 | 200 | 403 | 403 | 200 |
| GET laporan payroll | 403 | 403 | 200 | 403 | 200 |
| GET ekspor payroll | 403 | 200 | 200 | 403 | 200 |
| PUT config | 403 | 403 | 403 | 403 | 403 |
| GET dashboard | 403 | 403 | 403 | 403 | 200 |
| GET statistik | 200/403 | 200/403 | 200/403 | 403 | 200 |
| GET section config Report | 200 | 200 | 200 | 403 | 200 |
| PUT section config Report | 403 | 403 | 403 | 403 | 403 |
| PUT section Payroll | 403 | 403 | 403 | 403 | 403 |

Catatan: `PUT section Payroll` hanya `200` untuk role dengan `payroll_configs` U (superadmin/hrmanager). `PUT section Report` hanya `200` untuk role dengan `report_configs` U (superadmin/hrmanager/hr_ast).

Catatan: angka `200` memerlukan fixture `work_base_id` + `period_id` valid.

### 11.3 Integrasi rekonsiliasi

| Tes | Pembanding |
|-----|------------|
| Rekap Gaji total | jumlah `payroll.ReadService.Records` untuk periode/work base |
| BPJS total | `bpjs.ReadService.ForPeriod` |
| PPh total | `pph/readservice.ForPeriod` |
| Kehadiran total | `attendance.ReadService.PreparesRange` |
| Lembur & UM total | `attendance.ReadService.OvertimeRange` |
| Cuti total | `leave.ReadService.RequestsForPeriod` |
| Dashboard payroll | `payroll.ReadService.SummaryByPeriods` |
| Statistik kehadiran | `attendance.ReadService.SummaryRange` |
| Section grouping | jumlah baris semua section = jumlah karyawan; tidak ada grup di dua section |

Semua tes integrasi memakai env `HRIS_REPORT_IT=1` dan DB uji, bukan DB produksi.

### 11.4 Frontend

- `npm run build` lulus.
- Halaman Report dimuat dengan user V-only.
- Tombol ekspor/print/settings disabled sesuai scope.
- Setiap halaman dengan section grup menampilkan tombol Pengaturan Section; editor bisa tambah/nama/hapus section dan assign grup.
- Section kosong bisa disimpan; grup duplikat ditolak; pesan error tampil.
- Tabel dan ekspor mengikuti nama/urutan section.
- Tidak ada panggilan langsung ke `/api/v1/payroll/periods`, `/api/v1/leave/periods`, `/api/organization/work-bases`, `/api/v1/settings/employee-data/groups`, atau `/api/v1/employees/karyawan-extra` dari halaman Report (grep bukti).
- Tidak ada PUT data (transfer/bulk cabang/tanggal penggajian) dari halaman Report; PUT hanya untuk section config ke endpoint pemilik.

### 11.5 Regresi

- `go build ./...`, `go vet ./...`, `go test ./...`.
- Route matrix 64 route + route section config.
- Smoke semua laporan kanonik + dashboard + statistik.
- Sweep endpoint tanpa 5xx.
- SQL integritas semua `rows_found = 0` (kecuali laporan legacy yang dipertahankan).
- `grep -R "MANAJEMEN GAJI" internal/modules/reports internal/modules/dashboard` → kosong.
- `grep -R "supervisor_breakdowns" internal/modules/reports internal/modules/dashboard` → kosong.
- `grep -R "INSERT \\|UPDATE \\|DELETE \\|Exec(" internal/modules/reports internal/modules/dashboard` → hanya repository `report_configs`; section payroll lewat endpoint Payroll.

---

## 12. Risiko dan Mitigasi

| # | Risiko | Dampak | Mitigasi |
|---|--------|--------|----------|
| 1 | Guard V/C/U/D aktif sebelum scope dimigrasi | semua non-superadmin 403 | deploy skrip migrasi lebih dulu; smoke per role; feature flag sementara |
| 2 | Read service baru mengubah angka | laporan tidak cocok dengan baseline | rekonsiliasi sebelum/sesudah; snapshot baseline di DB uji |
| 3 | Perpindahan `report_configs` memutus modal | pengaturan laporan gagal simpan | tes modal + endpoint baru; fallback alias sementara bila perlu |
| 4 | Penghapusan legacy memutus bookmark/user | user lama 404 | catat sunset; redirect sementara ke laporan kanonik; komunikasi |
| 5 | `supervisor_breakdowns` dihapus dari Core | fitur audit hilang | sudah 0 baris dan UI tersembunyi; laporan Supervisor ditunda |
| 6 | Aksi tulis pindah ke Payroll | user Report kehilangan akses edit | beri akses Payroll yang sesuai; tombol di Report menjadi tautan |
| 7 | Query bulk read service mahal | laporan lambat | index sumber, batasi kolom, uji EXPLAIN; cache bila perlu |
| 8 | Work base user tidak tersedia di options | tab kosong | filter work base by access; tes user dengan 1 dan >1 work base |
| 9 | Management tetap bisa menulis config | pelanggaran view-only | `RequireManagementReadOnly` + tes role 8 |
| 10 | Print browser berbeda dari print legacy | format berubah | uji cetak semua laporan kanonik; CSS print |
| 11 | Impor melingkar Report ↔ modul sumber | build gagal | read service di modul sumber; `go list -deps` |
| 12 | Scope Cuti bergeser | role kehilangan akses | role set identik; migrasi dari `view leave`; tes per role |

---

## 13. Definition of Done M12 (G-M12)

- `go build ./...` dan `go vet ./...` lulus.
- Route matrix Report + Dashboard 100% terisi (64 route).
- User `reports` V-only: GET laporan operasional `200`; ekspor dan config `403`.
- User `payroll_reports` V-only: GET laporan payroll `200`; ekspor `403` kecuali punya `report_export`.
- User `report_export` V: ekspor `200`.
- User tanpa V: semua endpoint M12 `403`.
- Management: GET `200`; seluruh mutasi/config `403`.
- `report_configs` dimiliki Report; `dbpolicy` terdaftar; route settings lama hilang.
- **Semua laporan yang punya section grup** (Laporan Payroll, Lembur & UM, Rekap UM, Kehadiran, Rekap Kerja, Rekap Gaji, BPJS, PPh/Kompensasi) punya editor section di halaman masing-masing.
- **Label grup aktif** dipakai (`base_group_karyawan`/`PayrollGroupLabel`); tidak ada `MANAJEMEN GAJI` di paket `reports`/`dashboard`.
- HR dapat membuat nama section, menggabungkan grup, mengurutkan section, dan menyimpan section kosong sementara; grup duplikat ditolak `422`.
- Section config tersimpan di pemilik yang benar: `payroll_configs` untuk Laporan Payroll, `report_configs` untuk laporan lain.
- Tabel dan ekspor memakai label/urutan section yang sama.
- Tidak ada query langsung ke tabel Attendance/Schedule/Leave/Employee/Org/Payroll/PPh/BPJS dari `reports`/`dashboard`.
- Tidak ada write ke tabel sumber; satu-satunya write adalah `report_configs`.
- Tidak ada route/halaman/helper/permission legacy dalam lingkup M12 tanpa catatan sunset.
- Rekonsiliasi angka laporan vs read service lulus.
- Smoke laporan kanonik, ekspor, dashboard, statistik lulus.
- Sweep tidak menghasilkan 5xx.
- Frontend build lulus; permission map dan menu memakai resource baru.
- Dokumentasi hasil dan operasional diperbarui.
- G-M12 digabung ke **G-CORE**.

---

## 14. Keputusan yang Diminta

| # | Pertanyaan | Usulan | Dampak bila ditolak |
|---|-----------|--------|---------------------|
| D-1 | Hapus route/halaman legacy lembur (`/admin/reports/lembur`) dan uang makan (`/admin/reports/uang-makan`) beserta print server-side? | **Ya**; pertahankan `lembur-uang-makan` + `rekap-uang-makan` | route legacy dipertahankan dengan sunset; cleanup lebih besar dan query lintas buku tetap ada |
| D-2 | Resource ekspor/print: satu `report_export` V atau pisah `report_export` + `report_print`? | **Satu `report_export` V**; print legacy dihapus | jika dipisah, tambah resource dan migrasi grant print |
| D-3 | Laporan Cuti memakai resource `reports`/`report_export` atau tetap `leave`/`export leave`? | **Pindah ke `reports`/`report_export`**, migrasi grant dari `view leave`/`export leave` (role set identik) | jika tetap, Report memiliki pengecualian guard dan resource Leave |
| D-4 | Pindahkan aksi tulis **data** Payroll (transfer, bulk cabang, tanggal penggajian) dari halaman Report ke Payroll? | **Ya**; editor section tetap di halaman sebagai config | halaman Report tetap menulis data Payroll dan G-M12 sulit dinyatakan lulus |
| D-5 | Hapus route `kirim-audit` dan pembacaan `supervisor_breakdowns`? | **Ya**; laporan Supervisor ditunda | route mati dipertahankan; Core membaca tabel Supervisor |
| D-6 | Tambah endpoint `GET /api/v1/reports/options`? | **Ya** | halaman Report tetap bergantung izin Payroll/Leave/Org |
| D-7 | Tambah `Statistik` ke menu Laporan? | **Ya**, satu tempat dengan tautan Dashboard dihapus | Statistik tetap tersembunyi |
| D-8 | `report_configs` instance-wide (tanpa work base)? | **Ya** | butuh skema baru `work_base_id`/`scope_id` dan migrasi |
| D-9 | Dashboard/Statistik tetap di paket `dashboard` atau digabung ke `reports`? | **Tetap paket terpisah**, dimiliki M12 | penggabungan menambah perubahan struktur tanpa manfaat |
| D-10 | `rekap-kerja/export-combined` dihapus atau diberi perilaku berbeda? | **Hapus** (duplikat) | route duplikat dipertahankan |
| D-11 | Hapus `Reports/Index.vue` mock dan `Reports/KaryawanTitipan` orphan? | **Ya** | dead code tetap ada |
| D-12 | Tambah `RequireManagementReadOnly` ke semua route M12? | **Ya** | management dapat menulis config bila grant salah |
| D-13 | Section per laporan di **halaman masing-masing** (bukan satu halaman pusat)? | **Ya** (jawaban user) | fitur tidak sesuai permintaan |
| D-14 | Model section: `sections[]` di `report_configs` untuk laporan non-payroll; `payroll_configs` tetap untuk Laporan Payroll? | **Ya** | butuh model/tabel config baru atau duplikasi data payroll |
| D-15 | Izinkan section kosong sementara (buat nama dulu, link grup kemudian), dengan minimal satu section dan minimal satu grup untuk payroll? | **Ya** | HR harus mengisi grup saat membuat section; alur terkunci |
| D-16 | Laporan yang mendapat editor section: Laporan Payroll, Lembur & UM, Rekap UM, Kehadiran, Rekap Kerja, Rekap Gaji, BPJS, PPh/Kompensasi? | **Ya**, 8 laporan | sebagian laporan tetap tanpa editor section |
| D-17 | Siapa yang boleh mengedit section? Report section: `report_configs` U (superadmin, hrmanager, hr_ast). Section Payroll: `payroll_configs` U (superadmin, hrmanager). | **Ya**, sesuai pemilik config | HR tertentu tidak bisa mengedit section sampai grant ditambah |

---

## 15. Keputusan Final

Status per 8 Desember 2026 setelah eksekusi bertahap. Yang ditunda dicatat di §16.9.

| # | Keputusan | Status |
|---|-----------|--------|
| D-1 | Hapus legacy lembur/uang makan | **selesai**; route, handler, print, export, dan halaman legacy dihapus |
| D-2 | Satu `report_export` V | **selesai** |
| D-3 | Cuti memakai `reports`/`report_export` | **selesai** (migrasi grant) |
| D-4 | Pindahkan aksi tulis data Payroll | **selesai**; Transfer Bank dipindah ke menu Payroll, halaman Report read-only |
| D-5 | Hapus `kirim-audit` + `supervisor_breakdowns` | **selesai** |
| D-6 | Endpoint `reports/options` | **selesai**; dropdown periode dan work base halaman Report memakai options |
| D-7 | Statistik masuk menu Laporan | **selesai** |
| D-8 | `report_configs` instance-wide | **selesai** |
| D-9 | Dashboard tetap paket terpisah | **selesai** (guard dan query langsung dimigrasi ke read service) |
| D-10 | Hapus `rekap-kerja/export-combined` | **selesai** |
| D-11 | Hapus halaman mock/orphan | **selesai** untuk `Reports/Index`; `Reports/KaryawanTitipan` dipertahankan karena dipakai wrapper Employee |
| D-12 | `RequireManagementReadOnly` | **selesai** |
| D-13 | Section per laporan di halaman masing-masing | **selesai** |
| D-14 | Model `sections[]` + `payroll_configs` untuk Laporan Payroll | **selesai** |
| D-15 | Section kosong sementara diizinkan | **selesai** |
| D-16 | 8 laporan mendapat editor section | **selesai** (Laporan Payroll memakai editor existing; 7 tipe report-owned) |
| D-17 | Hak edit section sesuai pemilik config | **selesai** (migrasi scope) |

---

## 16. Hasil Implementasi M12

### 16.1 RBAC dan route

- Katalog `internal/auth/catalog.go`: tambah `reports`, `payroll_reports`, `report_export`, `report_configs`.
- `internal/auth/scope.go`: `view reports` → `reports` V; `export reports`/`print reports` → `report_export` V; `view payroll reports` → `payroll_reports` V; `manage report configs` → `report_configs` V+C+U.
- Route Report/Dashboard memakai `RequireView` resource + `RequireManagementReadOnly`.
- Route baru: `GET /api/v1/reports/options`, `GET/PUT /api/v1/reports/configs/{report_type}`.
- Route `kirim-audit` dan `kirim-audit/export` dihapus; total route Report menjadi **42** setelah legacy lembur/uang makan dan `rekap-kerja/export-combined` dihapus.
- `GET /api/v1/laporan/payroll/kirim-all` dan export-nya menerima `payroll_reports` V **atau** `payroll_records` V agar halaman Payroll → Transfer Bank dapat memakainya.
- Tes: `internal/auth/m12_scopes_test.go`, `internal/auth/m12_matrix_test.go`, `internal/modules/reports/module_route_test.go`.

### 16.2 Kepemilikan tabel

- `dbpolicy`: `report_configs` → `OwnerReport`.
- Handler `report_configs` pindah dari `settingsdata` ke `reports/configs.go`; route lama `/api/v1/settings/report-configs*` dan file `settingsdata/reportconfigs.go` dihapus.
- `decodeJSON` dipindah ke `settingsdata/helpers.go` karena masih dipakai halaman employee data.

### 16.3 Kontrak baca dan endpoint opsi

- `org.ReadService.ActiveWorkBases()` dan `leave.ReadService.Periods()` ditambahkan.
- `GET /api/v1/reports/options` mengembalikan work base, periode payroll, periode cuti, dan grup karyawan; guard `reports`/`payroll_reports` V.
- Dropdown periode **dan pita work base** di semua halaman Report memakai options melalui composable `useReportOptions`; halaman Report tidak lagi memakai `useWorkBaseStore`.
- Read service baru/tambahan: `employees.ReadService` (Details, EffectiveSalaries, GroupMasters, PlacementsOn, Compensations, ContractsExpiring, Birthdays, LatestPositions, CountActive), `schedule.ReadService` (HolidaysBetween), `attendance.ReadService` (PreparesRange, OvertimeRange, OvertimeSums, SummaryRange, TotalsRange, StatusBreakdown, TopOvertime, DailyTrend, MonthlyTrend), `leave.ReadService` (RequestsForPeriod, RequestDays, PaidLeaveDays, LeaveBalances, RequestSums, TypeEntitlements, PendingRequests, CountByTypeCodeThisMonth), `payroll.ReadService` (ReportRecords, TotalsByPeriods, EmployeeTotals, RecordMonths), dan `misc.ReadAuditLogs`.

### 16.4 Migrasi Report

- **Bug label grup diperbaiki:** `reports/shared.go` dan `reports/handlers_rekap_gaji.go` tidak lagi memakai `MANAJEMEN GAJI`; memakai `payroll.ReadService.PayrollGroupLabel()` dan filter `is_active`/`deleted_at`. Semua laporan kembali mengelompokkan karyawan per grup aktif.
- Section per laporan diterapkan ke Kehadiran, Rekap Kerja, Rekap Gaji, BPJS, Rekap PPh & Kompensasi, Lembur & Uang Makan, dan Rekap Uang Makan melalui `buildSectionPlans`.
- Fallback tanpa config tetap satu section per grup (`A. NAMA GRUP`).
- Grup belum ditempatkan tampil sebagai `BELUM DITEMPATKAN`.
- Semua pembacaan tabel sumber report sudah pindah ke read service. Query langsung yang tersisa hanya `report_configs` (tabel milik Report) dan join `users` untuk nama pengubah config; helper domain bersama (`PeriodMembers`, `InWorkBasePeriod`) tetap dipakai sesuai kontrak M1–M11.

### 16.5 Dashboard dan Statistik

- Guard Dashboard/Statistik diperbarui ke resource V/C/U/D + `RequireManagementReadOnly`.
- Query langsung di `dashboard/module.go` dan `dashboard/statistik.go` sudah dimigrasikan sepenuhnya ke read service (`employees`, `attendance`, `leave`, `schedule`, `payroll`, `misc`, `konstanta`); tidak ada lagi `DB.Raw`/`DB.Table` di paket dashboard.

### 16.6 Frontend

- `SectionSettingsButton.vue` baru: HR membuat/menamai/menghapus section, menempatkan grup, menyimpan section kosong sementara.
- Tombol **Pengaturan Section** ditambahkan ke Kehadiran, Rekap Kerja, Rekap Gaji, BPJS, Rekap PPh & Kompensasi, dan Lembur & Uang Makan.
- Laporan Payroll tetap memakai `GajiKaryawanSettings`; backend kini menerima section kosong selama minimal satu grup ditempatkan.
- Router dan sidebar memakai `resource`/`scope` baru.
- `ReportSettingsModal` memakai `/api/v1/reports/configs/{type}`.
- Halaman mock `Reports/Index.vue` dan redirect mati dihapus; `Reports/KaryawanTitipan` dipertahankan (dipakai wrapper Employee).
- **Payroll → Transfer Bank** (`web/src/Pages/Admin/Payroll/TransferBank/Index.vue`) memuat daftar transfer All In/Print beserta aksi tulis (tanggal transaksi, cabang, keterangan, isi semua cabang). Tab **Kirim ALL** dihapus dari halaman Report Payroll sehingga Report read-only.
- Tombol **Statistik** ditambahkan ke menu Laporan.
- Pita work base semua halaman Report memakai `/api/v1/reports/options` (`useReportOptions`).
- Route/halaman legacy `Reports/Lembur*` dan `Reports/UangMakan/*` dihapus.
- Build frontend lulus.

### 16.7 Cleanup

- Dihapus: route `kirim-audit`, `buildKirimAudit`, `decodeGroupCodes`, `writeTransferWorkbook`, route settings report-configs, file `settingsdata/reportconfigs.go`, halaman `Reports/Index.vue`, redirect `reports/pph` dan `reports/karyawan-titipan`.
- Dihapus juga: route/handler/print/export legacy lembur & uang makan (`reports/legacy.go`, handler legacy di `handlers_uang_makan.go`, `prints.go`, `exports.go`), route `rekap-kerja/export-combined`, halaman `Reports/Lembur/*` dan `Reports/UangMakan/*`, serta tab `Kirim ALL` di halaman Report Payroll.
- `attendance_overtime_setting` default masih ada di config lama dan tidak dibaca; tidak dihapus karena data konfigurasi milik Attendance.

### 16.8 Verifikasi yang dijalankan

| Perintah | Hasil |
|----------|-------|
| `go build ./...` | lulus |
| `go vet` paket Report/Dashboard/read service/Auth | lulus |
| `go test ./internal/modules/reports ./internal/modules/dashboard ./internal/modules/employees ./internal/modules/attendance ./internal/modules/leave ./internal/modules/schedule ./internal/modules/payroll/readservice ./internal/modules/misc ./internal/auth` | lulus |
| `npm run build` | lulus |
| `node scripts/smoke.mjs` | **19/19** |
| `node scripts/sweep.mjs` | 0 × 5xx (352 endpoint: 144 × 200, 92 × 404, 112 × 405, 4 × 422) |
| Integrasi `HRIS_REPORT_IT=1` (reports, employees, attendance, leave, schedule, payroll readservice, misc) | lulus |
| `TestM12HTTPGuardMatrix` (V-only, payroll-only, config editor, management, no-V) | lulus |
| `TestKirimAllReconcilesPayRecords` (total transfer = `payroll.ReadService.ReportRecords` untuk grup yang ikut payroll) | lulus |
| Uji manual endpoint cuti (rekap/saldo/tren), dashboard, statistik harian/bulanan/semester/payroll/komposisi | 200 dan bentuk respons sesuai |
| Uji RBAC HTTP: `hrbranch` GET laporan 200, PUT section 403; `hr_ast` PUT section 200 | lulus |

### 16.9 Sisa pekerjaan / utang

Tidak ada paket kerja inti yang tersisa. Catatan minor:

- `attendance_overtime_setting` default masih ada di config lama (tidak dibaca).
- Tombol ekspor UI belum digate `report_export` di semua halaman (paritas lama).
- `report_configs` tetap dibaca langsung oleh modul Report karena tabel itu milik Report sendiri.
- Komposisi gaji menghitung **karyawan unik** per jabatan (bukan baris `pay_records`), sehingga periode split tidak menggandakan headcount.

### 16.10 Perbaikan dari review kode

Review menemukan isu penting yang sudah diperbaiki:

1. **Rekap Kerja kehilangan baris saat section menggabungkan grup** — `aggregateKerjaBuckets` sekarang menjumlahkan baris dengan `bagian` yang sama, bukan menimpa. Tes: `TestAggregateKerjaBucketsMergesSameBagian`.
2. **Aturan section diambil dari grup pertama** — setiap item karyawan sekarang menyimpan `_rule`; `resume()` dan `rekap()` memakai `employeeRule` per karyawan, sehingga section campuran aturan (mis. JAKARTA + ALL IN) tidak salah menghitung hari kerja/uang makan. Tes: `TestEmployeeRuleUsesItemOverride`.
3. **Tab legacy Lembur/Uang Makan membaca `res.data`** setelah pindah ke `/reports/options` — diganti `res.payroll_periods`.
4. **Migration `model_type`** dikoreksi ke `App\Core\Modules\Auth\Models\User`.
5. **Config GET** sekarang menerima `reports` V **atau** `payroll_reports` V, sehingga editor section halaman payroll tidak terkunci.
6. **Tombol Setting Lembur & Uang Makan** digate `canUpdate('report_configs')`.
7. **Soft-deleted `report_configs`** dihidupkan kembali saat simpan (menghindari duplicate key). Tes integrasi: `TestReportConfigStoreRevivesSoftDeleted`.
8. **Teks/komentar `MANAJEMEN GAJI`** di UI diganti “label payroll aktif”.

Sisa minor yang tidak diubah: ekspor payroll masih memakai `payroll_reports` (paritas lama), tombol ekspor UI belum digate `report_export`, dan `group_name` rekap memakai grup karyawan (bukan label section).

---

## 17. Operasional yang Dijalankan

- Backup sebelum migrasi: `tmpx/m12-pre-rbac-20261209.sql` (tabel `permission_scopes` + `report_configs`).
- Migrasi `scripts/2026-12-09-m12-rbac-report.sql` dijalankan ke `hris_go`:
  - `reports` 6 baris scope V,
  - `payroll_reports` 6 baris scope V,
  - `report_export` 3 baris scope V,
  - `report_configs` 3 baris scope 7 (V+C+U).
- Server lokal dibangun ulang (`hris.exe`) dan dijalankan di `:8090`.
- Smoke dan sweep dijalankan setelah restart; hasil di §16.8.
- Sesi lanjutan 8 Des 2026: server dihentikan, `hris.exe` dibangun ulang dari sumber terbaru, dijalankan kembali di `:8090`, lalu smoke/sweep dan uji endpoint cuti/dashboard/statistik diulang terhadap database terbaru.
- Rollback: revert commit kode; hapus baris `permission_scopes` resource baru bila perlu; `report_configs` tidak diubah selain baris uji yang sudah dibersihkan.
