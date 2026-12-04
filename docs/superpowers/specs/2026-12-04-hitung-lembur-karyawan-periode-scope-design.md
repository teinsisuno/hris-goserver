# Hitung Lembur dan UM — Karyawan Dibatasi Karyawan Periode

Tanggal: 2026-12-04
Status: disetujui (arahan pemilik produk)

## Tujuan

Di `/admin/attendance/hitung-lembur-dan-um`, karyawan yang **tampil dan dihitung**
hanya anggota **Karyawan Periode** (`employee_period_members`) untuk
**periode terpilih × work base terpilih**. Filter group tetap berlaku, tetapi
hanya sebagai irisan: anggota group yang bukan anggota periode tidak muncul.

Rentang tanggal (`start_date`–`end_date`) di dalam periode terpilih **tetap
dipakai** sebagai dasar agregasi baris `att_prepares` dan sebagai rentang kerja
job Hitung Lembur. Yang berubah hanya penentuan **siapa** karyawannya.

## Latar belakang

Saat ini daftar karyawan halaman ini diambil dari:

```go
baseIDs := h.employeeIDsInWorkBasePeriod(wb, startDate, endDate)              // riwayat penempatan
baseIDs = intersectIDs(baseIDs, h.employeeIDsInPeriodMembershipRange(startDate, endDate, wb))
```

Dua masalah:

1. Keanggotaan dicari lewat **overlap tanggal** `pay_periods`, bukan
   `period_id` yang dipilih. Bila dua periode beririsan tanggal (mis. 1–30 Nov
   dan 21 Nov–20 Des), anggota keduanya ikut; bila tanggal diedit manual,
   scope ikut tanggal, bukan periode.
2. Hasilnya masih di-AND dengan riwayat penempatan, sehingga anggota periode
   yang riwayat penempatannya tidak beririsan (atau kosong) **hilang** — padahal
   aturan `/admin/attendance/sync` yang baru menjadikan keanggotaan sebagai
   penentu, bukan penempatan.

Job Hitung Lembur (tahap 1) bahkan sama sekali tidak memakai keanggotaan.

## Goals

- `GET /attendance/prepare/overtime-summary` menerima `period_id`. Bila dikirim:
  daftar = `employee_period_members` untuk `period_id` + `work_base_id`,
  **tanpa** irisan riwayat penempatan.
- `GET /attendance/prepare/overtime-navigation` memakai scope yang sama.
- `GET /attendance/prepare/overtime-summary/export` dan
  `GET /attendance/prepare/overtime-roster/export` memakai scope yang sama.
- `POST /attendance/prepare/hitung-lembur` menerima `period_id`. Bila dikirim,
  job hanya memuat baris `att_prepares` milik anggota periode itu di buku itu.
- `period_id` tidak valid → `422` field `period_id`, bukan daftar kosong.
- Filter `group_codes[]`/`group` yang sudah ada otomatis menjadi irisan.
- Tanpa `period_id` (mis. daftar periode gagal dimuat), perilaku lama tidak
  berubah.

## Non-goals

- Tidak mengubah tahap 2 (`hitung-uang-lembur`) — sudah memakai keanggotaan
  periode.
- Tidak mengubah `att_prepares`, Sync, Manual Sync, atau Push Prepare.
- Tidak menambah kolom/tabel baru.
- Tidak mengubah arti kolom rekap (hadir, LM, lembur tetap dari `att_prepares`
  dalam rentang tanggal).

## Desain

### Helper scope

Satu helper di `internal/modules/attendance/util.go`:

```go
// overtimeEmployeeIDs returns the employee scope of the Hitung Lembur page.
// With a period, membership of that period × work base is the authority.
// Without one, the legacy placement ∩ membership-range intersection is kept.
func (h *handler) overtimeEmployeeIDs(periodID, workBaseID int64, start, end string) ([]int64, error)
```

- `periodID > 0` → `employeeIDsInPeriodMembershipStrict(periodID, workBaseID)`
  (tanpa riwayat penempatan, tanpa filter tanggal periode).
- `periodID == 0` → perilaku lama: `employeeIDsInWorkBasePeriodStrict` ∩
  `employeeIDsInPeriodMembershipRange`.

Job tahap 1 memakai helper kedua `hitungLemburEmployeeIDs` dengan aturan:

