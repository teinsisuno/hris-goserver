# Rencana Teknis M4 — Schedule

**Tanggal:** 5 Desember 2026
**Induk:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A
**Status:** **rencana — menunggu review user sebelum eksekusi.**
**Prasyarat:** M2 Org dan M3 Employee selesai; work base, Karyawan Periode (`employee_period_members`), RBAC V/C/U/D, dan `dbpolicy` sudah ada.
**Dasar:** `docs/inventaris-m4-schedule.md`, `docs/rencana-modul-m2-org.md` §5–§7, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, serta `docs/laporan-bug-modul-cuti.md` §8 (K-01).
**Prinsip:** Core sudah ada. M4 adalah perbaikan kepemilikan tabel, penerapan RBAC, penutupan penulisan lintas modul, penegakan Karyawan Periode/work base, perbaikan integritas roster, dan pembersihan — bukan pembangunan ulang UI.
**Gate:** verifikasi gate M2/M3/M4 tetap **ditunda dan digabung ke G-CORE** (keputusan 5 Desember 2026). Implementasi M4 tetap diselesaikan dan di-commit; checklist G-M4 dijalankan pada verifikasi akhir Core.
**Larangan:** tidak menyentuh engine/tabel/route Supervisor; tidak mengubah definisi karyawan aktif (SCH-01); tidak menambah DSN/pool kedua; tidak mengubah desain UI di luar RBAC dan perbaikan yang disebut dokumen ini.

---

## 0. Ringkasan Keputusan (usulan)

1. **Resource RBAC M4 (4):** `work_patterns`, `shifts`, `calendars`, `rosters`. `rosters` memakai V+C+U; D tidak diekspos karena tidak ada route hapus roster.
2. **Tabel milik M4 (7):** `sch_work_patterns`, `sch_work_pattern_details`, `sch_work_pattern_types`, `sch_shifts`, `sch_working_calendars`, `sch_holidays`, `sch_employee_shift_rosters`, semuanya `OwnerSchedule` + `ReadAll: true` di `dbpolicy`.
3. **Karyawan Periode adalah gate tunggal roster.** `employee_period_members` menjadi sumber eligibility; syarat tambahan work-history overlap di `periodEmployeeIDs` dihapus setelah tes kesetaraan.
4. **Roster unik per hari.** Duplikat `(employee_id, date)` dibersihkan dan dicegah unique index; semua penulis memakai upsert, bukan INSERT buta.
5. **Tidak ada penulisan `sch_*` dari luar Schedule.** Leave dan Settings memanggil service Schedule; Schedule memanggil service `employeedata` untuk tabel group Employee.
6. **Kalender menjadi kontrak tunggal.** Satu kalender aktif per tahun; hari libur wajib di tahun kalender; hapus kalender ikut menghapus hari liburnya; `weekend_days` default `[0]` (Minggu).
7. **Hapus shift/pola kerja diblokir bila sudah dipakai.** Gunakan `is_active = 0`; data roster lama tetap terbaca lewat snapshot.
8. **Roster hanya untuk anggota periode; sel hari kerja wajib shift; setiap baris wajib `work_pattern_type`.** Cuti dipertahankan; assign pola yang sama tidak mengosongkan sel.
9. **Frontend memakai V/C/U/D:** route/menu/tombol mengikuti resource; halaman aksi memakai `meta.scope`; route orphan dihapus atau di-redirect.
10. **Gate M4 digabung ke G-CORE.** M4 tidak menunggu gate M2/M3 dijalankan lebih dulu.

---

## 1. Tujuan M4

1. Menetapkan **kepemilikan tabel Schedule**: tujuh tabel `sch_*` dan batas tulis terhadap tabel Employee, Leave, Payroll, dan Org.
2. Menerapkan **RBAC V/C/U/D** pada seluruh route Schedule dan menghapus guard `RequirePermission` di modul ini.
3. Menegakkan **management view-only** pada route Schedule.
4. Menegakkan **work base** dan **Karyawan Periode** pada semua endpoint roster; user tidak bisa menulis roster di luar periode/work base yang sah.
5. Menutup **penulisan lintas modul**: Leave (approve/cancel cuti) dan Settings (Cek Jadwal, label tipe pola) memakai service Schedule; Schedule berhenti menulis `employee_group_members` langsung.
6. Menutup **duplikasi roster** dan celah integritas: unique index per hari, upsert, transaksi, dan pembersihan data lama.
7. Menjadikan **kalender** sebagai kontrak hari kerja/hari libur untuk Leave dan Attendance: satu kalender per tahun, validasi hari libur, cascade delete, dan service baca.
8. Memperbaiki **perilaku bisnis roster**: generate, override, import, assignment, update cuti, dan integrasi cuti yang konsisten.
9. Melindungi **shift dan pola kerja** dari penghapusan yang merusak roster; validasi kode, tipe, siklus, dan usage.
10. Menyediakan **service kontrak Schedule** untuk modul lain, sehingga pembaca bertahap bisa pindah dari query langsung ke service saat M6/M7/M11/M12 dikerjakan.
11. Merapikan **frontend Schedule**: resource guard, menu, tombol disabled, route orphan, halaman import, dan template.
12. Menghapus **dead code/dead route** M4 dan mencatat setiap pengecualian.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Isi |
|------|-----|
| Shift | CRUD, keluarga kode (`konstanta`), validasi jam, usage, delete guard, RBAC |
| Pola kerja | CRUD pola, siklus/detail, tipe pola, validasi, delete guard, transaksi, RBAC |
| Kalender | CRUD kalender, hari libur, `weekend_days`, kalender aktif per tahun, cascade delete, service |
| Roster baca | Grid roster, pemilih karyawan, assignment, group pola, filter work base, Karyawan Periode |
| Roster tulis | Generate, override, import, update cuti, assignment pola, group bulk update |
| Integrasi | Leave approve/cancel → roster; Settings Cek Jadwal → roster; Settings label tipe pola |
| RBAC & ownership | 4 resource, guard V/C/U/D, management read-only, `dbpolicy`, migrasi scope |
| Work base | Validasi work base aktif, work base wajib untuk mutasi roster, membership per work base |
| Data integrity | Unique roster per hari, dedupe, upsert, transaksi, orphan cleanup |
| Frontend | `meta.resource`/`meta.scope`, sidebar, tombol disabled, route orphan, import/template |
| Pembersihan | Route/halaman/komponen mati, duplikasi kode, dokumentasi |

### 2.2 Out of scope

| Area | Pemilik / jadwal |
|------|------------------|
| Engine Supervisor, route/tabel Supervisor | Setelah G-CORE; route Supervisor yang memakai endpoint Core hanya dicatat |
| Attendance (M7) — import, sync, prepare, overtime, detect, recap | M7; M4 hanya menyediakan service baca roster/kalender |
| Leave (M6) — tipe, kebijakan, saldo, ledger, kalender cuti | M6; M4 hanya menutup penulisan roster dari Leave dan menyediakan service |
| Payroll (M11), PPh (M10), Reports (M12) | Modul masing-masing; M4 tidak memigrasikan pembaca |
| Konfigurasi overtime/attendance (`overtime_rules`, dsb.) | M7 |
| Definisi karyawan aktif (SCH-01) | Setelah Core stabil |
| `user_work_bases` dan pembatasan user per work base | Fase 1 WP-08 (belum ada di kode) |
| Perombakan desain UI di luar RBAC | Tidak dilakukan |
| Multi-cabang | Tidak didukung (satu instance = satu cabang) |
| Drop tabel/kolom | Tidak ada; hanya index dan pembersihan baris duplikat yang disetujui |

