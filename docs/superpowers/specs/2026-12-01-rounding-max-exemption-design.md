# Pembulatan Lembur 30 Menit & Pengecualian Maks Lembur Minggu/Libur — Design

**Tanggal:** 1 Desember 2026
**Status:** draft — menunggu persetujuan
**Halaman:** `/admin/attendance/hitung-lembur-dan-um`

## 1. Tujuan

Dua perubahan pada Hitung Lembur dan UM:

1. **Pembulatan waktu lembur.** Saat Hitung Lembur, durasi lembur dibulatkan per 30 menit dengan ambang 25 menit: `0–24 → 0`, `25–54 → 30`, `55–84 → 60`, dan seterusnya. Berlaku untuk kolom `overtime` dan `lm`.
2. **Pengecualian maks lembur Minggu/Libur.** Di tab General, field **Maks lembur — Minggu/Libur** mendapat daftar karyawan yang dikecualikan. Untuk karyawan terpilih, cap `sunday_holiday` tidak berlaku (dianggap tanpa batas). Cap Workday dan Sabtu tidak berubah.

## 2. Keputusan

- Pembulatan memakai `rounding_interval` / `rounding_threshold` dari `attendance_calculator_configs`, dengan default `30` / `5` — sama dengan engine lama (`roundUpInterval` di `overtime.go`). Kombinasi ini menghasilkan persis interval yang diminta.
- Pembulatan diterapkan setelah rule waktu menghasilkan menit mentah, **sebelum** `maks_lembur` memotong hasil, sehingga hasil akhir tidak pernah melebihi cap.
- Pembulatan berlaku untuk `Overtime` dan `LM`; `LateMinutes` tidak dibulatkan.
- Pengecualian disimpan di record `hitung-lembur-general` sebagai `sunday_holiday_exempt_employee_ids` (array ID numerik). Hanya berlaku untuk hari Minggu/libur.
- UI memakai `SearchableMultiSelect.vue` yang sudah dipakai tab Rate UM; daftar karyawan sudah dimuat di offcanvas (`all_work_bases=1`).

## 3. Non-goals

- Tidak menambah UI pengaturan interval/threshold pembulatan.
- Tidak mengubah cap Workday/Sabtu atau rumus uang (`overtime_rule_money.go`).
- Tidak mengubah endpoint, skema tabel, atau permission.

## 4. Perubahan

### 4.1 Engine waktu — `internal/modules/attendance/overtime_rule_time.go`

- `timeInput` mendapat `RoundingInterval` dan `RoundingThreshold int` (`0` = tanpa pembulatan, menjaga test murni yang ada tetap valid).
- Di `computeDayTime`, setelah switch rule dan sebelum blok `MaxMinutes`:
  `res.Overtime = roundUpInterval(res.Overtime, in.RoundingInterval, in.RoundingThreshold)` dan hal yang sama untuk `res.LM`.

### 4.2 Job Hitung Lembur — `internal/modules/attendance/overtime_engine_job.go`

- Ambil `cfg := engine.config(wpID)` lalu `roundingValue(engine.setting, cfg, "rounding_interval", 30)` dan `roundingValue(engine.setting, cfg, "rounding_threshold", 5)`; isikan ke `timeInput`.
- Baca `sunday_holiday_exempt_employee_ids` dari config General ke himpunan ID.
- Fungsi bantu kecil `hitungLemburEffectiveMax(maxByDay, day, exempt bool)`: mengembalikan `0` bila `exempt` dan hari `daySunday`/`dayHoliday`; selain itu `hitungLemburMaxMinutes(maxByDay, day)`. Dipakai untuk `MaxMinutes`.

### 4.3 Backend config — `internal/modules/attendance/util.go`

- `defaultsFor("hitung-lembur-general")` menambah `"sunday_holiday_exempt_employee_ids": []any{}`.

### 4.4 Frontend config — `.../composables/settingsDefaults.js`

- `SETTINGS_DEFAULTS['hitung-lembur-general']` menambah `sunday_holiday_exempt_employee_ids: []`.
- `prepareForSave` untuk general menormalkan daftar ke ID numerik unik > 0.

### 4.5 Tab General — `.../Components/GeneralTab.vue`

- Props baru: `employees`, `loading`, `error` (pola sama dengan `RateUmTab`).
- Di bawah tiga input maks lembur, tambah blok **Karyawan dikecualikan dari batas Minggu/Libur** memakai `SearchableMultiSelect` yang menulis ke `draft.sunday_holiday_exempt_employee_ids`.
- Tampilkan status loading/error daftar karyawan tanpa memblokir input nominal.

### 4.6 Offcanvas — `.../Components/SettingsOffcanvas.vue`

- Kirim `employees`, `employeesLoading`, `employeesError` ke `GeneralTab`.

## 5. Verifikasi

- Unit test baru untuk pembulatan batas `24/25/54/55/84` pada `computeDayTime`, termasuk LM.
- Unit test `hitungLemburEffectiveMax` (exempt hanya Minggu/libur).
- Perbarui ekspektasi `TestHitungLemburJobRuleSelection` (integration, `HRIS_ATT_IT=1`) agar memakai menit terbulatkan.
- `go build ./...`, `go test ./internal/modules/attendance/...`, `cd web && npm run build`.
- Manual: Hitung Lembur menampilkan menit kelipatan 30; karyawan terpilih tidak terpotong cap Minggu/Libur.

## 6. Risiko

- Config calculator di DB dev bisa punya interval selain 30; hasil mengikuti config (sama seperti engine lama). Bila perlu interval tetap 30, ubah config di database.
- Test integration lama mengasumsikan menit mentah; perlu disesuaikan.
