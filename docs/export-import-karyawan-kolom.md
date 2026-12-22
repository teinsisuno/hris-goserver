# Report Kolom Export & Import Data Karyawan

Halaman: `/admin/employees/daftar-karyawan`
Sumber kode:

- Export: `internal/modules/employees/export.go`
- Import Template Lama: `internal/modules/employees/import.go`
- Import Karyawan 2026: `internal/modules/employees/import_2026.go`
- UI Import: `web/src/Pages/Admin/Employees/Import.vue`
- Modal Export: `web/src/Pages/Admin/Employees/Karyawan/Components/ExportModal.vue`

Dua mode impor tersedia di UI:

1. **Template Lama** (`legacy`) — pemetaan huruf kolom dapat diubah di panel *Pengaturan Kolom* (halaman `admin.employees.import`); default di bawah adalah default template.
2. **Karyawan 2026** (`karyawan-2026`) — pemetaan kolom tetap A–AE, departemen & jabatan dibuat otomatis.

---

## 1. Export Data Karyawan

Endpoint: `GET /api/v1/employees/export`
Sheet: `Data Karyawan`, header di baris 1, kolom A–AD.
Urutan baris: `employees.no_urut ASC, employees.name ASC`.

### 1.1 Peta kolom Excel → sumber data (tabel.kolom)

| excel.kolom | mengisi ke tabel.kolom |
|---|---|
| A. NIP | `employees.nip` |
| B. NAMA LENGKAP | `employees.name` |
| C. L/P | `employee_profiles.gender` |
| D. NIK KTP | `employees.nik` (ditulis sebagai teks) |
| E. TEMPAT LAHIR | `employee_profiles.place_of_birth` |
| F. TANGGAL LAHIR (YYYY-MM-DD) | `employee_profiles.date_of_birth` (format `YYYY-MM-DD`) |
| G. AGAMA | `employee_profiles.religion` |
| H. GOL DARAH | `employee_profiles.blood_type` |
| I. ALAMAT LENGKAP | `employee_profiles.address` |
| J. PEKERJAAN/POSISI | `positions.name` (via `employee_work_histories.position_id`, riwayat aktif; jika tidak ada, riwayat terbaru) |
| K. GAJI POKOK | `employee_salaries.gaji_pokok` (baris terbaru: `effective_date DESC, id DESC`; `deleted_at IS NULL`) |
| L. PREMI | `employee_salaries.premi` |
| M. TUNJANGAN | `employee_salaries.tunjangan` |
| N. TANGGAL MASUK (YYYY-MM-DD) | `employee_work_histories.start_date` (riwayat aktif, fallback riwayat terbaru) |
| O. STATUS (PERMANENT/CONTRACT) | `employee_work_histories.employment_status` (di-uppercase) |
| P. TIPE GAJI (MONTHLY/DAILY) | `employee_work_histories.payroll_cycle` (di-uppercase) |
| Q. NAMA BANK | `employee_profiles.bank_name` |
| R. NOMOR REKENING | `employee_profiles.bank_account_number` (ditulis sebagai teks) |
| S. NAMA DI REKENING | `employee_profiles.bank_account_name` |
| T. NOMOR KONTRAK | `employee_contracts.contract_number` (`is_latest = 1`, `deleted_at IS NULL`) |
| U. MULAI KONTRAK | `employee_contracts.start_date` |
| V. DURASI | `employee_contracts.duration_months` |
| W. HUBUNGAN KELUARGA | `employee_families.relation` → label uppercase (`spouse`→`SUAMI/ISTRI`, `child`→`ANAK`, `parent`→`ORANG TUA`, `sibling`→`SAUDARA`, `other`→`LAINNYA`) dari kontak darurat (`is_emergency_contact = 1`, urut `name ASC`, ambil satu per karyawan) |
| X. NAMA KONTAK DARURAT | `employee_families.name` (kontak darurat) |
| Y. L/P KONTAK | `employee_families.gender` (kontak darurat) |
| Z. NO TELP DARURAT | `employee_families.emergency_phone` (kontak darurat) |
| AA. SHIFT | *(kosong — tidak diisi oleh proses export)* |
| AB. BPJS TK | `employee_profiles.bpjs_ketenagakerjaan` (ditulis sebagai teks) |
| AC. BPJS KS | `employee_profiles.bpjs_kesehatan` (ditulis sebagai teks) |
| AD. PTKP | `employee_profiles.ptkp` |