---

## 3. Inventaris dan Koreksi

Acuan angka: `docs/inventaris-m4-schedule.md` — **28 route backend**, **11 route frontend Admin** (1 duplikat/orphan), **10 permission lama**, **7 tabel**, **29 file Go pemakai `sch_*` di luar modul**, **2 modul penulis** (Leave, Settings), **22 kandidat dead/gap**.

**Koreksi/temuan yang mengubah rencana:**

| Temuan | Verifikasi | Dampak |
|--------|------------|--------|
| `schedule/groups.go:330-333` masih UPDATE langsung `employee_group_members` | Selain jalur service di `groups.go:354-365` | M4-03 harus menutup titik ini |
| Leave menulis roster langsung saat approve/cancel | `leave/requests.go:661-677` | M4-08 mengganti dengan service Schedule |
| Settings Cek Jadwal menulis roster langsung | `settings/cekJadwal.go:462-464,500-533` | M4-08 mengganti dengan service Schedule |
| Settings menulis `sch_work_pattern_types` | `settings/system_settings.go:394` | M4-05 menyediakan service tulis |
| Tidak ada service Schedule yang diekspor | package hanya mengekspor `Mount` | M4-03 menambah `schedule.Service` |
| Tidak ada DDL/seed `sch_*` di repo | `internal/db` dan `scripts/*.sql` | Skema tetap dari DB pra-ada; M4 hanya index/validasi |
| `dbpolicy` belum mendaftarkan `sch_*` | `policy.go:140-199` | M4-03 mendaftarkan 7 tabel |
| Roster berpotensi duplikat | `types.go:234-255`; insert tanpa upsert | M4-08 unique index + upsert |
| Halaman Import Roster tidak tertaut dan tidak memuat shift | `router/index.js:257`; `Roster/Import.vue:148` | M4-09 putuskan/hapus/tautkan |
| Route `/admin/attendance/roster` duplikat tanpa menu | `router/index.js:201` | M4-09 redirect/delete |
| Supervisor memakai endpoint Schedule Core | `web/src/Pages/Supervisor/Schedule/**` | Dicatat; Fase 2 WP-23 |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Periode dan Karyawan Periode

- Roster selalu terikat pada satu **pay period** (`pay_periods`). Tanggal di luar periode → 422 dengan pesan yang menyebut periode.
- Karyawan yang boleh dijadwalkan adalah anggota **Karyawan Periode** (`employee_period_members`) untuk `pay_period_id` dan `work_base_id` terpilih.
- Gate tunggal: `domain.PeriodMembers(db, periodID, workBaseID)` ditambah filter `employees.deleted_at IS NULL`.
- Syarat work-history overlap di `periodEmployeeIDs` (`util.go:283-314`) dipakai hanya selama migrasi untuk membandingkan hasil; setelah tes kesetaraan lulus, dihapus.
- Karyawan yang tidak menjadi anggota → 422 yang menyebut nama karyawan (maksimal 10 + jumlah sisanya), seperti perilaku sekarang.
- Transfer mid-period mengikuti keputusan M3: membership periode berjalan tetap di work base asal.

### 4.2 Work base

- `work_base_id` wajib untuk mutasi roster: generate, import, override, update cuti, assignment, dan group bulk update.
- GET roster/employees/assignments/groups boleh tanpa `work_base_id` (perilaku lama lintas work base), tetapi bila dikirim harus valid.
- Validasi: work base ada, `deleted_at IS NULL`, dan `is_active = 1` untuk mutasi. Work base nonaktif hanya boleh dibaca untuk histori.
- `override` dan `update-cuti` menerima `work_base_id`; frontend mengirim work base aktif. Bila tidak dikirim, backend menurunkan dari baris roster/membership yang ada; bila ambigu → 422.
- Tidak ada `user_work_bases` di kode saat ini. M4 **tidak** menjadikan work base sebagai batas akses user; itu tetap WP-08. Yang ditegakkan adalah validitas work base dan membership.

### 4.3 Shift

- Validasi: `code` wajib dan unik di antara baris **non-deleted**; `name` wajib; `work_hour_start`/`work_hour_end` wajib (`00:00` diperbolehkan untuk dayoff).
- `work_pattern_id` bila diisi harus pola aktif/non-deleted.
- Keluarga kode (`external_code`) tetap memakai `konstanta` grup `shift_external_code`; peringatan ketidakcocokan jam/keluarga tetap ditampilkan, bukan memblokir.
- **Hapus shift:** ditolak 422 bila shift dipakai `sch_employee_shift_rosters` (non-deleted) atau `sch_work_pattern_details`; pengguna diarahkan menonaktifkan (`is_active = 0`).
- Data roster lama menyimpan `shift_code`/`external_code`; pembaca roster memakai snapshot bila join shift kosong/terhapus.
- `getShiftFamilies` membaca `konstanta`; M4 memindahkan baca ke service konstanta read-only (lihat §5.3), bukan query langsung baru.

### 4.4 Pola kerja dan tipe pola

- Validasi: `code` unik non-deleted; `employee_type` wajib dan harus ada di `sch_work_pattern_types` (non-deleted) untuk create/update; data lama yang tipenya tidak ada tetap terbaca.
- Siklus (`details`): `day_type` wajib salah dari `work_day`, `half_day`, `day_off`, `is_sun`; hari kerja/half day wajib `shift_id` valid; `day_number` unik dalam satu grup; simpan grup dalam satu transaksi (delete lama + insert baru).
- `cycle_day` diisi jumlah hari dalam grup (perilaku sekarang dipertahankan dan didokumentasikan).
- **Hapus pola:** ditolak 422 bila dipakai `sch_shifts.work_pattern_id` atau roster non-deleted; gunakan `is_active = 0`.
- **Hapus grup siklus:** boleh, karena roster merujuk pola, bukan detail; tetap dalam transaksi dan menolak bila grup tidak ada.
- `sch_work_pattern_types`: Schedule adalah pemilik tabel. Settings tetap memiliki route `/api/v1/settings/work-pattern-types`, tetapi tulis label/keterangan lewat `schedule.Service.UpdateWorkPatternType`.
- `appendPatternDetails` dibersihkan dari penetapan `DayName` ganda.

### 4.5 Kalender dan hari libur

- **Satu kalender aktif per tahun.** API sudah menolak tahun ganda (`calendars.go:70-85`); data lama dengan beberapa baris per tahun diperiksa skrip. Kalender yang dipakai adalah baris `is_active = 1` untuk tahun tersebut; bila tidak ada, baris tahun tersebut dengan id terbesar.
- `weekend_days` adalah array 0–6 (0 = Minggu). Kosong/null diperlakukan `[0]`. Ini kontrak untuk Leave/Attendance; roster tetap mengikuti siklus pola kerja dan hanya memakai hari libur.
- **Hari libur:**
  - `date` wajib dan harus berada di tahun kalender induk.
  - `type` wajib salah dari `Nasional`, `Perusahaan`, `Cuti Bersama`; `is_national_holiday`/`is_company_holiday` diturunkan dari tipe.
  - Duplikat `(working_calendar_id, date)` ditolak; dibersihkan lebih dulu oleh skrip.
- **Hapus kalender:** soft-delete kalender **dan** seluruh hari liburnya dalam satu transaksi. Pesan menyebut jumlah hari libur yang ikut dihapus. Ini mengganti perilaku sekarang yang meninggalkan hari libur yatim.
- **Sumber hari libur roster:** `schedule.Service.HolidaysInRange(start, end)` memfilter kalender aktif dan non-deleted; generate/import tidak lagi mengambil semua `sch_holidays` mentah.
- `weekend_days`, daftar libur, dan kalender tahunan diekspos lewat service untuk Leave/Attendance. Perbaikan konsumen Leave (K-01, Sabtu hardcoded) dikerjakan di M6 dengan service ini; M4 hanya memastikan kontraknya tersedia dan diuji.

