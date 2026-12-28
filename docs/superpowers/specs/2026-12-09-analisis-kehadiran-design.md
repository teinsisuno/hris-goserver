# Desain — Analisis Kehadiran Manual Sync (Waktu Kerja & Overtime)

Tanggal: 2026-12-09
Status: menunggu persetujuan
Topik pemicu sesi berikutnya: **"kita kerjakan analisis kehadiran"**

## 1. Maksud dan alasan

Manual Sync saat ini hanya mendeteksi `check_in`/`check_out`. Pemilik ingin
menambahkan analisis otomatis: hari kerja, waktu kerja, overtime, status
kehadiran, dan review status. Analisis dijalankan sebagai **proses terpisah**
dari Fetch, sehingga HR bisa:

1. Fetch dan mengoreksi jam scan lebih dulu;
2. menjalankan **Hitung Waktu Kerja** untuk menghitung kolom analisis;
3. mengoreksi `hari_kerja` bila perlu;
4. Push Prepare memakai hasil analisis.

Proses terpisah dipilih (opsi B) agar Fetch tetap ringan dan analisis bisa
dijalankan ulang tanpa mengambil ulang raw scan.

## 2. Keputusan utama

- Analisis **bukan** bagian dari Fetch. Ada endpoint + tombol/modal terpisah.
- Hasil disimpan di `att_manual_detect`, bukan langsung di `att_prepares`.
- Nilai hasil analisis **ditimpa** setiap kali proses dijalankan ulang,
  termasuk `hari_kerja` yang sempat diedit HR.
- Fetch/Save mengosongkan hasil analisis yang sudah basi (lihat §11).
- Push Prepare menyalin `status`, `review_status`, dan `overtime` (lihat §13).

## 3. Sasaran

- Kolom baru di `att_manual_detect`: `hari_kerja`, `waktu_kerja`, `overtime`,
  `status`, `review_status`.
- Pengaturan Manual Sync mendapat: toggle setengah hari, toleransi waktu kerja,
  toleransi keterlambatan, dan matriks template per `employee_type × keluarga
  shift`.
- Modal **Hitung Waktu Kerja** untuk memilih karyawan/group dalam periode +
  work base + rentang tanggal.
- `hari_kerja` dapat diedit HR lewat dropdown di tabel; tombol Save per baris
  dan Save semua menyimpan jam sekaligus `hari_kerja`.
- Push Prepare memakai hasil analisis dan memetakan overtime ke `lm` atau
  `overtime` di `att_prepares`.

## 4. Bukan sasaran

- Menghitung ulang komponen payroll/gaji.
- Mengubah engine Hitung Lembur yang sudah ada.
- Menambah `hari_kerja`/`waktu_kerja` ke `att_prepares` (skema nilainya
  berbeda: `att_prepares.hari_kerja` hanya 1.00/0.75/0.50).
- Menyimpan `late_minutes` ke `att_manual_detect`.

## 5. Batasan

- Go, paket `internal/modules/attendance`; Vue 3 untuk UI.
- Tidak ada migration runner otomatis; perubahan skema lewat script SQL manual.
- Template dipilih dari `employee_type` roster dan keluarga `external_code`
  shift (fallback `external_code` roster), memakai `konstanta` yang sudah ada.
- Semua hitungan waktu dalam **menit**.

## 6. Skema data

### 6.1 `att_manual_detect`

| Kolom | Tipe | Keterangan |
|---|---|---|
| `review_status` | `VARCHAR(20)` | Rename dari `status` lama. Nilai: `perhatian`, `over_hour`, `under_hour`, `lengkap`. |
| `status` | `VARCHAR(20) NULL` | Baru. Nilai: `hadir`, `off`, `lembur`, `absent`, `izin`, `sakit`, `cuti`. |
| `hari_kerja` | `DECIMAL(3,1) NULL` | `-1.0`, `0.0`, `0.5`, `1.0`. |
| `waktu_kerja` | `INT NULL` | `raw_work_hours` dalam menit. |
| `overtime` | `INT NULL` | Overtime dalam menit (tidak pernah negatif). |

### 6.2 Migration script

