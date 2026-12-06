# Rencana Teknis M6 — Leave (Cuti)

**Tanggal:** 6 Desember 2026
**Induk:** `docs/rencana_pengerjaan_upgrade_v2.md` §10A
**Status:** **rencana — menunggu review user sebelum eksekusi.**
**Prasyarat:** M2 Org (work base), M3 Employee (`employees`, `employee_work_histories`, `employee_profiles`, `employee_period_members`), dan M4 Schedule (`sch_working_calendars`, `sch_holidays`, `sch_employee_shift_rosters`) selesai; RBAC V/C/U/D, `dbpolicy`, `pagesettings`, dan pola service kontrak sudah ada. M5 Kasbon selesai dan tidak menjadi prasyarat fungsional Cuti.
**Dasar:** `docs/inventaris-m6-leave.md`, `docs/laporan-bug-modul-cuti.md`, `docs/rencana-modul-m5-kasbon.md` §5–§6 dan §16, `docs/inventaris-m5-kasbon.md`, `docs/rencana-modul-m4-schedule.md` §5–§6 dan §16, `docs/inventaris-m4-schedule.md`, `docs/rencana-modul-m3-employee.md` §5–§6 dan §16, `docs/inventaris-m3-employee.md`, `docs/rencana-modul-m2-org.md`.
**Prinsip:** Core sudah ada. M6 adalah perbaikan kepemilikan tabel, penerapan RBAC V/C/U/D, penutupan query/tulis lintas modul, perbaikan integritas saldo/pengajuan/periode, penyelesaian 43 temuan `laporan-bug-modul-cuti.md`, dan pembersihan — **bukan** pembangunan ulang UI atau perubahan skema.
**Gate:** verifikasi gate M2/M3/M4/M5/M6 tetap **ditunda dan digabung ke G-CORE** (keputusan 5 Desember 2026). Implementasi M6 tetap diselesaikan dan di-commit; checklist G-M6 dijalankan pada verifikasi akhir Core.
**Larangan:** tidak menyentuh engine/tabel/route Supervisor; tidak mengubah definisi karyawan aktif (SCH-01); tidak menambah DSN/pool kedua; **tidak ada perubahan skema** tabel cuti; tidak mengubah desain UI di luar RBAC dan perbaikan yang disebut dokumen ini; tidak menghapus data historis tanpa persetujuan.

---

## 0. Ringkasan Keputusan (usulan)

1. **Empat resource RBAC:** `leave` (operasional pengajuan/saldo/ledger/kalender/rekap/ekspor), `leave_types` (jenis cuti), `leave_settings` (kebijakan, periode, pengaturan modul, adjustment, close/calibrate/normalize), `leave_quota` (preview/generate kuota). Pemetaan permission lama memakai pemetaan generik yang sudah ada; tidak ada `explicitScopes` baru.
2. **Satu sumber otorisasi:** seluruh route cuti memakai `RequireView/Create/Update/Delete` atau `RequireAnyScope`; group memakai `RequireManagementReadOnly`; `RequirePermission` dihapus dari modul cuti.
3. **Kepemilikan tabel:** tambah 8 rule `OwnerLeave` di `dbpolicy` dengan `ReadAll: true`; `system_settings` group `leave` sudah dimiliki `OwnerLeave`; page key `admin.leave` sudah ada dan dipertahankan.
4. **Saldo hanya untuk `balance_type = decrement`.** Jenis `none`/`increment` tidak menulis usage, tidak dihitung saldo, dan tidak diproses saat close. 931 baris usage lama untuk jenis non-decrement **tidak dihapus otomatis**; dikecualikan dari perhitungan dan dilaporkan.
5. **Periode `closed` bersifat immutable.** Approve/reject/cancel/change/import/adjustment/generate/edit tidak boleh mengubah periode closed. Satu-satunya jalur menutup periode adalah `recap-period`; `PUT /periods/{id}` tidak menerima `status=closed`. Tidak ada fitur reopen di M6.
6. **Carry forward/expiry diperbaiki:** `auto_carry_forward_on_close=false` tidak lagi menghanguskan sisa secara otomatis; carry/expiry manual disediakan; expiry bawaan kedaluwarsa dijalankan oleh scheduler dan/atau aksi manual.
7. **Lampiran diverifikasi di server:** submit tidak lagi mempercayai `has_attachment`; approve menolak 422 bila dokumen wajib tidak benar-benar tersimpan.
8. **Fitur change-request di-retire:** route/handler/model dihapus karena tidak ada UI dan 0 baris; tabel diberi sunset, tidak di-drop di M6.
9. **Normalize/Calibrate dibatasi:** Normalize hanya memindahkan pengajuan yang seluruh rentangnya di dalam periode target dan menghitung ulang `sisa_cuti`; Calibrate hanya untuk jenis `decrement`, dalam satu transaksi, dengan hitungan ulang setelah commit.
10. **Kontrak baca untuk Attendance/Payroll:** `leave.ReadService` menyediakan cuti disetujui per rentang, izin per tanggal, tipe cuti, dan saldo; Payroll memakai service untuk saldo slip dan cuti tidak dibayar; Attendance (M7) memakai service yang sama.
11. **Kalender memakai kontrak Schedule:** `WeekendDays(year)`, `HolidaysInRange(start,end)`, dan roster/pattern dari `schedule.Service`; hardcode Sabtu dihapus (K-01).
12. **Data historis read-only:** skrip M6 hanya laporan. Perbaikan data (931 baris non-decrement, 3 pengajuan 0 hari, periode 3 closed) menunggu keputusan terpisah.
13. **Gate M6 digabung ke G-CORE.** M6 tidak menunggu gate M2–M5 dijalankan lebih dulu.

---

## 1. Tujuan M6

1. Menetapkan **kepemilikan tabel Cuti**: 8 tabel milik Leave; tabel Employee/Schedule/Payroll/Org hanya dibaca.
2. Menerapkan **RBAC V/C/U/D** pada 49 route cuti dan menghapus `RequirePermission` di modul ini.
3. Menegakkan **management view-only** pada seluruh route cuti.
4. Menutup **query/tulis lintas modul**: Schedule lewat service; notifikasi tetap platform; service baca disediakan untuk Attendance/Payroll.
5. Menjadikan **ledger dan saldo konsisten**: hanya jenis `decrement`, error insert tidak ditelan, saldo negatif tidak ter-debit dua kali.
6. Menjadikan **periode cuti immutable setelah closed** dan menutup semua jalur bypass carry/expiry.
7. Memperbaiki **pengajuan dan approval**: bulk ID, validasi periode, revalidasi saat approve, jumlah hari, lampiran, import, nomor dokumen.
8. Memperbaiki **kalender** agar memakai kalender kerja Schedule (Sabtu bukan akhir pekan default).
9. Memperbaiki **halaman Settings/Balances/Recap/Ledger/Cancellations** dan semua gap UX yang tercatat.
10. Menghapus **dead code/dead route/dead permission** M6 dan mencatat setiap pengecualian.
11. Menyediakan **service kontrak Cuti** untuk Attendance (M7), Payroll (M11), dan Reports (M12).
12. Menyelesaikan **tes, dokumentasi, dan checklist G-M6**.

---

## 2. Ruang Lingkup

### 2.1 In scope

| Area | Isi |
|------|-----|
| Jenis & kebijakan | CRUD jenis cuti, kebijakan, pengaturan modul |
| Periode cuti | CRUD periode, close, carry forward, expiry, normalisasi |
| Pengajuan | Create, update, approve, reject, cancel, bulk, import, print, dokumen, tanggal masuk |
| Saldo & ledger | Baca saldo, riwayat mutasi, adjustment, kalibrasi, perhitungan saldo |
| Kuota | Preview dan generate cuti tahunan, anniversary notifier |
| Kalender | Kalender tim/perusahaan, hari kerja, hari libur |
| Rekap & ekspor | Rekap periode, ekspor Excel/PDF |
| RBAC & ownership | 4 resource, guard V/C/U/D, management RO, `dbpolicy`, migrasi scope |
| Work base | Validasi work base, cakupan karyawan per periode/work base |
| Kontrak modul | `leave.ReadService`; Payroll berhenti query langsung untuk saldo/cuti tidak dibayar |
| Frontend | `meta.resource`, sidebar, tombol disabled, perbaikan form/tabel/UX |
| Pembersihan | Change-request, route lama, permission lama, script path |
| Dokumentasi | Inventaris, rencana, hasil implementasi, catatan operasional |

### 2.2 Out of scope

| Area | Pemilik / jadwal |
|------|------------------|
| Engine Supervisor, route/tabel Supervisor | Setelah G-CORE; `manage supervisor leave settings` tetap deferred |
| Modul Attendance (M7) selain pemakaian service baca | M7 |
| Modul Payroll (M11) selain penggantian query saldo/cuti tidak dibayar | M11 |
| Dashboard/Reports (M12) yang membaca tabel cuti | M12; M6 hanya menyediakan service |
| Definisi karyawan aktif (SCH-01) | Setelah Core stabil |
| Penambahan/perubahan kolom atau index tabel cuti | **Tidak ada perubahan skema** |
| Self-service pengajuan oleh karyawan | Sudah ditutup 4 Des 2026 (P-01); tidak dihidupkan kembali |
| Multi-cabang | Tidak didukung (satu instance = satu cabang) |
| Redesign UI di luar RBAC/bugfix | Tidak dilakukan |
| Perbaikan data historis otomatis | Keputusan D8; skrip M6 read-only |

---

## 3. Inventaris dan Koreksi

Acuan angka: `docs/inventaris-m6-leave.md` — **49 registrasi route (39 path unik)**, **8 halaman Admin + 5 Supervisor**, **9 permission lama**, **8 tabel milik M6**, **0 baris `permission_scopes` cuti**, **12 berkas pembaca lintas modul**, **18 kandidat dead/gap**, dan temuan data pada salinan DB lokal.

