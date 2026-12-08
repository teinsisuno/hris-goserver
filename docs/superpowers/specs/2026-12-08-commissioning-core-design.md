# Commissioning / Serah Terima Core — Design

**Tanggal:** 8 Desember 2026
**Status:** menunggu persetujuan
**Pendekatan:** A — tabel khusus `commissioning_*` di database yang sama, frontend baru di aplikasi yang ada.

---

## 1. Tujuan

Menyediakan fitur commissioning/serah terima **Core** di dalam aplikasi HRIS:

1. Checklist fungsional per menu → halaman → proses.
2. Kolom pemeriksaan **Dev** dan **HR** yang terpisah, bisa diisi satu per satu.
3. Catatan koreksi dan perbaikan per item, dengan prioritas, PIC, dan target.
4. Tanda tangan Dev dan HR — upload gambar atau gambar langsung di aplikasi.
5. Export hasil commissioning ke **Excel** dan **PDF** yang memuat status, catatan, tanda tangan, waktu, dan hash.
6. Sesi yang sudah ditandatangani terkunci dan tidak berubah.

Fitur ini dipakai sekali per rilis/commissioning, tetapi harus menyimpan bukti yang bisa dibaca ulang dan diaudit.

---

## 2. Konteks dan kondisi saat ini

- Aplikasi memakai **satu database MySQL** dan satu pool koneksi (`internal/config`, `internal/db`). Tidak ada DSN/pool kedua.
- Auth/RBAC sudah ada: `users`, `roles`, `permission_scopes`, `User.Scopes`, `RequireView/Create/Update/Delete`, `RequireManagementReadOnly`, `audit_logs`.
- Export Excel memakai `github.com/xuri/excelize/v2`; belum ada library PDF server-side.
- Route `/storage/*` saat ini menyajikan file tanpa autentikasi. Karena itu tanda tangan **tidak** disimpan sebagai file publik.
- Migrasi bersifat manual, bernomor, aditif, dan idempotent (`scripts/*.sql`); tidak ada AutoMigrate.
- Frontend Vue memakai `Pages/Admin`, `Layouts/Admin/Sidebar.vue`, `useApi`, `usePermission`, `DataTable`, `BaseModal`, `BaseButton`, `PageTabs`.

---

## 3. Goals

- Satu sesi commissioning dapat dibuat dari template checklist berversi.
- Item checklist disalin ke sesi (snapshot) sehingga perubahan template tidak mengubah sesi yang sudah ditandatangani.
- Dev dan HR mengisi status dan catatan masing-masing secara independen, dengan autosave.
- Item yang gagal dapat memiliki satu atau lebih temuan (koreksi/perbaikan) dengan prioritas P0/P1/P2, PIC, dan target.
- Sesi bisa ditandatangani hanya setelah kedua kolom selesai dan tidak ada P0/P1 terbuka.
- Tanda tangan bisa diunggah atau digambar; disimpan aman, tidak dapat diakses publik.
- Export Excel dan PDF memuat seluruh status, catatan, temuan, tanda tangan, dan hash snapshot.
- Semua aksi penting tercatat di `audit_logs`.

## 4. Non-goals

- Tidak membangun engine Supervisor atau tabel `sup_*`.
- Tidak membuat database/schema/DSN kedua.
- Tidak membuat aplikasi frontend terpisah.
- Tidak membuat template editor visual di v1; template v1 di-seed dari repo.
- Tidak membuat tanda tangan elektronik tersertifikasi (PSrE). Tanda tangan di sini adalah bukti internal.
- Tidak mengubah tabel Core yang sudah ada.
- Tidak mengaitkan otomatis item checklist ke data HRIS (mis. menarik angka payroll); v1 hanya mencatat status dan catatan.

## 5. Anti-goals

- Checklist yang berubah setelah sesi ditandatangani.
- Dua kolom dev/HR yang berbagi satu status.
- Tanda tangan berupa file publik di `/storage/*`.
- Export yang hanya berupa HTML mentah tanpa bukti identitas/waktu/hash.
- Sesi yang bisa diedit diam-diam setelah selesai.

## 6. Constraints

- Database tetap satu; tabel baru harus aditif dan tidak memakai foreign key ke tabel Core.
- Tidak ada AutoMigrate; skema lewat `scripts/2026-12-08-commissioning.sql`.
- Nama resource RBAC harus masuk `internal/auth/catalog.go` dan `internal/auth/scope.go`.
- Route wajib memakai `RequireAuth`, scope resource, dan `RequireManagementReadOnly` pada mutasi.
- Semua response mengikuti konvensi yang ada: `{data: ...}`, pagination `{data, links, meta}`, error 401/403/422/404.
- Tanda tangan disimpan di database sebagai BLOB (bukan file publik) agar ikut backup dan tidak bisa diakses tanpa autentikasi.
- Export PDF memakai library Go baru; Excel memakai `excelize` yang sudah ada.

