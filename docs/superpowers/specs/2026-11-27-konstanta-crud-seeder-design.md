# Konstanta Sistem — CRUD dan Seeder Otomatis

Tanggal: 2026-11-27

## 1. Maksud dan alasan

Tabel `konstanta` menyimpan nilai referensi yang krusial: status kepegawaian,
jenis pengakhiran, siklus gaji, jenis/status kontrak, alasan perubahan, dan
jenis perubahan gaji. Aplikasi Go **tidak punya seeder** untuk tabel ini dan
**tidak punya frontend CRUD** selain untuk `shift_external_code`. Selama ini
nilai-nilainya hanya ada karena database disalin dari aplikasi Laravel.

Akibatnya, pada database hasil migrasi skema (mis. `preparekrj`), tabel
`konstanta` kosong: impor karyawan mengosongkan status, dropdown kosong, dan
validasi menolak nilai yang sebenarnya sah.

Kita menambah **seeder idempoten yang berjalan otomatis saat aplikasi start**
dan **halaman CRUD "Konstanta Sistem"** untuk tujuh grup tersebut.

## 2. Sasaran

- Setiap deploy/start aplikasi mengisi konstanta sistem yang belum ada, tanpa
  menimpa baris yang sudah ada (termasuk yang sudah diedit HR).
- HR dengan izin `manage konstanta` dapat menambah/mengubah/menonaktifkan nilai
  lewat halaman baru **Konstanta Sistem**.
- `kode` tidak bisa diubah setelah dibuat; hapus hanya boleh bila kode belum
  dipakai data lain.
- Halaman dan API `shift_external_code` yang sekarang tidak berubah.

## 3. Bukan sasaran

- Mengelola `shift_external_code` di halaman baru (tetap di halaman Konstanta
  yang sekarang).
- Seeding `shift_external_code`.
- Grup konstanta buatan pengguna atau hierarki `parent_kode` untuk grup sistem.
- Mengubah kode yang sudah ada, atau menghapus kode yang sudah dipakai.
- Perubahan izin/role, atau CRUD permission.

## 4. Anti-sasaran

- Nilai yang sudah diubah HR tertimpa saat deploy berikutnya.
- Duplikat baris pada deploy berulang atau saat beberapa instance start
  bersamaan.
- Label historis rusak karena kode diganti/dihapus.
- Perubahan perilaku halaman Konstanta (kode shift).

## 5. Batasan

- Skema `konstanta`: `uuid` wajib, `(grup, kode)` unik, `label` ≤ 100,
  `urutan` int, `warna` varchar(20), `is_active` tinyint.
- Kode pada grup sistem memakai huruf kecil yang sudah ada (`permanent`,
  `contract`, …); pola `^[A-Za-z0-9_-]+$`, maksimal 50, **tidak** dipaksa
  huruf besar.
- Kolom pemakaian: `employee_work_histories.employment_status`,
  `employee_work_histories.payroll_cycle`,
  `employee_work_histories.contract_type`,
  `employee_work_histories.change_reason`,
  `employee_contracts.contract_type`, `employee_contracts.status`,
  `employee_terminations.termination_type`, `employee_salaries.change_type`.
- Izin yang ada: `view konstanta` dan `manage konstanta`.
- Go + GORM/chi, Vue 3 + komponen yang sudah dipakai halaman Konstanta.
- Seeder harus aman untuk multi-instance (unique index `(grup, kode)`).

## 6. Pendekatan yang dipertimbangkan

1. **Halaman baru "Konstanta Sistem" + registry grup + seeder startup.**
   Halaman kode shift tidak disentuh; CRUD generik memakai registry grup dan
   peta pemakaian. Dipilih.
2. **Tab di halaman Konstanta yang sekarang.** Satu menu, tetapi halaman 444
   baris dengan logika keluarga shift harus dipecah lebih dulu; risiko
   mengubah perilaku yang sudah dipakai. Ditolak.
3. **Seeder SQL saja tanpa frontend.** Cepat, tetapi HR tetap tidak bisa
   memperbaiki nilai saat produksi. Ditolak.

