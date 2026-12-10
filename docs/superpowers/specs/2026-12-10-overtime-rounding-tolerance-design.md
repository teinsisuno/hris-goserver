# Desain Toleransi Pembulatan Lembur

Tanggal: 2026-12-10
Status: disetujui

## Intent

Hasil lembur (OV) dan lembur minggu/libur (LM) dibulatkan ke kelipatan
**30 menit**, dengan toleransi pembulatan yang dapat diatur dari halaman
Hitung Lembur dan UM.

Rumus yang disepakati:

```
rounded = floor((m + (T - 1)) / 30) × 30
```

`m` = menit hasil lembur sebelum pembulatan, `T` = toleransi pembulatan
dalam menit. Contoh `T = 6`: 0–24 → 0, 25–54 → 30, 55–84 → 60,
85–114 → 90.

## Kondisi sekarang

- `roundUpInterval(m, interval, threshold)` di `overtime.go` sudah
  menghitung `floor((m + threshold) / interval) × interval`.
- `computeDayTime` sudah membulatkan OV dan LM sebelum batas maksimal
  lembur; interval dan threshold dibaca dari
  `attendance_calculator_configs` (Global: 30 dan 5).
- Belum ada pengaturan pembulatan di halaman Hitung Lembur dan UM.
- Threshold 5 ekuivalen dengan toleransi 6, karena
  `threshold = T - 1`.

## Keputusan

1. Tambah field **Toleransi pembulatan (menit)** di tab **General**
   halaman Hitung Lembur dan UM, key `rounding_tolerance_minutes`,
   default **6**.
2. Bila `T > 0`: mesin memakai interval **30** dan
   `threshold = T - 1`. Nilai ini **menimpa** threshold Calculator
   Configs untuk mesin Hitung Lembur.
3. Bila `T = 0` atau tidak diisi: fallback ke perilaku lama, yaitu
   `rounding_interval`/`rounding_threshold` dari page
   `hitung-lembur-engine` lalu Calculator Configs.
4. Pembulatan berlaku untuk **OV dan LM**, sebelum cap maksimal lembur,
   sama seperti perilaku sekarang.

## Non-goals

- Tidak mengubah rumus rule lembur (`rule_1`, `rule_2`, `rule_shift`,
  `rule_logshift`).
- Tidak menambah pengaturan interval; interval tetap 30.
- Tidak mengubah UI Calculator Configs; nilainya hanya menjadi fallback.

## Perubahan

- Backend: default `rounding_tolerance_minutes` di
  `defaultsFor("hitung-lembur-general")`.
- Backend: helper resolusi pembulatan (toleransi halaman → interval 30,
  threshold `T-1`) dipakai `overtime_engine_job.go`.
- Frontend: default dan validasi di `settingsDefaults.js`, field baru di
  `GeneralTab.vue`.
- Test: batas 24/25, 54/55, 84/85, 114/115, nilai 0, dan fallback saat
  toleransi 0.

## Risiko

- Mengubah toleransi lalu menjalankan ulang Hitung Lembur akan mengubah
  hasil periode tersebut; baris lama tidak berubah sampai job dijalankan.
- Nilai default 6 dipilih agar hasil yang sudah ada (threshold 5) tidak
  berubah saat fitur ini dipasang.