**Koreksi/temuan yang mengubah rencana:**

| Temuan | Verifikasi | Dampak |
|--------|------------|--------|
| Resource cuti belum ada di katalog | `catalog.go` 24 resource; `permission_scopes` 0 baris cuti | M6-02 menambah 4 resource; migrasi kumulatif M3–M6 |
| Sebagian besar saldo negatif berasal dari usage non-decrement | 931 baris `usage` untuk `balance_type none/increment` | M6-03 membatasi ledger ke `decrement`; data lama dikecualikan |
| Periode 3 closed tetapi saldo +1.016 | `leave_periods` + `employee_leaves` | Close lama tidak berjalan; jangan diubah otomatis |
| 3 pengajuan approved 0 hari | request `1624`, `1625`, `1667` (tanggal Minggu) | Approve harus menolak 0 hari (P-04) |
| `Ledger.Post` menelan semua error | `ledger.go:95-98` | Semua pemanggil harus memeriksa error (X-02) |
| `AccrualService.Seed` membuang error transaksi | `accrual.go:80-96` | Generate bisa melaporkan sukses palsu (G-02) |
| `PUT /periods` menerima `status=closed` | `handlers_settings.go:518-523` | Bypass carry/expiry (G-03) |
| Change-request 0 baris & tanpa UI | tabel + grep frontend | Retire (P-10) |
| Kalender hardcode Sabtu | `handlers_misc.go:402` vs `resolver.go:29-32` | K-01 |
| Form create jenis/kebijakan tidak lengkap | `Settings.vue:305-306` vs `handlers_settings.go:164-176,325-337` | T-01/T-02 |
| Bulk mengirim objek | `DataTable.vue:269-288` | X-01 |
| `api.delete` tidak ada | `Generate.vue:509` | G-01 |
| Payroll query langsung saldo/cuti | `payslip.go:290-351`; `gaji.go:1091-1125` | M6-06 service |
| Tidak ada route test cuti | package hanya 5 test | M6-07 |

---

## 4. Prinsip Data dan Aturan Bisnis

### 4.1 Periode cuti dan cakupan karyawan

- Periode cuti (`leave_periods`) adalah **periode kuota**, bukan `pay_periods`. Satu instance dapat punya beberapa periode; hanya satu berstatus `active`.
- Rentang periode tidak boleh tumpang tindih. Validasi create/update menolak overlap.
- **Cakupan karyawan** untuk daftar/saldo/kalender adalah karyawan non-deleted yang punya penempatan (`employee_work_histories`) yang beririsan dengan rentang periode; bila work base dipilih, penempatan harus di work base itu.
- **Cakupan generate kuota** mengikuti aturan yang sudah ada: karyawan non-deleted yang menjadi anggota `employee_period_members` pada `pay_periods` yang beririsan dengan periode cuti, ditambah filter work base bila dipilih.
- Leave tidak menambahkan gate `employee_period_members` pada pembuatan pengajuan; gate-nya adalah karyawan valid + aturan kebijakan. Ini disengaja karena periode cuti tidak sama dengan periode gaji.
- Work base **wajib valid** bila dikirim; untuk tulis (generate) work base harus `deleted_at IS NULL AND is_active = 1`; untuk baca, work base nonaktif masih boleh dibaca untuk histori.

### 4.2 Jenis cuti dan kebijakan

- Jenis cuti (`leave_types`) memiliki `balance_type`: `decrement` (mengurangi kuota), `increment` (menambah catatan, bukan kuota), `none` (tidak memakai kuota).
- **Hanya `decrement` yang punya saldo.** Jenis `none`/`increment` tetap boleh punya pengajuan dan hari, tetapi tidak menulis `employee_leaves` dan tidak muncul di Saldo Cuti.
- Kebijakan (`leave_policies`) per jenis: entitlement, accrual method, min service, carry forward mode/limit/expiry, allow negative.
- Satu jenis boleh punya beberapa kebijakan historis; yang dipakai adalah baris aktif dengan `id` terkecil (perilaku sekarang dipertahankan). M6 tidak mengubah model versi kebijakan.
- Form Settings mengirim field yang benar: `day_count_basis`, `applicable_gender`, `is_active`, `accrual_method`, `carry_forward_mode`, `min_service_months`, `accrual_days_per_month`, `max_carry_forward_days`, `carry_forward_expiry_months`.

### 4.3 Model ledger dan saldo

- `employee_leaves.amount` bertanda: positif menambah saldo, negatif mengurangi.
- `Balance(employee, type, period)` = `SUM(amount)` baris non-deleted **untuk jenis `decrement` saja**.
- `Available` = saldo − `pending` (`leave_requests.status='pending'` dengan `days_requested`).
- Hanya transisi berikut yang menulis ledger:
  - `accrual` saat generate;
  - `initial` saat kalibrasi;
  - `usage` saat approve/pengajuan langsung approved;
  - `adjustment` saat koreksi/pembatalan;
  - `carry_forward` saat carry;
  - `expiry` saat hangus.
- **Tidak ada `usage` untuk jenis non-decrement.** `settleApproval` harus memeriksa `typ.consumesBalance()` sebelum memanggil `PostUsage`.
- `Ledger.Post` mengembalikan `(*EmployeeLeave, error)`. Hanya duplicate-key (`1062`) yang dianggap idempoten (`nil, nil`); error lain dikembalikan dan transaksi dibatalkan.
- `Ledger.Debit`/`Credit` menormalkan tanda. Pemanggil tidak boleh mengirim nilai negatif ke `Debit`; saldo negatif ditangani eksplisit.
- `amount_after` diisi setelah insert. Bila terjadi error, transaksi dibatalkan.
- Unique `idempotency_key` tetap menjadi penjaga terakhir; `Post` memeriksa dulu, lalu INSERT, lalu duplicate-key.

### 4.4 Pengajuan dan approval

- Status: `pending → approved/rejected`, `approved → cancelled`, `pending → cancelled`. Tidak ada reopen.
- **Submit:**
  - jenis cuti harus ada dan aktif;
  - periode harus ada dan tidak closed;
  - setiap hari dalam rentang harus berada di dalam periode (P-03): `period.covers(start) && period.covers(end)`; bila produk ingin mendukung lintas periode, pengajuan harus dipecah — **tidak** didukung di M6;
  - `daysCharged > 0`; rentang tanpa hari kerja ditolak (0 hari);
  - aturan saldo, plafon, masa kerja, gender, notice, backdated, lampiran;
  - `has_attachment` dari klien **tidak dipercaya**. Bila jenis mewajibkan lampiran, request tetap boleh dibuat sebagai `pending`, tetapi tidak boleh di-approve sampai `leave_documents` benar-benar ada.
- **Approve:**
  - status harus `pending`; periode tidak closed;
  - revalidasi seluruh aturan `AssertAllowed` dengan dokumen yang benar-benar tersimpan (P-04);
  - hitung ulang `summary`, update `days_requested`, `days_calendar`, `days_working` sebelum posting (P-05);
  - tolak 0 hari;
  - `PostUsage` hanya untuk `decrement`;
  - tulis nomor dokumen sekali dan simpan;
  - apply roster lewat `schedule.Service.ApplyLeave`.
- **Reject:** status pending, periode tidak closed; hapus hari; tidak menyentuh saldo.
- **Cancel:**
  - status `pending` atau `approved`; periode tidak closed;
  - pending: hapus hari, tidak menyentuh saldo;
  - approved: hapus hari, posting reversal (`adjustment` positif) dengan idempotency key; hitung ulang `sisa_cuti`;
  - bersihkan roster lewat service.
- **Bulk:** payload `ids` wajib array angka. Frontend mengirim `selectedIds.map(x => x.id)`. Backend menolak elemen non-numerik dengan 422 yang jelas, dan memperlakukan `conflicts` sebagai kegagalan item (P-06).
- **Nomor dokumen:** pengajuan pending dicetak dengan label `DRAFT`; nomor final dibuat dan disimpan saat approve. Tidak ada nomor yang berubah-ubah (P-08).

### 4.5 Lampiran

- `GET /requests/{id}/documents` mengembalikan dokumen non-deleted.
- `POST /requests/{id}/documents` menyimpan metadata + file. Bila upload file gagal, request tetap ada tetapi tidak bisa di-approve.
- `DELETE /documents/{id}` soft-delete; hanya `leave` D.
- Approve memeriksa `hasDocuments(req.ID)` untuk jenis yang mewajibkan lampiran; bila kosong → 422 dengan pesan yang menyebut unggah dokumen.
- Frontend menampilkan peringatan persisten pada baris pengajuan yang belum punya dokumen wajib.

### 4.6 Import

- Preview dan commit hanya untuk periode **non-closed** (P-07).
- Import tetap memakai resolver hari kerja yang sama; Sabtu/Minggu/libur dilewati.
- Commit menjalankan validasi saldo minimal (kecuali ada opsi eksplisit “izinkan melewati batas” dengan audit — **tidak** diaktifkan di M6).
- Baris yang tanggalnya sudah dipakai dilewati, bukan menggagalkan seluruh file.
- Import tidak boleh membuat request 0 hari.

### 4.7 Close, carry forward, dan expiry

- `recap-period` adalah **satu-satunya** jalur menutup periode. `PUT /periods/{id}` hanya boleh mengubah nama, tanggal, dan `is_carry_forward`; `status` hanya boleh `active`/`recap`, tidak `closed`.
- Saat `Close`:
  - proses hanya baris `decrement` dengan saldo ≠ 0;
  - saldo positif: bila `auto_carry_forward_on_close=true`, carry sebesar allowance kebijakan ke periode berikutnya, lalu expiry sisanya; bila `false`, **tidak** carry dan **tidak** expiry otomatis (sisa tetap tercatat sampai aksi manual);
  - saldo negatif: **tidak** didebit dua kali. Bila ada periode berikutnya, pindahkan saldo negatif sebagai entri `carry_forward` bernilai negatif; bila tidak ada, biarkan dan catat di `recap_notes` sebagai “saldo minus dibawa” (keputusan D4);
  - tulis `closed_at`, `closed_by`, `recap_notes`.