---

## 7. Pendekatan yang dipertimbangkan

### A. Tabel baru di aplikasi dan database yang sama (dipilih)

Tambah modul `internal/modules/commissioning`, tabel `commissioning_*`, route `/api/v1/commissioning/*`, dan halaman Admin. Memakai auth, RBAC, audit log, backup, dan deploy yang sudah ada.

**Trade-off:** skema bertambah dan perlu migrasi; tetapi tidak ada duplikasi login, user, backup, atau deployment. Isolasi data dicapai lewat prefix tabel dan resource RBAC tersendiri.

### B. Database/schema terpisah

Memisahkan data commissioning secara fisik.

**Trade-off:** isolasi paling kuat, tetapi membutuhkan koneksi/pool kedua, duplikasi user/role/login, backup dan monitoring terpisah, serta endpoint tanda tangan sendiri. Untuk satu fitur serah terima, biaya operasionalnya tidak sebanding.

### C. Spreadsheet + e-sign di luar aplikasi

**Trade-off:** paling cepat, tetapi tidak ada RBAC, audit per item, keterkaitan identitas penandatangan, atau rekap yang bisa diverifikasi. Hanya cocok sebagai stopgap.

**Keputusan:** A, disetujui user 8 Desember 2026.

---

## 8. Arsitektur

```
Vue Admin
  Pages/Admin/Commissioning/Index.vue     daftar sesi
  Pages/Admin/Commissioning/Show.vue      detail + checklist + tanda tangan
        │
        ▼
internal/modules/commissioning
  module.go        route + guard
  handlers.go      HTTP
  service.go       status gate, snapshot, sign, export
  repository.go    query
  export_xlsx.go   excelize
  export_pdf.go    go-pdf/fpdf
  templates.go     seed/version
  template/core-v1.json
        │
        ▼
MySQL (database yang sama)
  commissioning_templates
  commissioning_template_sections
  commissioning_template_items
  commissioning_sessions
  commissioning_session_sections
  commissioning_session_items
  commissioning_findings
  commissioning_signatures
```

Tidak ada koneksi database kedua. Modul hanya menulis tabel `commissioning_*` dan `audit_logs`, serta membaca `users`/`companies` untuk metadata.

---

## 9. Model data

Semua tabel memakai `ENGINE=InnoDB`, `utf8mb4_unicode_ci`, `BIGINT UNSIGNED` untuk ID, `CHAR(36)` untuk UUID, dan `TIMESTAMP` untuk waktu.

### 9.1 `commissioning_templates`

| Kolom | Tipe | Catatan |
|---|---|---|
| `id` | BIGINT UNSIGNED PK | |
| `uuid` | CHAR(36) UNIQUE | |
| `code` | VARCHAR(50) | mis. `core` |
| `version` | INT | mis. `1` |
| `title` | VARCHAR(200) | |
| `source_doc` | VARCHAR(255) | path dokumen checklist |
| `checksum` | CHAR(64) | SHA-256 isi JSON template |
| `is_active` | TINYINT(1) | |
| `created_by` | BIGINT UNSIGNED | |
| `created_at`, `updated_at` | TIMESTAMP | |

Unique: `(code, version)`.

### 9.2 `commissioning_template_sections`

| Kolom | Tipe | Catatan |
|---|---|---|
| `id` | BIGINT UNSIGNED PK | |
| `template_id` | BIGINT UNSIGNED | |
| `no` | INT | nomor menu, mis. `7` |
| `title` | VARCHAR(200) | mis. `Pengelolaan Cuti` |
| `sort_order` | INT | |

### 9.3 `commissioning_template_items`

| Kolom | Tipe | Catatan |
|---|---|---|
| `id` | BIGINT UNSIGNED PK | |
| `template_id` | BIGINT UNSIGNED | |
| `section_id` | BIGINT UNSIGNED | menu, mis. `7` |
| `page_no` | VARCHAR(20) | halaman, mis. `7.1` |
| `page_title` | VARCHAR(200) | mis. `Generate Cuti Tahunan` |
| `process_text` | TEXT | teks proses; butir `- ...` |
| `is_backfill` | TINYINT(1) | 1 bila proses backfill |
| `sort_order` | INT | urutan menu → halaman → proses |