### 4.6 Roster baca

- Grid roster menampilkan **seluruh anggota Karyawan Periode** untuk work base terpilih; sel tanpa baris roster bernilai kosong. Ini mengganti perilaku sekarang yang hanya menampilkan karyawan yang sudah punya baris (keputusan yang diminta, §16).
- `getRoster` memuat baris roster hanya untuk employee ID yang relevan (bukan seluruh tabel), lalu memilih satu baris per `(employee, date)` secara deterministik (`pickRoster`).
- `getRosterEmployees` dan `getWorkPatternAssignments` memakai gate yang sama.
- `workPatternGroupIndex` tetap memakai penempatan terbaru (termasuk karyawan non-aktif) karena halaman ini mengelola group pola per work base, bukan roster periode; perilaku ini didokumentasikan dan diuji.
- Departemen ditampilkan dari penempatan yang berlaku pada akhir periode (perilaku sekarang).

### 4.7 Roster tulis: generate, override, assignment

- **Upsert tunggal:** semua penulis memakai `upsertRosterRow(tx, employeeID, date, data)`:
  - cari baris termasuk soft-deleted; bila ada, UPDATE + `deleted_at = NULL`; bila tidak, INSERT.
  - Unique index `(employee_id, date)` menjadi penjaga terakhir.
- **Generate:**
  - wajib `work_base_id`, pola, nama grup siklus, dan `employee_ids` yang semuanya anggota periode.
  - pola wajib punya `employee_type`; setiap hari kerja dalam siklus wajib punya shift valid.
  - siklus berjalan dari awal periode; hari cuti yang sudah ada dipertahankan dan indeks siklus tetap maju (perilaku sekarang).
  - hari libur dari kalender aktif; override menjadi `L`/`holiday` hanya untuk pola non-`SHIFT` dan non-`SC`.
  - tulis per karyawan dalam transaksi; error satu karyawan tidak meninggalkan baris setengah jadi.
- **Override:**
  - tanggal harus di dalam periode; karyawan anggota periode/work base.
  - hari kerja wajib shift; hari off boleh tanpa shift.
  - pola diturunkan dari baris lama → shift → pola terakhir karyawan; bila tidak ada `work_pattern_type` → 422.
  - upsert.
- **Assignment pola:**
  - bila pola target sama dengan pola berjalan karyawan, **lewati** (tidak menulis ulang, tidak mengosongkan sel).
  - bila berbeda, tulis `work_pattern_id`/`work_pattern_type` dan kosongkan `shift_id`/`shift_code`/`external_code` untuk seluruh hari periode, kecuali baris cuti.
  - wajib `work_base_id`; anggota periode; transaksi per karyawan.
- **Group bulk update:**
  - tetap menulis `employee_group_masters`/`employee_group_members` lewat service `employeedata` (tidak ada UPDATE langsung).
  - validasi karyawan berada di work base (perilaku sekarang).

### 4.8 Import roster

- Format tetap: baris 2 header `NIP`, `WP`, kolom tanggal 1–31; baris 3+ data.
- `work_base_id` wajib; hanya anggota Karyawan Periode work base tersebut.
- Resolusi karyawan memakai `domain.EmployeeByReference` (NIP lebih dulu, fallback `employee_code`), bukan `employee_code = ? OR nip = ?`.
- Resolusi shift mempertahankan urutan sekarang: shift weekend untuk Sabtu non-full, shift pola + external code, shift global, lalu kode shift.
- Hari libur dari service kalender; aturan override `L` sama dengan generate.
- Baris placeholder (tanpa kode) hanya dibuat bila pola karyawan diketahui; tidak pernah membuat baris tanpa `work_pattern_type`.
- Semua penulisan memakai upsert; hasil tetap `inserted`/`updated`/`errors`.
- **Template:** tambah `GET /api/schedule/roster/import/template?year=&month=&work_base_id=` yang mengembalikan CSV (`NIP,WP,1..31`) dengan guard `import rosters` C; tombol di frontend memakai endpoint ini, bukan `alert`. Bila disetujui format XLSX, endpoint yang sama dapat mengembalikan xlsx; CSV adalah default karena stdlib.

### 4.9 Integrasi cuti dan Cek Jadwal

- **Satu implementasi cuti → roster** di service Schedule:
  - `ApplyLeave(tx, input)`: set `external_code`, `is_leave`/`is_permit`, `leave_id`; buat baris bila belum ada dengan pola terakhir karyawan; lewati bila pola tidak diketahui (laporkan).
  - `ClearLeave(tx, employeeID, leaveID)`: kosongkan `external_code`, `is_leave`, `is_permit`, `leave_id`.
- Leave `settleApproval`/cancel memanggil service ini dengan `tx` yang sama; tidak ada UPDATE `sch_*` langsung.
- `roster/update-cuti` menjadi pembungkus service `SyncApprovedLeaves(period, workBaseID)`; menerima `work_base_id` dan memakai aturan yang sama.
- Settings Cek Jadwal memakai `UpdateRosterPattern` dan `UpdateRosterExternalCode`; bentuk respons dipertahankan.
- Semua jalur memakai upsert dan aturan `work_pattern_type` yang sama.

### 4.10 Duplikat dan konkurensi

- Sebelum unique index: laporkan duplikat `(employee_id, date)`, pilih baris yang dipertahankan (utamakan `shift_id` tidak null, lalu id terkecil), backup, lalu hapus baris duplikat (bukan soft-delete, karena unique index tetap melihat baris soft-deleted).
- Setelah index: INSERT duplikat tidak mungkin; upsert menangani balapan generate/import/override.
- Tidak ada operasi soft-delete roster yang didukung; penghapusan hanya lewat pembersihan duplikat.
- Index tambahan: `(date)`, `(work_pattern_id)`, `(leave_id)` untuk pembaca lintas modul.

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M4 | Hak modul lain |
|-------|---------|--------|----------------|
| `sch_work_patterns` | Schedule | CRUD | Read-only |
| `sch_work_pattern_details` | Schedule | CRUD | Read-only |
| `sch_work_pattern_types` | Schedule | Read + tulis via service | Read-only; Settings menulis lewat service |
| `sch_shifts` | Schedule | CRUD | Read-only |
| `sch_working_calendars` | Schedule | CRUD | Read-only via service |
| `sch_holidays` | Schedule | CRUD | Read-only via service |
| `sch_employee_shift_rosters` | Schedule | CRUD | Read-only; tulis via service |
| `employee_group_masters`, `employee_group_members` | Employee (M3) | Read; tulis via service `employeedata` | Pemilik menulis |
| `employees`, `employee_work_histories`, `employee_period_members` | Employee (M3) | Read-only | Pemilik menulis |
| `pay_periods` | Payroll (M11) | Read-only | Pemilik menulis |
| `leave_requests`, `leave_types` | Leave (M6) | Read-only | Pemilik menulis |
| `konstanta` | MasterData (M1) | Read-only via service | Pemilik menulis |
| `work_bases`, `departments` | Org (M2) | Read-only | Pemilik menulis |

**Aturan `dbpolicy`:**