`scripts/2026-12-09-att-manual-detect-analisis.sql`:

```sql
ALTER TABLE att_manual_detect
  CHANGE COLUMN status review_status VARCHAR(20) NOT NULL DEFAULT 'perhatian';

UPDATE att_manual_detect
SET review_status = 'perhatian'
WHERE review_status = 'draft';

ALTER TABLE att_manual_detect
  ADD COLUMN status VARCHAR(20) NULL AFTER review_status,
  ADD COLUMN hari_kerja DECIMAL(3,1) NULL AFTER status,
  ADD COLUMN waktu_kerja INT NULL AFTER hari_kerja,
  ADD COLUMN overtime INT NULL AFTER waktu_kerja;
```

Baris lama tidak dihitung ulang otomatis; kolom baru tetap `NULL` sampai
proses Hitung Waktu Kerja dijalankan.

## 7. Pengaturan (config `manual-sync`)

Tambahan key:

| Key | Tipe | Bawaan | Keterangan |
|---|---|---|---|
| `worktime_half_day` | bool | `false` | Aktifkan perhitungan setengah hari. |
| `worktime_tolerance_minutes` | int | `0` | Toleransi penentuan `hari_kerja` dalam menit (bukan review). |
| `late_tolerance_minutes` | int | `0` | Toleransi keterlambatan dalam menit. |
| `worktime_templates` | object | `{}` | Matriks `employee_type → keluarga → nama rule`. |

Bentuk matriks di UI:

```
FIXED        P [rule_2]  S [rule_2]  ML [rule_2]  M [rule_2]  L [rule_2]
FLEX-SHIFT   P [rule_1]  S [rule_2]  ML [rule_2]  M [rule_2]  L [rule_2]
...
```

- Baris = `employee_type` dari work pattern (ditambah yang sudah tersimpan).
- Kolom = keluarga `P`, `S`, `ML`, `M`, `L`.
- Pilihan dropdown: `rule_1`, `rule_2`, `rule_longshift`,
  `rule_longshift_nolate`, `rule_shift`, `rule_shift_nolate`.
- Sel kosong / kombinasi tak dikenal / tidak ada shift → fallback `rule_2`.
- Matriks bersifat global untuk halaman Manual Sync, bukan per work base.
  Work base hanya memilih karyawan yang diproses.
- Key config lain yang tidak dikelola form ini dikembalikan utuh saat simpan.

## 8. Aturan status dan `hari_kerja`

Urutan prioritas:

### 8.1 Cuti/izin/sakit (leave menang atas kondisi lain)

Kode leave dari `leave_requests → leave_types`:

| Kode | `status` | `hari_kerja` | `review_status` |
|---|---|---|---|
| `ITM` | izin | -1 | lengkap |
| `IMT` | izin | 0 | lengkap |
| `IPA` | izin | 0 | lengkap |
| `SKT` | sakit | 1 | lengkap |
| Cuti lain (`CT`, `CTN`, `CB`, dst.) | cuti | 1 | lengkap |

### 8.2 Tanpa leave

`employee_type` diambil dari `roster.work_pattern_type` (fallback
`work_patterns.employee_type`, lalu `FIXED`). Hanya nilai persis `"SHIFT"`
yang dianggap SHIFT; `LONGSHIFT` mengikuti aturan non-SHIFT.

| Kondisi jam | Hari | `status` | `hari_kerja` | `review_status` |
|---|---|---|---|---|
| check_in + check_out ada | holiday (SHIFT), atau holiday/Minggu (non-SHIFT) | lembur | 0 | over/under/lengkap (§8.4) |
| check_in + check_out ada | selain di atas | hadir | §8.3 | over/under/lengkap (§8.4) |
| hanya salah satu ada | apa pun | off | 0 | perhatian |
| tidak ada keduanya | hari off/dayoff | off | 0 | lengkap |
| tidak ada keduanya | hari kerja | absent | -1 | perhatian |

Catatan: aturan "tidak ada keduanya" memakai keputusan yang disetujui —
hari kerja tanpa scan = `absent`/`perhatian`; hari off = `off`/`lengkap`.

### 8.3 `hari_kerja` untuk status `hadir`

