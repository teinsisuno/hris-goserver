# Status Board — Core Web Sprint

Diperbarui 23 Nov 2026, setelah integrasi final. ✅ selesai & teruji · 🟡 sebagian · ⬜ belum.

| Paket | Isi | Status |
|---|---|---|
| `internal/auth`, `modules/auth`, `platform` | login, user, permission, company, notifications, SPA | ✅ |
| `modules/org`, `modules/settingsdata` | work base, departemen, posisi, company profile, salary grade, BPJS config, report config, employee-data | ✅ |
| `modules/settings` | page-settings, general/employee/payroll, payroll-configs, cek-jadwal, lock password | ✅ |
| `modules/employees` | karyawan, riwayat kerja, keluarga, dokumen, mutasi, terminasi, ordering, import | ✅ |
| `modules/employeedata` | kontrak, gaji, salary grid, Karyawan Periode, grouping, kompensasi | ✅ |
| `modules/schedule` | pola kerja, shift, kalender, roster | ✅ |
| `modules/attendance` | import, sync, prepare, audit, lembur, recap, consecutive | ✅ |
| `modules/leave`, `modules/kasbon` | cuti, saldo, ledger, pengajuan, kasbon | ✅ |
| `modules/payroll`, `modules/pph` | payroll, BPJS, PPh, THR | ✅ |
| `modules/nonemployee` | modul mandiri: data non karyawan (freelance/intern/komisaris), penghasilan per masa + PPh 21 (bukan pegawai 50% × Pasal 17, TER bulanan/harian, bebas, DTP), rekap masa & laporan tahunan + ekspor; ditarik read-only oleh `modules/pph` | ✅ |
| `modules/reports`, `modules/dashboard` | dashboard, statistik, semua laporan + ekspor | ✅ |
| `modules/misc` | file manager, audit log, mobile, konstanta, titipan, instance, admins/roles/permissions | ✅ |
| `modules/commissioning` | checklist serah terima, pemeriksaan Dev/HR, temuan, tanda tangan, export Excel/PDF | ✅ |
| desktop sync | outbox, replika MySQL, 3 hari offline | ⬜ |
| Supervisor B4 | import dua mode (.bin / Excel fingerprint) | ⬜ |

## Hasil verifikasi final (database = salinan produksi bersih)

| Pemeriksaan | Hasil |
|---|---|
| `go build ./...`, `go vet ./...` | lulus |
| Smoke test alur demo | **15/15** |
| Sweep endpoint GET non-Supervisor | **152 × 200, 0 × 5xx** |
| Perbandingan bentuk respons vs Laravel | **39/42 identik**; 3 beda = 2 bug Laravel yang diperbaiki + 1 path uji salah |
| Pemindaian 92 halaman Admin di browser | **92/92 tampil tanpa exception** |
| Ekspor Excel | **12/12 valid** |
| Login form nyata (browser) | masuk `/admin`, token & permission benar |
| Login role lain | hrmanager → Admin (124 izin), hrbranch → Supervisor (86), hr_ast → Admin (53) |
| CRUD tulis (contoh departemen) | create/update/delete 200 |

## Yang belum

- **Desktop offline** (Wails + MySQL portable + outbox + konflik) — fase berikut.
- **Engine Supervisor B4** — halaman Supervisor masih memanggil endpoint yang belum ada.
- Sebagian endpoint tulis belum diuji end-to-end: finalisasi payroll (diuji agen pada data uji), job audit (diuji agen), import dua fase (diuji agen).
- Normalisasi kode status absensi legacy di data produksi saat cutover.
- Ekspor bergaya sederhana (isi/kolom sama, bukan format visual persis).

## Alat

- `node scripts/extract-paths.mjs` — 404 path API frontend.
- `node scripts/sweep.mjs` — semua GET non-Supervisor dengan parameter wajib.
- `node scripts/smoke.mjs` — 15 pemeriksaan alur demo.
- `node scripts/page-sweep.mjs` — buka 92 halaman Admin di browser headless.
- `node scripts/compare.mjs` — bandingkan bentuk respons dengan Laravel (:8000).
- `node scripts/cdp-login.mjs` — login form nyata.
- `bash scripts/reset-db.sh` — kembalikan `hris_go` ke salinan produksi.
- `bash scripts/verify-all.sh` — build + smoke + sweep + compare.