- `internal/platform/dbpolicy/policy.go` menambah 7 rule `OwnerSchedule` dengan `ReadAll: true`.
- Tes memastikan Schedule tidak bisa menulis tabel Employee/Payroll/Leave/Org, dan modul lain tidak bisa menulis `sch_*` (kecuali lewat service yang tidak memakai guard ini).
- `ownerFor`/`CheckWrite` belum dipanggil di jalur produksi; M4 tetap mendaftarkan rule sebagai kontrak dan tes, mengikuti pola M2/M3.

### 5.2 Penulis lintas modul yang ditutup

| Lokasi | Tabel | Tindakan M4 |
|--------|-------|-------------|
| `internal/modules/leave/requests.go:661-677` | `sch_employee_shift_rosters` | Ganti dengan `schedule.Service.ApplyLeave`/`ClearLeave` |
| `internal/modules/settings/cekJadwal.go:462-464` | `sch_employee_shift_rosters` | Ganti dengan `UpdateRosterPattern` |
| `internal/modules/settings/cekJadwal.go:500-533` | `sch_employee_shift_rosters` | Ganti dengan `UpdateRosterExternalCode` |
| `internal/modules/settings/system_settings.go:394` | `sch_work_pattern_types` | Ganti dengan `UpdateWorkPatternType` |
| `internal/modules/schedule/groups.go:330-333` | `employee_group_members` | Ganti dengan service `employeedata` (`RemoveGroupMember`/`EnsureGroupMember`) |

### 5.3 Service kontrak Schedule

File baru `internal/modules/schedule/service.go`:

| Method | Dipakai oleh | Tujuan |
|--------|--------------|--------|
| `PeriodEmployees(periodID, workBaseID)` | internal M4; modul lain | gate Karyawan Periode |
| `RosterRange(employeeIDs, start, end)` | Attendance (M7), Reports, Payroll | baca roster terpilih deterministik |
| `CalendarForYear(year)` | Leave (M6), Attendance (M7) | kalender aktif + `weekend_days` |
| `HolidaysInRange(start, end)` | internal M4; Leave/Attendance | hari libur kalender aktif |
| `ApplyLeave(tx, input)` / `ClearLeave(tx, employeeID, leaveID)` | Leave | sinkronisasi cuti ke roster |
| `UpdateRosterPattern(tx, rosterID, patternID, actor)` | Settings | Cek Jadwal |
| `UpdateRosterExternalCode(tx, rosterID, code, actor)` | Settings | Cek Jadwal |
| `UpdateWorkPatternType(tx, id, label, description, actor)` | Settings | label tipe pola |
| `ShiftUsage(shiftID)` / `RosterUsageByExternalCode(code)` | Misc/Konstanta (opsional) | usage count tanpa query langsung |

**Aturan:** pembaca lama tetap boleh query langsung sampai modulnya dikerjakan; yang **ditutup di M4 adalah semua penulisan** dan semua pembaca baru memakai service.

### 5.4 Service konstanta

`shifts.go:26-39` membaca `konstanta` langsung. M4 menambahkan pembaca kecil `internal/platform/konstanta` (read-only: `Rows(db, group, activeOnly)` / `Options`), lalu Schedule memakai service itu. Modul lain yang masih query langsung dicatat untuk sweep G-M1/G-CORE. Bila user memilih menunda, Schedule tetap memakai query langsung dengan catatan sunset — keputusan §16.

---

## 6. RBAC M4

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go` (setelah 19 resource M1–M3):

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `work_patterns` | Pola Kerja | schedule | ✓ | ✓ | ✓ | ✓ |
| `shifts` | Shift | schedule | ✓ | ✓ | ✓ | ✓ |
| `calendars` | Kalender Kerja & Hari Libur | schedule | ✓ | ✓ | ✓ | ✓ |
| `rosters` | Roster & Penugasan | schedule | ✓ | ✓ | ✓ | — |

**Alasan `rosters` tanpa D:** tidak ada route hapus roster; perubahan baris memakai U. `manage rosters` lama tetap memetakan `ScopeAll`, tetapi D dimask oleh `SanitizeScope` karena resource tidak mengizinkannya.

**Tes katalog:** `TestResourceCatalogCount` (`internal/auth/rbac_v2_test.go:173-183`) berubah dari 19 menjadi 23; tambah `TestM4ResourceCatalog` yang mengunci 4 resource dan scope mask-nya.

### 6.2 Pemetaan permission lama

Pemetaan generik `PermissionScopes` sudah benar; **tidak perlu `explicitScopes` baru**:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view work patterns` / `manage work patterns` | `work_patterns` V / All |
| `view shifts` / `manage shifts` | `shifts` V / All |
| `view calendars` / `manage calendars` | `calendars` V / All |
| `view rosters` / `generate rosters` / `import rosters` / `manage rosters` | `rosters` V / C / C / All |

Migrasi memakai `cmd/migrate-scopes -preserve-existing` (default). Tidak ada permission retired baru. Setelah katalog bertambah, dry-run harus 0 `unknown`; resource M4 baru muncul sebagai baris yang ditambahkan.

### 6.3 Guard per route

| Kelompok route | Guard |
|----------------|-------|
| `GET /work-patterns` | `RequireView("work_patterns")` |
| `POST /work-patterns` | `RequireCreate("work_patterns")` |
| `POST /work-patterns/{id}/details` | `RequireCreate("work_patterns")` |
| `PUT /work-patterns/{id}` | `RequireUpdate("work_patterns")` |
| `DELETE /work-patterns/{id}/details/group` | `RequireDelete("work_patterns")` |
| `DELETE /work-patterns/{id}` | `RequireDelete("work_patterns")` |
| `GET /shift-families`, `GET /shifts` | `RequireView("shifts")` |
| `POST /shifts` | `RequireCreate("shifts")` |
| `PUT /shifts/{id}` | `RequireUpdate("shifts")` |
| `DELETE /shifts/{id}` | `RequireDelete("shifts")` |
| `GET /calendars` | `RequireView("calendars")` |
| `POST /calendars` | `RequireCreate("calendars")` |
| `PUT /calendars/{id}` | `RequireUpdate("calendars")` |
| `DELETE /calendars/{id}` | `RequireDelete("calendars")` |
| `POST /calendars/{id}/holidays` | `RequireCreate("calendars")` |
| `PUT /calendars/{id}/holidays/{holiday_id}` | `RequireUpdate("calendars")` |
| `DELETE /calendars/{id}/holidays/{holiday_id}` | `RequireDelete("calendars")` |
| `GET /roster`, `/roster/employees`, `/work-pattern-assignments`, `/work-pattern-groups` | `RequireView("rosters")` |
| `POST /roster/generate`, `/roster/import` | `RequireCreate("rosters")` |
| `POST /roster/override`, `/roster/update-cuti` | `RequireUpdate("rosters")` |
| `POST /work-pattern-assignments` | `RequireUpdate("rosters")` |
| `POST /work-pattern-groups/bulk-update` | `RequireUpdate("rosters")` |

**Middleware:** `RequireManagementReadOnly` dipasang pada group `/api/schedule` setelah `RequireAuth`. `RequireRole("superadmin")` tidak dipakai di Schedule; semua aksi diatur scope.

**Konsumen lintas modul:** `GET /work-patterns` dipakai halaman Attendance. Setelah guard `work_patterns` V aktif, role yang membuka pengaturan Attendance harus punya `work_patterns` V. Verifikasi role setelah migrasi; bila ada role attendance tanpa V work patterns, tambahkan lewat User Management atau gunakan `RequireAnyScope("work_patterns", View, "attendance", View)` saat resource attendance dibuat di M7.

### 6.4 Migrasi scope