`work_hour` = `work_patterns.work_day_hours` (jam; dikonversi ke menit).
`raw` = `waktu_kerja`.

Untuk hari **Sabtu** dengan `work_patterns.sat_type = 'half'`, `work_hour`
memakai `work_patterns.half_day_hours` (jam; sama dengan engine lembur).
Sabtu `full`/`off` tetap memakai `work_day_hours`.

`effective` = `raw + worktime_tolerance_minutes`. Toleransi hanya dipakai di
sini (penentuan `hari_kerja`), tidak di `review_status`.

- `worktime_half_day` aktif:
  - `effective < work_hour / 2` → **-1**
  - `work_hour / 2 ≤ effective < work_hour` → **0.5** (tepat setengah = 0.5)
  - `effective ≥ work_hour` → **1**
- `worktime_half_day` tidak aktif:
  - `effective < work_hour` → **-1**
  - `effective ≥ work_hour` → **1**

### 8.4 `review_status`

Prioritas:

1. check_in/check_out tidak lengkap → `perhatian` (kecuali hari off tanpa jam
   → `lengkap`, dan leave → `lengkap`);
2. `raw > 900` menit (15 jam) → `over_hour`;
3. `raw < work_hour` → `under_hour` (tanpa toleransi);
4. selain itu → `lengkap`.

Aturan ini juga berlaku pada baris `lembur`.

## 9. Template waktu kerja dan overtime

### 9.1 `late_minutes`

```
late = max(0, check_in − (schedule_in + late_tolerance_minutes))
```

Toleransi adalah tenggang setelah `schedule_in`: datang lebih awal atau
terlambat dalam batas toleransi menghasilkan `late = 0`, dan hanya kelebihan
keterlambatan yang dihitung. Dalam menit. Jika `check_in` atau `schedule_in`
tidak ada → `late = 0`.
`schedule_in` = `sch_shifts.work_hour_start`.

### 9.2 `raw_work_hours` (`waktu_kerja`)

| Rule | Rumus |
|---|---|
| `rule_1` | `max(0, (check_out − schedule_in) − late)` |
| `rule_2` | `max(0, check_out − check_in)` |
| `rule_longshift` | `max(0, (check_out − schedule_in) − late)` |
| `rule_longshift_nolate` | `max(0, check_out − check_in)` |
| `rule_shift` | `max(0, (check_out − schedule_in) − late)` |
| `rule_shift_nolate` | `max(0, check_out − check_in)` |

Jika `schedule_in` kosong pada rule yang memakainya → pakai `check_in`
(`late = 0`). Jika salah satu jam tidak ada → `raw = 0`.

### 9.3 `overtime`

| Rule | Senin–Jumat | Sabtu | Minggu/holiday |
|---|---|---|---|
| `rule_1` | `max(0, raw − work_hour)` | sama | sama |
| `rule_2` | `max(0, raw − work_hour)` | sama | sama |
| `rule_longshift` | `max(0, 180 − late)` | `max(0, 300 − late)` | Minggu (bukan holiday): `check_out − check_in` (tanpa batas 480); holiday: `max(0, 480 − late)` |
| `rule_longshift_nolate` | `180` | `300` | Minggu (bukan holiday): `check_out − check_in` (tanpa batas 480); holiday: `480` |
| `rule_shift` | `0` | `max(0, 120 − late)` | `max(0, 480 − late)` (hanya holiday) |
| `rule_shift_nolate` | `0` | `120` | `480` (hanya holiday) |

- Nilai dalam menit; tidak pernah negatif.
- Untuk `rule_shift`, Minggu yang bukan holiday **bukan** bucket holiday →
  overtime 0, meskipun statusnya `lembur` (lihat §17).
- Baris leave/off/absent/jam tidak lengkap → `waktu_kerja = 0`,
  `overtime = 0`.

## 10. Proses Hitung Waktu Kerja

### 10.1 Endpoint

`POST /api/v1/attendance/manual-sync/worktime`

Permission: `create attendances` (sama dengan Fetch/Lengkapi). Tolak bila
payroll periode terkunci (`rejectPayrollLocked`).

Body:

