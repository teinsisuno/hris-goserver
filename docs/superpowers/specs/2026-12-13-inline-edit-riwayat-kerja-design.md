# Inline Edit Riwayat Kerja (Superadmin) — Rancangan

Tanggal: 2026-12-13
Halaman: `/admin/employees/{id}` → tab **Riwayat Pekerjaan**

## Tujuan

Superadmin dapat memperbaiki 8 kolom `employee_work_histories` langsung di baris tabel, tanpa modal:

`employment_status`, `contract_type`, `payroll_cycle`, `start_date`, `end_date`, `actual_end`, `periode_aktif`, `tenure_start_date`.

Ini jalur **perbaikan data**, bukan alur operasional HR. Karena itu endpoint-nya terpisah dan tidak memakai ulang endpoint koreksi periode biasa maupun endpoint `periode-aktif`.

## Keputusan

1. **Endpoint baru, terpisah.** `PATCH /api/v1/employees/{employee}/work-histories/{history}/repair`, hanya untuk role superadmin. Tidak menerima `work_base_id`, `department_id`, `position_id`, `salary_grade_id`, `change_reason`, `notes`, atau `company_id`.
2. **Mode perbaikan.** Endpoint melewati `correctionBlockers` (roster/kehadiran/payroll/pengakhiran) dan pembatasan status berakhir, tetapi **tetap** menjalankan validasi struktural:
   - format tanggal;
   - `start_date` wajib;
   - `end_date >= start_date`;
   - `tenure_start_date <= start_date`;
   - `actual_end <= end_date`, dan `actual_end` hanya boleh diisi bila `end_date` diisi;
   - periode tidak boleh tumpang tindih dengan periode lain;
   - maksimal satu `periode_aktif = 1` per karyawan, dijaga dengan lock per karyawan.
3. **`periode_aktif` ikut dalam satu penyimpanan.** Switch cepat yang lama diganti checkbox di dalam mode edit, sehingga satu tombol Simpan mengirim satu request. Tidak ada lagi PATCH `periode-aktif` terpisah dari tabel ini.
4. **Modal koreksi tetap ada** untuk kolom yang tidak masuk 8 field di atas (base kerja, bagian, jabatan, grade, alasan, catatan), lewat ikon aksi terpisah. Tidak ada fitur yang hilang.
5. **`employment_status` boleh nilai berakhir** (resign/PHK/pensiun) karena ini mode perbaikan. Endpoint **tidak** membuat/mengubah `employee_terminations` atau `employees.is_active`; UI menampilkan peringatan bahwa efek lifecycle tetap harus lewat alur Pengakhiran.
6. **Audit.** Setiap penyimpanan menulis `audit_logs` dengan nilai lama dan baru untuk field yang berubah, `user_id` superadmin, dan `model_type = employee_work_histories`.

## Perilaku Endpoint

Request (hanya field yang berubah yang perlu dikirim):

```json
{
  "employment_status": "contract",
  "contract_type": "pkwt",
  "payroll_cycle": "monthly",
  "start_date": "2026-01-01",
  "end_date": "2026-12-31",
  "actual_end": "2026-12-20",
  "tenure_start_date": "2025-06-01",
  "periode_aktif": true
}
```

Response: `{ "data": <historyResource>, "message": "..." }`.

Validasi referensi konstanta memakai `loadKonstanta`: `employment_status` (semua nilai dari grup `employment_status` **atau** `termination_type`, karena alur pengakhiran menulis kode jenis pengakhiran ke kolom ini), `contract_type`, `payroll_cycle`. Nilai kosong mengosongkan kolom nullable, kecuali `start_date` yang wajib.

## Perubahan Server

- `internal/modules/employees/workhistory_handlers.go`: tambahkan `actual_end`, `payroll_cycle_label`, dan label/warna status yang jatuh ke grup `termination_type` (untuk periode yang sudah diakhiri) ke `historyResource`. Kolomnya sudah ada di `workColumns`.
- `internal/modules/employees/workhistory_repair.go` (baru): parser payload khusus 8 field, fungsi transaksi `repairPeriod`, handler `workHistoryRepair`, penulisan audit.
- `internal/modules/employees/module.go`: daftarkan route baru di dalam group `auth.RequireRole("superadmin")`.
- Tidak mengubah `correctPeriod`, `setActivePeriod`, atau endpoint lain.

## Perubahan UI (`TabRiwayatKerja.vue`)

- Tambah kolom **Siklus Payroll** dan **Actual End**.
- Tombol pensil mengubah baris menjadi mode edit: select untuk status/tipe kontrak/siklus, date input untuk 4 tanggal, checkbox untuk periode aktif.
- Tombol **Simpan** mengirim hanya field yang berubah ke endpoint baru; **Batal** mengembalikan baris.
- Error 422 ditampilkan per field di bawah input; error lain lewat notifikasi.
- Ikon aksi kedua membuka `ModalKoreksiPeriode` yang sudah ada.
- Peringatan kecil di baris edit: data absensi/payroll/kontrak yang sudah ada tidak dihitung ulang.
- Opsi diambil dari `/api/v1/employees/options` (`employment_statuses`, `contract_types`, `payroll_cycles`).

## Non-goals

- Tidak menghitung ulang payroll, absensi, cuti, roster, kontrak, atau membership periode.
- Tidak mengubah `employees.is_active`, tidak membuat/membatalkan pengakhiran.
- Tidak menambah edit `employee_id`, `id`, `uuid`, kolom audit, atau `deleted_at`.
- Tidak menyentuh halaman Pengelolaan Karyawan (`/admin/employees/pengelolaan-karyawan`); perubahan hanya di tab Riwayat Pekerjaan. Jika tabel di halaman itu juga perlu, itu pekerjaan terpisah.

## Risiko dan Mitigasi

- **Data transaksi tidak ikut berubah.** Mitigasi: peringatan UI + audit log; angka historis tetap seperti tersimpan.
- **Status berakhir tanpa termination row.** Mitigasi: peringatan UI; alur lifecycle tetap lewat Pengakhiran.
- **Overlap/dua periode aktif.** Tetap ditolak server; tidak bisa di-bypass lewat endpoint ini.

## Tes

- Integrasi server: 8 field tersimpan; `actual_end` divalidasi; overlap ditolak; dua periode aktif ditolak; perubahan pada periode yang punya payroll berhasil (bypass) dan tercatat di `audit_logs`; non-superadmin ditolak route.
- Frontend: mode edit, hanya field berubah yang dikirim, batal mengembalikan nilai, error 422 tampil per field.