1. Tambah 4 resource ke `catalog.go`; update tes jumlah katalog.
2. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — pastikan resource M4 muncul, `unknown=0`.
3. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
4. Uji role: superadmin, HR, management, user V-only, user tanpa V.
5. Baris `permission_scopes` yang sudah diatur manual tidak boleh tertimpa (`-preserve-existing`).

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu, route, dan halaman Schedule tidak tampil; akses langsung → home |
| `V = true`, `C/U/D = false` | Halaman tampil; tombol Tambah/Edit/Hapus/Generate/Import/Simpan **disabled** dengan tooltip |
| Management | GET 200; semua mutasi backend 403; tombol disabled |
| Superadmin | Semua resource V+C+U+D (D roster dimask) |
| Halaman aksi | Route memakai `meta.scope = create` (generate/import) atau `update` (detail/assignment/group) |

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

| Route | `meta.resource` | `meta.scope` | Catatan |
|-------|-----------------|--------------|---------|
| `/admin/schedule/work-patterns` | `work_patterns` | view | |
| `/admin/schedule/work-patterns/:id/details` | `work_patterns` | view | Tombol simpan/hapus disabled bila U/D false |
| `/admin/schedule/shifts` | `shifts` | view | |
| `/admin/schedule/calendars` | `calendars` | view | |
| `/admin/schedule/calendars/:id` | `calendars` | view | |
| `/admin/schedule/roster` | `rosters` | view | |
| `/admin/schedule/roster/generate` | `rosters` | create | |
| `/admin/schedule/roster/import` | `rosters` | create | Hapus/redirect bila tidak dipakai |
| `/admin/schedule/pengelolaan-pola-kerja` | `rosters` | update | |
| `/admin/schedule/group-pola-kerja` | `rosters` | update | |
| `/admin/attendance/roster` | — | — | Redirect ke `/admin/schedule/roster` atau hapus |

### 7.2 Menu

- Sidebar Admin Schedule memakai `resource` + `canView`:
  - Jadwal Umum → `rosters`
  - Pola & Jadwal Kerja → `work_patterns`
  - Shift → `shifts`
  - Buat Jadwal → `rosters` + `canCreate` (bukan `manage rosters`)
- **Kalender** dipindah dari grup Data Master ke grup Jadwal Kerja agar satu modul satu menu.
- Item yang tidak punya menu (Import, Assignment, Group) tetap dibuka dari tombol halaman; tombolnya mengikuti scope.
- Sidebar Supervisor tidak diubah di M4 (Fase 2).

### 7.3 Gap UI dan tindakan

| ID | Temuan | Tindakan |
|----|--------|----------|
| M4-U1 | Halaman Schedule tidak memakai `usePermission`/resource | Ganti ke `canView/canCreate/canUpdate/canDelete` |
| M4-U2 | Shifts hanya `isReadOnly` | Tombol CRUD mengikuti `shifts` C/U/D |
| M4-U3 | WorkPatterns Index hanya `isReadOnly`; Group memakai `view rosters` | Tombol pola mengikuti `work_patterns`; Group mengikuti `rosters` |
| M4-U4 | Details memaksa read-only keluar | Hapus redirect; disable tombol simpan/hapus |
| M4-U5 | Calendars memakai `manage calendars` | Tombol mengikuti `canCreate/Update/Delete('calendars')` |
| M4-U6 | Roster Index aksi tulis hanya `isReadOnly` | Override/update cuti mengikuti `canUpdate('rosters')`; import `canCreate` |
| M4-U7 | Groups/Assignments memakai `manage rosters` | Simpan mengikuti `canUpdate('rosters')` |
| M4-U8 | Import Roster tanpa cek permission dan shift tidak dimuat | Route meta `create`; panggil `fetchShifts` bila halaman dipertahankan |
| M4-U9 | Template download masih `alert` | Pakai endpoint template CSV; sembunyikan bila endpoint ditunda |
| M4-U10 | Menu Buat Jadwal memakai `manage rosters` | Ganti resource/scope |
| M4-U11 | Kalender di grup Data Master | Pindah ke Jadwal Kerja |
| M4-U12 | Route `/admin/attendance/roster` duplikat tanpa menu | Redirect ke roster Schedule; catat sunset |
| M4-U13 | Halaman Import Roster tidak tertaut | Putuskan: hapus dan pakai modal, atau tautkan dari Roster |

### 7.4 Pola tombol

- V-only: tombol tetap dirender tetapi `disabled`, dengan tooltip "Tidak punya izin".
- No-V: menu dan route tidak dirender; akses langsung diarahkan ke home.
- Management: semua tombol mutasi disabled.
- Superadmin: semua tombol tampil.

---

## 8. Dead Code / Dead Route M4