- Aksi manual (D4):
  - `POST /api/v1/leave/carry-forward/run` — jalankan carry untuk periode tertentu ke periode berikutnya, idempoten per employee/type/next period.
  - `POST /api/v1/leave/carry-forward/expire` — panggil `ExpireStaleCarryForward`; juga dipanggil scheduler harian.
- `ExpireStaleCarryForward` hanya menghanguskan sisa bawaan yang belum terpakai, bukan seluruh saldo.

### 4.8 Generate kuota

- `generate-quota` hanya untuk periode non-closed.
- `Seed` mengembalikan error; handler membatalkan respons sukses bila transaksi gagal (G-02).
- Karyawan yang sudah punya entri `accrual` untuk jenis+periode dilewati (`hasAccrualFor`), bukan berdasarkan saldo (G-06 sudah benar).
- Generate tidak menulis usage; hanya `accrual`.
- `is_generated` di-set setelah commit berhasil.

### 4.9 Kalender

- Hari kerja/libur memakai `schedule.Service.WeekendDays(year)` dan `HolidaysInRange(start,end)`; Sabtu **bukan** akhir pekan default (K-01).
- Rentang maksimum 62 hari; di luar itu 422 (K-04).
- `mode=team` wajib work base; `mode=company` hanya untuk pemegang `leave` V (seluruh pemakai `view leave` adalah back-office; tidak ada self-service).
- Frontend `Calendar.vue` memakai `is_weekend` dari API dan memperbaiki navigasi bulan (`setDate(1)` sebelum `setMonth`) (K-02).

### 4.10 Adjustment, normalize, calibrate

- **Adjustment:** hanya jenis `decrement`; tolak hasil akhir negatif kecuali `allow_negative_balance`; batas wajar ±365 hari per aksi; alasan wajib; periode non-closed; catat pelaku (S-02).
- **Normalize:** hanya memindahkan request yang **seluruh rentangnya** berada di periode target; pindahkan usage/reversal terkait; hitung ulang `sisa_cuti`; kembalikan pratinjau jumlah sebelum eksekusi; tidak memindahkan accrual/initial (S-01).
- **Calibrate:** hanya jenis `decrement` (default CT); satu transaksi; error dipropagasi; setelah commit hitung ulang saldo dan `sisa_cuti`; tidak menghapus accrual/initial; UI menampilkan konfirmasi destruktif.
- Keduanya dijaga `leave_settings` U, bukan `leave` U.

### 4.11 Change request

- Fitur change-request tidak dipakai dan tidak punya UI. M6 **me-retire** route `GET /change-requests`, `POST /requests/{id}/change`, `POST /change-requests/{id}/approve`, `POST /change-requests/{id}/reject`, handler, dan model.
- Tabel `leave_change_requests` tidak di-drop di M6; diberi catatan sunset. Drop dilakukan setelah G-CORE bila tidak ada klien.

### 4.12 Data historis

- M6 tidak mengubah baris historis secara otomatis.
- Skrip integritas read-only melaporkan: 931 usage non-decrement, 3 approved 0 hari, periode 3 closed dengan saldo, request `1512`, dan temuan lain.
- Bila user ingin perbaikan data, dibuat skrip terpisah dengan backup dan persetujuan (D8).

---

## 5. Kepemilikan Tabel dan Kontrak Modul

### 5.1 Tabel dan pemilik

| Tabel | Pemilik | Hak M6 | Hak modul lain |
|-------|---------|--------|----------------|
| `leave_types` | Leave | CRUD | Read-only |
| `leave_policies` | Leave | CRUD | Read-only |
| `leave_periods` | Leave | CRUD | Read-only |
| `leave_requests` | Leave | CRUD | Read-only |
| `leave_request_days` | Leave | CRUD | Read-only |
| `leave_documents` | Leave | CRUD | Read-only |
| `leave_change_requests` | Leave (sunset) | Read-only/no route | Read-only |
| `employee_leaves` | Leave | CRUD | Read-only; Payroll/Attendance via service |
| `system_settings` group `leave` | Leave | Read/tulis group | Row owner sudah ada |
| `employees`, `employee_profiles`, `employee_work_histories`, `employee_period_members` | Employee (M3) | Read-only | Pemilik menulis |
| `pay_periods` | Payroll (M11) | Read-only | Pemilik menulis |
| `sch_*` | Schedule (M4) | Read via service | Pemilik menulis |
| `users` | Org (M2) | Read-only (FK audit) | Pemilik menulis |
| `notifications` | Platform | Tulis lewat INSERT IGNORE (perilaku lama) | Platform |

**Aturan `dbpolicy`:**

- Tambah 8 rule `OwnerLeave` + `ReadAll: true` untuk tabel cuti.
- Tes memastikan:
  - Leave boleh menulis semua tabel cuti.
  - Payroll/Employee/Org/Schedule/Attendance tidak boleh menulis tabel cuti.
  - Leave tidak boleh menulis `employees`, `employee_work_histories`, `employee_period_members`, `pay_periods`, `sch_*` (kecuali lewat service).
  - Modul lain boleh membaca tabel cuti (`ReadAll`).

### 5.2 Penulis lintas modul

| Lokasi | Tabel | Tindakan M6 |
|--------|-------|-------------|
| `requests.go:663-683` | `sch_employee_shift_rosters` | Sudah via `schedule.Service`; M6 verifikasi dan tambah tes |
| `notify.go:104-111` | `notifications` | Tetap; tabel platform, bukan cuti |
| Selain itu | — | **Tidak ada** penulis baru |

### 5.3 Service kontrak Cuti

File baru `internal/modules/leave/read_service.go`:

```go
type ApprovedDay struct {
    EmployeeID int64
    Date       string
    Code       string
    Category   string
    Portion    float64
}

type TypeRef struct {
    ID          int64
    Code        string
    Name        string
    Category    string
    BalanceType string
    IsPaid      bool
}

type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService
func (s *ReadService) ApprovedDaysInRange(employeeIDs []int64, start, end string) ([]ApprovedDay, error)
func (s *ReadService) ApprovedPermit(employeeID int64, date, code string) (bool, error)
func (s *ReadService) Types() ([]TypeRef, error)
func (s *ReadService) TypeByCode(code string) (*TypeRef, error)
func (s *ReadService) ActivePeriod() (*LeavePeriod, error)
func (s *ReadService) PeriodForDate(date string) (*LeavePeriod, error)
func (s *ReadService) Balance(employeeID, typeID, periodID int64) (float64, error)
func (s *ReadService) BalancesForPeriod(periodID int64, employeeIDs []int64) (map[int64]float64, error)
func (s *ReadService) UnpaidLeaveDays(employeeID int64, start, end string) (int, error)
```

**Aturan:**

- Semua method mengembalikan error DB; tidak ada error yang ditelan.
- `Balance`/`BalancesForPeriod` hanya menjumlahkan jenis `decrement`.
- Service tidak menulis; penulisan tetap di handler/service domain.
- Attendance (M7) memakai `ApprovedDaysInRange`, `ApprovedPermit`, `Types`.
- Payroll memakai `Balance`/`BalancesForPeriod` untuk saldo slip dan `UnpaidLeaveDays` untuk cuti tidak dibayar.
- Reports/Dashboard tetap membaca langsung sampai M12.

### 5.4 Payroll: penggantian query langsung

| Lokasi | Tindakan | Perilaku |
|--------|----------|----------|
| `payroll/payslip.go:290-351` | Ganti dengan `leave.ReadService` (periode aktif/CT + saldo) | Angka sama untuk CT `decrement`; tidak lagi menjumlahkan jenis non-decrement |
| `payroll/gaji.go:1091-1125` | Ganti dengan `UnpaidLeaveDays` | Perhitungan hari cuti tidak dibayar dipertahankan |
| `payroll` lain | Tidak diubah | `pay_records` tetap milik Payroll |

### 5.5 Kontrak Schedule

Leave memakai `schedule.Service` untuk:

- `WeekendDays(year)` — kalender, menggantikan query langsung `sch_working_calendars`.
- `HolidaysInRange(start,end)` — resolver dan kalender, menggantikan query langsung `sch_holidays`.
- `RosterRange`/pattern — bila resolver membutuhkan pola kerja; minimal `WeekendDays` dan `HolidaysInRange`.
- `ApplyLeave`/`ClearLeave` — sudah dipakai.

### 5.6 Page settings

- `admin.leave` sudah terdaftar → `dbpolicy.OwnerLeave` (`pagesettings/registry.go:76`).
- Tidak ada page key baru. Tes registry memastikan `admin.leave.settings` tetap milik Leave.

---

## 6. RBAC M6

### 6.1 Katalog resource

Tambahan pada `internal/auth/catalog.go` (setelah 24 resource M1–M5):

| Resource | Label UI | Modul | V | C | U | D |
|----------|----------|-------|---|---|---|---|
| `leave` | Cuti | leave | ✓ | ✓ | ✓ | ✓ |
| `leave_types` | Jenis Cuti | leave | ✓ | ✓ | ✓ | ✓ |
| `leave_settings` | Kebijakan & Periode Cuti | leave | ✓ | ✓ | ✓ | ✓ |
| `leave_quota` | Generate Kuota Cuti | leave | ✓ | ✓ | — | — |

**Alasan:**

- `leave` D diperlukan untuk `DELETE /documents/{id}`; `manage leave` lama memetakan All.
- `leave_types` dan `leave_settings` punya route create/update/delete.
- `leave_quota` hanya punya preview (V) dan generate (C); tidak ada update/delete.
- `manage supervisor leave settings` tetap memetakan `supervisor_leave_settings` (deferred, out of scope).