Catatan export:

- Kolom **A, D, R, AB, AC** dipaksa bertipe teks di Excel agar NIK/rekening/no. BPJS tidak berubah jadi angka.
- Kolom **K, L, M** diformat angka `#,##0`.
- Kolom **AE** (Tipe Kontrak) tidak ikut diekspor; file export berakhir di **AD**. Header template impor punya AE untuk Tipe Kontrak.
- Kolom **AA** (SHIFT) ada di header tetapi nilainya selalu kosong.
- Filter export dari modal: `work_base_id` (atau `all_work_bases=1`), `pay_period_id`, `is_active` (keaktifan di periode payroll), `employment_status`.

---

## 2. Import Template Lama (`legacy`)

Endpoint: `POST /api/v1/employees/import/preview` lalu `POST /api/v1/employees/import`.
Pemetaan default kolom dibaca lewat **huruf**, dapat diubah lewat panel *Pengaturan Kolom* (`page_settings.page_key = admin.employees.import`). Baris header default 1.

| excel.kolom | mengisi ke tabel.kolom |
|---|---|
| A. NIP | `employees.nip` |
| B. NAMA LENGKAP | `employees.name` (wajib) |
| C. L/P | `employee_profiles.gender` (`L`/`P`) |
| D. NIK KTP | `employees.nik` (wajib 16 digit, unik); **sekaligus** mengisi `employee_profiles.npwp` = NIK dan `employee_profiles.has_npwp` = `1` |
| E. TEMPAT LAHIR | `employee_profiles.place_of_birth` |
| F. TANGGAL LAHIR (YYYY-MM-DD) | `employee_profiles.date_of_birth` |
| G. AGAMA | `employee_profiles.religion` (dinormalisasi, mis. `ISLAM`→`Islam`) |
| H. GOL DARAH | `employee_profiles.blood_type` (uppercase) |
| I. ALAMAT LENGKAP | `employee_profiles.address` |
| J. PEKERJAAN/POSISI | `positions.name` (dicocokkan dari daftar jabatan baku) → `employee_work_histories.position_id` dan `employee_work_histories.department_id` (departemen ditentukan dari peta jabatan → kode departemen; departemen & jabatan dibuat otomatis bila belum ada) |
| K. GAJI POKOK | *(tidak dibaca importer lama — kolom belum dipakai)* |
| L. PREMI | *(tidak dibaca importer lama — kolom belum dipakai)* |
| M. TUNJANGAN | *(tidak dibaca importer lama — kolom belum dipakai)* |
| N. TANGGAL MASUK (YYYY-MM-DD) | `employee_work_histories.start_date` dan `employee_work_histories.tenure_start_date` (riwayat kerja hanya dibuat bila tanggal masuk terisi; jika kosong, karyawan masuk kolam "Belum Ditempatkan") |
| O. STATUS (PERMANENT/CONTRACT) | `employee_work_histories.employment_status` (dinormalisasi ke konstanta: `permanent`, `contract`, dll.) |
| P. TIPE GAJI (MONTHLY/DAILY) | `employee_work_histories.payroll_cycle` (`monthly`/`weekly`/`daily`) |
| Q. NAMA BANK | `employee_profiles.bank_name` |
| R. NOMOR REKENING | `employee_profiles.bank_account_number` |
| S. NAMA DI REKENING | `employee_profiles.bank_account_name` |
| T. NOMOR KONTRAK | *(tidak dibaca importer lama — kolom belum dipakai)* |
| U. MULAI KONTRAK | *(tidak dibaca importer lama — kolom belum dipakai)* |
| V. DURASI | *(tidak dibaca importer lama — kolom belum dipakai)* |
| W. HUBUNGAN KELUARGA | `employee_families.relation` (dinormalisasi ke enum: `spouse`/`child`/`parent`/`sibling`/`other`; default `other`; nilai `DIRI SENDIRI` membuat kontak darurat dilewati) |
| X. NAMA KONTAK DARURAT | `employee_families.name` (kontak darurat dibuat hanya jika nama kontak terisi) |
| Y. L/P KONTAK | `employee_families.gender` (default `L` jika kosong/tidak dikenali) |
| Z. NO TELP DARURAT | `employee_families.emergency_phone` |
| AA. SHIFT | *(tidak dibaca importer lama — kolom belum dipakai)* |
| AB. BPJS TK | `employee_profiles.bpjs_ketenagakerjaan` |
| AC. BPJS KS | `employee_profiles.bpjs_kesehatan` |
| AD. PTKP | `employee_profiles.ptkp` (uppercase, spasi dihapus) |
| AE. TIPE KONTRAK | `employee_work_histories.contract_type` (`pkwt`/`pkwtt`/`harian_lepas`/`freelance`/`alih_daya`; jika kosong diturunkan dari status: `permanent`→`pkwtt`, `contract`→`pkwt`) |

