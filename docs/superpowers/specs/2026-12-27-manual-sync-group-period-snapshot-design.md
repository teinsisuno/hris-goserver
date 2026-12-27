# Rancangan: Filter Group Manual Sync & Auto Sync dari Snapshot Karyawan Periode

**Tanggal:** 27 Desember 2026
**Status:** disetujui (pendekatan A, snapshot murni)

## Tujuan

Filter group di halaman Manual Sync dan Auto Sync membaca `employee_period_members.groups`
(snapshot karyawan periode) untuk `pay_period_id` × `work_base_id` terpilih, bukan lagi
`employee_group_members` live.

## Cakupan

- Manual Sync: `/manual-sync/data` (filter tab + `employee.group_codes`), `/manual-sync/employees`
  (modal Fetch/Lengkapi/Hitung Waktu Kerja), Push Prepare, Hitung Waktu Kerja.
- Auto Sync: `data`, `stats`, scope body (fetch/lengkapi/write), `lock`, `employees` (lewat
  `manualSyncEmployees`), dan `group_codes` per karyawan di payload.
- Daftar kode/label group yang bisa dipilih di Pengaturan → Group dan modal Push Prepare tetap
  berasal dari `employee_group_masters`.

## Keputusan

1. **Snapshot murni:** `groups` NULL/kosong/invalid berarti tidak punya group (tidak cocok
   filter/tab mana pun). Tidak ada fallback ke `employee_group_members`.
2. **Pendekatan A:** helper Go membaca snapshot per periode × work base lalu menyaring daftar
   ID yang sudah dibatasi keanggotaan periode. Tidak ada filter JSON di SQL.
3. Snapshot mengikuti data periode: perubahan group master baru terbaca setelah snapshot
   diperbarui (tambah member/carry-forward/Update Data di Karyawan Periode).

## Implementasi

- File baru `internal/modules/attendance/period_group.go`:
  - `parsePeriodGroupCodes(raw []byte) []string` — parse JSON snapshot, trim, abaikan kosong/duplikat.
  - `(h *handler) periodGroupCodesByEmployee(periodID, workBaseID int64) map[int64][]string`.
  - `filterEmployeeIDsByGroupCodes(ids []int64, byEmp map[int64][]string, codes []string) []int64`.
- Ganti semua pemakaian `employee_group_members` di alur Manual Sync + Auto Sync dengan helper di
  atas; hapus `employeeIDsInGroupCodes` yang tidak lagi dipakai.
- Frontend tidak berubah (tetap mengirim `group_codes[]` berisi kode dari master).

## Tes

- Unit test parsing + filter (tanpa DB).
- Integrasi Manual Sync: snapshot dipakai walau keanggotaan live beda; NULL snapshot tidak cocok;
  `employee.group_codes` dari snapshot; push prepare & worktime memakai snapshot.
- Integrasi Auto Sync: filter/data/stats/lock memakai snapshot.
