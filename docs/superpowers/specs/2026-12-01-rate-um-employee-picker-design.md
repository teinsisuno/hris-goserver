# Rate UM — Pemilih Karyawan KABAG/KASHIFT (Search + Multi-select)

Tanggal: 2026-12-01
Status: menunggu persetujuan

## Intent dan alasan

Tab **Rate UM** di Pengaturan Hitung Lembur dan UM punya dua bucket anggota:
KABAG dan KASHIFT. Saat ini keduanya memakai `<select multiple size="5">`
native — daftar karyawan panjang tanpa pencarian dan butuh Ctrl+klik untuk
memilih lebih dari satu. Ini yang membuat pemilihan terasa susah.

Tujuan: ganti dengan kotak **search + multi-select** berbentuk chip, tanpa
mengubah model data maupun backend.

## Goals

- Cari karyawan berdasarkan kode atau nama (case-insensitive), client-side.
- Tambah karyawan lewat klik atau Enter; hapus lewat tombol × atau Backspace.
- Dropdown tetap terbuka saat menambah beberapa karyawan berturut-turut.
- Tampilkan chip `kode · nama` dan jumlah anggota per bucket.
- Cegah karyawan berada di dua bucket sekaligus: memilih di satu bucket
  memindahkannya dari bucket lain (engine memberi prioritas KABAG).
- Tetap disabled saat pengguna tidak punya izin edit.

## Non-goals

- Tidak mengubah endpoint atau skema `bucket_members`.
- Tidak menambah pemilih ALLIN eksplisit (tetap fallback untuk yang tidak dipilih).
- Tidak menyentuh tab lain di offcanvas.

## Anti-goals

- Jangan sampai satu karyawan tersimpan di KABAG dan KASHIFT sekaligus.
- Jangan memuat ulang daftar karyawan setiap kali mencari (data sudah di memori).

## Constraints

- Vue 3 + Tailwind 4, tanpa menambah library select baru.
- Ikuti gaya dan perilaku `web/src/Components/SearchableSelect.vue`.
- Daftar karyawan sudah dimuat penuh di client (maks ~1000 baris), jadi filter
  client-side memadai.

## Approaches

**A. Dua multi-select terpisah per bucket — dipilih.**
Setiap bucket punya kotak search + chip sendiri. Perubahan paling kecil,
sejalan dengan layout sekarang, dan anggota tiap bucket langsung terlihat.

**B. Satu panel penugasan — ditolak.**
Satu daftar karyawan yang sudah ditugaskan, tiap baris pilih bucket, tambah
lewat satu picker. Dobel mustahil dan rapi untuk daftar panjang, tetapi lebih
jauh dari layout sekarang dan lebih banyak kode baru. Ditunda.

## Design (pendekatan A)

### Komponen baru

`web/src/Components/SearchableMultiSelect.vue`

- Props: `modelValue` (array id), `options` (`[{ value, label }]`), `label`,
  `placeholder`, `disabled`, `error`, `helper`.
- Emits: `update:modelValue`.
- Perilaku:
  - Input teks memfilter opsi; opsi yang sudah dipilih tidak muncul lagi di
    daftar saran (penghapusan lewat chip).
  - Chip di atas input dengan tombol ×; label diambil dari `options`.
  - Klik opsi atau Enter menambah; dropdown tetap terbuka dan query
    di-reset agar bisa menambah beruntun.
  - ArrowUp/ArrowDown memindah highlight, Escape menutup, Backspace saat input
    kosong menghapus chip terakhir.
  - Klik di luar menutup dropdown.
  - ID tersimpan yang tidak ada di `options` (mis. karyawan tidak termuat)
    tetap dipertahankan dan ditampilkan `#<id>` supaya tidak hilang saat simpan.
  - Gaya mengikuti `SearchableSelect.vue` (border `--border-soft`, fokus
    `--primary`, dropdown `--bg-card`).

### Perubahan di RateUmTab

- Ganti `<select multiple>` pada loop `BUCKETS` dengan
  `<SearchableMultiSelect>`.
- Tambah handler `setMembers(bucket, ids)`:
  - Set `draft.bucket_members[bucket] = ids`.
  - Hapus `ids` dari bucket lain (KABAG/KASHIFT) agar tidak dobel.
- Label opsi: `` `${employee.employee_code} · ${employee.name}` ``.
- Pertahankan teks penjelas bahwa yang tidak dipilih memakai ALLIN.

## Yang diserahkan ke builder

- Detail visual chip (ukuran, warna, tata letak saat banyak chip).
- Apakah opsi terpilih ditampilkan abu-abu di dropdown atau disembunyikan
  (default: disembunyikan).
- Tanpa toast saat karyawan dipindah antar bucket; chip cukup hilang dari
  daftar lain.

## Verifikasi

- `npm run build` di `web/` lolos.
- Uji manual: cari nama/kode, tambah beberapa via Enter dan klik, hapus via ×
  dan Backspace, pindah karyawan antar bucket (tidak dobel), simpan lalu buka
  ulang offcanvas — chip tetap benar.