**Pemetaan tiga tingkat:** menu = `template_sections`, halaman = `page_no`/`page_title` pada item, proses = `process_text`. Tidak ada tabel halaman tersendiri karena halaman tidak punya status sendiri; ia hanya pengelompokan. Satu baris item selalu satu butir proses, dan halaman diulang pada setiap item agar filter/export tetap sederhana.

### 9.4 `commissioning_sessions`

| Kolom | Tipe | Catatan |
|---|---|---|
| `id` | BIGINT UNSIGNED PK | |
| `uuid` | CHAR(36) UNIQUE | |
| `template_id` | BIGINT UNSIGNED | |
| `template_code` | VARCHAR(50) | snapshot |
| `template_version` | INT | snapshot |
| `title` | VARCHAR(200) | |
| `app_version` | VARCHAR(100) | teks bebas/commit |
| `company_name` | VARCHAR(200) | snapshot profil |
| `branch_name` | VARCHAR(200) | snapshot profil |
| `status` | VARCHAR(30) | lihat §10 |
| `notes` | TEXT | catatan sesi |
| `lock_version` | INT | optimistic locking |
| `snapshot_hash` | CHAR(64) | hash saat tanda tangan pertama |
| `started_at` | TIMESTAMP | |
| `ready_at` | TIMESTAMP NULL | |
| `completed_at` | TIMESTAMP NULL | |
| `cancelled_at` | TIMESTAMP NULL | |
| `reopen_count` | INT DEFAULT 0 | |
| `last_reopened_by` | BIGINT UNSIGNED NULL | |
| `last_reopened_at` | TIMESTAMP NULL | |
| `reopen_reason` | TEXT NULL | |
| `created_by` | BIGINT UNSIGNED | |
| `created_at`, `updated_at` | TIMESTAMP | |

Index: `status`, `created_at`.

### 9.5 `commissioning_session_sections`

Snapshot bagian dari template: `id`, `session_id`, `no`, `title`, `sort_order`.

### 9.6 `commissioning_session_items`

| Kolom | Tipe | Catatan |
|---|---|---|
| `id` | BIGINT UNSIGNED PK | |
| `session_id` | BIGINT UNSIGNED | |
| `section_id` | BIGINT UNSIGNED | |
| `template_item_id` | BIGINT UNSIGNED | asal template |
| `page_no` | VARCHAR(20) | snapshot, mis. `7.1` |
| `page_title` | VARCHAR(200) | snapshot |
| `process_text` | TEXT | snapshot |
| `is_backfill` | TINYINT(1) | |
| `sort_order` | INT | |
| `dev_status` | VARCHAR(10) | `pending` / `pass` / `fail` / `na` |
| `dev_note` | TEXT | |
| `dev_checked_by` | BIGINT UNSIGNED NULL | |
| `dev_checked_at` | TIMESTAMP NULL | |
| `hr_status` | VARCHAR(10) | sama |
| `hr_note` | TEXT | |
| `hr_checked_by` | BIGINT UNSIGNED NULL | |
| `hr_checked_at` | TIMESTAMP NULL | |
| `priority` | VARCHAR(2) NULL | ringkasan prioritas tertinggi temuan terbuka |
| `pic` | VARCHAR(100) NULL | ringkasan |
| `target_date` | DATE NULL | ringkasan |
| `lock_version` | INT | optimistic locking |

Unique: `(session_id, template_item_id)`.
Index: `(session_id, section_id, sort_order)`, `(session_id, dev_status)`, `(session_id, hr_status)`.

`priority`/`pic`/`target_date` di item adalah ringkasan yang dihitung dari temuan terbuka; sumber kebenaran tetap `commissioning_findings`.

### 9.7 `commissioning_findings`

| Kolom | Tipe | Catatan |
|---|---|---|
| `id` | BIGINT UNSIGNED PK | |
| `uuid` | CHAR(36) UNIQUE | |
| `session_id` | BIGINT UNSIGNED | |
| `session_item_id` | BIGINT UNSIGNED | |
| `code` | VARCHAR(20) | `K-001` per sesi |
| `priority` | VARCHAR(2) | `P0`/`P1`/`P2` |
| `symptom` | TEXT | gejala |
| `expectation` | TEXT | harapan |
| `pic` | VARCHAR(100) | |
| `target_date` | DATE NULL | |
| `status` | VARCHAR(20) | `open` / `fixed` / `verified` / `cancelled` |
| `created_by` | BIGINT UNSIGNED | |
| `created_at` | TIMESTAMP | |
| `fixed_by`, `fixed_at` | NULL | |
| `verified_by`, `verified_at` | NULL | |
| `notes` | TEXT | |

Index: `(session_id, status)`, `(session_item_id)`.

### 9.8 `commissioning_signatures`