## 7. Desain

### 7.1 Registry grup (backend)

File baru `internal/modules/misc/konstanta_groups.go`:

```go
type konstantaGroup struct {
	Key         string
	Label       string
	Description string
	Usage       []konstantaUsage
}

type konstantaUsage struct {
	Table string // tabel yang menyimpan kode
	Field string // kolom kode
	Label string // nama yang ditampilkan di UI
}
```

Tujuh grup dan peta pemakaian:

| Grup | Pemakaian |
|---|---|
| `employment_status` | `employee_work_histories.employment_status` |
| `termination_type` | `employee_work_histories.employment_status`, `employee_terminations.termination_type` |
| `payroll_cycle` | `employee_work_histories.payroll_cycle` |
| `contract_type` | `employee_work_histories.contract_type`, `employee_contracts.contract_type` |
| `contract_status` | `employee_contracts.status` |
| `change_reason` | `employee_work_histories.change_reason` |
| `salary_change_type` | `employee_salaries.change_type` |

Semua hitungan pemakaian **menghitung baris soft-delete juga** (konservatif:
lebih baik menolak hapus daripada memutus label data lama).

### 7.2 API CRUD

Semua di bawah izin `view konstanta` (GET) dan `manage konstanta` (mutasi):

- `GET /api/v1/konstanta/groups` → `{data: [{key, label, description, total}]}`
- `GET /api/v1/konstanta/groups/{grup}` →
  `{data: {group: {key,label,description}, rows: [{id, kode, label, urutan, warna, is_active, usage: {total, by: [{label, count}]}}]}}`
- `POST /api/v1/konstanta/groups/{grup}` body
  `{kode, label, urutan?, warna?, is_active?}` → `201 {data: row}`
- `PUT /api/v1/konstanta/groups/{grup}/{id}` body
  `{kode?, label, urutan?, warna?, is_active?}` → `{data: row}`.
  `kode` berbeda dari yang tersimpan → 422.
- `DELETE /api/v1/konstanta/groups/{grup}/{id}` → `{message}`; bila
  `usage.total > 0` → 422 dengan pesan yang menyebut jumlah dan sumbernya.

Aturan validasi:

- Grup tak dikenal → 404 `{message}`; baris yang bukan milik grup → 404.
- `kode` wajib saat membuat; pola `^[A-Za-z0-9_-]+$`, ≤ 50, unik per grup.
- `label` wajib, ≤ 100 karakter (rune).
- `urutan` 0–9999; bila kosong saat membuat → `MAX(urutan)+10` pada grup itu.
- `warna` salah satu `primary|success|warning|danger|neutral|info` atau null
  (`info` ada karena data lama memakainya; `Badge` memetakannya ke primary).
- `is_active` bawaan `true`; `parent_kode` selalu NULL untuk grup sistem.
- Pesan error berbahasa Indonesia, bentuk 422 `{message, errors}` seperti
  modul lain.

### 7.3 Seeder

File baru `internal/db/konstanta_seed.go`:

```go
type konstantaSeed struct {
	Grup, Kode, Label, Warna string
	Urutan                   int
}

var konstantaSeeds = []konstantaSeed{ /* 39 baris, 7 grup */ }

func SeedKonstanta(gdb *gorm.DB) (int64, error)
```

- Satu transaksi; tiap baris:
  `INSERT IGNORE INTO konstanta (uuid, grup, kode, parent_kode, label, urutan, warna, is_active, created_at, updated_at) VALUES (UUID(), ?, ?, NULL, ?, ?, ?, 1, NOW(), NOW())`.
- `INSERT IGNORE` memanfaatkan unique `(grup, kode)`: aman untuk deploy
  berulang dan beberapa instance yang start bersamaan.
- Tidak pernah mengubah baris yang sudah ada (label/urutan/warna HR tetap).
- Mengembalikan jumlah baris yang benar-benar ditambahkan.
- `shift_external_code` tidak ikut.
- `cmd/hris/main.go`: panggil setelah `Ping()` dan sebelum server start;
  bila gagal → `log.Fatalf("seed konstanta: %v", err)` (aplikasi tidak boleh
  jalan tanpa referensi ini). Bila ada baris baru →
  `log.Printf("konstanta: %d baris awal ditambahkan", n)`.

