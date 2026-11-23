/**
 * Opsi form identitas karyawan.
 *
 * Dipakai bersama oleh halaman **Edit Karyawan** (`Edit.vue`) dan **sunting di
 * tempat** pada Detail Karyawan (`Show.vue`), supaya daftar pilihannya hanya ada
 * di satu tempat — dua salinan cepat berbeda begitu ada kode baru.
 *
 * Nilai Inggris pada `maritalStatusOptions` wajib dipertahankan: payroll membaca
 * `single` untuk menentukan PTKP (lihat `PayrollReportController`). Jangan
 * diganti label Indonesianya.
 */

export const genderOptions = [
  { value: 'L', label: 'Laki-laki' },
  { value: 'P', label: 'Perempuan' },
]

export const bloodTypeOptions = [
  { value: 'A', label: 'A' },
  { value: 'B', label: 'B' },
  { value: 'AB', label: 'AB' },
  { value: 'O', label: 'O' },
]

export const maritalStatusOptions = [
  { value: 'single', label: 'Belum Kawin' },
  { value: 'married', label: 'Kawin' },
  { value: 'divorced', label: 'Cerai Hidup' },
  { value: 'widowed', label: 'Cerai Mati' },
]

export const ptkpOptions = [
  { value: 'TK/0', label: 'TK/0 - Tidak Kawin, 0 tanggungan' },
  { value: 'TK/1', label: 'TK/1 - Tidak Kawin, 1 tanggungan' },
  { value: 'TK/2', label: 'TK/2 - Tidak Kawin, 2 tanggungan' },
  { value: 'TK/3', label: 'TK/3 - Tidak Kawin, 3 tanggungan' },
  { value: 'K/0', label: 'K/0 - Kawin, 0 tanggungan' },
  { value: 'K/1', label: 'K/1 - Kawin, 1 tanggungan' },
  { value: 'K/2', label: 'K/2 - Kawin, 2 tanggungan' },
  { value: 'K/3', label: 'K/3 - Kawin, 3 tanggungan' },
]