**Tes katalog:** `TestResourceCatalogCount` berubah dari 24 menjadi **28**; tambah `TestM6ResourceCatalog` yang mengunci 4 resource dan mask-nya.

### 6.2 Pemetaan permission lama

Pemetaan generik `PermissionScopes` sudah menghasilkan resource yang tepat; **tidak perlu `explicitScopes` baru**:

| Permission lama | Resource + scope |
|-----------------|------------------|
| `view leave` | `leave` V |
| `export leave` | `leave` V (aksi `export` → View) |
| `manage leave` | `leave` All |
| `approve leave` | `leave` U |
| `cancel leave` | `leave` U |
| `generate leave quota` | `leave_quota` C (+V dari `LegacyScopes`) |
| `manage leave types` | `leave_types` All |
| `manage leave settings` | `leave_settings` All |
| `manage supervisor leave settings` | `supervisor_leave_settings` All (deferred) |

Tidak ada permission di-retire di M6. Fitur change-request yang di-retire tidak punya permission tersendiri.

**Dampak role setelah migrasi:**

| Role | Efektif |
|------|---------|
| `superadmin` | katalog penuh |
| `hrmanager` | `leave` All, `leave_types` All, `leave_settings` All, `leave_quota` V+C |
| `hrbranch` | `leave` All, `leave_quota` V+C |
| `hr_ast` | `leave` V |
| `hrb_ast` | `leave` V |
| `manajemen` | `leave` V |
| `management` (English) | — (grant V manual bila diperlukan) |
| `adm_manager` | — |

### 6.3 Guard per route

| Route/kelompok | Guard |
|----------------|-------|
| `GET /module-settings` | `RequireView("leave_settings")` |
| `PUT /module-settings` | `RequireUpdate("leave_settings")` |
| `GET /types` | `RequireAnyResourceScope(leave V, leave_types V, leave_settings V)` |
| `POST /types` | `RequireCreate("leave_types")` |
| `PUT /types/{type}` | `RequireUpdate("leave_types")` |
| `DELETE /types/{type}` | `RequireDelete("leave_types")` |
| `GET /policies` | `RequireAnyResourceScope(leave V, leave_settings V, leave_quota V)` |
| `POST/PUT/DELETE /policies` | `RequireCreate/Update/Delete("leave_settings")` |
| `GET /periods` | `RequireAnyScope("leave", View, "leave_settings", View, "leave_quota", View)` |
| `POST/PUT/DELETE /periods` | `RequireCreate/Update/Delete("leave_settings")` |
| `GET /requests`, `/requests/{id}`, `/requests/{id}/print`, `/requests/{id}/documents` | `RequireView("leave")` |
| `POST /requests`, `/requests/import/preview`, `/requests/import` | `RequireCreate("leave")` |
| `PUT /requests/{id}`, `PATCH /requests/{id}/tanggal-masuk` | `RequireUpdate("leave")` |
| `POST /requests/{id}/approve`, `/reject`, `/cancel` | `RequireUpdate("leave")` |
| `POST /requests/bulk-approve`, `/bulk-reject`, `/bulk-cancel` | `RequireUpdate("leave")` |
| `POST /requests/approve-print` | `RequireAnyScope("leave", Create, Update)` |
| `POST /requests/{id}/documents` | `RequireAnyScope("leave", Create, Update)` |
| `DELETE /documents/{id}` | `RequireDelete("leave")` |
| `GET /balances`, `/employee-balance`, `/ledger` | `RequireView("leave")` |
| `POST /ledger/adjustment` | `RequireAnyScope("leave_settings", Create, Update)` |
| `GET /accrual/preview` | `RequireView("leave_quota")` |
| `POST /generate-quota` | `RequireCreate("leave_quota")` |
| `POST /recap-period`, `/calibrate`, `/normalize-period` | `RequireUpdate("leave_settings")` |
| `POST /carry-forward/run`, `/carry-forward/expire` (D4) | `RequireUpdate("leave_settings")` |
| `GET /calendar` | `RequireView("leave")` |
| `GET /export/*` | `RequireView("leave")` |
| Change-request routes | **Dihapus** |

**Middleware group:**

- `d.Auth.RequireAuth`
- `auth.RequireManagementReadOnly`
- Tidak ada lagi `RequirePermission` di modul Cuti.

**Jumlah route target:** 49 baseline − 4 change-request + 2 carry-forward (bila D4 disetujui) = **47**; tanpa endpoint carry manual = **45**. Route test mengunci angka final setelah keputusan.

### 6.4 Migrasi scope

1. Tambah 4 resource ke `catalog.go`; update tes jumlah katalog 24 → 28.
2. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
   - Pastikan `unknown=0`.
   - Resource `leave`, `leave_types`, `leave_settings`, `leave_quota` muncul sebagai baris baru.
   - `deferred` tidak lagi memuat delapan permission cuti Admin; `manage supervisor leave settings` tetap deferred.
3. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
4. Periksa `permission_scopes`:
   - `hrmanager`: leave All, leave_types All, leave_settings All, leave_quota V+C.
   - `hrbranch`: leave All, leave_quota V+C.
   - `hr_ast`/`hrb_ast`/`manajemen`: leave V.
   - `management`: tidak ada baris (grant manual bila perlu).
5. Uji login superadmin, HR, `hr_ast`, `hrbranch`, `manajemen`, `management`, V-only, no-V.

**Catatan:** migrasi M3/M4/M5/M6 bersifat kumulatif. Di DB lokal saat ini hanya resource M1/M2 yang ada; satu kali `migrate-scopes` akan mengisi M3–M6 sekaligus. Tidak ada perubahan skema.

### 6.5 Perilaku UI

| Kondisi | Perilaku |
|---------|----------|
| `V = false` | Menu dan route Cuti tidak tampil; akses langsung diarahkan ke home |
| `V = true`, `C/U/D = false` | Halaman tampil; tombol Tambah/Edit/Hapus/Setujui/Generate/Simpan **disabled** dengan tooltip |
| `C = true` / `U = true` | Tombol aktif sesuai aksi |
| Management | GET 200; semua mutasi 403; tombol disabled |
| Superadmin | semua resource sesuai katalog |
| `leave_quota` V-only | Halaman Generate tampil; tombol Generate disabled |
| `leave_settings` V-only | Halaman Pengaturan/Rekap tampil; tombol simpan/tutup periode disabled |

---

## 7. Frontend dan Gap

### 7.1 Route dan resource

| Route | `meta.resource` | `meta.scope` |
|-------|-----------------|--------------|
| `/admin/leave/settings` | `leave_settings` | view |
| `/admin/leave/generate` | `leave_quota` | view |
| `/admin/leave/requests` | `leave` | view |
| `/admin/leave/cancellations` | `leave` | view |
| `/admin/leave/balances` | `leave` | view |
| `/admin/leave/recap` | `leave` | view |
| `/admin/leave/calendar` | `leave` | view |
| `/admin/leave/ledger` | `leave` | view |

- Hapus entri `leave.*` dari `ROUTE_PERMISSIONS` (`web/src/router/index.js:376-383`) dan pindahkan ke `meta.resource`/`meta.scope` pada definisi route.
- `ROUTE_PERMISSIONS` `reports.cuti` tetap `view leave` (M12 belum dimigrasikan).

### 7.2 Menu

- Sidebar Admin (`Sidebar.vue:81-93`) mengganti `permission` menjadi `resource`/`scope`:
  - Generate → `resource: 'leave_quota'`
  - Pengajuan/Pembatalan/Saldo/Rekap/Kalender/Riwayat → `resource: 'leave'`
- Pengaturan Cuti di Data Master → `resource: 'leave_settings'`.
- Sidebar Supervisor tidak diubah di M6; route tetap memakai permission lama sampai fase Supervisor.

### 7.3 Perbaikan halaman

| Halaman | Perbaikan |
|---------|-----------|
| `Settings.vue` | Default form jenis cuti: `day_count_basis:'working'`, `applicable_gender:'all'`, `is_active:true`; tambah kontrol. Default kebijakan: `accrual_method:'annual_full'`, `carry_forward_mode:'none'`; binding `requires_one_year_service`→`min_service_months`, `can_carry_forward`→`carry_forward_mode`; kolom tipe cuti pakai slot; tampilkan error validasi per field; tombol CRUD digating `leave_types`/`leave_settings` |
| `Generate.vue` | `api.destroy`; tombol CRUD periode `leave_settings`; generate `leave_quota` C; banner bila V-only; konfirmasi close menampilkan carry/expiry sebenarnya |
| `Requests.vue` | Bulk kirim ID; `isHrOrAdmin` diganti `canCreate('leave')`/`canUpdate('leave')`; filter jenis aktif; reset pagination saat periode berubah; tombol approve/reject/cancel sesuai `canUpdate('leave')`; label DRAFT untuk print pending |
| `Cancellations.vue` | Filter `status=pending,approved` di server; export PDF disambungkan; export Excel cek `res.ok`; tombol cancel `canUpdate('leave')` |
| `Balances.vue` | Export PDF disambungkan; adjustment/normalize/calibrate `canUpdate('leave_settings')`; tampilkan entitas dari accrual (S-03); sertakan baris saldo 0 yang punya entitlement |
| `Recap.vue` | Tombol tutup periode `canUpdate('leave_settings')`; narasi carry forward sesuai perilaku; tampilkan saldo negatif di bagian “Perlu perhatian” |
| `Calendar.vue` | Navigasi bulan pakai `setDate(1)`; `is_weekend` dari API; mode tim/perusahaan |
| `Ledger.vue` | Reset pending saat filter berubah; muat semua karyawan (pagination loop); label saldo jenis/periode; indikator 200 mutasi + pagination |

### 7.4 Matriks User Management

- `RolePermissionsTab.vue:180-196` — tambah grup:
  ```js
  { key: 'cuti', label: 'Cuti', resources: ['leave', 'leave_types', 'leave_settings', 'leave_quota'] },
  ```
