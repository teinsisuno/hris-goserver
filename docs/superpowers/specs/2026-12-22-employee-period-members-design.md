# Rancangan: `employee_period_members` — Snapshot Group, Snapshot Gaji, dan Kolom Manual Periode

**Tanggal:** 22 Desember 2026
**Status:** diimplementasikan (2026-12-22, branch `feat/employee-period-members-snapshot`)
**Ruang lingkup:** backend Go, skema database, frontend Vue, skrip migrasi, tes

---

## 1. Tujuan

1. `employee_period_members` menjadi pusat data karyawan per periode untuk Jadwal,
   Absensi, Payroll, dan Laporan.
2. Baris karyawan periode membawa **snapshot** data yang berubah tiap periode:
   `groups` (group karyawan), `salary_snapshot` (nominal komponen gaji), dan
   `work_pattern_id` (pola kerja, lewat entri POLA KERJA di snapshot group).
3. Group karyawan **tidak diubah mekanismenya** — `employee_group_members`,
   `employee_group_masters`, dan halaman grouping tetap berjalan seperti sekarang.
   Yang ditambahkan hanya kolom snapshot group di `employee_period_members`.
4. Menambah kolom manual per periode: `manual_insentif`, `pot_bank`, `revisi`.
5. Merapikan halaman `/admin/employees/salaries` tab **Karyawan Periode**.

### Non-goal

- Tidak memindahkan pengelolaan group ke per periode; tidak menghapus
  `employee_group_members`. (`employee_groups` juga dibiarkan seperti sekarang.)
- Tidak mengubah aturan kunci payroll, otorisasi, atau definisi karyawan aktif.
- Tidak mengubah halaman `/admin/employees/period-check` (halaman uji baca-saja).

---

## 2. Keputusan Desain

### 2.1 Snapshot diambil ulang dari data terkini, bukan disalin

- Saat karyawan **ditambahkan ke periode**, baris member mengisi `groups` dan
  `salary_snapshot` dari data master saat itu.
- Carry-forward periode memanggil jalur tambah yang sama, jadi snapshot periode baru
  **diambil ulang** (bukan menyalin snapshot periode sebelumnya). Perpindahan group
  atau perubahan gaji otomatis terbawa.
- Tombol **Update Data** di tab Karyawan Periode mengambil ulang snapshot untuk seluruh
  anggota periode + work base terpilih.
- Kolom manual (`manual_insentif`, `pot_bank`, `revisi`) **tidak** ditimpa oleh Update
  Data.

### 2.2 Bentuk `groups` (JSON snapshot)

```json
[
  {"label": "POLA KERJA", "master_id": 12, "code": "POLA-PAGI", "name": "Pagi", "work_pattern_id": 3},
  {"label": "KELOMPOK PENGGAJIAN", "master_id": 45, "code": "MINGGUAN", "name": "Mingguan"}
]
```

- Sumber: keanggotaan aktif di `employee_group_members` + `employee_group_masters`
  (`deleted_at IS NULL`) milik karyawan, satu entri per `group_label`.
- `code`/`name`/`work_pattern_id` adalah snapshot; `master_id` tetap tersimpan sebagai
  jejak ke master.

### 2.3 Bentuk `salary_snapshot` (JSON, nominal saja)

Isinya nominal hasil resolve komponen gaji karyawan untuk periode itu — sumber:
`employee_salary_components` (komponen per periode) + `salary_components` (definisi
template) + `employee_salaries` (record efektif pada `pay_periods.start_date`) +
`employee_work_histories` (masa kerja untuk template `masa_kerja_bertingkat`).
Template/konfigurasi tidak ikut disimpan.

```json
{
  "effective_date": "2026-01-01",
  "salary_record_id": 123,
  "components": [
    {"code": "GAJI_POKOK", "name": "Gaji Pokok", "nominal": 5000000},
    {"code": "TUNJANGAN", "name": "Tunjangan", "nominal": 500000}
  ],
  "total": 5500000
}
```

Bila `salary_snapshot` NULL (baris lama sebelum migrasi/update), tampilan dan pembaca
jatuh ke perhitungan langsung seperti sekarang; snapshot terisi saat Update Data atau
saat karyawan ditambahkan.

### 2.4 Kolom manual