Kolom lain yang ikut terisi otomatis oleh importer lama:

| tabel.kolom | asal / nilai |
|---|---|
| `employees.uuid` | UUID baru |
| `employees.employee_code` | dibuat otomatis `EMP{YY}{0001}` |
| `employees.is_active` | `1` |
| `employee_profiles.uuid`, `employee_id` | UUID baru, id karyawan hasil insert |
| `employee_work_histories.uuid`, `employee_id`, `work_base_id=NULL`, `end_date=NULL`, `change_reason='initial'`, `notes='Impor Excel: <nama file>'` | dibuat sistem |
| `employee_families.is_dependent=0`, `is_emergency_contact=1`, `uuid`, `employee_id` | dibuat sistem |
| `departments` / `positions` | dibuat otomatis bila kode/nama belum ada |

---

## 3. Import Karyawan 2026 (`karyawan-2026`)

Endpoint: sama dengan mode legacy, ditambah `mode=karyawan-2026`.
Pemetaan **tetap** A–AE (tidak mengikuti Pengaturan Kolom), header baris 1.
Kolom A–AE semuanya punya field (tidak ada kolom kosong).

| excel.kolom | mengisi ke tabel.kolom |
|---|---|
| A. NIP | `employees.nip` |
| B. NAMA LENGKAP | `employees.name` (wajib) + `employee_profiles` dibuat |
| C. L/P | `employee_profiles.gender` (`L`/`P`) |
| D. NIK | `employees.nik` (wajib 16 digit, unik) + fallback `employee_profiles.npwp`/`has_npwp=1` bila AA kosong |
| E. TEMPAT LAHIR | `employee_profiles.place_of_birth` |
| F. TANGGAL LAHIR | `employee_profiles.date_of_birth` |
| G. AGAMA | `employee_profiles.religion` |
| H. GOL. DARAH | `employee_profiles.blood_type` (uppercase, tanda `+`/`-` dipangkas) |
| I. ALAMAT | `employee_profiles.address` |
| J. DEPARTEMEN | `departments.name` (dicari case-insensitive; dibuat otomatis bila belum ada) → `employee_work_histories.department_id` |
| K. JABATAN | `positions.name` di bawah departemen tsb (dicari / dibuat otomatis) → `employee_work_histories.position_id` |
| L. TANGGAL BERAKHIR | `employee_work_histories.end_date` (jika M kosong, juga dipakai sebagai `actual_end`) |
| M. TANGGAL RESIGN | `employee_work_histories.actual_end` (jika L kosong, juga dipakai sebagai `end_date`); nilai L/M terisi memaksa `employment_status = resign` |
| N. TANGGAL BERGABUNG | `employee_work_histories.start_date` dan `employee_work_histories.tenure_start_date` (kosong/tidak sah = baris gagal) |
| O. STATUS KEPEGAWAIAN | `employee_work_histories.employment_status` (dinormalisasi) |
| P. TIPE GAJI | `employee_work_histories.payroll_cycle` (`monthly`/`weekly`/`daily`) |
| Q. NAMA BANK | `employee_profiles.bank_name` |
| R. NO. REKENING | `employee_profiles.bank_account_number` |
| S. NAMA REKENING | `employee_profiles.bank_account_name` |
| T. *(tidak ada header / tidak dibaca)* | — |
| U. *(tidak ada header / tidak dibaca)* | — |
| V. *(tidak ada header / tidak dibaca)* | — |
| W. HUBUNGAN KELUARGA | `employee_families.relation` (dinormalisasi; default `other`) |
| X. NAMA KONTAK DARURAT | `employee_families.name` (kontak darurat dibuat hanya bila terisi) |
| Y. L/P | `employee_families.gender` (default `L`) |
| Z. NO. TELP | `employee_families.emergency_phone` |
| AA. NPWP | `employee_profiles.npwp` dan `has_npwp=1` (jika kosong memakai NIK dari D) |
| AB. BPJS KETENAGAKERJAAN | `employee_profiles.bpjs_ketenagakerjaan` (nilai `0`/`-`/kosong dilewati) |
| AC. BPJS KESEHATAN | `employee_profiles.bpjs_kesehatan` (nilai `0`/`-`/kosong dilewati) |
| AD. PTKP | `employee_profiles.ptkp` (uppercase, spasi dihapus) |
| AE. TIPE KONTRAK | `employee_work_histories.contract_type` (dinormalisasi; bila kosong diturunkan dari status) |