- Resource tampil dengan checkbox V/C/U/D sesuai katalog; `leave_quota` tanpa U/D.
- Superadmin dapat memberi scope per role dan override per user.

### 7.5 Script

- `scripts/pages.json` — tidak ada route cuti yang dihapus (kecuali change-request tidak punya halaman), jadi tidak berubah.
- `scripts/api-paths.json` — hapus entri change-request bila ada; tambah endpoint carry-forward (bila D4).
- Jalankan page sweep setelah perubahan.

---

## 8. Dead Code / Dead Route M6

| ID | Temuan | Bukti | Tindakan | Risiko |
|----|--------|-------|----------|--------|
| M6-C1 | Change-request tanpa UI/0 baris | `module.go:65-69`; tabel 0 | Hapus 4 route + handler + model; tabel sunset | Rendah |
| M6-C2 | Resource cuti tidak ada di katalog | `catalog.go` | Tambah 4 resource | Rendah |
| M6-C3 | Guard `RequirePermission` | `module.go:19-90` | Ganti V/C/U/D + management RO | Sedang (akses role) |
| M6-C4 | Tidak ada route test | package leave | Tambah `module_route_test.go` | Rendah |
| M6-C5 | 8 tabel tanpa owner | `dbpolicy/policy.go` | Tambah rule `OwnerLeave` | Rendah |
| M6-C6 | Jenis nonaktif tampil | `handlers_settings.go:41-50` | Filter aktif untuk form | Rendah |
| M6-C7 | Bulk objek | `DataTable.vue:269-288` | Kirim ID; validasi backend | Sedang |
| M6-C8 | `api.delete` | `Generate.vue:509` | `api.destroy` | Rendah |
| M6-C9 | Closed period bypass | `requests.go`, `handlers_settings.go` | Guard closed | Sedang |
| M6-C10 | `Post` menelan error | `ledger.go:95-98` | Return error | Sedang |
| M6-C11 | `Seed` menelan error | `accrual.go:80-96` | Propagasi error | Sedang |
| M6-C12 | Usage non-decrement | `requests.go:647-650`; 931 baris | Hanya decrement | Sedang (angka saldo berubah) |
| M6-C13 | Negative double debit | `periods.go:137-144` | Tangani negatif | Sedang |
| M6-C14 | Kalender hardcode/query langsung | `handlers_misc.go:402`; `resolver.go` | Pakai Schedule service | Rendah |
| M6-C15 | Form Settings tidak lengkap | `Settings.vue:305-306` | Lengkapi | Rendah |
| M6-C16 | Tidak ada service baca | package leave | `ReadService` | Rendah |
| M6-C17 | Filter setelah pagination | `Cancellations.vue:261-298` | Filter server | Rendah |
| M6-C18 | Nomor dokumen pending | `print.go:211-217` | `DRAFT` | Rendah |

**Aturan penghapusan:** grep seluruh repo, cek `scripts/pages.json`/`api-paths.json`, konfirmasi tidak ada klien mobile/desktop, tambah route test yang memastikan route mati tidak terdaftar, dan catat di hasil paket kerja.

---

## 9. Paket Kerja M6

| ID | Pekerjaan | Output | Acceptance |
|----|-----------|--------|------------|
| M6-01 | Baseline & verifikasi inventaris | `docs/inventaris-m6-leave.md`: route, tabel, permission, pemakai, data, kandidat dead/gap | Semua route punya resource/guard; tabel punya pemilik; kandidat terverifikasi |
| M6-02 | RBAC catalog, guard, migrasi, ownership | 4 resource; 8 rule `OwnerLeave`; guard V/C/U/D + management RO; `RequirePermission` hilang; `migrate-scopes` dry-run/apply | V-only GET 200/mutasi 403; no-V 403; management GET 200/mutasi 403; dry-run 0 unknown |
| M6-03 | Ledger, saldo, periode | `Post` return error; `Seed` propagasi; closed guard; carry/expiry; negative close; non-decrement; normalize/calibrate | Saldo decrement benar; tidak ada usage non-decrement baru; close idempoten; closed immutable |
| M6-04 | Pengajuan, approval, import, lampiran | Bulk ID; covers; revalidasi approve; days recompute; zero-day reject; attachment; import closed/balance; document number | X-01/P-02..P-08 lulus; tidak ada approve 0 hari; lampiran wajib terverifikasi |
| M6-05 | Kalender & kontrak Schedule | `WeekendDays`/`HolidaysInRange`; K-01..K-04; resolver konsisten | Kalender = resolver untuk Sabtu/Minggu/libur; range limit |
| M6-06 | Frontend RBAC & bugfix halaman | Route/menu resource; tombol disabled; T-01..T-04; C-01..C-03; S-03/S-04; R-01..R-03; L-01..L-03; K-02 | Build lulus; V-only disabled; no-V menu hilang; form create type/policy berhasil |
| M6-07 | Service kontrak & Payroll | `leave.ReadService`; Payroll saldo/cuti tidak dibayar memakai service | Tes service vs query lama sama; tidak ada query saldo langsung di Payroll |
| M6-08 | Cleanup & dokumentasi | Hapus change-request/route lama; update inventaris + hasil; catat sunset | Tidak ada dead route/permission dalam lingkup; docs diperbarui |
| M6-09 | Tes & gate G-M6 | Unit, route, integritas, RBAC, frontend, regresi | `go test`, `go vet`, `gofmt`, `npm run build`, permission test lulus; route matrix 100% |

### 9.1 Urutan dan dependency

```
M6-01 (selesai — baseline)
  ├── M6-02 RBAC/Ownership ─────────────┐
  ├── M6-03 Ledger/Periode ─────────────┤
  │        └── M6-04 Pengajuan/Import   │
  │                 └── M6-05 Kalender  │
  └─────────────────────────────────────┤
                                        M6-06 Frontend
                                          └── M6-07 Service/Payroll
                                                └── M6-08 Cleanup/Docs
                                                      └── M6-09 Tests/Gate
```

- M6-02 dan M6-03 boleh paralel setelah M6-01.
- M6-04 bergantung pada M6-03 (ledger/close) dan M6-02 (guard).
- M6-05 bergantung pada M6-03/M6-04.
- M6-06 baru mengaktifkan resource frontend setelah katalog dan migrasi scope siap.
- M6-07 setelah service stabil; M6-08 terakhir setelah route stabil; M6-09 setelah semua paket.

---

## 10. Migrasi dan Skrip

### 10.1 Skema dan integritas

**Tidak ada perubahan skema.** Skrip baru bersifat **read-only**:

`scripts/2026-12-06-m6-leave-integrity.sql`:

1. **Duplikat** `leave_request_days (employee_id,date)` — harus kosong.
2. **Pengajuan di luar periode** — `start_date`/`end_date` di luar `leave_periods`.
3. **Pengajuan tanpa periode / periode tumpang tindih**.
4. **Approved tanpa usage yang punya hari > 0**; **usage untuk request non-approved tanpa reversal**.
5. **`days_requested` ≠ jumlah portion** (kecuali request cancelled yang harinya sudah dihapus).
6. **Approved 0 hari** — daftar.
7. **Usage per `balance_type`** — menandai 931 baris non-decrement.
8. **Saldo negatif** semua jenis dan decrement-only.
9. **Periode closed dengan saldo ≠ 0**.
10. **Pending di periode closed**.
11. **`is_generated` vs keberadaan accrual**.
12. **Orphan** `leave_documents`, `employee_leaves`, `leave_change_requests`.
13. **Counts** semua tabel dan `permission_scopes` cuti.
14. **Role grant** permission cuti vs resource target.

Tidak ada `ALTER TABLE`, `DELETE`, atau `DROP`. Bila user meminta perbaikan data, dibuat skrip terpisah dengan backup dan persetujuan (D8).

### 10.2 Migrasi scope