| ID | Temuan | Bukti | Tindakan | Risiko |
|----|--------|-------|----------|--------|
| M4-C1 | `/admin/attendance/roster` duplikat | `router/index.js:201` | Redirect ke `/admin/schedule/roster`; catat sunset | Rendah |
| M4-C2 | Halaman Import Roster tidak tertaut | `router/index.js:257` | Hapus route+halaman, atau tautkan dari Roster | Rendah–sedang |
| M4-C3 | Import Roster tidak memuat shift | `Roster/Import.vue:148` | Perbaiki bila halaman dipertahankan | Rendah |
| M4-C4 | Template download simulasi | `Roster/Import.vue:270-272` | Endpoint CSV nyata atau sembunyikan | Rendah |
| M4-C5 | `sch_work_pattern_types` ditulis Settings | `system_settings.go:394` | Service tulis Schedule | Sedang |
| M4-C6 | `DayName` diisi dua kali | `patterns.go:41-46` | Bersihkan | Rendah |
| M4-C7 | Kode shift soft-deleted memblokir kode baru | `shifts.go:315-323` | Query unik hanya non-deleted | Rendah |
| M4-C8 | Hapus kalender meninggalkan hari libur | `calendars.go:193-213` | Cascade soft-delete | Sedang |
| M4-C9 | Hari libur di luar tahun/tipe bebas | `calendars.go:217-263` | Validasi tahun + tipe | Rendah |
| M4-C10 | Duplikat roster | `types.go:234-255` | Dedupe + unique index + upsert | Sedang–tinggi (data) |
| M4-C11 | `getRoster` memuat semua baris | `roster.go:126-137` | Filter per employee; tampilkan semua anggota periode | Sedang (perilaku UI) |
| M4-C12 | `override`/`update-cuti` tanpa work base | `roster_write.go:349-504,508-664` | Tambah `work_base_id` + validasi | Sedang |
| M4-C13 | Assignment mengosongkan sel walau pola sama | `roster_write.go:759-808` | Skip bila sama | Sedang (data) |
| M4-C14 | Import memakai OR NIP/employee_code | `import.go:178-179` | `domain.EmployeeByReference` | Rendah |
| M4-C15 | Details memaksa read-only keluar | `Details.vue:256-258` | Hapus redirect | Rendah |
| M4-C16 | Menu/route permission tidak sinkron | `Sidebar.vue:29,70`; router | Samakan resource/scope | Rendah |
| M4-C17 | Schedule UPDATE langsung `employee_group_members` | `groups.go:330-333` | Service `employeedata` | Sedang |
| M4-C18 | `bindWorkBase` tidak cek aktif/deleted | `roster_write.go:14-50` | Validasi | Rendah |
| M4-C19 | Gate periode duplikat | `util.go:283-314` | `domain.PeriodMembers` | Sedang |
| M4-C20 | Hari libur tidak difilter kalender | `roster_write.go:246-254`; `import.go:137-144` | Service kalender | Sedang |
| M4-C21 | `employee_type` tidak divalidasi terhadap tipe | `patterns.go:131-138` | Validasi create/update | Rendah |
| M4-C22 | Route Supervisor memakai endpoint Core | `web/src/Pages/Supervisor/Schedule/**` | Catat untuk Fase 2; tidak diubah | — |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/api-paths.json`/log akses, konfirmasi tidak ada klien mobile/desktop, tambah route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 9. Paket Kerja M4

| ID | Pekerjaan | Output | Acceptance |
|----|-----------|--------|------------|
| M4-01 | Baseline & verifikasi inventaris | `docs/inventaris-m4-schedule.md`: route matrix, tabel, permission, pemakai lintas modul, kandidat dead/gap | Semua route punya resource/guard; semua tabel punya pemilik; kandidat terverifikasi |
| M4-02 | RBAC catalog, migrasi, guard backend | 4 resource; guard V/C/U/D; management RO; update tes katalog; `migrate-scopes` dry-run/apply | V-only GET 200/mutasi 403; no-V 403; management GET 200/mutasi 403; dry-run 0 unknown |
| M4-03 | Ownership, dbpolicy, service kontrak | 7 rule `OwnerSchedule`; `schedule.Service`; baca konstanta via service; hapus UPDATE langsung group | Tes dbpolicy lulus; tidak ada write `sch_*` dari luar; tidak ada write tabel Employee dari Schedule |
| M4-04 | Shift & keluarga kode | Validasi kode non-deleted, delete guard, snapshot fallback, RBAC | CRUD shift lulus; hapus shift terpakai 422; kode bisa dipakai ulang setelah hapus |
| M4-05 | Pola kerja, siklus, tipe pola | Validasi tipe/day_type/shift; transaksi detail; delete guard; service tipe pola | Siklus invalid ditolak; hapus pola terpakai 422; Settings menulis lewat service |
| M4-06 | Kalender & hari libur | Kalender aktif per tahun; validasi tahun/tipe/duplikat; cascade delete; service | Kalender+libur CRUD lulus; hapus kalender menghapus libur; roster memakai libur kalender aktif |
| M4-07 | Roster baca & membership | `domain.PeriodMembers`; tampilkan semua anggota; filter per employee; work base valid | Non-member tidak tampil/tidak bisa ditulis; grid memuat anggota periode; work base invalid 422 |
| M4-08 | Roster tulis & integrasi | Upsert; unique index; generate/override/assignment/import/update-cuti; service Leave/Settings | Generate/override/import/assignment lulus; tidak ada duplikat; cuti approve/cancel sinkron; Cek Jadwal lewat service |
| M4-09 | Frontend RBAC, menu, orphan, template | `meta.resource`/`scope`; sidebar; tombol disabled; redirect orphan; template CSV/hidden | Build lulus; V-only disabled; no-V menu hilang; route orphan beres |
| M4-10 | Tes, cleanup, dokumentasi, G-M4 | Unit/integration/route tests; docs; checklist gate | `go test`, `go vet`, `gofmt`, `npm run build`, permission test lulus; route matrix 100%; docs selesai |

### 9.1 Urutan dan dependency

```
M4-01
  ├── M4-02 RBAC ───────────────┐
  ├── M4-03 Ownership/service ──┤
  │        ├── M4-04 Shift      │
  │        ├── M4-05 Pattern    │
  │        ├── M4-06 Calendar   │
  │        ├── M4-07 Roster read│
  │        └── M4-08 Roster write
  └─────────────────────────────┤
                                M4-09 Frontend
                                  └── M4-10 Cleanup/Tests/Docs/Gate
```

- M4-02 dan M4-03 boleh paralel setelah M4-01.
- M4-08 bergantung pada M4-06 (libur) dan M4-07 (membership).
- M4-09 baru mengaktifkan guard frontend setelah M4-02 dan migrasi scope siap.
- M4-10 terakhir setelah route stabil.

---

## 10. Migrasi dan Skrip

### 10.1 Skrip SQL (aditif, butuh persetujuan)

`scripts/2026-12-05-m4-schedule-integrity.sql`:

1. **Laporan duplikat roster** `(employee_id, date)` — harus diperiksa sebelum unique index.
2. **Laporan orphan roster:** `shift_id`/`work_pattern_id` menunjuk baris non-deleted yang tidak ada; `leave_id` menunjuk cuti yang tidak ada.
3. **Laporan hari libur:** duplikat `(working_calendar_id, date)`, tanggal di luar tahun kalender, dan hari libur milik kalender yang sudah dihapus.
4. **Laporan usage:** shift/pola yang dipakai roster, untuk konfirmasi delete guard.
5. **Unique index** `sch_employee_shift_rosters (employee_id, date)` setelah duplikat dibersihkan (backup + hapus baris duplikat; bukan soft-delete).
6. **Unique index** `sch_holidays (working_calendar_id, date)` setelah duplikat dibersihkan.
7. **Index pendukung:** roster `(date)`, `(work_pattern_id)`, `(leave_id)`; shift `(work_pattern_id, external_code)`; detail `(work_pattern_id, name)`.
8. Tidak ada DROP TABLE/kolom.

**Catatan:** unique index roster memakai `(employee_id, date)` tanpa `deleted_at`. Karena aplikasi tidak mendukung soft-delete roster, baris duplikat harus dihapus permanen setelah backup. Bila user tidak setuju menghapus permanen, alternatifnya generated column `active_day_key` (MySQL 8) — keputusan §16.

### 10.2 Migrasi scope

1. Tambah 4 resource di `catalog.go`.
2. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
3. Periksa bagian `added`, `skipped`, `unknown`, `retired`; pastikan 0 unknown.
4. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Uji role HR, management, V-only, no-V.

### 10.3 Urutan operasional

1. Backup DB.
2. Jalankan skrip integrity bagian laporan; periksa duplikat/orphan.
3. Jika bersih (atau setelah dedupe disetujui), pasang unique index.
4. Deploy backend + frontend.
5. Jalankan `migrate-scopes` dry-run → apply.
6. Uji login superadmin, HR, management, V-only; buka Shift, Pola Kerja, Kalender, Roster, Generate, Import.
7. Uji approve/cancel cuti → roster; uji Cek Jadwal Settings.
8. Uji generate/import/override/assignment pada satu periode uji.

### 10.4 Rollback

| Skenario | Tindakan |
|----------|----------|
| Scope M4 salah | Perbaiki lewat User Management atau `permission_scopes`; superadmin bypass |
| Migrasi menimpa baris manual | `-preserve-existing` mencegah; restore dari backup |
| Unique index gagal | Jangan pasang; perbaiki duplikat, ulangi |
| Service cuti bermasalah | Kembalikan pemanggil Leave ke implementasi lama sementara, dengan catatan; data tidak berubah |
| Service Cek Jadwal bermasalah | Kembalikan Settings ke UPDATE lama sementara; catat sunset |
| Kalender cascade menghapus libur | Restore dari backup; pesan konfirmasi frontend wajib |
| Index menyebabkan query lambat | Index tambahan bersifat aditif; drop index bila perlu |

---

## 11. Rencana Tes

### 11.1 Unit

- `auth.PermissionScopes`: 4 resource M4 + mapping generik.
- `SanitizeScope`: `rosters` D dimask; resource M4 lain penuh.
- `ApplyScopePolicy`: management V-only, superadmin bypass, user override.
- Route test: 28 route terdaftar dengan guard resource yang benar; route mati tidak terdaftar.
- Shift: kode unik non-deleted; validasi jam; delete guard; snapshot fallback.
- Pola kerja: validasi `employee_type`, `day_type`, `shift_id`, `day_number`; transaksi grup; delete guard.
- Kalender: validasi tahun/tipe/duplikat; `weekend_days` default; cascade delete; `HolidaysInRange` hanya kalender aktif.
- Roster: `pickRoster`/`groupRosterPicks`; upsert (insert/update/restore); unique key; assignment no-op; cycle index dengan cuti.
- Import: `domain.EmployeeByReference` NIP → employee_code; resolusi shift Sabtu; placeholder hanya dengan pola.
- Service: `ApplyLeave`/`ClearLeave` (baris ada/tidak ada, pola tidak diketahui); `UpdateRosterPattern`; `UpdateWorkPatternType`.
- Work base: valid/inactive/deleted; membership per base.

### 11.2 Matriks route × role

| Resource | V-only GET | V-only mutasi | Tanpa V | Management | Superadmin |
|----------|------------|---------------|---------|------------|------------|
| `work_patterns` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `shifts` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `calendars` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 |
| `rosters` | 200 | 403 | 403 | GET 200; mutasi 403 | 200 (D dimask) |

### 11.3 Integrasi (gate `HRIS_M4_IT=1`)

- Generate roster: anggota periode berhasil; non-member 422; workday tanpa shift 422; pola tanpa `employee_type` 422.
- Generate dengan cuti: baris cuti tetap; siklus tetap maju.
- Override: hari kerja tanpa shift 422; hari off 200; tanggal di luar periode 422.
- Import: NIP ditemukan; NIP kosong fallback `employee_code`; non-member dilewati dengan error; Sabtu half-day; libur `L`.
- Assignment: pola sama tidak mengosongkan sel; pola berbeda mengosongkan shift tetapi mempertahankan cuti.
- Update cuti: approve/cancel Leave → baris roster dibuat/dibersihkan; `roster/update-cuti` idempoten.
- Cek Jadwal Settings: ganti pola/kode lewat service; respons sama.
- Duplikat: generate/import/override bersamaan tidak membuat dua baris; unique index menolak.
- Kalender: hapus kalender menghapus libur; generate memakai libur kalender aktif; hari libur di luar tahun ditolak.
- RBAC: V-only, no-V, management, superadmin pada endpoint perwakilan.
- Table guard: Schedule tidak menulis tabel Employee/Payroll/Leave; Leave/Settings tidak menulis `sch_*` langsung (tes service).
- Work base: invalid/inactive 422; membership work base lain 422.

### 11.4 Frontend

- `npm run build` lulus.
- `node --test src/utils/permissionScopes.test.js` lulus.
- V-only: tombol Tambah/Edit/Hapus/Generate/Import/Simpan disabled di semua halaman Schedule.
- No-V: menu dan route Schedule tidak tampil; akses langsung diarahkan ke home.
- Management: semua tombol mutasi disabled.
- Details Pola Kerja bisa dibuka V-only; tombol simpan/hapus disabled.
- Menu Kalender ada di grup Jadwal Kerja; Buat Jadwal mengikuti `canCreate('rosters')`.
- Route `/admin/attendance/roster` redirect; route Import dihapus atau tertaut.
- Template roster mengunduh file nyata atau tombol disembunyikan.
- Tidak ada route orphan Schedule yang tersisa.

### 11.5 Regresi

```bash
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

