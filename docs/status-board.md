# Status Board — Core Web Sprint

Diperbarui saat integrasi. ✅ selesai & teruji · 🟡 sebagian · ⬜ belum.

| Paket | Isi | Agen | Status |
|---|---|---|---|
| `internal/auth`, `modules/auth`, `platform` | login, user, permission, company, notifications, SPA | saya | ✅ |
| `modules/org`, `modules/settingsdata` | work base, departemen, posisi, company profile, salary grade, config BPJS, report config, employee-data | agen 1 | 🟡 |
| `modules/settings` | page-settings, general/employee/payroll, payroll-configs, cek-jadwal, lock password | agen 2 | 🟡 |
| `modules/employees` | karyawan, riwayat kerja, keluarga, dokumen, mutasi, terminasi, ordering, import | agen 3 | 🟡 |
| `modules/employeedata` | kontrak, gaji, salary grid, Karyawan Periode, grouping, kompensasi | agen 4 | 🟡 |
| `modules/schedule` | pola kerja, shift, kalender, roster | agen 5 | 🟡 |
| `modules/attendance` | import, sync, prepare, audit, lembur, recap, consecutive | agen 6 | 🟡 |
| `modules/leave`, `modules/kasbon` | cuti, saldo, ledger, pengajuan, kasbon | agen 7 | 🟡 |
| `modules/payroll`, `modules/pph` | payroll, BPJS, PPh, THR | agen 8 | 🟡 |
| `modules/reports`, `modules/dashboard` | dashboard, statistik, semua laporan + ekspor | agen 9 | 🟡 |
| `modules/misc` | file manager, audit log, mobile, konstanta, titipan, instance, admins/roles/permissions | agen 10 | 🟡 |
| desktop sync | outbox, replika MySQL, 3 hari offline | belum | ⬜ |
| Supervisor B4 | import dua mode (.bin / Excel fingerprint) | belum | ⬜ |

## Alat verifikasi

- `node scripts/extract-paths.mjs` — 404 path API dari frontend.
- `node scripts/sweep.mjs` — panggil semua GET (270 non-supervisor) dengan token; laporan `scripts/sweep-report.json`.
- `node scripts/smoke.mjs` — 15 pemeriksaan alur demo.