| Kolom | Tipe | Catatan |
|---|---|---|
| `id` | BIGINT UNSIGNED PK | |
| `uuid` | CHAR(36) UNIQUE | |
| `session_id` | BIGINT UNSIGNED | |
| `party` | VARCHAR(10) | `dev` / `hr` |
| `signer_user_id` | BIGINT UNSIGNED | |
| `signer_name` | VARCHAR(200) | nama yang diketik |
| `signer_role` | VARCHAR(100) | snapshot role |
| `method` | VARCHAR(10) | `upload` / `draw` |
| `image_blob` | MEDIUMBLOB | PNG hasil normalisasi |
| `image_mime` | VARCHAR(30) | `image/png` |
| `image_sha256` | CHAR(64) | hash gambar |
| `snapshot_hash` | CHAR(64) | hash sesi saat tanda tangan |
| `signed_at` | TIMESTAMP | |
| `ip_address` | VARCHAR(45) | |
| `user_agent` | VARCHAR(255) | |
| `revoked_at` | TIMESTAMP NULL | |
| `revoked_by` | BIGINT UNSIGNED NULL | |
| `revoke_reason` | TEXT NULL | |

Index: `(session_id, party, revoked_at)`. Aplikasi memastikan maksimal satu tanda tangan aktif per `(session_id, party)`.

---

## 10. Status dan gate

### 10.1 Status sesi

| Status | Arti |
|---|---|
| `in_progress` | sesi dibuat; item sedang diisi |
| `ready_to_sign` | semua item punya status dev & HR, tidak ada `pending`/`fail`, tidak ada P0/P1 terbuka |
| `partially_signed` | satu pihak sudah menandatangani; item terkunci |
| `completed` | kedua pihak menandatangani; sesi terkunci |
| `cancelled` | sesi dibatalkan sebelum selesai |

`ready_to_sign` dihitung server-side dan disimpan saat gate terpenuhi. Frontend tidak boleh menentukan status sendiri.

### 10.2 Status item

| Status | Arti |
|---|---|
| `pending` | belum diperiksa |
| `pass` | lulus |
| `fail` | gagal; wajib punya minimal satu temuan aktif |
| `na` | tidak berlaku; wajib catatan alasan |

### 10.3 Gate tanda tangan

Sesi boleh ditandatangani bila:

1. Semua item `dev_status` ∈ {`pass`, `na`} dan `hr_status` ∈ {`pass`, `na`}.
2. Tidak ada temuan **aktif** dengan prioritas `P0` atau `P1`. Temuan aktif = status **bukan** `verified` dan **bukan** `cancelled`; jadi `open` maupun `fixed` sama-sama menghalangi.
3. Setiap item `fail` sudah diubah menjadi `pass` setelah perbaikan; item `fail` yang tersisa menghalangi.
4. Setiap item `fail` wajib memiliki minimal satu temuan aktif. Aturan ini ditegakkan di gate `ready_to_sign`/sign, bukan di `PUT item`, agar UI bisa membuat temuan setelah status fail dipilih.
5. P2 boleh aktif; wajib tercantum di export sebagai risiko yang diterima.

Setelah tanda tangan pertama:

- Item, temuan, dan metadata sesi **tidak bisa diubah** (409).
- Tanda tangan kedua menyelesaikan sesi.
- Perubahan setelah tanda tangan hanya lewat **reopen** oleh superadmin dengan alasan; tanda tangan aktif dicabut (`revoked_at`), status kembali `in_progress`, `reopen_count` bertambah, dan audit dicatat.

### 10.4 Snapshot hash

Saat tanda tangan pertama, server menghitung SHA-256 dari JSON kanonik:

```
{
  session: {uuid, template_code, template_version, title, app_version, company_name, branch_name},
  sections: [{no, title, sort_order}],
  items: [{page_no, page_title, process_text, is_backfill, sort_order,
           dev_status, dev_note, hr_status, hr_note}],
  findings: [{code, priority, symptom, expectation, status}]
}
```

Hash disimpan di `commissioning_sessions.snapshot_hash` dan di setiap `commissioning_signatures.snapshot_hash`. Export mencantumkan hash tersebut.

---

## 11. API

Prefix: `/api/v1/commissioning`. Semua route memakai `RequireAuth`.