```json
{
  "period_id": 1,
  "work_base_id": 2,
  "start_date": "2026-12-01",
  "end_date": "2026-12-31",
  "employee_ids": [1, 2],
  "group_codes": ["P"]
}
```

Validasi dan scope seperti `push-prepare`: periode, work base, rentang di dalam
periode, karyawan/group; scope = membership periode ∩ work base ∩ pilihan.
Jika scope kosong → 422.

### 10.2 Perhitungan per baris

Untuk setiap baris `att_manual_detect` dalam scope:

1. Muat roster/shift/work pattern (`schedule_in`, `work_hour`, `is_dayoff`,
   `external_code`, `employee_type`), leave, hari libur, dan hari Minggu.
2. Pilih template: `worktime_templates[employee_type][keluarga]`; kosong →
   `rule_2`.
3. Tentukan `status` dan `hari_kerja` (§8).
4. Hitung `late`, `raw`, `overtime` (§9).
5. Tulis `hari_kerja`, `waktu_kerja`, `overtime`, `status`, `review_status`.
   Semua nilai lama ditimpa.
6. Baris yang tidak bisa dihitung (roster/shift hilang) → hitung dengan
   fallback yang tersedia; jika jam tidak lengkap, ikuti §8.

Statistik respons: `processed`, `updated`, `failed` + pesan. Baris terkunci
payroll tidak diproses karena endpoint sudah menolak.

### 10.3 Modal UI

Tombol **Hitung Waktu Kerja** di toolbar Manual Sync, membuka modal seperti
Lengkapi/Push: daftar karyawan anggota periode di work base aktif, pencarian,
pilih semua, dan pilihan group (opsional). Setelah selesai, tabel dimuat ulang
dan banner menampilkan statistik.

## 11. Fetch dan Save

### 11.1 Fetch

- Fetch tetap hanya mengisi `check_in`/`check_out`, `raw_logs`,
  `window_logs`, `auto_detect`, `detection_window`, dan penanda manual.
- Baris baru: `review_status` = `lengkap` bila IN+OUT ada, `perhatian` bila
  tidak. `status`, `hari_kerja`, `waktu_kerja`, `overtime` = `NULL`.
- **Dengan Timpa**: baris yang diproses di-reset — `hari_kerja`,
  `waktu_kerja`, `overtime`, `status` = `NULL`; `review_status` dihitung ulang
  seperti baris baru.
- **Tanpa Timpa**: hanya sisi jam yang kosong diisi; kolom hasil analisis
  dibiarkan apa adanya (bisa basi sampai Hitung dijalankan lagi).
- Nilai `draft` tidak dipakai lagi.

### 11.2 Save per baris / Save semua

- Menyimpan `check_in`/`check_out`, penanda manual, dan `hari_kerja` dari
  payload.
- Mengosongkan `waktu_kerja`, `overtime`, `status` untuk baris yang disimpan.
- `review_status` dihitung ulang: `lengkap` bila IN+OUT ada, `perhatian` bila
  tidak.
- `hari_kerja` ditulis bila dikirim frontend (selalu dikirim, termasuk nilai
  hasil edit dropdown); bila tidak dikirim, dibiarkan.
- Frontend menandai perubahan `hari_kerja` sebagai dirty, sehingga guard
  "belum disimpan" mencakup dropdown ini.

## 12. Tampilan Manual Sync

- Kolom tabel baru: **Hari Kerja** (dropdown -1, 0, 0.5, 1), **Waktu Kerja**
  (menit), **Overtime** (menit), **Status**, **Review Status**.
- Badge status memakai `status`; badge review memakai `review_status`.
- `-1` dan `0.5` diberi warna berbeda agar mudah terlihat.
- Nilai `NULL` ditampilkan `—` (belum dihitung).
- Filter/pencarian dan paginasi tidak berubah.
- Tombol **Hitung Waktu Kerja** di toolbar, di samping Lengkapi/Push Prepare.

## 13. Push Prepare

- `status` dan `review_status` disalin dari `att_manual_detect` apa adanya.
- Overtime:
  - hari **Minggu atau holiday** → `att_prepares.lm = overtime`,
    `lm_count = 0`;
  - hari lain (termasuk Sabtu) → `att_prepares.overtime = overtime`,
    `overtime_count = 0`.