1. Tambah 4 resource di `catalog.go`; update `TestResourceCatalogCount` 24 → 28.
2. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`.
3. Periksa:
   - `unknown_permissions=0`.
   - `deferred` tidak lagi memuat delapan permission cuti Admin.
   - Resource cuti muncul di laporan baris baru.
4. `go run ./cmd/migrate-scopes -apply -preserve-existing`.
5. Verifikasi `permission_scopes`:
   - `hrmanager` leave All / leave_types All / leave_settings All / leave_quota V+C.
   - `hrbranch` leave All / leave_quota V+C.
   - `hr_ast`, `hrb_ast`, `manajemen` leave V.
   - `management` tanpa baris; grant manual bila perlu.
6. Uji role: superadmin, HR, management, V-only, no-V.

**Catatan:** bila langkah M3/M4/M5 belum dijalankan, jalankan sekali untuk M2–M6 secara kumulatif. `-preserve-existing` menjaga pengaturan manual.

### 10.3 Urutan operasional

1. Backup DB.
2. Jalankan skrip integritas M3/M4/M5 yang masih tertunda (bila belum) dan `scripts/2026-12-06-m6-leave-integrity.sql`; periksa laporan.
3. Bangun binary baru, lalu jalankan `migrate-scopes -dry-run -report -preserve-existing` → `-apply -preserve-existing` **sebelum** binary baru melayani trafik.
4. Deploy/start backend + frontend M6.
5. Uji login superadmin, `hrmanager`, `hrbranch`, `hr_ast`, `manajemen`, `management`, V-only, no-V.
6. Buka semua halaman cuti; uji create type/policy, submit, approve, reject, cancel, bulk, import, print, saldo, ledger, calendar, generate, close.
7. Uji periode closed: approve/cancel/import/adjustment/generate ditolak; PUT status closed ditolak.
8. Uji carry/expiry manual (bila D4) dan scheduler expiry.
9. Uji Payroll: saldo slip dan cuti tidak dibayar sama dengan sebelum M6 untuk CT `decrement`.
10. Verifikasi gate M6 penuh tetap digabung ke G-CORE.

**Peringatan urutan:** RBAC baru **tanpa fallback**. Bila binary baru sudah melayani trafik sebelum `migrate-scopes -apply`, role tanpa baris resource cuti (semua non-superadmin) akan mendapat 403 dan menu Cuti hilang sampai migrasi dijalankan. Jalankan migrasi lebih dulu, atau minta superadmin memberi scope manual lewat User Management sebelum cutover.

### 10.4 Rollback

| Skenario | Tindakan |
|----------|----------|
| Scope cuti salah | Perbaiki lewat User Management atau restore `permission_scopes` dari backup; superadmin bypass |
| Migrasi menimpa baris manual | `-preserve-existing` mencegah; restore dari backup |
| Guard baru memblokir role sah | Beri scope lewat User Management; tidak perlu rollback kode |
| Perubahan ledger membuat angka berbeda | Rollback kode handler; data tidak berubah |
| Close/carry bermasalah | Rollback kode; periode yang sudah closed tetap closed, koreksi lewat backup/restore |
| Service Payroll berbeda angka | Kembalikan sementara query lama, catat sunset; data tidak berubah |
| Change-request dihapus memutus klien | Kembalikan route satu baris; catat sunset |

---

## 11. Rencana Tes

### 11.1 Unit

- `auth.PermissionScopes`: delapan permission cuti Admin memetakan ke 4 resource.
- `auth.IsRetiredPermission`: tidak ada permission cuti baru yang retired.
- Katalog: jumlah 28; `leave`/`leave_types`/`leave_settings` All; `leave_quota` V+C.
- `SanitizeScope`: `leave_quota` D/U dimask; `leave` D dipertahankan.
- Route test: jumlah route final; change-request tidak terdaftar; trailing slash tidak ada.
- `dbpolicy`: 8 tabel cuti owner Leave; larangan tulis lintas modul.
- `pagesettings`: `admin.leave` owner Leave.
- `rules.AssertAllowed`: covers kedua ujung; 0 hari; saldo; non-decrement tidak cek saldo; attachment.
- `ledger.Post`: duplicate idempoten; error non-duplicate diteruskan; `Debit` negatif tidak menggandakan.
- `periods.Close`: saldo positif, negatif, carry, auto=false, tanpa next period.
- `accrual.Seed`: error transaksi diteruskan; hasAccrual bukan saldo.
- `resolver`/calendar: Sabtu kerja, Minggu/libur non-kerja; konsisten dengan `schedule.Service`.
- `readservice`: hasil sama dengan query lama untuk rentang/periode uji.

### 11.2 Matriks route × role

| Resource | V-only GET | V-only POST | C-only POST | U-only POST | Tanpa V | Management | Superadmin |
|----------|------------|-------------|-------------|-------------|---------|------------|------------|
| `leave` | 200 | 403 | 200 (create) | 200 (approve/cancel/update) | 403 | GET 200; POST 403 | 200 |
| `leave_types` | 200 | 403 | 200 | 200 | 403 | GET 200; POST 403 | 200 |
| `leave_settings` | 200 | 403 | 200 | 200 | 403 | GET 200; POST 403 | 200 |
| `leave_quota` | 200 | 403 | 200 (generate) | — | 403 | GET 200; POST 403 | 200 |

### 11.3 Integrasi (manual/DB, opsional `HRIS_M6_IT=1`)

- Pengajuan: submit, approve, reject, cancel; saldo dan ledger benar; 0 hari ditolak.
- Bulk: `ids` angka → sukses; `ids` objek → 422 dengan pesan jelas.
- Closed: approve/cancel/import/adjustment/generate/edit ditolak; PUT status closed ditolak.
- Lampiran: jenis wajib tanpa dokumen tidak bisa approve; setelah dokumen tersimpan bisa.
- Import: periode closed ditolak; tanggal sudah dipakai dilewati; tidak ada 0 hari.
- Periode: close dengan carry/expiry/negative; `auto=false`; manual carry/expiry idempoten.
- Non-decrement: approve tidak membuat usage; saldo tidak berubah.
- Generate: error transaksi tidak dilaporkan sukses; regenerate tidak menggandakan accrual.
- Kalender: Sabtu kerja; Minggu/libur non-kerja; range > 62 hari 422.
- Normalize: hanya request seluruh rentang di dalam periode; saldo dihitung ulang.
- Service: `ApprovedDaysInRange`, `Balance`, `UnpaidLeaveDays` sama dengan query lama.
- RBAC: V-only, no-V, management, superadmin pada semua kelompok route.

### 11.4 Frontend

- `npm run build` lulus.
- `node --test src/utils/permissionScopes.test.js` lulus.
- V-only: halaman tampil; tombol mutasi disabled.
- No-V: menu Cuti hilang; akses langsung diarahkan ke home.
- Management: halaman tampil; tombol disabled; API 403.
- Settings: create jenis cuti dan kebijakan berhasil (tidak 422); edit checkbox berefek.
- Requests: bulk approve/reject/cancel berhasil; filter jenis aktif; pagination reset.
- Cancellations: filter server; total/pagination benar.
- Balances/Recap: tombol sesuai permission; narasi carry benar; saldo negatif tampil.
- Calendar: navigasi bulan tidak melompat; Sabtu tidak merah.
- Ledger: pending reset; semua karyawan bisa dipilih; label saldo jelas.
- Generate: hapus periode berhasil; CRUD periode sesuai permission.
- Matriks User Management menampilkan grup Cuti.
- Page sweep tidak menemukan 404 baru.

### 11.5 Regresi

```bash
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

- Tes Payroll yang memakai saldo/cuti tetap lulus.
- Smoke test Core lama tetap lulus.
- `cmd/routedump` dibandingkan dengan matriks route M6.
- Tidak ada query saldo langsung di Payroll setelah M6-07.
- Tidak ada `RequirePermission` di `internal/modules/leave`.

---

## 12. Risiko dan Mitigasi

| Risiko | Mitigasi |
|--------|----------|
| Migrasi RBAC tanpa fallback memblokir role | Dry-run, backup, apply sebelum cutover; grant manual lewat User Management |
| Perubahan non-decrement membuat angka saldo berbeda | Diumumkan ke HR; 931 baris lama dilaporkan; tidak dihapus; perbandingan sebelum/sesudah |
| Closed period guard memblokir koreksi | Prosedur koreksi lewat periode aktif/backup; reopen tidak disediakan di M6 |
| Carry/expiry mengubah saldo | Tes negatif/positif/auto=false; konfirmasi UI menampilkan angka |
| Saldo negatif close | Ditangani eksplisit; tidak double debit; dicatat di `recap_notes` |
| Lampiran wajib memblokir approval lama | Hanya jenis yang memang mewajibkan; UI menampilkan dokumen yang kurang |
| Service Payroll mengubah angka | Bandingkan peta lama vs baru; hanya `decrement` |
| Change-request dihapus memutus klien | Grep frontend/script; route test; sunset |
| Normalize/Calibrate destruktif | Batasi, transaksi, konfirmasi, hitung ulang setelah commit |
| Work base nonaktif | Frontend hanya aktif; backend validasi untuk tulis |
| Scope creep ke Attendance/Payroll/Reports | Non-goal §2.2; M6 hanya service baca dan penggantian query saldo |
| `migrate-scopes` menimpa pengaturan manual | `-preserve-existing` default; dry-run; backup |

---

## 13. Definition of Done M6 (G-M6)

**Catatan 6 Desember 2026:** verifikasi gate M6 ditunda dan digabung ke G-CORE. Checklist ini menjadi verifikasi akhir Core, bukan blocker untuk lanjut M7.

- `go build ./...`, `go test ./...`, `go vet ./...`, `gofmt` bersih.
- Route matrix M6 100% terisi: jumlah route final, resource, V/C/U/D, status.
- V-only: GET 200; semua mutasi 403.
- Tanpa V: semua endpoint cuti 403.
- Management: GET 200; semua mutasi 403.
- 8 tabel cuti terdaftar `OwnerLeave`; tidak ada penulisan dari modul lain; Leave tidak menulis tabel Employee/Schedule/Payroll/Org.
- Saldo hanya `decrement`; tidak ada usage baru untuk non-decrement; `Ledger.Post` meneruskan error non-duplicate.
- Periode closed immutable; carry/expiry/negative close benar; `PUT` tidak bisa `closed`.
- Pengajuan/approval/import/lampiran/bulk/nomor dokumen sesuai §4.
- Kalender memakai `schedule.Service`; Sabtu bukan akhir pekan default.
- Service baca tersedia; Payroll memakai service untuk saldo/cuti tidak dibayar; Attendance dapat memakai kontrak.
- Frontend memakai `resource`/`scope`; menu, route, tombol, dan matriks User Management sesuai.
- Change-request dan route/permission mati dihapus; pengecualian punya catatan sunset.
- Skrip integritas read-only dijalankan; temuan dicatat; tidak ada perubahan data otomatis.
- Dokumentasi M6 diperbarui (`inventaris`, `rencana` §15–§16, catatan operasional).

---

## 14. Keputusan yang Diminta

