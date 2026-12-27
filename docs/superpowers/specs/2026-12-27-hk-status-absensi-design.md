# Rancangan: Penentuan HK dari Jenis Hari, Status, dan Absensi

**Tanggal:** 27 Desember 2026
**Status:** disetujui

## Masalah

`computeWorktime` saat ini menentukan `hari_kerja` untuk baris `hadir` dengan
membandingkan menit kerja (`waktu_kerja`) langsung terhadap
`sch_work_patterns.work_day_hours`: bila kurang sedikit saja (mis. 537 vs 540
menit) HK menjadi `-1`, walaupun status `hadir` dan absensi ada. Ada 298 baris
`hadir` dengan HK `-1` di data lokal.

## Aturan Baru

HK ditentukan berurutan dari atas (keputusan disetujui 2026-12-27):

```
1. Hari kerja? (roster / pola kerja)
   └ OFF / LIBUR / dayoff  → status off,    HK 0   (selesai)
2. Minggu / hari libur?
   └ SHIFT + holiday        → lembur (kalau ada scan), HK 0
   └ non-SHIFT Minggu/libur → lembur (kalau ada scan), HK 0; tanpa scan → off, HK 0
3. Status cuti / izin / sakit (pengajuan cuti approved)
   └ ITM                   → izin,  HK -1
   └ IMT / IPA             → izin,  HK 0
   └ SKT                   → sakit, HK 1
   └ cuti lainnya          → cuti,  HK 1
4. Jam scan (check_in / check_out)
   └ dua-duanya ada        → hadir, HK mengikuti ambang di bawah
   └ hanya satu ada        → off / perhatian, HK 0
   └ tidak ada             → absent, HK -1
5. Beri nilai HK
```

Untuk baris `hadir` (dua scan ada), `work_hour` adalah jam kerja efektif hari
itu dalam menit: `work_day_hours × 60`; untuk Sabtu dengan
`sat_type = half`, memakai `half_day_hours × 60`. Bila tidak tersedia,
fallback 480 menit.

| Jam kerja (`raw`) | HK |
|---|---|
| `< work_hour / 2` | **0** |
| `≥ work_hour / 2` dan `< work_hour − 120` | **0.5** |
| `≥ work_hour − 120` | **1** |

Contoh Senin–Jumat pola 9 jam (540): `< 270` → 0; `270–419` → 0.5;
`≥ 420` → 1. Contoh Sabtu 6 jam (360): `< 180` → 0; `180–239` → 0.5;
`≥ 240` → 1.

`waktu_kerja`, `overtime`, dan `review_status` (`under_hour`/`over_hour`/
`lengkap`) tetap dihitung dari jam seperti sekarang.

## Keputusan Pelaksana

1. **Langkah 1 (dayoff)** memakai `IsDayoff` yang sudah ada (pola
   `OFF`/`LIBUR`, `roster.IsDayoff`, atau `shift.IsDayoff`). Baris dayoff
   menghasilkan `status=off`, `hari_kerja=0`, `waktu_kerja=0`, `overtime=0`;
   `review_status=lengkap` bila tidak ada scan, `perhatian` bila ada scan.
2. **Langkah 2**:
   - non-SHIFT Minggu/libur: dua scan → `lembur`, HK 0, hitung waktu/overtime/
     review; satu scan → `off`, HK 0, `perhatian`; tanpa scan → `off`, HK 0,
     `lengkap`.
   - SHIFT holiday: dua scan → `lembur`, HK 0, hitung waktu/overtime/review;
     satu scan → `off`, HK 0, `perhatian`; tanpa scan → `absent`, HK -1,
     `perhatian`.
   - SHIFT pada Minggu non-holiday bukan lembur → lanjut ke langkah 3–4.
3. **Langkah 3** kode leave tidak berubah. Leave tetap dibaca lewat
   `att_manual_detect.leave_id` yang disinkronkan `syncLeaveIDs` dari
   pengajuan cuti approved.
4. **Langkah 4** dua scan → `hadir`, HK memakai tiga ambang di atas.
   Satu scan → `off`/0/`perhatian`; tanpa scan → `absent`/-1/`perhatian`.
5. **Opsi Pengaturan** `worktime_half_day` dan `worktime_tolerance_minutes`
   **tidak dihapus** dari UI/config, tetapi tidak lagi memengaruhi HK.
   `late_tolerance_minutes`, `rounding_tolerance_minutes`, dan
   `worktime_templates` tetap dipakai.
6. **Hitung ulang tetap menimpa** seluruh kolom analisis (tidak ada penanda
   edit manual). Dengan aturan baru, baris `hadir` bernilai 0/0.5/1 sesuai
   ambang, bukan -1.
7. **Auto Sync** memakai `computeWorktime` yang sama. Pemetaan
   `allowedHariKerja` tidak berubah: hanya 0.5/0.75/1 yang ditulis ke
   `att_prepares`; nilai -1 tidak menimpa nilai lama (D-12).
8. Tidak ada perubahan skema database, frontend, atau `worktimeConfigFromPage`.

## Cakupan Perubahan

- `internal/modules/attendance/manualsync_worktime.go` — urutan aturan
  `computeWorktime`; ganti `hariKerjaForHadir` dengan fungsi ambang HK baru.
- Test unit `manualsync_worktime_test.go` dan test integrasi terkait
  disesuaikan; tambah kasus hierarchy dan ambang 0/0.5/1.

## Non-Goals

- Menambah kolom/penanda edit manual HK.
- Mengubah UI Pengaturan atau menghapus opsi config lama.
- Mengubah rumus `waktu_kerja`, `overtime`, `late_minutes`, atau aturan
  pembulatan overtime.