Data seed diambil dari isi `hris_go.konstanta` saat ini: 4 status kepegawaian,
6 jenis pengakhiran, 3 siklus gaji, 5 jenis kontrak, 5 status kontrak,
12 alasan perubahan, 4 jenis perubahan gaji (total 39 baris).

### 7.4 Frontend

Halaman baru `web/src/Pages/Admin/Master/KonstantaSistem/Index.vue`:

- Route `/admin/master/konstanta-sistem`, name `master.konstanta-sistem`,
  title **Konstanta Sistem**, izin `view konstanta` di peta permission router.
- Item sidebar baru **Konstanta Sistem** di grup Master Data, di samping
  **Konstanta** (kode shift) yang sekarang.
- Struktur:
  - Header + subjudul singkat.
  - Pemilih grup (tombol tab, membungkus bila sempit) dari
    `GET /konstanta/groups`, dengan jumlah baris.
  - Tabel: Kode, Nama, Urutan, Dipakai, Status, Aksi. Baris nonaktif
    diredupkan; pencarian lokal; empty state.
  - Tombol **Tambah** dan **Ubah** membuka modal: Kode (hanya saat tambah),
    Nama, Urutan, Warna (pilihan yang sama dengan halaman kode shift),
    Aktif. Saat mengubah, Kode ditampilkan sebagai teks (disabled).
  - Hapus memakai ConfirmDialog; bila server menolak karena dipakai, pesan
    server ditampilkan apa adanya.
  - Tombol mutasi hanya untuk `manage konstanta`; pengguna `view` hanya
    melihat tabel.
- Komponen yang dipakai ulang: `BaseCard`, `BaseButton`, `BaseModal`,
  `TextInput`, `SelectInput`, `Badge`, `ConfirmDialog`, `DataTable`,
  `useApi`, `useNotification`, `usePermission`.

### 7.5 Berkas yang disentuh

- `internal/modules/misc/konstanta_groups.go` (baru) — registry, handler,
  validasi, hitungan pemakaian.
- `internal/modules/misc/module.go` — daftar route baru.
- `internal/db/konstanta_seed.go` (baru) — data seed + `SeedKonstanta`.
- `cmd/hris/main.go` — panggil seeder setelah ping.
- `internal/db/konstanta_seed_test.go` (baru) — validasi data seed.
- `internal/db/konstanta_seed_integration_test.go` (baru) — test gated
  idempotensi.
- `internal/modules/misc/konstanta_groups_test.go` (baru) — validasi murni.
- `web/src/Pages/Admin/Master/KonstantaSistem/Index.vue` (baru).
- `web/src/router/index.js` — route + permission.
- `web/src/Layouts/Admin/Sidebar.vue` — item menu.

## 8. Keputusan yang diambil perancang

- Halaman terpisah, bukan tab, agar halaman kode shift tidak berubah.
- `kode` immutable dan hapus ditolak bila masih dipakai; `is_active` adalah
  cara "menghilangkan" nilai tanpa merusak data lama.
- Hitungan pemakaian memasukkan baris soft-delete.
- Seeder insert-only, berjalan di setiap start, dan fatal bila gagal.
- Kode grup sistem tidak diubah menjadi huruf besar (nilai lama huruf kecil).
- `shift_external_code` dikecualikan dari seeder dan halaman baru.
- Tidak ada perubahan izin/role; halaman memakai `view`/`manage konstanta`
  yang sudah ada.

## 9. Yang diserahkan ke pelaksana

- Tata letak tab grup, modal, dan pesan kosong/loading.
- Nama file test dan cakupan tambahan.
- Susunan pesan validasi yang ringkas.
- Detail tampilan kolom "Dipakai" (mis. tooltip rincian) — minimal total
  dulu, rincian bila tidak mengganggu tabel.