- Tes Attendance/Leave/Settings yang menyentuh roster harus tetap lulus setelah service dipakai.
- `cmd/routedump` dibandingkan dengan matriks route M4.
- Smoke test Core lama tetap lulus.

---

## 12. Risiko dan Mitigasi

| Risiko | Mitigasi |
|--------|----------|
| Perubahan Leave/Settings meregresi approval/Cek Jadwal | Service mempertahankan bentuk input/output; tes integrasi Leave/Settings; rollback call site |
| Unique index gagal karena data duplikat | Laporan lebih dulu; backup; hapus duplikat hanya setelah persetujuan; index tidak dipasang bila kotor |
| Menghapus duplikat permanen | Backup wajib; alternatif generated column `active_day_key`; keputusan user |
| RBAC membuat pengaturan Attendance tidak bisa memuat work patterns | Dry-run role; pastikan role attendance punya `work_patterns` V; `RequireAnyScope` saat M7 |
| Grid roster menampilkan semua anggota memperbesar respons | Pagination/filter departemen sudah ada; batasi bulan; ukur performa |
| Assignment no-op mengubah perilaku lama | Justru mencegah kehilangan shift; tes eksplisit; pesan konfirmasi diperbarui |
| Delete guard membuat user tidak bisa menghapus pola/shift | Sediakan `is_active=0`; pesan menjelaskan usage |
| Cascade delete kalender menghapus libur | Konfirmasi frontend menyebut jumlah libur; transaksi; backup |
| Work base wajib memutus halaman Supervisor yang tidak mengirim | Supervisor belum diaktifkan; Admin frontend mengirim; catat untuk Fase 2 |
| Service cuti berbeda dari implementasi lama | Tes approve/cancel/create-row; bandingkan hasil update-cuti |
| `migrate-scopes` menimpa pengaturan manual | `-preserve-existing` default; dry-run; backup |
| Scope creep ke Attendance/Payroll | Non-goal §2.2; M4 hanya menutup write dan menyediakan service |

---

## 13. Definition of Done M4 (G-M4)

**Catatan 5 Desember 2026:** verifikasi gate M4 ditunda dan digabung ke G-CORE. Checklist ini menjadi verifikasi akhir Core, bukan blocker untuk lanjut M5.

- `go build ./...`, `go vet ./...`, `gofmt` bersih.
- Route matrix M4 100% terisi: resource, V/C/U/D, status.
- V-only: GET 200; semua mutasi 403.
- Tanpa V: semua endpoint M4 403.
- Management: GET 200; semua mutasi 403.
- 7 tabel `sch_*` terdaftar `OwnerSchedule`; tidak ada penulisan `sch_*` dari luar Schedule; Schedule tidak menulis tabel Employee kecuali lewat service `employeedata`.
- Semua roster ditulis untuk anggota Karyawan Periode; non-member 422.
- Unique `(employee_id, date)` aktif; tidak ada duplikat; semua penulis upsert.
- Kalender aktif per tahun, hari libur valid, cascade delete, dan service kalender dipakai roster.
- Shift/pola terpakai tidak bisa dihapus; `is_active` menjadi jalur nonaktif.
- Leave approve/cancel dan Settings Cek Jadwal memakai service Schedule.
- Frontend memakai resource V/C/U/D; route/menu orphan beres; template roster nyata atau disembunyikan.
- Dead route/handler/komponen M4 tidak tersisa; pengecualian punya catatan sunset.
- Dokumentasi M4 diperbarui.

---

## 14. Keputusan yang Diminta

| # | Keputusan | Usulan | Dampak bila disetujui |
|---|-----------|--------|------------------------|
| D1 | Nama/jumlah resource RBAC | 4 resource: `work_patterns`, `shifts`, `calendars`, `rosters`; `rosters` tanpa D | Matriks User Management bertambah 4 baris |
| D2 | Menutup write Leave/Settings | M4 mengubah call site Leave dan Settings agar memakai service Schedule | Approval cuti dan Cek Jadwal tetap berjalan, tetapi kode dua modul disentuh |
| D3 | Hapus kalender | Cascade soft-delete hari libur; validasi tahun/tipe/duplikat | Hari libur tidak lagi yatim; konfirmasi hapus berubah |
| D4 | Hapus shift/pola terpakai | Blokir 422; gunakan `is_active = 0` | User tidak bisa menghapus data yang dipakai roster |
| D5 | Isi grid roster | Tampilkan semua anggota Karyawan Periode, termasuk yang belum punya baris | Grid lebih lengkap; respons lebih besar |
| D6 | Halaman Import Roster standalone | Hapus halaman + route; pertahankan modal di Roster/Index; template dipindah ke modal | Satu jalur import; route orphan hilang |
| D7 | Route `/admin/attendance/roster` | Redirect ke `/admin/schedule/roster`, catat sunset | Bookmark lama tetap berfungsi |
| D8 | Template import | Endpoint CSV `NIP,WP,1..31`; tombol nyata | Tidak ada lagi tombol `alert`; format CSV bisa dibuka Excel |
| D9 | Pembaca `konstanta` | Bangun `internal/platform/konstanta` read-only di M4 | Menutup query langsung Schedule; modul lain menyusul di G-M1 |
| D10 | Perbaikan kalender Leave (K-01) | Service disediakan M4; konsumen Leave diperbaiki di M6 | M4 tidak menyentuh logika cuti; bug Sabtu selesai di M6 |