| Kolom | Tipe | Arti |
|---|---|---|
| `manual_insentif` | `decimal(15,2) NOT NULL DEFAULT 0` | Insentif bulanan manual; **menggantikan** `insentif` dari `employee_salaries` di payroll/absensi. Mulai dari 0 saat member ditambahkan, diisi lewat inline edit. |
| `pot_bank` | `decimal(15,2) NOT NULL DEFAULT 0` | Disiapkan untuk potongan bank: default 0, diisi lewat inline edit, tanpa formula. Payroll nanti dapat mengambil nilai potongan dari kolom ini (integrasi terpisah). |
| `revisi` | `decimal(15,2) NOT NULL DEFAULT 0` | Nilai revisi manual (boleh negatif) yang **menggantikan** nilai otomatis `revisi = -tunjangan_masa_kerja` khusus **segmen A** di perhitungan payroll. Tidak ditambahkan di atasnya; segmen lain tidak berubah. |

### 2.5 Aturan tulis

- Baris member yang pay period-nya sudah terkunci (ada `pay_records.locked_at IS NOT
  NULL`) tidak bisa diedit kolom manualnya maupun di-Update Data.
- Kolom manual hanya bisa diisi untuk karyawan yang memang anggota periode itu.

---

## 3. Perubahan Skema & Migrasi

### 3.1 `employee_period_members`

```sql
ALTER TABLE `employee_period_members`
  ADD COLUMN `groups` json DEFAULT NULL AFTER `work_base_id`,
  ADD COLUMN `salary_snapshot` json DEFAULT NULL AFTER `groups`,
  ADD COLUMN `manual_insentif` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `salary_snapshot`,
  ADD COLUMN `pot_bank` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `manual_insentif`,
  ADD COLUMN `revisi` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `pot_bank`;
```

Skrip: `scripts/2026-12-22-employee-period-members-snapshot.sql`. Tidak ada backfill
JSON di SQL (resolve template gaji rumit); snapshot diisi lewat tombol Update Data /
penambahan member. `internal/provision/sql/schema.sql` ikut diperbarui. Tidak ada tabel
yang dihapus.

---

## 4. Backend

### 4.1 employeedata — snapshot

- Helper baru (bisa di `employeedata/snapshot.go`):
  - `buildGroupsSnapshot(db, employeeID)` → JSON array dari `employee_group_members` +
    `employee_group_masters` (aktif, satu per label).
  - `buildSalarySnapshot(db, employeeID, periodID)` → nominal komponen memakai resolver
    yang sudah ada (`entitlementsFor` + `salaryRecordsForBefore` + `entitlementValues`
    / atau `payroll/readservice.SalaryValuesBatch`).
- `applyMembership` (tambah anggota): setelah insert, isi `groups` dan
  `salary_snapshot`; kolom manual mulai dari 0.
- `groupingPeriod` (GET `/api/v1/employees/grouping/period`): tiap karyawan
  mengembalikan `groups` (array terurai), `manual_insentif`, `pot_bank`, `revisi`;
  `salary_components` diambil dari `salary_snapshot` bila ada (fallback hitung live).
  Kontrak kolom `contract_type_label`/`employment_status_label` pada payload tidak
  wajib dihapus dari API, cukup tidak ditampilkan UI.

### 4.2 employeedata — endpoint baru

| Endpoint (permission `employee_salaries`) | Fungsi |
|---|---|
| `POST /api/v1/employees/grouping/period/update-data` | Body `{work_base_id, period}`. Ambil ulang `groups` + `salary_snapshot` semua anggota periode itu (tolak bila periode terkunci). Response ringkasan `{updated, failed}`. |
| `PATCH /api/v1/employees/grouping/period/member-fields` | Body `{work_base_id, period, employee_id, manual_insentif?, pot_bank?, revisi?}`. Inline edit satu sel (hanya field yang dikirim). Validasi angka ≥ 0 atau boleh negatif untuk revisi? (revisi boleh negatif — usulan). Tolak bila terkunci. |
| `GET /api/v1/employees/grouping/period/settings` | Ambil pengaturan tab filter group halaman ini (`display_group_label`, `display_tabs`). Disimpan di `system_settings` dengan key sendiri (mis. `period_member_board`). |
| `PUT /api/v1/employees/grouping/period/settings` | Simpan pengaturan tab filter group halaman ini. |

Semua di bawah middleware `auth.RequireUpdate("employee_salaries")` (kecuali GET
settings memakai `RequireView("employee_salaries")`).

### 4.3 Payroll

- **`manual_insentif`**: sumber nilai insentif per periode berubah dari
  `employee_salaries.insentif` ke `employee_period_members.manual_insentif` pada:
  perhitungan payroll (`payroll/gaji.go`), job lembur/insentif
  (`attendance/overtime_engine_job.go`), dan pembaca laporan yang memakai insentif
  tersebut.
