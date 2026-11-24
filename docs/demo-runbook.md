# Runbook Demo — 24 Nov 2026, 14.00

## Sebelum presentasi

```bash
cd /d/hris-goserver

# 1. data bersih dari salinan produksi (menghapus sisa data uji)
bash scripts/reset-db.sh

# 2. build frontend (sekali; ulangi hanya jika web/src berubah)
cd web && npm run build && cd ..

# 3. build & jalankan server
go build -o hris.exe ./cmd/hris
./hris.exe
```

Buka `http://127.0.0.1:8090` — login `superadmin@uranop.com` / `PassTersulit2026`.

## Alur demo (15 menit)

1. **Login** — form asli, masuk ke Dashboard.
2. **Dashboard** — 226 karyawan, cuti/izin periode, total payroll, kontrak berakhir, grafik 6 periode.
3. **Data Karyawan** — daftar per work base (BASE-01), statistik, filter, detail karyawan.
4. **Pengelolaan Gaji** — Karyawan Periode: 206 anggota, 35 belum masuk, komponen gaji per orang.
5. **Kehadiran → Resume Kehadiran** — HK, deduct, cuti/izin/sakit, terlambat, LM/lembur dari data asli.
6. **Kehadiran → Sync Kehadiran** — tampilkan halaman; jelaskan Audit Kehadiran (job background).
7. **Payroll → Gaji Karyawan** — pilih periode November 2026, tabel payroll.
8. **Laporan → Rekap Gaji** — section per Group Karyawan, total Rp 651 juta; klik Export.
9. **Laporan → Lembur & Uang Makan** — 206 karyawan, 202 punya data, 30 hari.
10. **Laporan → Laporan Kehadiran / BPJS / Cuti** — tunjukkan beberapa.
11. **File Manager** — folder Data Sample.
12. **Settings** — umum, karyawan, payroll.

## Kalau ada yang ditanya "apakah sudah semua?"

Jawab jujur dengan status board:
- Core web sudah jalan dan terverifikasi pada data asli (151 endpoint GET 200, 0 error 500, 36/42 bentuk respons identik dengan Laravel).
- Ekspor Excel utama sudah menghasilkan file valid.
- **Desktop offline** dan **engine Supervisor B4** belum dikerjakan — itu fase berikutnya sesuai roadmap.
- Beberapa endpoint tulis belum diuji end-to-end (dibaca: CRUD master sudah diuji; payroll finalisasi dan audit job perlu uji lanjutan).

## Reset cepat jika demo mengotori data

```bash
bash scripts/reset-db.sh     # server boleh tetap jalan
```

## Cek cepat sebelum masuk ruangan

```bash
curl -s localhost:8090/api/health
node scripts/smoke.mjs        # harus 15/15
```
