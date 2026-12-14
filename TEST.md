### Ringkasan Alur Kerja Query

1. **`normalized_histories` (Menentukan tanggal selesai efektif):**
* Mengambil data riwayat kerja dari `employee_work_histories` yang belum dihapus (`deleted_at IS NULL`).
* Menentukan `effective_end_date` menggunakan urutan prioritas (`COALESCE`):
1. `actual_end` (tanggal berhenti aktual), jika ada.
2. Jika kosong, pakai `end_date` (tanggal akhir rencana/kontrak).
3. Jika masih kosong, ambil `start_date` dari riwayat kerja berikutnya milik karyawan yang sama (`LEAD`), lalu kurangi **1 hari** (`DATE_SUB(..., INTERVAL 1 DAY)`). Jika tidak ada riwayat berikutnya, nilainya tetap `NULL` (artinya masih berjalan/terbuka).

2. **`active_in_period` (Menyaring yang aktif di periode & memberi nomor urut):**
* Memilih riwayat kerja yang **beririsan** dengan periode `:period_start` hingga `:period_end`:
* Mulai pada atau sebelum `:period_end` (`start_date <= :period_end`), **dan**
* Belum berakhir (`effective_end_date IS NULL`) atau berakhir pada/setelah `:period_start` (`effective_end_date >= :period_start`).


* Memberi nomor urut `rn` per karyawan (`PARTITION BY employee_id`), diurutkan dari `start_date` terbaru ke terlama (dan `id` terbesar jika tanggal mulainya sama). `rn = 1` menandakan riwayat paling baru dalam rentang periode tersebut.


3. **`SELECT` utama (Menggabungkan dengan data karyawan & menerapkan filter):**
* Menggabungkan (`INNER JOIN`) tabel `employees` yang aktif (`deleted_at IS NULL`) dengan riwayat terpilih (`aip.rn = 1`).
* Jika `payroll_cycle` kosong (`NULL`), dianggap `'monthly'`.
* Menerapkan filter opsional berdasarkan `:work_base_id` dan `:payroll_cycle` (jika parameter bernilai `NULL`, filter diabaikan).
* Mengurutkan hasil akhir berdasarkan `employee_id` dari kecil ke besar.