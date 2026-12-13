# Desain Rekrut Ulang (Rehire) Karyawan

Tanggal: 2026-12-13
Status: menunggu persetujuan

## Intent

Mantan karyawan yang sudah keluar (resign, habis kontrak, dsb.) dan tidak
mendapat kontrak lanjutan perlu bisa **dipekerjakan lagi** tanpa membuat
record karyawan baru. Satu tindakan **Rekrut Ulang** di halaman
**Pengelolaan Karyawan**:

- menambah **periode kerja baru** di `employee_work_histories`;
- menambah **periode kontrak baru** di `employee_contracts`;
- mengisi `tenure_start_date` dari **tanggal mulai kontrak baru** (masa
  kerja dihitung ulang, tidak mewarisi masa kerja lama);
- mengaktifkan kembali karyawan (`employees.is_active = 1`);
- menyimpan periode dan pengakhiran lama apa adanya sebagai riwayat.

Pintu masuknya ada dua, memakai endpoint dan modal yang sama:

1. aksi baris **Rekrut Ulang** di daftar **Pengelolaan Karyawan**;
2. tombol **Rekrut Ulang** di kepala halaman profil
   `/admin/employees/{id}` (hanya untuk karyawan nonaktif).

## Kondisi sekarang

- Belum ada endpoint rehire. `RecordMovement` menolak karyawan nonaktif
  (`internal/modules/employees/workhistory_service.go:119`) dan
  mengasumsikan periode terakhir masih berjalan; `recordInitial` hanya
  untuk karyawan yang belum punya periode (`:469`).
- Konstanta `change_reason = 'rehire'` ("Rekrut Ulang") sudah ada dan
  sudah masuk `resetReasons` (`:29`), tetapi belum dipakai jalur mana pun.
- `employee_terminations.is_eligible_for_rehire` sudah ada beserta
  checkbox-nya di `ModalPengakhiran.vue`.
- `latestTerminations` mengembalikan terminasi terakhir tanpa melihat
  apakah sudah ada periode sesudahnya
  (`internal/modules/employees/management_ordering.go:176`). Setelah
  rehire, baris daftar akan tetap menampilkan "Resign" bila tidak
  dirapikan.

## Keputusan

1. **Siapa yang boleh** — semua karyawan `is_active = 0` yang punya
   periode kerja dan periode terakhirnya sudah tertutup.
   `is_eligible_for_rehire` **tidak** dijadikan syarat (hanya informasi).
   Superadmin tidak butuh jalur khusus di luar aturan ini.
2. **Endpoint khusus** — `POST /api/v1/employees/{employee}/rehire`
   dengan fungsi `recordRehire`, bukan memperluas `RecordMovement`.
3. **Tanggal** — satu tanggal, **Tanggal Mulai**, dipakai untuk
   `start_date` periode kerja, `start_date` kontrak, dan
   `tenure_start_date`. Wajib **setelah** `end_date` periode terakhir
   (minimal sehari sesudahnya); boleh tanggal lampau.
4. **Kontrak selalu dibuat** — `is_latest = 1` (kontrak lain di-nol-kan),
   `status = 'active'`, `version = maks+1`, `work_history_id` = periode
   baru. Nomor kontrak opsional; bila kosong dibuat sistem
   (`nextContractNumber`). Durasi wajib untuk PKWT; tanggal berakhir =
   mulai + durasi (inklusif, memakai `contractEndDate`).
5. **Status kepegawaian** wajib salah satu status aktif
   (`activeEmploymentStatuses`); status berakhir tetap hanya lewat
   Pengakhiran.
6. **Periode terakhir masih terbuka** → tolak dengan pesan agar ditutup
   lewat Pengakhiran (kasus artefak impor, jalur perbaikan superadmin).
7. **Daftar** — `latestTerminations` mengembalikan terminasi terakhir
   hanya untuk karyawan yang masih nonaktif (`employees.is_active = 0`).
   Rehire mengaktifkan kembali karyawan, sehingga terminasi lama
   tersembunyi dan kolom "Resign Status" kembali "Masih aktif". Predikat
   ini juga menjaga terminasi yang menunjuk periode lama (artefak impor)
   tetap tampil.
8. **Izin** — create `employee_movements` **dan** create
   `employee_contracts` (sama seperti pengangkatan/demosi yang juga
   menulis kontrak).
9. **Dua pintu masuk** — daftar Pengelolaan Karyawan dan kepala halaman
   profil sama-sama memakai `ModalRekrutUlang.vue`. Di profil, setelah
   sukses, payload karyawan dan tab Riwayat Pekerjaan sama-sama dimuat
   ulang.

## Perubahan

- Backend: file baru `internal/modules/employees/rehire.go` berisi
  `recordRehire` + handler `rehireStore`; route di `module.go`.
- Backend: `management_ordering.go` — filter terminasi yang masih berlaku.
- Frontend: `PengelolaanKaryawan/Index.vue` — aksi baris **Rekrut Ulang**
  untuk `!item.is_active` (gated izin), memuat ulang daftar setelah sukses.
- Frontend: `PengelolaanKaryawan/Components/ModalRekrutUlang.vue` —
  form tanggal mulai, base kerja, bagian, jabatan, status kepegawaian,
  tipe kontrak, durasi (PKWT), siklus payroll, grade, nomor kontrak,
  catatan. Terisi awal dari periode terakhir (dibaca dari
  `/work-histories`); tanggal mulai default = sehari setelah periode
  terakhir berakhir atau hari ini, mana yang lebih lambat.
- Frontend: `Karyawan/Show.vue` — tombol **Rekrut Ulang** di kepala
  halaman untuk karyawan nonaktif, memakai modal yang sama; setelah
  sukses memuat ulang profil dan tab Riwayat Pekerjaan.
- Test: integration `rehire_integration_test.go` (gated `HRIS_EMP_IT=1`)
  untuk sukses, penolakan karyawan aktif, tanggal tumpang tindih, PKWT
  tanpa durasi, dan terminasi lama tidak lagi muncul di daftar.

## Non-goals

- Tidak mengubah/menghapus periode dan pengakhiran lama; tidak membuat
  satu periode bersambung.
- Tidak menyentuh saldo cuti, keanggotaan periode payroll, data gaji,
  roster, atau Employee Placement.
- Tidak menambah tombol rehire di tab Riwayat Pekerjaan; pintu masuknya
  hanya daftar Pengelolaan Karyawan dan kepala halaman profil.
- Tidak menjadikan `is_eligible_for_rehire` sebagai syarat.

## Risiko

- `end_date` periode yang ditutup pengakhiran mengikuti akhir periode
  payroll, bukan hari kerja terakhir (`actual_end`). Karena itu rehire
  harus mulai setelah `end_date`; tanggal di dalam bulan yang sama
  ditolak sebagai tumpang tindih.
- Karyawan nonaktif dengan periode terakhir masih terbuka (artefak
  impor) tidak bisa direkrut ulang sampai periodenya ditutup lebih dulu.
- `tenure_start_date` sengaja di-reset; bila HR ingin masa kerja lama
  diakui, itu dilakukan lewat Koreksi Periode setelah rehire.