Kolom lain yang ikut terisi otomatis oleh importer 2026:

| tabel.kolom | asal / nilai |
|---|---|
| `employees.uuid` | UUID baru |
| `employees.employee_code` | dibuat otomatis `EMP{YY}{0001}` |
| `employees.is_active` | `0` bila status terminal (`resign`, `fired`, `contract_end`, `retirement`, `death`) atau tanggal akhir/berakhir terisi; selain itu `1` |
| `employee_profiles.uuid`, `employee_id` | UUID baru, id karyawan hasil insert |
| `employee_work_histories.uuid`, `employee_id`, `work_base_id=NULL`, `change_reason='initial'`, `notes='Impor Excel: <nama file>'` | dibuat sistem |
| `employee_families.is_dependent=0`, `is_emergency_contact=1`, `uuid`, `employee_id` | dibuat sistem |
| `departments.code`, `departments.name` | kode dibuat dari nama (`UPPER`, non-alfanumerik → `-`, maks 50, suffix hash bila bentrok); departemen baru dibuat bila belum ada |
| `positions.code`, `positions.name`, `positions.department_id` | kode `POS-<NAMA>` (maks 50, suffix hash bila bentrok); jabatan baru dibuat bila belum ada |

---

## 4. Ringkasan perbedaan penting

| Aspek | Export | Import Template Lama | Import Karyawan 2026 |
|---|---|---|---|
| Rentang kolom | A–AD (30 kolom) | A–AE (kolom dibaca sesuai peta; K/L/M/T/U/V/AA tidak dipakai) | A–AE (peta tetap) |
| Gaji (K–M) | Diekspor dari `employee_salaries` | Tidak diimpor | Tidak diimpor |
| Kontrak (T–V) | Diekspor dari `employee_contracts` | Tidak diimpor | Tidak diimpor |
| Tipe kontrak | Tidak diekspor | AE | AE |
| Departemen | Tidak diekspor | Ditentukan otomatis dari peta jabatan | J (dibuat otomatis) |
| Tanggal akhir/resign | Tidak diekspor | Tidak diimpor | L dan M |
| NPWP | Tidak diekspor | Otomatis = NIK | AA (fallback NIK) |
| Shift (AA) | Header ada, nilai kosong | Tidak diimpor | Tidak ada (AA = NPWP) |