- `periodID > 0` → himpunan yang sama dengan halaman (keanggotaan periode).
- `periodID == 0` → **scope job lama**: `employeeIDsInWorkBasePeriodStrict`
  saja (lebih lebar dari daftar halaman). Ini disengaja agar pemanggil lama
  yang belum mengirim `period_id` tetap menghitung baris yang sama seperti
  sebelumnya; halaman selalu mengirim `period_id`.

Semua endpoint di atas memakai helper ini agar daftar, ekspor, navigasi, dan
job tidak pernah berbeda.

### Validasi `period_id`

- GET: pakai `h.queryPeriodID(w, q.Get("period_id"))` yang sudah ada
  (`prepare.go`) — 422 `The selected period id is invalid.`
- POST `hitung-lembur`: validasi body dengan pola yang sama
  (`periodBounds(id) == nil` → 422). Nilai kosong/absen = tanpa periode.
- Job menyimpan `period_id` di `attendance_jobs.period_id` (kolom sudah ada);
  kunci anti-duplikat tetap `(type, work_base_id, start_date, end_date)`.

### Endpoint

| Endpoint | Perubahan |
|---|---|
| `overtime-summary` | `period_id` → `overtimeEmployeeIDs`; sisa query (search, group, agregasi, nominal UM/lembur, `has_stage1_data`) tidak berubah. |
| `overtime-navigation` | `period_id` → `overtimeEmployeeIDs` agar prev/next konsisten dengan daftar. |
| `overtime-summary/export` | idem; `period_id` dibaca dari query. |
| `overtime-roster/export` | idem. |
| `hitung-lembur` | body `period_id`; `ids := hitungLemburEmployeeIDs(periodID, wb, start, end)`; `startJob(..., periodID, ...)`; `runHitungLemburJob(jobID, start, end, wb, periodID)` menghitung ulang scope yang sama di dalam job (bukan dari body) agar konsisten. |

### Frontend

`web/src/Pages/Admin/Attendance/HitungLemburDanUm/Index.vue`

- `handleCalculate()` mengirim `period_id: selectedPeriodId.value`.
- `handleExport()` dan `handleExportRoster()` menambahkan `period_id` (bila ada).
- Input tanggal mulai/akhir diberi `:min`/`:max` dari `selectedPeriod`
  (`start_date`/`end_date`) supaya rentang tetap di dalam periode terpilih.
- Link ke halaman Detail membawa `period_id`.

`Detail.vue`

- Membaca `period_id` dari query, meneruskannya ke `overtime-navigation`, dan
  menyertakannya di link kembali.
- Export detail tetap per karyawan (tidak perlu scope periode).

## Perilaku yang diharapkan

- Anggota periode tanpa riwayat penempatan di buku itu → **tetap tampil** dan
  ikut dihitung (keanggotaan sudah membawa `work_base_id`).
- Non-anggota yang punya `att_prepares` di rentang itu → tidak tampil dan tidak
  dihitung job.
- Anggota group yang bukan anggota periode → tidak tampil (group hanya irisan).
- Anggota periode yang belum punya `att_prepares` → tampil dengan angka nol.
- Periode tanpa anggota di buku itu → tabel kosong dengan pesan yang ada.
- Tanpa `period_id` → hasil persis seperti sekarang.

## Testing

- Integration test `internal/modules/attendance/overtime_period_scope_integration_test.go`
  (gate `HRIS_ATT_IT=1`, fixture `seedPushPrepareFixture`), memeriksa:
  - summary + `period_id` hanya memuat 4 anggota fixture, bukan `outsider`
    yang punya `att_prepares`;
  - anggota tanpa riwayat penempatan tetap muncul;
  - `group_codes[]` × `period_id` menyisakan satu anggota group;
  - navigation memakai scope yang sama;
  - `overtimeEmployeeIDs` (dipakai job) mengembalikan himpunan yang sama;
  - `period_id` tidak valid → 422 pada summary, navigation, kedua export, dan
    `hitung-lembur`.
  - tanpa `period_id` → perilaku lama (outsider ikut bila punya penempatan).
- Unit test `query`/scope helper bila memungkinkan tanpa DB.
- `go build ./...`, `go vet ./...`, `go test ./internal/modules/attendance`,
  `npm run build` di `web/`.