| # | Keputusan | Usulan | Dampak bila disetujui |
|---|-----------|--------|-----------------------|
| D1 | Bentuk resource RBAC | 4 resource: `leave`, `leave_types`, `leave_settings`, `leave_quota`; pemetaan generik | Matriks User Management menambah 4 baris; granularitas setara permission lama |
| D2 | Kepemilikan tabel | 8 rule `OwnerLeave` + `ReadAll`; page key `admin.leave` tetap | Kontrak dbpolicy bertambah; tes diperbarui |
| D3 | Saldo non-decrement | Hanya `decrement` menulis/membaca saldo; 931 baris lama dikecualikan, tidak dihapus | Angka Saldo Cuti berubah (negatif palsu hilang); data historis utuh |
| D4 | Carry/expiry | `auto=false` tidak menghanguskan; tambah endpoint manual carry/expiry; scheduler expiry | Dua route baru; saldo periode berubah sesuai kebijakan; butuh uji |
| D5 | Saldo negatif saat close | Carry negatif ke periode berikutnya bila ada; bila tidak, catat “saldo minus dibawa” | Tidak ada double debit; perlu keputusan akuntansi |
| D6 | Lampiran | Request pending boleh dibuat; approve wajib dokumen nyata | Pengajuan tanpa dokumen tidak bisa disetujui; UX unggah harus jelas |
| D7 | Change-request | Retire route/handler/model; tabel sunset | 4 route hilang; tidak ada klien yang terdampak |
| D8 | Data historis | Skrip read-only; tidak ada perbaikan otomatis | 931 usage non-decrement, 3 approved 0 hari, periode 3 tetap apa adanya; perbaikan terpisah bila diminta |
| D9 | Normalize/Calibrate | Normalize hanya rentang penuh + recalc; Calibrate hanya decrement + transaksi | Fitur tetap ada; perilaku lebih aman |
| D10 | Payroll | Saldo slip dan cuti tidak dibayar memakai `leave.ReadService` | Payroll tidak query langsung; angka CT `decrement` sama |
| D11 | Scoping baca | `view leave` = back-office (semua data); kalender `company` hanya untuk pemegang V; tidak ada self-service | Tidak ada perubahan akses karyawan; dokumen X-04/K-03 diterima sebagai kebijakan |
| D12 | Gate M6 | Verifikasi G-M6 digabung ke G-CORE | Implementasi selesai dan di-commit tanpa menunggu verifikasi gate penuh |

**Catatan:** bila user tidak berkeberatan, usulan D1–D12 dipakai sebagai keputusan final di §15 dan eksekusi dimulai. Jika ada keberatan, diskusikan dulu; jangan mengubah kode sebelum keputusan dicatat.

---

## 15. Keputusan Final (6 Desember 2026)

User menyetujui D1–D12 pada 6 Desember 2026. Keputusan final:

| # | Keputusan | Status |
|---|-----------|--------|
| D1 | 4 resource: `leave`, `leave_types`, `leave_settings`, `leave_quota`; pemetaan generik | Disetujui & dieksekusi |
| D2 | 8 rule `OwnerLeave` + `ReadAll`; `admin.leave` tetap | Disetujui & dieksekusi |
| D3 | Hanya `decrement` menulis/membaca saldo; 931 baris lama dikecualikan, tidak dihapus | Disetujui & dieksekusi |
| D4 | `auto=false` tidak menghanguskan; endpoint manual carry/expiry + scheduler | Disetujui & dieksekusi |
| D5 | Saldo negatif di-carry sebagai entri negatif bila ada periode berikutnya; bila tidak, dicatat di `recap_notes` | Disetujui & dieksekusi |
| D6 | Request pending tetap dibuat; approve wajib dokumen nyata | Disetujui & dieksekusi |
| D7 | Retire change-request; tabel sunset | Disetujui & dieksekusi |
| D8 | Skrip read-only; tidak ada perbaikan data otomatis | Disetujui & dieksekusi |
| D9 | Normalize hanya rentang penuh + recalc; Calibrate hanya decrement + transaksi | Disetujui & dieksekusi |
| D10 | Payroll memakai `leave.ReadService` | Disetujui & dieksekusi |
| D11 | `view leave` = back-office; tidak ada self-service | Disetujui & dieksekusi |
| D12 | Verifikasi G-M6 digabung ke G-CORE | Disetujui & dieksekusi |

---

## 16. Hasil Implementasi M6

**Branch:** `m6-leave` (dibuat dari `master` 7e28fb2, 6 Desember 2026).
**Status:** seluruh paket M6-01–M6-09 dieksekusi. Verifikasi gate penuh tetap digabung ke G-CORE.

### 16.1 RBAC dan route

- `internal/auth/catalog.go` — empat resource baru: `leave` (All), `leave_types` (All), `leave_settings` (All), `leave_quota` (V+C). Jumlah katalog menjadi **28**.
- `internal/auth/rbac_v2_test.go` — jumlah katalog 28.
- `internal/auth/m6_scopes_test.go` — katalog, pemetaan delapan permission lama, dan sanitasi `leave_quota`.
- `internal/auth/middleware.go` — helper `RequireAnyResourceScope` untuk endpoint referensi bersama (types/policies/periods).
- `internal/auth/m6_middleware_test.go` — tes any-of resource/scope.
- `internal/modules/leave/module.go` — seluruh 47 route memakai `RequireView/Create/Update/Delete` atau `RequireAnyScope`; group memakai `RequireManagementReadOnly`; `RequirePermission` dihapus.
- Empat route change-request dihapus; dua route carry-forward manual ditambahkan.
- `internal/modules/leave/module_route_test.go` — mengunci 47 route dan memastikan route change-request tidak terdaftar.

### 16.2 Kepemilikan tabel

- `internal/platform/dbpolicy/policy.go` — delapan tabel cuti terdaftar `OwnerLeave` + `ReadAll: true`.
- `internal/platform/dbpolicy/policy_test.go` — tes tulis/baca tabel cuti dan larangan tulis ke tabel Employee/Payroll/Schedule.
- `admin.leave` sudah ada di `pagesettings/registry.go`; tidak berubah.

### 16.3 Ledger, saldo, dan periode

- `ledger.go` — `Post`/`Credit`/`Debit` mengembalikan `(*EmployeeLeave, error)`; hanya duplicate-key yang idempoten; error lain diteruskan.
- `Balance`/`BalancesFor`/`History` membatasi saldo ke `balance_type = decrement` melalui `balanceScope`.
- `PostUsage`/`ReverseUsage` menerima `*LeaveType` dan tidak menulis ledger untuk jenis non-decrement.
- `accrual.go` — `Seed` mengembalikan error; `seedFor` meneruskan error; `is_generated` hanya di-set setelah commit.
- `periods.go` — `planClose` menangani saldo positif/negatif dan `auto_carry_forward_on_close=false`; saldo negatif di-carry sebagai entri negatif atau dicatat di `recap_notes`; `CarryForward` manual dan `ExpireStaleCarryForward` tersedia; semua error ledger dipropagasi. `notify.go` menjalankan expiry bawaan pada scheduler harian.
- `requests.go` — normalize hanya memindahkan pengajuan yang seluruh rentangnya di dalam periode target dan menghitung ulang `sisa_cuti`; kalibrasi dibatasi periode non-closed dan memeriksa error.
- `handlers_balances.go` — adjustment hanya jenis `decrement`, batas ±365 hari, menolak saldo minus bila kebijakan tidak mengizinkan; entitlement dihitung dari accrual/initial, bukan policy.
- `handlers_settings.go` — `PUT /periods/{id}` menolak `status=closed`; `GET /types` mendukung `include_inactive=1`. `Activate` menolak menutup periode aktif lain secara diam-diam; periode aktif baru harus menunggu periode lama ditutup lewat Rekap Cuti.

### 16.4 Pengajuan, approval, import, lampiran

- `rules.go` — validasi periode memakai `periodCoversRange` (kedua ujung); parameter `enforceTiming`/`enforceAttachment`.
- `requests.go` — `Approve` mengembalikan violations, memvalidasi ulang saldo/tipe/lampiran, menolak 0 hari, memperbarui `days_requested`/`days_calendar`/`days_working`, dan hanya memposting usage untuk `decrement`.
- `Cancel`/`Reject`/`Update`/`ImportApproved` memakai `closeGuard`; pembatalan hanya me-reverse usage jenis `decrement`.
- `handlers_requests.go` — bulk `ids` wajib angka (objek ditolak 422); conflicts/violations dihitung gagal; filter status mendukung daftar (`pending,approved`).
- Lampiran: submit boleh membuat pending tanpa dokumen; approve memeriksa `leave_documents` nyata; approve-and-print menolak jenis wajib lampiran.
- `print.go` — pengajuan pending dicetak sebagai `DRAFT`; nomor final disimpan saat approve.
- `import.go`/`handlers_export.go` — periode closed dikecualikan; export pay period memakai irisan; status export mendukung daftar.

### 16.5 Kalender

- `resolver.go` — `weekendFor` memakai `schedule.Service.WeekendDays`; `isHoliday` memakai `schedule.Service.HolidaysInRange` per tahun.
- `handlers_misc.go` — `is_weekend` dari `WeekendDays` (bukan hardcode Sabtu); holiday memakai kalender aktif; rentang maksimum 62 hari; carry forward manual hanya untuk periode yang sudah ditutup.
- `Calendar.vue` — navigasi bulan memakai `setDate(1)` sebelum `setMonth`.

### 16.6 Frontend

- `router/index.js` — route cuti memakai `meta.resource`/`meta.scope`.
- `Sidebar.vue` — item cuti memakai `resource`; Pengaturan Cuti `leave_settings`.
- `RolePermissionsTab.vue` — grup Cuti berisi empat resource.
- `Settings.vue` — form jenis cuti mengirim `day_count_basis`, `applicable_gender`, `is_active`; form kebijakan mengirim `accrual_method`, `carry_forward_mode`, `min_service_months`; checkbox dipetakan ke field sebenarnya; kolom tipe cuti memakai slot; error validasi ditampilkan; status periode tidak lagi menawarkan `closed`.
- `Generate.vue` — `api.destroy`; tombol generate `leave_quota`; CRUD/close/carry periode `leave_settings`; tombol carry/expiry manual.
- `Requests.vue` — bulk mengirim ID; tombol memakai `canCreate`/`canUpdate`; pagination reset saat periode berubah.
- `Cancellations.vue` — filter status di server; export PDF disambungkan; export Excel memeriksa `res.ok`; tombol cancel `canUpdate('leave')`; bulk mengirim ID.
- `Balances.vue` — PDF stub dihapus; export memeriksa `res.ok`; adjustment/normalize/calibrate `leave_settings`.
- `Recap.vue` — tombol tutup periode `leave_settings`; narasi carry diperbaiki; pratinjau menampilkan saldo negatif.
- `Ledger.vue` — pending di-reset; semua halaman karyawan dimuat; label saldo diperjelas; indikator 200 mutasi.
- `Supervisor/Leave/Generate.vue`, `Supervisor/Leave/Requests.vue`, `Supervisor/Leave/Cancellations.vue` — perbaikan `api.destroy` dan payload bulk; arsitektur Supervisor tidak diubah.