- `hari_kerja` dan `waktu_kerja` **tidak** disalin.
- Bila `status` masih `NULL` (belum dihitung), Push tetap berjalan dengan
  derivasi lama sebagai fallback dan menambahkan peringatan
  "N baris belum dihitung" ke pesan respons.
- Baris terkunci tetap dilewati seperti sekarang.

## 14. API dan data

- `GET /manual-sync/data`: tambah `hari_kerja`, `waktu_kerja`, `overtime`,
  `status`, `review_status`.
- `POST /manual-sync/save`: item boleh membawa `hari_kerja`.
- `POST /manual-sync/worktime`: proses baru (§10).
- `POST /manual-sync/push-prepare`: mapping baru (§13).
- Permission tidak berubah.

## 15. Migrasi dan kompatibilitas

- Rename `status` → `review_status`; nilai `draft` → `perhatian`.
- Kolom baru nullable, sehingga UI aman menampilkan `—`.
- Kode yang membaca `status` lama (struct, query, response, badge) harus
  dipindah ke `review_status`; `status` baru khusus status kehadiran.
- Script SQL dijalankan manual di dev dan produksi.

## 16. Pengujian

Unit test (fungsi murni):

- `late_minutes` clamp dan toleransi; `schedule_in` kosong.
- Setiap rule: `raw`, overtime weekday/Sabtu/Minggu/holiday, clamp 0.
- Setengah hari: batas tepat `work_hour/2` → 0.5; aktif/nonaktif.
- Review status: perhatian, over_hour, under_hour, lengkap; lembur ikut dinilai.
- Status/hari_kerja: leave ITM/IMT/IPA/SKT/lain, off, absent, hadir, lembur,
  jam tidak lengkap.
- Template: lookup `employee_type × keluarga`, fallback `rule_2`, family kosong.

Integration test:

- Hitung Waktu Kerja menulis kelima kolom untuk scope terpilih.
- Rerun menimpa `hari_kerja` hasil edit HR.
- Save menyimpan `hari_kerja` dan mengosongkan `waktu_kerja`/`overtime`/`status`.
- Fetch dengan Timpa mengosongkan hasil analisis; tanpa Timpa tidak.
- Push Prepare memetakan Minggu/holiday ke `lm` dan hari kerja ke `overtime`.
- Push dengan baris belum dihitung memberi peringatan dan tetap berjalan.

Verifikasi: `go build ./...`, `go vet`, `go test ./...`, integration
`HRIS_ATT_IT=1`, `npm --prefix web run build`.

## 17. Keputusan yang perlu dikonfirmasi saat eksekusi

1. **`absent` vs `off` tanpa jam**: desain memakai `absent`/`perhatian` untuk
   hari kerja tanpa scan, dan `off`/`lengkap` untuk hari off. Ini mengoreksi
   jawaban awal yang menyebut "tidak ada keduanya = off/lengkap".
2. **`LONGSHIFT`** diperlakukan sebagai non-SHIFT (lembur saat holiday dan
   Minggu), karena aturan Anda memakai perbandingan persis `"SHIFT"`.
3. **`rule_shift` Minggu**: overtime 0 karena aturan menulis "hanya holiday",
   meskipun statusnya `lembur` untuk non-SHIFT.
4. **Tanpa Timpa**, hasil analisis lama dipertahankan; bisa basi sampai Hitung
   dijalankan lagi.
5. **Edit `hari_kerja` oleh HR ditimpa** saat Hitung dijalankan ulang.
6. **Overtime negatif dijadikan 0.**
7. **`review_status` baris leave = `lengkap`.**

## 18. Yang diserahkan ke pelaksana

- Tata letak kolom baru dan dropdown di tabel.
- Bentuk modal Hitung Waktu Kerja (mengikuti modal Lengkapi).
- Nama file/struktur helper aturan hitung (disarankan satu file rule + test
  tabel).
- Pesan statistik dan peringatan Push Prepare.
- Penyesuaian teks bantuan di Pengaturan → Deteksi.