**Catatan:** bila user tidak berkeberatan, usulan D1–D10 dipakai sebagai keputusan final di §15 dan eksekusi dimulai.

---

## 15. Keputusan Final (5 Desember 2026)

| # | Keputusan | Status |
|---|-----------|--------|
| D1 | 4 resource RBAC: `work_patterns`, `shifts`, `calendars`, `rosters`; `rosters` tanpa D | Disetujui & dieksekusi |
| D2 | Penulisan Leave/Settings ke `sch_*` ditutup lewat service Schedule | Disetujui & dieksekusi |
| D3 | Hapus kalender ikut menghapus hari libur; validasi tahun/tipe/duplikat | Disetujui & dieksekusi |
| D4 | Hapus shift/pola terpakai diblokir; gunakan `is_active = 0` | Disetujui & dieksekusi |
| D5 | Grid roster menampilkan semua anggota Karyawan Periode | Disetujui & dieksekusi |
| D6 | Halaman Import Roster standalone dihapus; import tetap di modal Roster/Index; template dipindah ke modal | Disetujui & dieksekusi |
| D7 | Route `/admin/attendance/roster` di-redirect ke roster Schedule | Disetujui & dieksekusi |
| D8 | Template import CSV `NIP,WP,1..31` lewat endpoint nyata | Disetujui & dieksekusi |
| D9 | Pembaca `konstanta` read-only `internal/platform/konstanta` | Disetujui & dieksekusi |
| D10 | Perbaikan K-01 (Sabtu) di Leave dikerjakan di M6 memakai service kalender M4 | Disetujui; ditunda ke M6 |

---

## 16. Hasil Implementasi M4

**Branch:** `m4-schedule` (dibuat dari `master` d339625).

### 16.1 RBAC dan kepemilikan

- `internal/auth/catalog.go` — 4 resource Schedule; `TestResourceCatalogCount` menjadi 23.
- `internal/modules/schedule/module.go` — seluruh guard memakai `RequireView/Create/Update/Delete`; `RequireManagementReadOnly` dipasang pada group; route template import ditambahkan.
- `internal/platform/dbpolicy/policy.go` — 7 tabel `sch_*` terdaftar `OwnerSchedule` + `ReadAll`.
- `internal/auth/m4_scopes_test.go` — mapping generik, katalog, dan sanitasi `rosters` tanpa D.

### 16.2 Service dan penulisan lintas modul

- `internal/modules/schedule/service.go` — `PeriodEmployees`, `RosterRange`, `WeekendDays`, `HolidaysInRange`, `ApplyLeave`, `ClearLeave`, `UpdateRosterPattern`, `UpdateRosterExternalCode`, `UpdateWorkPatternType`, `upsertRosterRow`.
- Leave (`requests.go`) memakai `schedule.Service.ApplyLeave`/`ClearLeave`; Settings (`cekJadwal.go`, `system_settings.go`) memakai service Schedule.
- `schedule/groups.go` tidak lagi UPDATE `employee_group_members` langsung; memakai `employeedata.Service.RemoveGroupMembers`.
- `internal/platform/konstanta` — pembaca read-only; Schedule tidak lagi query `konstanta` langsung.

### 16.3 Shift, pola kerja, kalender

- Shift: kode unik hanya non-deleted; delete guard menghitung roster + detail pola; roster memakai snapshot `shift_code` bila shift terhapus.
- Pola kerja: validasi `employee_type` terhadap `sch_work_pattern_types`, `day_type` enum, shift wajib untuk hari kerja, `day_number` unik, simpan siklus dalam transaksi, delete guard.
- Kalender: hari libur wajib di tahun kalender, tipe tervalidasi, duplikat ditolak, hapus kalender men-soft-delete hari liburnya dalam transaksi; tanggal libur yang dihapus dapat ditambahkan kembali dengan restore baris lama.
- Roster generate/import memakai `HolidaysInRange` (kalender aktif), bukan query semua `sch_holidays`.

### 16.4 Roster

- Gate Karyawan Periode dipusatkan pada `domain.PeriodMembers`; gate work-history overlap dihapus.
- Grid roster menampilkan semua anggota periode dan hanya memuat baris untuk ID tersebut.
- Work base wajib dan harus aktif untuk generate/import/override/update-cuti/assignment/group bulk.
- Semua penulis roster memakai upsert; assignment pola yang sama tidak lagi mengosongkan sel.
- Integrasi cuti hanya membuat baris baru di dalam pay period dan untuk anggota Karyawan Periode; baris yang sudah ada tetap diperbarui.
- Import memakai `domain.EmployeeByReference` (NIP → employee_code) dan route template CSV.
- `scripts/2026-12-05-m4-schedule-integrity.sql` — laporan duplikat/orphan + unique index roster dan hari libur + index pendukung.

### 16.5 Frontend

- Route Schedule memakai `meta.resource`/`meta.scope`; `/admin/attendance/roster` redirect.
- Sidebar Schedule memakai resource/scope; Kalender pindah ke grup Jadwal Kerja; Buat Jadwal memakai `canCreate('rosters')`.
- Tombol Shift, Pola Kerja, Kalender, Roster, Assignment, dan Group mengikuti V/C/U/D; halaman Detail tidak lagi memaksa read-only keluar.
- Halaman Import Roster standalone dihapus; modal Roster/Index mendapat unduhan template CSV.

### 16.6 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus (termasuk tes baru `internal/modules/schedule`, `internal/auth`, `dbpolicy`).
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npm run build` di `web/` — lulus.
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- Review independen branch: 3 temuan Important diperbaiki — unique index hari libur vs baris soft-deleted (laporan/validasi/restore), transaksi per karyawan pada generate/assignment, dan upsert roster atomik `ON DUPLICATE KEY UPDATE`; temuan Minor dicatat di ledger.

### 16.7 Langkah operasional yang belum dijalankan (butuh DB)

1. Backup DB.
2. Jalankan `scripts/2026-12-05-m4-schedule-integrity.sql`; periksa laporan duplikat/orphan.
3. Setelah backup dan persetujuan, bersihkan duplikat roster; jalankan ulang skrip untuk memasang unique index.
4. Jalankan `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`; pastikan `unknown=0`.
5. Jalankan `go run ./cmd/migrate-scopes -apply -preserve-existing`.
6. Uji login superadmin, HR, management, V-only; buka Shift, Pola Kerja, Kalender, Roster, Generate, Assignment, Group.
7. Uji approve/cancel cuti → roster dan Cek Jadwal Settings.
8. Verifikasi gate M4 penuh tetap digabung ke G-CORE.

**Catatan:** M4 tidak menyentuh engine/tabel/route Supervisor, tidak mengubah definisi karyawan aktif (SCH-01), dan tidak menambah DSN/pool kedua.