| Method | Path | Guard | Fungsi |
|---|---|---|---|
| GET | `/templates` | `commissioning` V atau party V | daftar template/versi |
| GET | `/sessions` | `commissioning` V atau party V | daftar sesi + progress |
| POST | `/sessions` | `commissioning` C | buat sesi dari template |
| GET | `/sessions/{id}` | `commissioning` V atau party V | detail sesi + item + temuan + tanda tangan |
| PATCH | `/sessions/{id}` | `commissioning` U | ubah judul/app version/catatan |
| POST | `/sessions/{id}/cancel` | `commissioning` U | batalkan sesi |
| PUT | `/sessions/{id}/items/{itemId}/dev` | `commissioning_dev` U | isi status/catatan dev |
| PUT | `/sessions/{id}/items/{itemId}/hr` | `commissioning_hr` U | isi status/catatan HR |
| POST | `/sessions/{id}/items/{itemId}/findings` | party U atau `commissioning` U | tambah temuan |
| PUT | `/sessions/{id}/findings/{findingId}` | party U atau `commissioning` U | ubah status/PIC/target |
| POST | `/sessions/{id}/sign` | `commissioning_dev` U / `commissioning_hr` U | tanda tangan multipart |
| GET | `/sessions/{id}/signatures/{party}/image` | party V atau `commissioning` V | ambil gambar tanda tangan |
| POST | `/sessions/{id}/reopen` | superadmin | buka kunci sesi |
| GET | `/sessions/{id}/export.xlsx` | party V atau `commissioning` V | export Excel |
| GET | `/sessions/{id}/export.pdf` | party V atau `commissioning` V | export PDF |

**Catatan route:**

- Semua mutasi memakai `RequireManagementReadOnly`.
- `PUT item` mengirim `{status, note, lock_version}`; server menolak 409 bila versi berbeda. `status=fail` diterima walau belum ada temuan; gate yang menolak tanda tangan sampai temuan aktif ada.
- `GET /sessions/{id}` mengembalikan struktur bertingkat agar frontend tidak mengelompokkan sendiri:
  `{data:{session, sections:[{no,title,pages:[{no,title,items:[...]}]}], findings, signatures, progress}}`.
- `POST sign` menerima `multipart/form-data`: `party`, `method`, `signer_name`, `image` (file) atau `image_data` (base64 PNG). `party=dev` wajib `commissioning_dev` U; `party=hr` wajib `commissioning_hr` U; superadmin boleh keduanya dan dicatat di audit.
- `POST/PUT findings`:
  - Pembuatan temuan: `commissioning_dev` U, `commissioning_hr` U, atau `commissioning` U.
  - `open` → `fixed`: `commissioning_dev` U atau superadmin.
  - `fixed` → `verified`: `commissioning_hr` U atau superadmin (verifikasi tidak boleh oleh orang yang sama yang menandai fixed, kecuali superadmin).
  - `cancelled`: pembuat temuan atau superadmin, wajib alasan.
  - `verified` bersifat final; koreksi setelahnya membuat temuan baru.
- `GET signature image` mengembalikan `image/png`; tidak pernah lewat `/storage/*`.
- `GET sessions` mengembalikan progress: `{dev_done, dev_total, hr_done, hr_total, findings_active, p0_active, p1_active, p2_active}`.
- Error 422 memakai `{message, errors:{field:[msg]}}`, 403 `{message}`, 404 `{message}`, 409 `{message}`.

---

## 12. RBAC

Tambah tiga resource ke `internal/auth/catalog.go`:

| Key | Label | Module | Izin |
|---|---|---|---|
| `commissioning` | Commissioning & Serah Terima | `commissioning` | V, C, U |
| `commissioning_dev` | Commissioning — Pemeriksaan Dev | `commissioning` | V, U |
| `commissioning_hr` | Commissioning — Pemeriksaan HR | `commissioning` | V, U |

Aturan:

- Superadmin selalu penuh, termasuk boleh mengisi/menandatangani kedua pihak; setiap tindakan tetap dicatat di audit.
- User Dev diberi `commissioning_dev` V+U dan `commissioning` V (agar bisa membuka sesi).
- User HR diberi `commissioning_hr` V+U dan `commissioning` V.
- Pembuat sesi butuh `commissioning` C.
- **Party binding:** `party=dev` hanya boleh diisi/ditandatangani oleh pemegang `commissioning_dev` U; `party=hr` hanya oleh pemegang `commissioning_hr` U. Route memakai `RequireAnyResourceScope`, lalu handler memeriksa party terhadap scope user. User yang memegang keduanya boleh mengerjakan keduanya.
- Management view-only; mutasi ditolak `RequireManagementReadOnly`.
- Tidak ada grant otomatis ke role mana pun; admin mengatur lewat User Management.

Sidebar `canOpen` diperluas agar item bisa memakai `resources: ['commissioning','commissioning_dev','commissioning_hr']` dengan aturan “salah satu V”.

---

## 13. Frontend

### 13.1 Menu

