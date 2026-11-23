# HRIS Rewrite — Bahan Presentasi

## 1. Ringkasan

Aplikasi HRIS yang berjalan sekarang (Laravel + Vue + MySQL) di-rewrite ke **Go + Vue + MySQL**, tanpa mengubah tampilan. Target dua mode: **server** dan **desktop offline** (satu desktop per cabang, full operasional maksimal 3 hari). Sekaligus memperbaiki bug backend dan melengkapi engine Supervisor.

## 2. Kondisi aplikasi lama (audit 23 Nov 2026)

| Ukuran | Angka |
|---|---|
| Route API | 636 (483 dipakai frontend) |
| Halaman Vue | 227 (Admin 61k baris, Supervisor 18k) |
| Backend PHP | ±96 ribu baris, 104 controller |
| Tabel | 100, ukuran 238 MB (167 MB audit log) |
| Test | 1.113 lulus, tetapi berjalan di SQLite |
| File pengguna | ±2 MB |

**Tiga lapis masalah:**

1. **Core jalan tetapi berlubang.** Bug transaksi nyata: sync menimpa baris terkunci, status cuti hilang, kolom `department_id` yang sudah dihapus masih dibaca, payroll menulis kolom bank ke tabel salah, THR menyimpan ke kolom `premi`, laporan punya 4 rumus uang makan berbeda, hapus periode bisa menghapus `pay_records`.
2. **Engine Supervisor praktis mati.** Lima tabel `supervisor_*` berisi 0 baris; modul karyawan gagal boot (class tidak ada); hampir semua endpoint absensi/laporan 500; tidak ada endpoint approve/reject/lock; tabel `attendance_autologs` tidak pernah terisi; permission Sidebar/router/API tidak sinkron.
3. **Halaman tanpa backend.** Persetujuan terminasi, Position Histories, Employee Ordering, verifikasi/download dokumen, `salary-components` Supervisor, `salary-grades` di path salah.

Data produksi juga masih menyimpan kode status absensi lama (`ct`, `izn`, `skt`, `cmd`, `ctn`, `ctm`) — perlu normalisasi saat cutover.

## 3. Keputusan yang sudah dikunci

- **Big-bang**: aplikasi baru menggantikan yang lama setelah selesai; tidak ada dua aplikasi menulis DB yang sama.
- **Data**: dump/import MySQL pada jendela beku saat cutover.
- **Frontend dipertahankan**: Vue tidak diubah; kontrak API harus identik (snake_case, ID numerik, boolean asli, 4 variasi envelope, error 401/403/422).
- **Desktop**: replika penuh DB cabang, sinkronisasi bintang ke server, toleransi offline 3 hari.
- **Supervisor B4**: engine data sendiri, import dua mode — `.bin` mengambil `att_prepares`, Excel mengambil raw fingerprint; dikerjakan setelah Core.

## 4. Arsitektur baru

```
Vue SPA (tidak berubah)
   │  /api/*  Bearer token
   ▼
Go (chi) ── auth + permission (kompatibel Sanctum & spatie)
   │
   ├── internal/modules/<domain>
   ├── internal/domain (periode, Karyawan Periode, penempatan)
   └── MySQL (skema identik) ── GORM + raw SQL
   │
   └── static: Vite build, /storage, SPA fallback
```

**Mengapa Go:** satu binary untuk server dan desktop, tanpa runtime PHP; cocok untuk Wails + MySQL lokal pada mode desktop; tetap satu basis kode.

## 5. Desktop offline (desain)

- Topologi **bintang**: satu desktop ↔ server; pengguna lain lewat web.
- Desktop membawa **replika penuh** database cabang (238 MB, murah).
- Identitas: kolom `uuid` sudah ada di 80 tabel; PK `bigint` tetap, dengan **pembagian rentang ID** antar-node agar foreign key tidak perlu dipetakan ulang.
- Perubahan dilacak per baris (`updated_at` + tombstone untuk hapus keras).
- Tulis offline masuk **outbox**, diputar saat online; tarik delta sejak watermark.
- Konflik: deteksi per baris + daftar review untuk data uang (payroll, lembur, kasbon); append-only digabung otomatis.
- Batas 3 hari: lisensi tidak mengunci saat offline; melewati 3 hari → peringatan/mode baca-saja.
- Supervisor B4: `.bin` → `att_prepares`; Excel → raw fingerprint + proses deteksi.

## 6. Hasil sprint Core web (23 Nov 2026)

Semua diverifikasi pada **salinan bersih data produksi**:

| Pemeriksaan | Hasil |
|---|---|
| Build & vet Go | lulus |
| Smoke alur demo | **15/15** |
| Sweep endpoint GET non-Supervisor | **152 × 200, 0 × error 500** |
| Bentuk respons vs Laravel | **39/42 identik** (3 beda: 2 bug Laravel yang diperbaiki, 1 path uji salah) |
| 92 halaman Admin di browser | **92/92 tampil tanpa exception** |
| Ekspor Excel | **12/12 valid** |
| Login form nyata | masuk dashboard, token & permission benar |

Halaman yang sudah terbukti dengan angka asli: Dashboard (226 karyawan, Rp 656 Jt), Daftar Karyawan (206), Resume Kehadiran, Karyawan Periode (206/35), Gaji Karyawan, Rekap Gaji (Rp 651.309.454,4), Pengajuan Cuti (1.318), Lembur & Uang Makan (202 dari 206), PPh Tahunan (201 karyawan, Rp 725.726,15), File Manager, Settings.

Alat verifikasi: `scripts/smoke.mjs`, `sweep.mjs`, `page-sweep.mjs`, `compare.mjs`, `cdp-login.mjs`, `reset-db.sh`.

## 7. Roadmap

1. **Sprint web Core** (sekarang): paritas endpoint, ekspor, perbaikan bug.
2. **Hardening**: sweep 0 error, test kontrak vs Laravel, normalisasi data legacy.
3. **Desktop**: Wails, MySQL portable, outbox, konflik, uji 3 hari offline.
4. **Supervisor B4**: import dua mode, snapshot, breakdown, Kirim Audit.
5. **Cutover**: jendela beku, dump/import, uji asap, go-live.

## 8. Risiko & mitigasi

- **Cakupan 636 endpoint tidak mungkin sempurna semalam** → prioritas alur demo; endpoint belum selesai membalas pesan jelas.
- **Kontrak frontend sensitif** (envelope, tipe) → sweep otomatis + perbandingan dengan Laravel sebagai oracle.
- **Data legacy tidak konsisten** → normalisasi status saat cutover.
- **Desktop offline** → replika penuh + konflik per baris, bukan last-write-wins diam-diam.