### 16.7 Service kontrak dan Payroll

- `internal/modules/leave/read_service.go` — `ReadService` dengan `ApprovedDaysInRange`, `ApprovedPermit`, `Types`, `TypeByCode`, `ActivePeriod`, `PeriodForDate`, `PeriodForRange`, `Balance`, `BalancesForPeriod`, `BalancesForType`, `UnpaidLeaveDays`.
- `internal/modules/leave/read_service_test.go` — tes integrasi (`HRIS_LEAVE_IT=1`) membandingkan hasil service dengan query langsung.
- `payroll/payslip.go` — saldo cuti slip memakai `ReadService.BalancesForType` (CT, `decrement`), tidak lagi menjumlahkan semua jenis.
- `payroll/gaji.go` — cuti tidak dibayar memakai `ReadService.UnpaidLeaveDays`.

### 16.8 Pembersihan

- Route/handler/model change-request dihapus dari modul Cuti; tabel `leave_change_requests` dibiarkan dengan catatan sunset.
- Helper mati dihapus: `bodyBool`, `toAnyList`, `ptr`, `timePtr`, `normalizeDateString`, `LeaveRequestDay.charged`.
- `scripts/api-paths.json` — dua endpoint carry-forward ditambahkan.
- `scripts/2026-12-06-m6-leave-integrity.sql` — laporan read-only; dijalankan pada DB lokal dan tidak menemukan pelanggaran baru selain temuan historis yang sudah tercatat.

### 16.9 Verifikasi yang sudah dijalankan

- `go build ./...` — lulus.
- `go test ./...` — lulus (seluruh paket).
- `go vet ./...` — lulus.
- `gofmt` pada file yang diubah — bersih.
- `npm run build` di `web/` — lulus (`✓ built in 4.59s`).
- `node --test src/utils/permissionScopes.test.js` — 3/3 lulus.
- `HRIS_LEAVE_IT=1 go test ./internal/modules/leave -run TestReadService -v` — 2/2 lulus.
- `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing` — `unknown_permissions=0`, `new_scope_rows=65`, resource `leave` (5 role), `leave_quota` (2), `leave_settings` (1), `leave_types` (1); `-apply` **belum** dijalankan.
- `go run ./cmd/routedump` — 47 route cuti terdaftar (termasuk dua carry-forward; change-request tidak ada).
- `mysql hris_go < scripts/2026-12-06-m6-leave-integrity.sql` — laporan berjalan; temuan historis: 931 usage non-decrement, 321/12 grup negatif, periode 3 closed dengan +1.016, 3 approved 0 hari.

### 16.10 Langkah operasional yang belum dijalankan (butuh DB)

1. Backup DB.
2. Jalankan skrip integritas M3/M4/M5 yang masih tertunda (bila belum) dan `scripts/2026-12-06-m6-leave-integrity.sql`.
3. `go run ./cmd/migrate-scopes -dry-run -report -preserve-existing`; pastikan `unknown=0`.
4. `go run ./cmd/migrate-scopes -apply -preserve-existing` **sebelum** binary baru melayani trafik.
5. Uji login superadmin, `hrmanager`, `hrbranch`, `hr_ast`, `manajemen`, `management`, V-only, no-V.
6. Uji halaman Settings (buat jenis/kebijakan), Requests (submit/approve/reject/cancel/bulk/import), Cancellations, Balances, Recap, Calendar, Ledger, Generate.
7. Uji periode closed: approve/cancel/import/adjustment/generate/edit ditolak.
8. Uji carry/expiry manual dan scheduler expiry.
9. Uji Payroll: saldo slip dan cuti tidak dibayar sama untuk CT `decrement`.
10. Verifikasi gate M6 penuh tetap digabung ke G-CORE.

**Catatan:** M6 tidak menyentuh engine/tabel/route Supervisor, tidak mengubah skema, tidak menambah DSN/pool kedua, dan tidak mengubah definisi karyawan aktif (SCH-01).

### 16.11 Temuan review independen dan perbaikan

Review independen menemukan tiga isu kritis dan beberapa isu penting. Tindakan:

| ID | Temuan | Tindakan |
|----|--------|----------|
| R-1 | Periode closed bisa dibuka lagi lewat `PUT status=recap` | `updatePeriod` menolak seluruh perubahan pada periode closed |
| R-2 | Expiry carry forward bisa menghanguskan accrual baru | `expireAmount` mengurangi pemakaian sejak carry (FIFO); idempotency key memuat `entry.ID`; tes `TestExpireAmountKeepsFreshAccrual` |
| R-3 | Carry/close memilih periode berikutnya yang sudah closed atau tumpang tindih | Target harus `start_date > period.EndDate` dan `status <> 'closed'` |
| R-4 | Export panic pada `leave_period_id`/`pay_period_id`/`work_base_id` non-angka | `buildExportData` mengembalikan error; handler 422 |
| R-5 | `isHrViewer` memakai permission string lama | Memakai `CanScope("leave", View)` |
| R-6 | Normalize bisa menulis ke/dari periode closed | Target dan sumber closed ditolak |
| R-7 | Validasi periode tumpang tindih belum ada | `periodOverlaps` dipakai di create/update |
| R-8 | Saldo slip Payroll berubah sumber/periode | Dikembalikan ke semantik lama (periode aktif + snapshot `sisa_cuti`), fallback ledger CT lewat `ReadService.BalancesForType` |
| R-9 | Tes belum menyentuh `Close`/`CarryForward`/`Expire` DB dan matriks guard | Tes pure `expireAmount`/`AssertAllowed` ditambahkan; tes DB-backed Close/Carry/Expire dan paritas payroll dicatat sebagai utang tes G-CORE |
| R-10 | Cancel menerima status rejected | Hanya pending/approved |
| R-11 | `mode=team` tanpa work base | 422 |
| R-12 | Error `Activate` diabaikan setelah insert | Diperiksa dan dikembalikan |
| R-13 | `balanceScope` menyembunyikan jenis soft-deleted | Join tidak lagi mensyaratkan `lt.deleted_at IS NULL` |
| R-14 | `updateTanggalMasuk` mengabaikan error | Error dan `updated_by` ditangani |
| R-15 | Import bisa memilih karyawan deleted | Filter `deleted_at IS NULL` |

**Utang tes yang dicatat (tidak memblokir M6):** tes integrasi DB untuk `Close`/`CarryForward`/`ExpireStaleCarryForward` (positif, negatif, auto=false, tanpa next, next closed) dan paritas angka slip Payroll sebelum/sesudah. Ini masuk checklist G-CORE.

---

## 17. Operasional yang Sudah Dijalankan (6 Desember 2026)

Langkah DB lokal dijalankan pada `hris_go` setelah review dan merge lokal ke `master`.

| Langkah | Hasil |
|---------|--------|
| Backup DB | `C:/Users/TENGKU/AppData/Local/Temp/hris_go-m6-backup-20261206-200810.sql` (277 MB) |
| `scripts/2026-12-05-m3-employee-integrity.sql` | berhasil; unique index `employee_period_members_unique`, `karyawan_titipan_rosters_unique`, index `employee_salaries_employee_effective`, `employee_contracts_employee_latest` terpasang |
| `scripts/2026-12-05-m4-schedule-integrity.sql` | berhasil; unique index roster/holiday dan index pendukung terpasang. Laporan menemukan **4.343 baris roster** yang merujuk `work_pattern_id=24` yang sudah soft-deleted (data historis; tidak dibersihkan otomatis) |
| `scripts/2026-12-05-m5-kasbon-integrity.sql` | tidak ada temuan |
| `scripts/2026-12-06-m6-leave-integrity.sql` | temuan historis tetap: 931 usage non-decrement, 321/12 grup negatif, periode 3 closed +1.016, 3 approved 0 hari |
| `migrate-scopes -dry-run -report -preserve-existing` | `unknown=0`, `new_scope_rows=65`; resource cuti muncul: `leave` 5 role, `leave_quota` 2, `leave_settings` 1, `leave_types` 1 |
| `migrate-scopes -apply -preserve-existing` | selesai; `permission_scopes` 43 → **108 baris**, 27 resource |
| Verifikasi role | `hrmanager` leave/leave_types/leave_settings All + leave_quota V+C; `hrbranch` leave All + leave_quota V+C; `hr_ast`/`hrb_ast`/`manajemen` leave V; `management` tanpa baris |
| Push `master` | **belum berhasil** — koneksi ke GitHub tidak tersedia (`Could not resolve host: github.com`) |
| Build & restart lokal | `hris.exe` M6 dibangun dan server lokal di-restart (PID baru); `/api/health` 200 |
| Smoke GET cuti (superadmin) | `types`, `periods`, `requests?status=pending,approved`, `balances`, `calendar`, `ledger`, `accrual/preview` semuanya **200** |
| Kalender K-01 | 2026-12-05 (Sabtu) `is_weekend=false`; 2026-12-06 (Minggu) `is_weekend=true` |
| Guard validasi | export `leave_period_id=abc` → 422; kalender 365 hari → 422; `mode=team` tanpa work base → 422 |

**Catatan:** data historis yang dilaporkan skrip tidak diubah otomatis. Uji login role non-superadmin masih manual karena kredensial role tidak tersedia di sesi ini; baris `permission_scopes` sudah diverifikasi di DB.