Tambah item sidebar **Commissioning** (ikon `bx bx-check-shield`) sebelum **Settings**, dengan `resources` di atas. Route:

- `/admin/commissioning` — daftar sesi.
- `/admin/commissioning/:id` — detail sesi.

### 13.2 Halaman daftar

- Filter status, cari judul, filter tahun.
- Kolom: judul, template/versi, status, progress Dev, progress HR, temuan P0/P1, dibuat oleh/tanggal, aksi (buka, export).
- Tombol **Buat Sesi** (modal: template, judul, app version, catatan).
- Badge status berwarna.

### 13.3 Halaman detail

Tata letak:

```text
┌ Commissioning Core v1.0 — PT ... ─────────────────────────────┐
│ Status: In Progress   Dev 120/338   HR 85/338   P0 0  P1 2   │
│ [Export Excel] [Export PDF] [Tanda Tangan] [Batalkan]          │
├───────────────────────────────────────────────────────────────┤
│ [Cari proses...] [Status: Semua ▾] [Party: Semua ▾]          │
│ [ ] Hanya backfill                                             │
├───────────────────────────────────────────────────────────────┤
│ ▼ 7. Pengelolaan Cuti                                          │
│   7.1 Generate Cuti Tahunan                                    │
│   ┌─────────────────────────────────────────────────────────┐ │
│   │ - Generate cuti tahunan di awal periode                 │ │
│   │   Dev [Lulus ▾] catatan   HR [Belum ▾] catatan          │ │
│   │   Temuan: 0                                             │ │
│   └─────────────────────────────────────────────────────────┘ │
│   ...                                                          │
├───────────────────────────────────────────────────────────────┤
│ Tanda Tangan                                                   │
│ Dev: [Belum]  HR: [Belum]     [Tanda Tangan Dev] [HR]         │
└───────────────────────────────────────────────────────────────┘
```

Komponen:

- `CommissioningSessionList.vue`
- `CommissioningSessionDetail.vue`
- `CommissioningItemRow.vue`
- `CommissioningFindingModal.vue`
- `CommissioningSignatureModal.vue` (tab Upload / Gambar)
- `CommissioningSignatureCanvas.vue`
- `CommissioningProgress.vue`

Perilaku:

- Status item disimpan otomatis saat diubah (debounce 300 ms), dengan indikator “Tersimpan”.
- Catatan disimpan lewat tombol simpan di modal catatan.
- `fail` mewajibkan minimal satu temuan; UI membuka modal temuan.
- `na` mewajibkan catatan alasan.
- Setelah `partially_signed`, seluruh kontrol item disabled; tombol tanda tangan pihak kedua tetap aktif.
- Setelah `completed`, halaman read-only; tombol Reopen hanya untuk superadmin.
- Filter dan pencarian di sisi klien untuk 338 item; tidak perlu pagination per item.
- Tampilan responsif: tabel bisa discroll horizontal; modal tanda tangan memenuhi lebar layar di ponsel.

### 13.4 Tanda tangan

Modal tanda tangan:

- Tab **Upload**: pilih PNG/JPEG, preview, validasi ukuran ≤ 2 MB.
- Tab **Gambar**: canvas dengan pointer events, tombol Hapus dan Undo, garis tebal.
- Nama penandatangan (prefilled dari user, bisa diubah), pernyataan “Saya menyatakan pemeriksaan ini benar”.
- Konfirmasi mengirim multipart; server menormalkan gambar ke PNG.
- Setelah tersimpan, tampilkan gambar, nama, waktu, dan hash.

---

## 14. Export

### 14.1 Excel (`export.xlsx`)

Sheet:

1. **Ringkasan** — judul, template/versi, app version, company/branch, status, progress, jumlah temuan, snapshot hash, waktu export, tanda tangan (nama, metode, waktu, hash).
2. **Checklist** — No. halaman, Halaman, Bagian/menu, Proses, Backfill, Dev Status, Dev Note, Dev By, Dev At, HR Status, HR Note, HR By, HR At, Temuan, Prioritas.
3. **Temuan** — Kode, No item, Prioritas, Gejala, Harapan, PIC, Target, Status, Dibuat, Diperbaiki, Diverifikasi.
4. **Tanda Tangan** — gambar Dev/HR + metadata.

Gunakan `excelize`; gambar disisipkan dengan `AddPicture`. Nama file: `commissioning-{code}-v{version}-{tanggal}.xlsx`.

### 14.2 PDF (`export.pdf`)

Gunakan `github.com/go-pdf/fpdf` (dependency baru).

Isi:

1. **Cover** — judul, perusahaan/cabang, app version, tanggal, status, snapshot hash.
2. **Ringkasan** — progress Dev/HR, jumlah temuan, ringkasan tanda tangan.
3. **Checklist** — header berulang per halaman; baris bagian; baris item dengan status Dev/HR, catatan, temuan.
4. **Temuan** — daftar koreksi dan status.
5. **Tanda Tangan** — kotak Dev dan HR berisi gambar, nama, jabatan/role, waktu, hash.

Footer setiap halaman: `Commissioning {uuid} · hash {snapshot_hash} · halaman x/y`.
Jika status belum `completed`, beri tanda **DRAFT** di cover.

### 14.3 Aturan export

- Export boleh kapan saja; PDF/Excel menandai status sesi.
- Setiap export dicatat di `audit_logs` (`session.export`, format).
- Export tidak mengubah data.
- Jika gambar tanda tangan belum ada, kotak tanda tangan kosong dengan status “Belum ditandatangani”.

---

## 15. Migrasi, seed, dan template

### 15.1 Migrasi

`scripts/2026-12-08-commissioning.sql`:

- `CREATE TABLE IF NOT EXISTS` untuk 8 tabel.
- Index dan unique key sesuai §9.
- Tidak ada `FOREIGN KEY` ke tabel Core.
- Tidak mengubah tabel existing.
- Rollback: `DROP TABLE` delapan tabel `commissioning_*` (didokumentasikan di komentar; hanya untuk lingkungan uji).

### 15.2 Template

- Template v1 disimpan di `internal/modules/commissioning/templates/core-v1.json`.
- JSON berisi `code`, `version`, `title`, `source_doc`, `sections[]`, `items[]`.
- Sumber manusia: `docs/checklist-commissioning-core.md`.
- Script `scripts/checklist-commissioning-to-json.mjs` membaca tabel Markdown dan menghasilkan JSON; dijalankan manual saat checklist berubah.
- `cmd/commissioning-seed` membaca JSON, menghitung checksum, dan melakukan upsert berdasarkan `(code, version)`.
  - `-dry-run` mencetak ringkasan.
  - Jika `(code, version)` sudah ada dengan checksum berbeda, perintah menolak; naikkan `version` untuk perubahan.
  - Idempotent bila checksum sama.
- Template tidak diedit dari UI pada v1.

### 15.3 Membuat sesi

`POST /sessions`:

1. Baca template + sections + items.
2. Buat `commissioning_sessions` dengan snapshot metadata.
3. Salin sections dan items ke `commissioning_session_sections`/`commissioning_session_items`.
4. Set `status='in_progress'`, `started_at=NOW()`.
5. Audit `session.create`.

Jika template tidak ada/nonaktif → 422.

---

## 16. Audit dan keamanan

- Semua aksi tulis memanggil helper lokal `writeAudit` (tidak mengimpor paket `misc`) yang menulis ke `audit_logs` dengan `context='commissioning'`, `module='commissioning'`, `model_type`, `model_id`, `old_values`, `new_values`, `ip_address`, `user_agent`.
- Aksi: `session.create`, `session.update`, `session.cancel`, `item.dev_update`, `item.hr_update`, `finding.create`, `finding.update`, `session.sign`, `session.reopen`, `session.export`.
- Tanda tangan:
  - Maksimal 2 MB.
  - Hanya PNG/JPEG.
  - Server mendekode gambar dengan `image/png`/`image/jpeg`, menolak file rusak, lalu **re-encode ke PNG** sebelum disimpan; metadata file asli dibuang.
  - Disimpan sebagai BLOB; endpoint gambar memeriksa sesi dan izin.
  - `image_sha256` dan `snapshot_hash` disimpan.
- Sesi `completed` read-only; reopen hanya superadmin dan beralasan.
- Tidak ada route publik untuk gambar tanda tangan.
- `lock_version` mencegah dua pihak menimpa perubahan bersamaan; 409 meminta reload.

---

## 17. Pengujian dan acceptance

### 17.1 Unit

- Gate status: `pending`/`fail` menghalangi; `na` wajib catatan; P0/P1 terbuka menghalangi; P2 boleh.
- Snapshot hash deterministik (urutan field dan item stabil).
- Normalisasi gambar: PNG/JPEG valid; file rusak ditolak.
- Template seed: idempotent; checksum berbeda ditolak.
- RBAC: dev hanya bisa update dev; HR hanya HR; management tidak bisa mutasi.

### 17.2 Integrasi (DB)

- Buat sesi dari template; jumlah item = jumlah template.
- Isi dev dan HR; autosave; `lock_version` 409.
- Item `fail` membuat temuan; perbaiki → verified → item pass.
- Gate `ready_to_sign`; tanda tangan dev; item terkunci; tanda tangan HR; `completed`.
- Export Excel/PDF terbuka dan memuat tanda tangan.
- Reopen superadmin mencabut tanda tangan dan mencatat audit.
- Sesi completed tidak bisa diedit.