- **`revisi`**: di `payroll/gaji.go` (generate & regenerate), untuk segmen A nilai
  `revisi` diambil dari `employee_period_members.revisi` (menggantikan
  `-tjMasaKerja`); segmen lain tetap seperti sekarang.
- **`pot_bank`**: tidak ada formula di tahap ini. Default 0, diisi lewat inline edit;
  tahap lanjut: payroll dapat mengambil nilai potongan dari kolom ini (posisi/opsi
  integrasi ditentukan saat tahap itu dikerjakan).

---

## 5. Frontend — `/admin/employees/salaries` tab Karyawan Periode (`PeriodBoard.vue`)

1. **Daftar "Belum Masuk Periode" default tersembunyi.** Tombol di header membuka
   **drawer kiri** berisi pencarian + tabel karyawan belum masuk periode + tombol
   "Masukkan". Tabel karyawan periode menjadi **full width**.
2. **Kolom tabel karyawan periode**:
   `Nama | Komponen Gaji | Group | Manual Insentif | Pot. Bank | Revisi`
   - Kolom Status Kontrak dan Status Kepegawaian dihapus.
   - Aksi "Keluarkan" per baris tetap tersedia (tombol ikon kecil di ujung baris).
   - **Group** menampilkan badge group dari snapshot JSON (kode/nama per label).
   - **Komponen Gaji** menampilkan snapshot nominal (nama dari definisi komponen /
     tersimpan saat render).
3. **Inline edit** pada sel Manual Insentif, Pot. Bank, Revisi: klik sel → input angka
   → Enter/blur menyimpan via `PATCH .../member-fields`; gagal = notifikasi error dan
   nilai kembali. Nonaktif bila periode terkunci atau pengguna tidak punya izin update.
4. **Tombol "Update Data"** di header: memanggil `POST .../update-data`, lalu memuat
   ulang papan dan menampilkan ringkasan.
5. **Filter tab group** seperti `/admin/attendance/manual-sync`: pengaturan sendiri
   untuk halaman ini (`display_group_label` + `display_tabs`) lewat panel pengaturan
   (offcanvas); tab menyaring baris berdasarkan kolom `groups` JSON snapshot karyawan
   periode (bukan `employee_group_members`).

---

## 6. Tahapan Implementasi & Pengujian

| Tahap | Isi |
|---|---|
| 1 | Skrip SQL + `schema.sql`; helper snapshot group & salary di employeedata |
| 2 | `applyMembership` mengisi snapshot; endpoint update-data, member-fields, settings |
| 3 | Payload `groupingPeriod` mengembalikan `groups` + kolom manual (+ snapshot salary) |
| 4 | Frontend PeriodBoard: drawer kiri, tabel full width kolom baru, inline edit, Update Data, filter tab group + panel pengaturan; `npm run build` |
| 5 | Integrasi payroll: `manual_insentif` menggantikan insentif salary; `revisi` segmen A; (tahap lanjut: opsi `pot_bank`) |
| 6 | Tes & dokumentasi |

Tes baru: snapshot group diisi saat tambah member; carry-forward mengambil snapshot
baru; update-data menyegarkan snapshot tanpa menimpa kolom manual; inline edit per
field; periode terkunci menolak edit/update-data; settings tab group tersimpan;
payroll memakai `manual_insentif` dan `revisi` segmen A; snapshot salary sama dengan
resolver live.

Tes yang sudah ada dipertahankan; tes integrasi yang menyiapkan baris member lewat
insert langsung tetap sah (kolom baru punya default).

---

## 7. Keputusan yang Sudah Dikonfirmasi

1. `manual_insentif` mulai dari 0 saat member ditambahkan, diisi lewat inline edit.
2. `revisi` boleh negatif.
3. `pot_bank` default 0, tanpa formula; diisi lewat inline edit dan nanti diambil
   payroll sebagai data potongan (integrasi terpisah).
4. Aksi "Keluarkan" per baris tetap di ujung tabel.
5. Snapshot (`groups`, `salary_snapshot`) diambil ulang dari data terkini saat member
   ditambahkan, saat carry-forward, dan lewat tombol Update Data — tidak disalin dari
   periode sebelumnya.
6. Group tidak diubah mekanismenya; hanya snapshot JSON yang ditambahkan.
7. Filter tab group halaman Karyawan Periode punya pengaturan sendiri.
8. `salary_snapshot` hanya berisi nominal.