### 17.3 Frontend

- Halaman daftar/detail muncul untuk user dengan `commissioning` V, `commissioning_dev` V, atau `commissioning_hr` V.
- Dev/HR hanya bisa mengubah kolomnya.
- Canvas tanda tangan berfungsi di desktop dan tablet; upload PNG/JPEG.
- Filter, progress, dan badge status benar.
- Page sweep tidak menghasilkan exception.

### 17.4 Acceptance

- Dev mengisi seluruh item; HR mengisi seluruh item.
- Satu item gagal → temuan → diperbaiki → pass.
- Tanda tangan Dev dan HR (satu upload, satu gambar).
- Export Excel dan PDF berisi seluruh status, catatan, temuan, tanda tangan, hash.
- Sesi terkunci; audit log memuat seluruh aksi.
- Tidak ada akses publik ke gambar tanda tangan.

---

## 18. Keputusan yang diambil di design ini

| # | Keputusan | Alasan |
|---|---|---|
| D-1 | Tabel di DB yang sama, prefix `commissioning_*` | Opsi A; isolasi logis, tanpa duplikasi auth/backup |
| D-2 | Satu sesi per instance/cabang | Model 1 instance = 1 cabang; company/branch di-snapshot |
| D-3 | Template di-snapshot ke sesi | Sesi bertanda tangan tidak berubah saat template diedit |
| D-4 | Tanda tangan disimpan sebagai BLOB di DB | `/storage/*` publik; BLOB ikut backup dan dijaga endpoint auth |
| D-5 | Dua kolom status terpisah (dev/HR) | Sesuai alur pemeriksaan independen |
| D-6 | Gate tanda tangan: semua item pass/na, tidak ada P0/P1 | Mencegah serah terima dengan blocker |
| D-7 | P2 boleh terbuka dengan catatan | Risiko diterima; dicantumkan di export |
| D-8 | Tanda tangan pertama mengunci item | Mencegah perubahan setelah salah satu pihak menandatangani |
| D-9 | Reopen hanya superadmin + alasan | Menjaga integritas bukti |
| D-10 | Export Excel + PDF server-side | Excel untuk rekap; PDF untuk dokumen bertanda tangan |
| D-11 | Template v1 di-seed dari repo; tanpa editor UI | Menjaga scope v1 kecil |
| D-12 | RBAC tiga resource (`commissioning`, `_dev`, `_hr`) | Memisahkan hak per pihak tanpa memakai nama role di route |
| D-13 | Signature image dinormalisasi ke PNG | Validasi isi file dan membuang metadata |
| D-14 | Tanda tangan internal, bukan PSrE | Kebutuhan serah terima internal |
| D-15 | Tiga tingkat dipetakan ke `section` + `page_no/page_title` pada item + `process_text` | Halaman tidak punya status sendiri; cukup pengelompokan, tanpa tabel baru |
| D-16 | P0/P1 menghalangi selama status belum `verified`/`cancelled` | Temuan `fixed` yang belum diverifikasi tidak boleh lolos gate |
| D-17 | Party binding: dev hanya oleh `commissioning_dev` U, HR hanya oleh `commissioning_hr` U; superadmin boleh keduanya | Memisahkan wewenang tanpa menambah tabel assignee |
| D-18 | `fail` diterima di `PUT item`; syarat temuan aktif ditegakkan di gate/sign | Menghindari deadlock UI dan tetap mencegah tanda tangan yang tidak sah |

---

## 19. Yang diserahkan ke builder

- Penamaan file/komponen frontend yang konsisten dengan pola yang ada.
- Detail styling (mengikuti `uistyle.md` dan komponen yang ada).
- Pemilihan library PDF (`go-pdf/fpdf` direkomendasikan) dan penyesuaian layout halaman.
- Format persis sheet Excel (kolom, lebar, style) selama isinya sesuai §14.
- Strategi polling/refresh progress (manual refresh cukup untuk v1).
- Apakah perlu endpoint `print` HTML; tidak wajib karena PDF sudah ada.

---

## 20. Di luar cakupan

- Engine Supervisor dan tabel `sup_*`.
- Desktop offline.
- Template editor UI dan versioning otomatis dari UI.
- Tanda tangan elektronik tersertifikasi.
- Integrasi otomatis item checklist ke data HRIS (angka payroll, absensi, dll.).
- Multi-cabang dalam satu sesi (model saat ini satu instance = satu cabang).
