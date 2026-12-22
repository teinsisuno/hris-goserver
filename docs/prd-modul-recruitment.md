# PRD — Modul Rekrutmen (Recruitment / ATS) HRIS Go

**Tanggal:** 18 Desember 2026
**Status:** DRAFT — menunggu review. Dokumen ini belum menyetujui pengerjaan kode.
**Pemilik modul:** Core (halaman Admin, dikelola HR)
**Platform:** HRIS Go (Go + chi + GORM/MySQL) & frontend Vue 3 (`web/`)
**Dokumen terkait:** `CLAUDE.md`, `docs/uistyle.md`, `docs/catatanku.md`, `docs/rencana_pengerjaan_upgrade_v2.md`, `docs/sistem-update.md`

---

## 1. Ringkasan Eksekutif

Modul Rekrutmen mengelola proses pengadaan karyawan dari ujung ke ujung di dalam aplikasi HRIS:
**pengajuan lowongan → publikasi (halaman karier publik) → lamaran masuk → seleksi & pipeline → wawancara
terstruktur & scorecard → penawaran kerja → diterima → konversi menjadi data karyawan** — plus talent pool,
laporan rekrutmen, dan kepatuhan pelindungan data pribadi (UU PDP No. 27/2022).

Aplikasi ini **belum memiliki modul rekrutmen**. Yang sudah ada dan bisa dipakai ulang:

| Kebutuhan modul rekrutmen | Yang sudah ada di aplikasi |
|---|---|
| Referensi struktur organisasi | `departments`, `positions`, `work_bases`, `companies`, konstanta (`employment_status`, `contract_type`) |
| Referensi kandidat menjadi karyawan | Modul `employees` (`employees`, `employee_profiles`, kontrak, gaji, dll.) |
| RBAC V/C/U/D | Katalog resource `internal/auth/catalog.go` + `permission_scopes` + middleware scope |
| Notifikasi lonceng | Tabel `notifications` + `NotificationBell.vue` |
| Ekspor Excel / PDF | `github.com/xuri/excelize/v2`, `github.com/go-pdf/fpdf` |
| Upload & penyimpanan berkas | Pola `multipart` + direktori storage (khusus CV dibuat **privat**, lihat §14) |
| Background job harian | Pola goroutine scheduler modul `leave` (`HRIS_DISABLE_BACKGROUND_JOBS`) |
| Audit log | Tabel `audit_logs` + pola `writeAudit` modul `commissioning` |
| Halaman admin | Layout Admin, Sidebar, `BaseCard/BaseButton/BaseModal/StatusBadge/PageTabs/SearchableSelect`, token desain `uistyle.md` |

**Keputusan inti yang diusulkan (bisa dikoreksi saat review):**

1. Modul **Core/Admin** saja; tidak menambah dashboard/tabel Supervisor pada v1.
2. Satu aplikasi = satu cabang; setiap lowongan terikat **satu `work_base_id`** (bila posisi tersedia di
   beberapa work base, HR membuat satu lowongan per work base pada v1).
3. **Halaman karier publik** opsional di `/careers` (tanpa login, tanpa akun kandidat), dapat dimatikan
   lewat pengaturan. Lamaran publik tercatat sebagai kandidat dengan **persetujuan (consent) UU PDP**.
4. **Persetujuan lowongan satu langkah** berbasis izin (bukan nama role di kode): pengaju (U) → pending →
   disetujui (U) → open → dipublikasikan. Approval berjenjang (atasan → HR → manajemen) **di luar v1**.
5. **Tidak ada AI** (parsing CV, skoring otomatis, ringkasan) dan **tidak ada integrasi API job board**
   (JobStreet/Glints/LinkedIn) di v1; sumber pelamar dicatat manual & lewat parameter tautan.
6. **Konversi kandidat → karyawan** memakai halaman tambah karyawan yang sudah ada dengan data terisi awal
   (*prefill*), bukan membuat alur penyimpanan karyawan baru.
7. Retensi & anonimisasi data pelamar otomatis berjalan harian (default **12 bulan**, dapat diatur).

---

## 2. Latar Belakang & Hasil Riset Web

Riset dilakukan terhadap literatur dan praktik ATS/HRIS rekrutmen terkini (2024–2026), termasuk konteks
Indonesia (vendor HRIS lokal) dan regulasi pelindungan data pribadi.

### 2.1 Fitur yang dianggap standar pada modul rekrutmen/ATS modern

| Area | Praktik umum di pasar | Adaptasi untuk HRIS Go |
|---|---|---|
| Lowongan / requisition | Draft → approval → publish → close; headcount, jabatan, departemen, rentang gaji, hiring manager | `recruitment_jobs` + approval 1 langkah berbasis izin + sinkron ke `departments`/`positions`/`work_bases`/konstanta yang sudah ada |
| Kanal publikasi | Career page perusahaan + distribusi job board | Halaman karier publik bawaan (`/careers`) + tautan bagikan; integrasi API job board ditunda |
| Kandidat & pipeline | Database kandidat, pelacakan lamaran, kanban tahapan, riwayat perpindahan, alasan penolakan | `recruitment_candidates` + `recruitment_applications` + riwayat tahap; aksi penolakan wajib alasan |
| Screening & assessment | Pertanyaan penyaring, tes, CV parsing, AI matching | **Tidak ada AI/parsing** di v1; CV disimpan dan dibaca manusia; kriteria wawancara per lowongan |
| Wawancara | Penjadwalan, panel/pewawancara, pengingat, scorecard terstruktur | `recruitment_interviews` + daftar pewawancara + pengingat lonceng H-1 + scorecard 1–5 & rekomendasi |
| Penawaran (offer) | Template surat, approval, e-signature, batas waktu | `recruitment_offers` + PDF surat (fpdf) + upload balasan bertanda tangan; e-signature digital ditunda |
| Onboarding | Handoff otomatis ke data karyawan | Tombol "Jadikan Karyawan" → form karyawan yang ada dengan `prefill` → tautan balik `employee_id` |
| Talent pool | Kandidat relevan untuk lowongan mendatang | Flag `is_talent_pool` + catatan + perpanjangan retensi dengan consent |
| Analitik | Time-to-hire, cost-per-hire, source-of-hire, offer acceptance, funnel, aging | Funnel, time-to-hire, source-of-hire, offer acceptance, aging per tahap, ekspor Excel. **Cost-per-hire** tidak ada (tidak ada data biaya di v1) |
| Privasi & kepatuhan | Consent, retensi, anonymization, audit trail | Consent eksplisit, teks kebijakan, retensi + anonimisasi harian, hak hapus, audit log |

### 2.2 Praktik wawancara terstruktur (dipakai desain scorecard)

- 4–6 kompetensi/kriteria per lowongan; skor skala 1–5 dengan jangkar perilaku; rekomendasi akhir
  (`strong_hire` / `hire` / `no_hire` / `strong_no_hire`) + kekuatan & kekhawatiran.
- Pewawancara menilai **sebelum** debrief; skor dan rekomendasi dikumpulkan per pewawancara lalu
  diagregasi (rata-rata per kriteria, distribusi rekomendasi) di halaman lamaran.
- Keputusan akhir tetap manusia; tidak ada keputusan otomatis.

### 2.3 Kepatuhan UU PDP No. 27/2022 (ringkas, bukan nasihat hukum)

- **Pasal 20–21**: consent harus eksplisit, spesifik, dapat ditarik; informasi mencakup identitas pengendali,
  jenis data, tujuan, retensi, hak subjek data, dan konsekuensi penarikan.
- **Pembatasan tujuan & retensi (Pasal 15–16)**: data pelamar yang tidak lolos disimpan terbatas
  (praktik pasar 6–12 bulan), lalu dihapus/dianonimkan; lebih lama hanya bila consent talent pool sah atau
  ada kewajiban hukum.
- **Hak subjek data (Pasal 8)**: akses, koreksi, penghapusan, penarikan consent, keberatan keputusan otomatis.
- **Transfer lintas negara (Pasal 55–56)**: relevan bila penyimpanan cloud di luar Indonesia — pada v1 data
  disimpan di server lokal instance (MySQL + disk), sehingga risiko lebih rendah.
- **Notifikasi kebocoran (Pasal 46–47)**: 3×24 jam; berlaku untuk data pelamar.
- Praktik yang diterapkan: consent terpisah untuk proses seleksi vs talent pool (paling aman: consent
  talent pool diminta terpisah saat menandai talent pool bila memungkinkan), bahasa Indonesia yang jelas,
  akses dibatasi izin RBAC, CV tidak disajikan publik, log audit untuk akses hapus/ubah.

> Catatan: teks final kebijakan privasi & consent sebaiknya ditinjau HR/legal perusahaan sebelum go-live.

### 2.4 Yang **tidak** diadopsi dari riset (dan alasannya)

| Tren | Alasan tidak dipakai di v1 |
|---|---|
| AI copilot sourcing / screening otomatis | Tidak ada layanan AI di aplikasi; risiko bias & UU PDP Pasal 10 (keputusan otomatis) |
| CV parsing otomatis | Tidak ada dependensi parser PDF/DOCX; butuh evaluasi biaya & akurasi |
| Integrasi API JobStreet/Glints/LinkedIn | Butuh kredensial, persetujuan vendor, dan pemeliharaan API; cukup tautan & pencatatan sumber |
| Video interview / rekaman | Tidak ada layanan media; wawancara online memakai tautan rapat eksternal |
| E-signature digital (tanda tangan kanvas) | v1 PDF + unggah salinan bertanda tangan; dapat dipertimbangkan fase 2 (pola tanda tangan sudah ada di `commissioning`) |
| Email/WhatsApp otomatis ke kandidat | Aplikasi belum punya SMTP/WhatsApp gateway; v1 memakai konfirmasi di layar admin + notifikasi lonceng internal |
| Cost-per-hire | Tidak ada pencatatan biaya rekrutmen di v1 |

---

## 3. Tujuan, Non-Goal, dan Anti-Goal

### 3.1 Tujuan

1. Satu tempat untuk seluruh proses rekrutmen di cabang, menggantikan spreadsheet/chat.
2. Mempercepat proses: pipeline visual, penjadwalan wawancara, scorecard, penawaran, dan laporan.
3. Memberi visibilitas: posisi terbuka, kandidat per tahap, waktu rekrutmen, sumber kandidat terbaik.
4. Menyambungkan rekrutmen dengan data kepegawaian (referensi departemen/jabatan/work base dan konversi ke karyawan).
5. Patuh UU PDP: consent, retensi, anonimisasi, akses terbatas.

### 3.2 Metrik keberhasilan (setelah dipakai)

| Metrik | Arah | Cara ukur |
|---|---|---|
| Waktu proses lamaran→keputusan | Turun | Laporan `avg_time_to_hire_days` & aging |
| Lamaran masuk lewat halaman karier | Ada | Jumlah aplikasi `applied_via=public` |
| Wawancara dengan scorecard terisi | ≥ 80% | Feedback submitted / interview completed |
| Data pelamar kedaluwarsa teranonimisasi tepat waktu | 100% | Laporan job retensi harian |
| Waktu admin memasukkan lowongan & memindah tahap | Cepat | UAT HR |

### 3.3 Non-goal / Anti-goal (v1)

- Bukan pengganti payroll, absensi, cuti, atau master karyawan; tidak menghitung gaji/BPJS/PPh.
- Tidak ada akun/login kandidat, tidak ada portal lamaran untuk banyak cabang/tenant.
- Tidak ada AI/CV parsing, job board API, e-signature, video interview, email/WhatsApp gateway.
- Tidak ada perubahan pada mekanisme update/installer; rilis hanya menambah skema & kode modul.
- Tidak ada tampilan di dashboard Supervisor pada v1.
- Tidak ada migrasi database otomatis; skema dikirim sebagai file SQL + sinkron ke `provision`.

---

## 4. Persona & Peran

| Persona | Peran aplikasi | Kebutuhan utama |
|---|---|---|
| Staf HR / Rekruter | `superadmin`, `hrmanager`, `hr_ast`, `hrbranch`, `hrb_ast` (sesuai penetapan izin) | Kelola lowongan, kandidat, pipeline, jadwal wawancara, offer, laporan |
| Hiring Manager / Atasan departemen | User Admin (sering ditunjuk sebagai `hiring_manager_user_id` / pewawancara) | Melihat lowongan terkait, menilai wawancara lewat scorecard meski tanpa hak ubah kandidat penuh |
| Pewawancara | User Admin yang ditugaskan di interview | Lihat jadwal, isi scorecard sendiri, lihat agregat |
| Manajemen | role `management` / `manajemen` | Hanya laporan (view-only, ditegakkan `RequireManagementReadOnly` + scope) |
| Pelamar (publik) | Tanpa login | Lihat lowongan terbuka di `/careers`, melamar dengan CV, persetujuan privasi, konfirmasi |
| Superadmin | `superadmin` | Akses penuh; mengatur matriks izin V/C/U/D lewat User Management |

---

## 5. Prinsip Arsitektur & Batasan Aplikasi

Diambil dari `CLAUDE.md`, `docs/catatanku.md`, dan pola kode yang ada:

1. **RBAC V/C/U/D** per resource; runtime memakai `permission_scopes`, bukan permission string lama.
   `superadmin` otomatis penuh; `management` selalu view-only (`ApplyScopePolicy` + middleware).
2. **Satu aplikasi satu cabang**; tanpa `branch_id`. Pemilahan data memakai `work_base_id` dan tab work base
   (`?tab=CODE`) seperti halaman lain.
3. **Auth Bearer token**, tanpa CSRF. Endpoint publik hanya khusus `/api/careers/*` (tanpa `RequireAuth`).
4. **Tanpa migrasi otomatis**: perubahan skema disertai `scripts/YYYY-MM-DD-recruitment.sql` (idempotent) dan
   pembaruan `internal/provision/sql/schema.sql`, `seed_auth.sql`, `seed_basic.sql`.
5. **Kepemilikan tabel** dicatat di `internal/platform/dbpolicy/policy.go` (`OwnerRecruitment`).
6. **Konvensi respons**: sukses `{"data": ...}`; paginasi `{data, links, meta}`; error `{"message": "..."}`;
   validasi 422 `{"message": "...", "errors": {field: [...]}}`; `404` untuk data tak ada; `403` untuk izin.
7. **Route statis didaftarkan sebelum wildcard `{id}`**; mount modul lewat `router.go` (`recruitment.Mount(r, d)`).
8. **Frontend**: Vue 3 + Pinia, request lewat `composables/useApi.js` (bukan axios), komponen & token desain
   `uistyle.md` (warna via CSS variable, target laptop 1366×768, tinggi konten efektif ~688px,
   `rounded-md`). Setelah ubah `web/src`, jalankan `npm run build`.
9. **Rilis** hanya lewat `scripts/build-release.ps1 -Version X.Y.Z`; catatan rilis menyebut nama file `.sql`.
10. **Tidak ada tebak-tebakan data produksi**: pengujian menulis hanya ke DB uji/transaksi terisolasi.

---

## 6. Alur Proses End-to-End

```
[HR] Buat Lowongan (draft)
   │  isi judul, jabatan, departemen, work_base, headcount, deskripsi,
   │  persyaratan, kriteria wawancara, rentang gaji (opsional), penanggung jawab
   ▼
[HR] Ajukan (pending_approval) ──► [HR/Approver] Setujui ──► open
   │                                      └─ Tolak ──► draft (catatan)
   ▼
[HR] Publikasikan ke Halaman Karier (published_to_career=1)
   ▼
[Publik] Buka /careers/:slug ──► isi formulir + unggah CV + centang consent ──► POST lamaran
   │  (validasi, honeypot, rate limit; kandidat & lamaran dibuat/ditautkan, tahap "Lamaran Masuk")
   ▼
[HR] Pipeline lowongan (kanban per tahap)
   ├─ Seleksi Berkas ─► Wawancara HR ─► Wawancara User ─► Penawaran ─► Diterima
   ├─ Tolak (wajib alasan) ─► Ditolak (terminal)
   ├─ Mengundurkan Diri ─► terminal
   └─ Talent Pool ─► terminal sementara + flag kandidat (retensi diperpanjang)
   ▼
[HR] Jadwalkan wawancara (pewawancara, waktu, mode) ──► notifikasi lonceng + pengingat H-1
   ▼
[Pewawancara] Isi scorecard (kriteria 1–5, rekomendasi, kekuatan/kekhawatiran)
   ▼
[HR] Buat Penawaran (draft) ─► ajukan ─► setujui ─► kirim (PDF) ─► accepted / declined / expired
   ▼
[HR] "Jadikan Karyawan" ─► form karyawan terisi awal ─► simpan ─► tautkan employee_id
   │  (lamaran menjadi hired; retensi kandidat dihentikan)
   ▼
[HR] Laporan: funnel, time-to-hire, source-of-hire, aging; ekspor Excel
```

**Aturan waktu & retensi:**
- Saat lamaran mencapai status terminal (`rejected`, `withdrawn`, `talent_pool`): `closed_at = NOW()`;
  `candidates.retention_until = GREATEST(existing, DATE(closed_at) + retention_months)`.
- Saat `hired` / ditautkan ke karyawan: `retention_until = NULL`; kandidat **tidak** dianonimisasi otomatis
  (datanya menjadi bagian data kepegawaian dan mengikuti kebijakan employee).
- Job harian 08:00 WIB: (a) anonimisasi kandidat kedaluwarsa yang tidak punya lamaran aktif dan tidak hired;
  (b) tutup lowongan `open` yang melewati `closing_date`; (c) tandai `expired` penawaran `sent` yang lewat
  `offer_expired_at`; (d) kirim pengingat wawancara H-1 / hari ini.

---

## 7. Kebutuhan Fungsional

Setiap FR diberi kriteria penerimaan (AC) utama.

### FR-01 — Pengaturan Rekrutmen (`recruitment_settings`)

- Satu halaman pengaturan dengan bagian:
  - **Halaman Karier**: aktif/nonaktif (`career_page_enabled`, default aktif), judul, teks pembuka (intro),
    teks kebijakan privasi, teks persetujuan (consent), versi consent (naik otomatis bila teks consent berubah).
  - **Retensi & SLA**: `retention_months` (default 12, min 1, max 60), `sla_stage_days` (default 7).
  - **Tahapan Pipeline**: daftar `recruitment_stages` — tambah, ubah nama/warna, urutkan, aktif/nonaktif.
    Tahap terminal punya `outcome` (`hired`/`rejected`/`withdrawn`/`talent_pool`). Tahap yang pernah dipakai
    tidak boleh dihapus (hanya dinonaktifkan); tahap non-terminal yang masih memiliki lamaran aktif tidak bisa
    dinonaktifkan.
  - **Sumber Pelamar**: daftar `recruitment_sources` — tambah, ubah, urutkan, aktif/nonaktif.
- **AC:** perubahan consent menaikkan `consent_version`; pengaturan tersimpan tercatat `updated_by`;
  hanya user dengan scope U pada `recruitment_settings` bisa menyimpan; perubahan tahap/sumber tercatat di
  `audit_logs`.

### FR-02 — Lowongan / Requisition (`recruitment_jobs`)

- Daftar lowongan dengan filter: pencarian judul/kode, status, departemen, work base, halaman.
  Kartu ringkasan (total, draft, menunggu persetujuan, terbuka, ditutup).
- Form lowongan:
  - Wajib: `title`, `work_base_id`, `employment_status` (dari konstanta), `headcount` (≥1), `description`,
    `requirements`, `recruiter_user_id` (default pembuat), `closing_date` (opsional; bila lewat, ditutup otomatis).
  - Opsional: `department_id`, `position_id`, `contract_type` (konstanta), `benefits`, `salary_min`,
    `salary_max` (min ≤ max), `show_salary` (tampilkan rentang di halaman publik), `location_note`,
    `hiring_manager_user_id`.
  - `criteria` (array kriteria wawancara: `name` wajib, `description` opsional, `sort_order`) — disimpan
    replace-all di `recruitment_job_criteria`.
  - `slug` otomatis dari judul (huruf kecil, strip, unik; dapat diubah manual), `code` otomatis `LOW-000001`.
- Transisi status (lihat §8.1): Simpan draft, Ajukan, Setujui, Tolak (catatan wajib), Publikasikan /
  Lepas publikasi, Tutup, Buka kembali, Batalkan (alasan wajib).
- Validasi: lowongan hanya bisa dihapus (soft delete) bila `draft`/`cancelled` dan belum punya lamaran.
  `work_base_id` tidak boleh diubah bila sudah ada lamaran (422).
- **AC:** publikasi hanya bisa dilakukan saat status `open`; halaman publik hanya menampilkan lowongan
  `open` + `published_to_career=1` + (`closing_date` kosong atau ≥ hari ini); semua aksi tercatat di
  audit log (`recruitment.job.*`).

### FR-03 — Halaman Karier Publik (`/careers`)

- Route publik (tanpa login, tanpa layout admin): `/careers` (daftar), `/careers/:slug` (detail + form lamaran),
  `/careers/kebijakan-privasi` (teks privasi), opsional `/careers/status` (lihat §17, ditunda P2).
- Halaman menampilkan identitas perusahaan dari `companies` (nama, logo) lewat `/api/company` yang sudah publik.
- Daftar lowongan: kartu lowongan (judul, departemen, jabatan, work base, jenis status kepegawaian/kontrak,
  batas tanggal, ringkasan). Filter sederhana: pencarian teks.
- Detail lowongan: deskripsi, persyaratan, benefit, lokasi (work base + `location_note`), rentang gaji hanya
  bila `show_salary=1`; tombol "Lamar Sekarang" ke form.
- Form lamaran (multipart): `full_name*`, `email*`, `phone*`, `cv*` (pdf/doc/docx, ≤ 5 MB), `nik` (opsional,
  16 digit), `city`, `expected_salary`, `available_from`, `cover_letter`, `consent*` (wajib,
  dicentang), honeypot `website` (harus kosong). Parameter query `?source=<code>` (validasi ke
  `recruitment_sources`, default `career_page`); `?ref=<kode_karyawan>` opsional untuk referensi karyawan
  (dicocokkan ke `employees.employee_code`, isi `referrer_employee_id`).
- Setelah berhasil: tampilkan layar konfirmasi + `application_code` (mis. `APP-000123`) + pesan
  "Tim HR akan menghubungi Anda". Kandidat tidak bisa melihat/mengubah lamaran.
- Jika lowongan tidak eligible (bukan open/published, atau lewat closing_date): `404` untuk detail, `422`
  untuk apply.
- Lamaran ganda untuk lowongan yang sama dengan email sama (kandidat belum dianonimisasi) ditolak `422`
  dengan pesan ramah.
- **AC:** endpoint publik tidak memerlukan token; validasi ekstensi/ukuran CV; nama file disimpan UUID di
  direktori privat; IP + user agent consent dicatat; honeypot terisi → respons sukses palsu tanpa menyimpan
  (atau 422; pilih satu dan konsisten, rekomendasi: simpan tidak, balas 422 generik).

### FR-04 — Kandidat (`recruitment_candidates`)

- Daftar kandidat dengan filter: pencarian nama/email/telepon, lowongan, tahap, status lamaran, sumber,
  work base (via lowongan), flag talent pool, halaman. Kolom: nama, kontak, lamaran aktif, tahap terakhir,
  sumber, talent pool, tanggal masuk.
- Tambah kandidat internal (HR): data identitas & kontak; cek duplikat email/telepon lewat
  `GET /api/v1/recruitment/candidates/lookup?email=&phone=`; bila sudah ada, UI mengarahkan untuk memakai
  kandidat tersebut (menambah lamaran) alih-alih membuat baru.
- Detail kandidat: identitas, CV (unduh), consent (tanggal/versi), retensi, catatan internal, riwayat
  lamaran (semua lowongan), talent pool, audit.
- Ubah data kandidat (U), unggah ganti CV (U), unduh CV (V).
- **Hapus / hapus data pribadi (D)**: menjalankan anonimisasi (lihat §14.3) + menghapus file CV dari disk +
  audit log; respons sukses; daftar & laporan tetap menghitung lamaran (tanpa PII).
- **Talent pool**: toggle `is_talent_pool` + catatan; mengaktifkan memperpanjang `retention_until` =
  hari ini + `retention_months`; menonaktifkan tidak memendekkan retensi.
- **AC:** anonimisasi menghapus nama/email/telepon/NIK/alamat/CV/cover letter; detail kandidat teranonimisasi
  menampilkan label "Data telah dianonimkan" tanpa PII; tidak bisa diubah kembali.

### FR-05 — Pipeline & Lamaran (`recruitment_pipeline`)

- Halaman **Pipeline** memilih lowongan (dropdown/route query `?job=ID`), menampilkan kolom per tahap aktif
  (urutan `sort_order`) berisi kartu lamaran: nama kandidat, `application_code`, sumber, tanggal masuk,
  `days_in_stage`, badge umur (merah bila > `sla_stage_days`), jadwal wawancara berikutnya (jika ada).
  Jumlah kartu per kolom dibatasi (mis. 100 + `count` total); pencarian nama dalam pipeline.
- Aksi kartu: buka detail lamaran/kandidat, pindah tahap (drag-and-drop atau menu "Pindah ke tahap…"),
  jadwalkan wawancara, buat penawaran.
- Detail lamaran (`/admin/recruitment/candidates/:id?application=ID` atau panel samping):
  ringkasan kandidat + lowongan, tahap & status, riwayat perpindahan (siapa, kapan, catatan), wawancara &
  scorecard, penawaran, tautan karyawan (bila sudah dikonversi), catatan.
- Tambah lamaran internal (C): pilih kandidat yang ada + lowongan + sumber + referrer karyawan (opsional) +
  ekspektasi gaji/tanggal tersedia + catatan. Tahap awal = tahap non-terminal pertama (default `applied`).
- Pindah tahap (`PUT /applications/{id}/stage`): `stage_id` + `note`. Aturan:
  - Target terminal `rejected`: `rejection_reason` wajib salah satu
    `not_qualified | experience_mismatch | salary_mismatch | position_filled | no_show | other` (+ `rejection_note`).
  - Target terminal `hired`: jika ada penawaran aktif, status penawaran harus `accepted`; jika tidak ada
    penawaran, wajib `without_offer=true` (konfirmasi UI). Mengisi `hired_at`.
  - Membuka kembali dari terminal (`talent_pool`/`rejected`/`withdrawn`) ke tahap aktif diizinkan (U) dengan
    catatan; `hired` tidak bisa dibuka kembali (kelola lewat modul karyawan).
  - Setiap perpindahan menulis `recruitment_application_histories`, memperbarui `status`/`closed_at`/
    `hired_at`, dan retensi (lihat §6).
- **AC:** lamaran aktif tidak bisa berada di dua tahap; perpindahan tidak valid → 422; riwayat tidak bisa
  diedit/dihapus; pipeline menampilkan data sesuai `work_base` lowongan (dan tab work base bila dipakai).

### FR-06 — Jadwal Wawancara (`recruitment_interviews`)

- Halaman **Jadwal Wawancara**: daftar/kalender sederhana (filter rentang tanggal, status, lowongan,
  pewawancara); kartu/baris: judul, kandidat, lowongan, waktu mulai–selesai, mode, pewawancara, status.
- Buat/ubah wawancara dari detail lamaran: `title` (mis. "Wawancara HR — Ronde 1"), `start_at`, `end_at`
  (wajib `end_at > start_at`), `mode` (`onsite`/`online`/`phone`), `location` (wajib bila onsite),
  `meeting_link` (wajib bila online), `interviewer_user_ids[]` (minimal 1 user admin aktif), `notes`.
- Deteksi bentrok: bila salah satu pewawancara punya wawancara `scheduled` lain yang beririsan waktu →
  `422` dengan pesan siapa & waktunya; tidak ada tombol paksa pada v1.
- Status wawancara: `scheduled` → `completed` | `cancelled` (`cancel_reason` wajib) | `no_show`
  (via `POST /interviews/{id}/status`). Hapus hanya bila belum ada feedback (D); selain itu batalkan.
- Notifikasi lonceng: saat wawancara dibuat/diubah → semua pewawancara + recruiter; pengingat H-1 pagi dan
  pagi hari-H → pewawancara + recruiter (job harian).
- **AC:** pewawancara yang ditugaskan bisa melihat wawancaranya sendiri dan mengisi feedback tanpa harus
  memiliki izin ubah kandidat penuh (otorisasi baris: assigned interviewer **atau** scope terkait).

### FR-07 — Scorecard Wawancara (`recruitment_interview_feedbacks`)

- Kriteria diambil dari `recruitment_job_criteria` lowongan (bila kosong, scorecard hanya berisi rekomendasi
  + catatan).
- Form feedback untuk pewawancara: per kriteria skor 1–5 + catatan (opsional), `overall_score` (opsional,
  dihitung otomatis dari rata-rata kriteria bila kriteria ada), `recommendation` wajib
  (`strong_hire`/`hire`/`no_hire`/`strong_no_hire`), `strengths`, `concerns`, lalu "Kirim" (`submit=true`).
  Draf boleh disimpan (`submit=false`) sekalipun wawancara masih `scheduled`/`completed`.
- Setelah `submitted_at` terisi: pemilik tidak bisa mengubah; user dengan U pada `recruitment_candidates`
  dapat "Buka kunci" (catat audit) untuk koreksi.
- Tampilan agregat di detail wawancara/lamaran (pengguna dengan V `recruitment_candidates`): rata-rata per
  kriteria, distribusi rekomendasi, daftar feedback (nama pewawancara, skor, catatan, waktu kirim).
- **AC:** satu feedback per (wawancara, pewawancara); pewawancara lain tidak bisa mengubah feedback milik
  orang lain; agregat dihitung dari feedback submitted; semua perubahan tercatat di audit log.

### FR-08 — Penawaran Kerja (`recruitment_offers`)

- Halaman **Penawaran**: daftar dengan filter status/lowongan/pencarian; detail modal/halaman.
- Buat penawaran dari detail lamaran (hanya untuk lamaran `active`; satu penawaran non-`cancelled` per
  lamaran — dicek dalam transaksi):
  - `position_title`, `department_name`, `work_base_name` (snapshot otomatis dari lowongan, dapat disesuaikan),
    `employment_status`, `contract_type`, `start_date` (wajib), `end_date` (opsional untuk PKWT),
    `salary` (wajib, ≥ 0), `salary_notes` (mis. tunjangan), `benefits`, `offer_expired_at` (default +7 hari
    dari dibuat), `notes` (internal).
  - `offer_number` otomatis `OFF-000001`.
- Alur status (§8.4): draft → ajukan (`pending_approval`) → setujui (`approved`, catat `approved_by/at`)
  atau tolak (kembali `draft` + `approval_note` wajib) → kirim (`sent`, `sent_at`) → catat respons
  (`accepted` / `declined`, `response_note`, `responded_at`) → atau `cancelled` (alasan wajib) / `expired`
  otomatis oleh job harian bila lewat `offer_expired_at`.
- **Surat penawaran PDF** (`GET /offers/{id}/letter.pdf`, V `recruitment_offers`): kop perusahaan (nama, alamat,
  telepon, email, logo dari `companies`), nomor & tanggal surat, data kandidat, jabatan, status/tipe kontrak,
  tanggal mulai, gaji & catatan tunjangan, benefit, batas waktu penerimaan, blok tanda tangan (nama recruiter
  & jabatan, area tanda tangan). Dapat diunduh/dicetak HR untuk dikirim manual.
- **Unggah salinan bertanda tangan** (`POST /offers/{id}/signed`, U, PDF ≤ 5 MB, direktori privat) dan unduh (V).
- Penolakan kandidat / kedaluwarsa tidak menghapus penawaran; riwayat status tampil di detail.
- **AC:** PDF memuat data benar & bisa dibuka (uji dengan pembaca PDF); status tidak bisa melompati aturan;
  offer `sent` lewat waktu menjadi `expired` oleh job harian + notifikasi ke recruiter; `accepted` memicu
  notifikasi ke HR bahwa siap "Jadikan Karyawan".

### FR-09 — Konversi ke Karyawan (`link-employee`)

- Tombol **"Jadikan Karyawan"** di detail lamaran (tersedia bila lamaran belum tertaut karyawan dan status
  bukan `rejected`/`withdrawn`; bila ada offer, harus `accepted` atau konfirmasi `without_offer`).
- Aksi membuka halaman tambah karyawan yang sudah ada (`/admin/employees/daftar-karyawan/create`, atau route
  yang berlaku sekarang) dengan query `?from_candidate=<candidate_id>&application=<application_id>`; halaman
  memanggil
  `GET /api/v1/recruitment/applications/{id}/employee-prefill` (V kandidat atau V employees) lalu mengisi form:
  nama, email, telepon, NIK, tanggal lahir, tempat lahir, gender, alamat, kota (jika field form karyawan ada).
  Field lain diisi HR sesuai aturan employee module (validasi tetap milik modul employees).
- Setelah simpan karyawan berhasil, frontend memanggil
  `POST /api/v1/recruitment/applications/{id}/link-employee` `{employee_id}`: memverifikasi karyawan ada,
  mengisi `employee_id`, `hired_at`, memindahkan lamaran ke tahap `hired` (bila belum; menulis riwayat), dan
  mengosongkan `retention_until`. Bila gagal, tampilkan pesan dan tetap di halaman karyawan (data karyawan
  sudah tersimpan; HR bisa tautkan manual lewat detail lamaran dengan memilih karyawan).
- Penautan manual tersedia di detail lamaran: pilih karyawan yang sudah ada (verifikasi `employee_id` belum
  tertaut ke lamaran lain).
- **AC:** satu karyawan hanya tertaut ke satu lamaran (unique `employee_id`); perubahan pada form karyawan
  hanya berupa pembacaan query prefill (tanpa mengubah validasi/store employees); tes regresi halaman karyawan
  lulus.

### FR-10 — Talent Pool

- Daftar kandidat ditandai `is_talent_pool=1` (halaman **Talent Pool** memakai daftar kandidat dengan filter
  tetap), menampilkan lowongan terakhir, catatan, `retention_until`.
- Aksi: tambah/ubah catatan, hapus tanda, buat lamaran baru untuk lowongan baru langsung dari kandidat,
  perpanjang retensi (dengan catatan bahwa consent masih berlaku; sistem tidak bisa memverifikasi consent,
  catat siapa & kapan).
- Job anonimisasi tidak menyentuh kandidat dengan lamaran aktif; kandidat talent pool dianonimisasi setelah
  `retention_until` lewat.

### FR-11 — Notifikasi & Pengingat

- Notifikasi in-app (tabel `notifications`, tipe mengikuti gaya nama Laravel agar konsisten dengan lonceng
  yang ada):
  - `App\Notifications\RecruitmentApplicationReceivedNotification` — ke recruiter + hiring manager lowongan
    saat lamaran publik masuk.
  - `App\Notifications\RecruitmentInterviewScheduledNotification` — ke pewawancara saat wawancara dibuat/diubah.
  - `App\Notifications\RecruitmentInterviewReminderNotification` — H-1 dan hari-H pagi.
  - `App\Notifications\RecruitmentOfferPendingNotification` — ke approver/pihak terkait saat offer diajukan.
  - `App\Notifications\RecruitmentOfferExpiredNotification` — ke recruiter saat offer kedaluwarsa.
  - `App\Notifications\RecruitmentOfferAcceptedNotification` — ke recruiter saat kandidat menerima (dicatat).
- Payload `data`: `{"title": "...", "message": "...", "url": "/admin/recruitment/..."}` (sesuai
  `NotificationBell.vue`: `item.data.title`, `item.data.message`).
- Penerima fallback: bila `recruiter_user_id`/`hiring_manager_user_id` kosong → `created_by` lowongan.
  Dedup penerima per notifikasi (satu user satu baris).
- **AC:** tidak ada notifikasi ke user nonaktif; job harian tidak menggandakan pengingat (id deterministik).

### FR-12 — Laporan & Analitik

- Halaman **Laporan** dengan filter: rentang tanggal (`applied_at`), lowongan, departemen, work base, sumber.
  (Default: 90 hari terakhir.)
- Kartu KPI: lowongan aktif, total lamaran, total hired, `avg_time_to_hire_days` (lamaran masuk → hired),
  `offer_acceptance_rate` (accepted / (accepted+declined+expired)), rata-rata hari di tahap aktif.
- **Funnel** per tahap (berdasarkan riwayat pernah mencapai tahap): jumlah lamaran, konversi dari tahap
  sebelumnya, konversi dari lamaran masuk.
- **Sumber pelamar**: jumlah lamaran & hired per sumber, rasio hire.
- **Aging**: daftar lamaran aktif dengan `days_in_stage > sla_stage_days` (urut terbesar), klik ke detail.
- **Ekspor Excel** (excelize) untuk funnel, sumber, aging, dan daftar kandidat (filter sama), nama file
  `rekrutmen-<laporan>-<tanggal>.xlsx`.
- **AC:** angka funnel konsisten dengan data contoh (uji dengan data seed uji); laporan view-only untuk
  `management`; ekspor memeriksa scope V `recruitment_reports`.

### FR-13 — Audit Log

- Semua aksi tulis penting dicatat ke `audit_logs` (`context='main'`, `module='recruitment'`,
  `model_type`/`model_id`, `old_values`/`new_values` JSON, IP, user agent):
  - job: create/update/submit/approve/reject/publish/unpublish/close/reopen/cancel/delete;
  - application: create/stage move/reopen/link-employee;
  - candidate: create/update/cv replace/anonymize/talent-pool toggle;
  - interview: create/update/status/delete; feedback: submit/unlock;
  - offer: create/update/submit/approve/reject/send/respond/expire/cancel/signed upload;
  - settings/stages/sources: update.
- View/download CV juga dicatat? Rekomendasi: catat aksi unduh CV di `audit_logs` (action
  `recruitment.candidate.cv_download`) untuk jejak akses PII. Bila terlalu ramai, minimal hapus/anonimisasi.

### FR-14 — Hak Subjek Data Pelamar (operasional HR)

- HR dapat melihat, mengoreksi (ubah kandidat), dan menghapus/menganonimisasi data kandidat (D
  `recruitment_candidates`).
- Teks kebijakan privasi memuat kontak perusahaan (dari profil perusahaan) untuk permintaan subjek data.
- Permintaan penarikan consent/hapus diproses HR lewat aksi hapus; tidak ada portal mandiri kandidat di v1.
- Anonimisasi harian otomatis sesuai retensi.
- **AC:** setelah anonimisasi, data PII tidak bisa dipulihkan dari API/UI; baris statistik tetap ada;
  catatan audit anonimisasi tersimpan.

---

## 8. Mesin Status & Transisi

Semua transisi divalidasi di backend (bukan hanya UI) dan menulis riwayat/audit.

### 8.1 Lowongan (`recruitment_jobs.status`)

| Dari | Aksi / ke | Syarat |
|---|---|---|
| `draft` | `pending_approval` (Ajukan) | field wajib lengkap; minimal 1 kriteria tidak wajib |
| `pending_approval` | `open` (Setujui) | isi `approved_by`, `approved_at` |
| `pending_approval` | `draft` (Tolak) | `approval_note` wajib |
| `open` | `published_to_career=1` / `0` | toggle publish/unpublish; publish hanya saat `open` |
| `open` | `closed` (Tutup) | `close_note` opsional; atau otomatis bila `closing_date` lewat |
| `closed` | `open` (Buka Kembali) | belum ada hire? tidak wajib; catat |
| `draft`/`pending_approval`/`open` | `cancelled` | alasan wajib; tidak bisa bila sudah ada lamaran `hired` |
| `draft`/`cancelled` | dihapus (soft delete) | belum ada lamaran |

Saat `closed`/`cancelled`: `published_to_career=0` otomatis (halaman publik langsung menolak).
Saat `hired_count >= headcount`: tampilkan banner "Headcount terpenuhi — tutup lowongan?" (tidak auto-close).

### 8.2 Lamaran (`recruitment_applications.status` diturunkan dari tahap terminal)

| Status | Arti | `stage.outcome` |
|---|---|---|
| `active` | masih dalam proses | — |
| `hired` | diterima & jadi karyawan | `hired` |
| `rejected` | ditolak | `rejected` |
| `withdrawn` | mengundurkan diri | `withdrawn` |
| `talent_pool` | disimpan untuk peluang berikutnya | `talent_pool` |

Tahap awal saat lamaran dibuat = tahap non-terminal aktif dengan `sort_order` terkecil.
Pindah ke tahap non-terminal selalu `active`. Pindah dari terminal ke non-terminal = reopen (catatan wajib;
status kembali `active`, `closed_at=NULL`, `rejection_reason=NULL`, `hired_at=NULL` kecuali `hired` tidak
boleh dibuka kembali).

### 8.3 Wawancara (`recruitment_interviews.status`)

`scheduled` → `completed` | `cancelled` (alasan wajib) | `no_show`. Status final tidak bisa diubah kembali
kecuali user U `recruitment_candidates` membuka kembali ke `scheduled` (catat audit).

### 8.4 Penawaran (`recruitment_offers.status`)

| Dari | Ke | Catatan |
|---|---|---|
| `draft` | `pending_approval` | Ajukan |
| `pending_approval` | `approved` | Setujui (`approved_by`, `approved_at`) |
| `pending_approval` | `draft` | Tolak (`approval_note` wajib) |
| `approved` | `sent` | Kirim (`sent_at`) |
| `sent` | `accepted` / `declined` | Catat respons (`responded_at`, `response_note`) |
| `sent` | `expired` | Otomatis job harian bila `offer_expired_at < now` |
| `draft`/`pending_approval`/`approved`/`sent` | `cancelled` | Alasan wajib |
| `declined`/`expired`/`cancelled` | (buat penawaran baru) | Penawaran lama tetap sebagai riwayat |

Hanya `draft` yang bisa diedit isinya. Penawaran baru untuk lamaran yang sama diizinkan bila semua
penawaran sebelumnya berstatus final (`declined`/`expired`/`cancelled`).

---

## 9. Rancangan Data

Semua tabel baru berprefix `recruitment_`. Engine InnoDB, `utf8mb4_unicode_ci`, kolom standar
`created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at` (soft delete) bila relevan.
ID `bigint unsigned` auto increment + `uuid char(36)` unique (konsisten dengan modul lain).

### 9.1 Daftar tabel

| # | Tabel | Fungsi | Relasi kunci |
|---|---|---|---|
| 1 | `recruitment_settings` | Konfigurasi tunggal (`id=1`): halaman karier, consent, retensi, SLA | — |
| 2 | `recruitment_stages` | Tahap pipeline (global, dapat dikonfigurasi) | — |
| 3 | `recruitment_sources` | Master sumber pelamar | — |
| 4 | `recruitment_jobs` | Lowongan/requisition | `work_base_id`, `department_id`, `position_id`, `recruiter_user_id`, `hiring_manager_user_id` |
| 5 | `recruitment_job_criteria` | Kriteria wawancara per lowongan | `job_id` → jobs (CASCADE) |
| 6 | `recruitment_candidates` | Data kandidat (PII) + CV + consent + retensi | `created_by`, `updated_by` |
| 7 | `recruitment_applications` | Lamaran kandidat × lowongan (tahap & status) | `candidate_id`, `job_id`, `stage_id`, `source_id`, `referrer_employee_id`, `employee_id` |
| 8 | `recruitment_application_histories` | Jejak perpindahan tahap/status | `application_id` (CASCADE), `from_stage_id`, `to_stage_id`, `moved_by` |
| 9 | `recruitment_interviews` | Jadwal wawancara | `application_id` (CASCADE) |
| 10 | `recruitment_interview_interviewers` | Pewawancara per wawancara | `interview_id` (CASCADE), `user_id` |
| 11 | `recruitment_interview_feedbacks` | Scorecard per pewawancara | `interview_id` (CASCADE), `interviewer_user_id` |
| 12 | `recruitment_interview_feedback_items` | Skor per kriteria | `feedback_id` (CASCADE), `criterion_id` (SET NULL) |
| 13 | `recruitment_offers` | Penawaran kerja | `application_id`, `approved_by` |
| 14 | `recruitment_offer_histories` *(opsional, direkomendasikan)* | Riwayat status penawaran | `offer_id` (CASCADE), `changed_by` |

> Catatan: bila ingin lebih ringkas, `recruitment_offer_histories` bisa digabung ke audit log; namun riwayat
> terstruktur memudahkan tampilan timeline penawaran. **Rekomendasi: sertakan.**

### 9.2 Kolom penting

**recruitment_settings**
`career_page_enabled tinyint(1) default 1`, `career_page_title varchar(200)`, `career_page_intro text`,
`privacy_notice longtext`, `consent_text text`, `consent_version varchar(30)`, `retention_months int default 12`,
`sla_stage_days int default 7`, `created_by`, `updated_by`, `created_at`, `updated_at`.

**recruitment_stages**
`code varchar(40) unique`, `name varchar(100)`, `sort_order int default 0`, `is_terminal tinyint(1) default 0`,
`outcome varchar(20) null` (`hired|rejected|withdrawn|talent_pool`), `color varchar(20) default 'primary'`,
`is_active tinyint(1) default 1`, `created_at`, `updated_at`.
Seed default: `applied` (Lamaran Masuk, 1), `screening` (Seleksi Berkas, 2), `interview_hr` (Wawancara HR, 3),
`interview_user` (Wawancara User, 4), `offer` (Penawaran, 5), `hired` (Diterima, 6, terminal/`hired`),
`rejected` (Ditolak, 7, terminal/`rejected`), `withdrawn` (Mengundurkan Diri, 8, terminal/`withdrawn`),
`talent_pool` (Talent Pool, 9, terminal/`talent_pool`).

**recruitment_sources**
`code varchar(40) unique`, `name varchar(100)`, `sort_order int default 0`, `is_active tinyint(1) default 1`,
`created_at`, `updated_at`.
Seed default: `career_page` (Halaman Karier), `referral` (Referensi Karyawan), `instagram`, `facebook`,
`jobstreet`, `glints`, `linkedin`, `walk_in` (Walk-in), `event` (Event/Bursa Kerja), `other` (Lainnya).

**recruitment_jobs**
`uuid`, `code varchar(20) unique` (`LOW-000001`), `title varchar(200)`, `slug varchar(220) unique`,
`work_base_id bigint unsigned`, `department_id bigint unsigned null`, `position_id bigint unsigned null`,
`employment_status varchar(50)`, `contract_type varchar(50) null`, `headcount smallint unsigned default 1`,
`status varchar(20) default 'draft'`, `published_to_career tinyint(1) default 0`, `published_at datetime null`,
`closing_date date null`, `description longtext`, `requirements longtext`, `benefits longtext null`,
`salary_min decimal(15,2) null`, `salary_max decimal(15,2) null`, `show_salary tinyint(1) default 0`,
`location_note varchar(255) null`, `recruiter_user_id bigint unsigned null`,
`hiring_manager_user_id bigint unsigned null`, `submitted_at datetime null`, `approval_note text null`,
`approved_by bigint unsigned null`, `approved_at datetime null`, `closed_at datetime null`,
`close_note varchar(500) null`, `created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at`.
Index: `status`, `work_base_id`, `department_id`, `closing_date`, `recruiter_user_id`, `hiring_manager_user_id`.
FK: `work_base_id` → `work_bases.id` (RESTRICT), `department_id`/`position_id`/`recruiter_user_id`/
`hiring_manager_user_id`/`approved_by` → `SET NULL`, `created_by`/`updated_by` → `users` `SET NULL`.

**recruitment_job_criteria**
`job_id` (CASCADE), `name varchar(150)`, `description text null`, `sort_order int default 0`,
`created_at`, `updated_at`. Index `job_id`.

**recruitment_candidates**
`uuid`, `full_name varchar(200)`, `email varchar(200) null`, `phone varchar(50) null`,
`nik varchar(16) null`, `birth_date date null`, `birth_place varchar(100) null`, `gender char(1) null`,
`address text null`, `city varchar(100) null`, `current_company varchar(200) null`,
`current_position varchar(200) null`, `linkedin_url varchar(255) null`,
`expected_salary decimal(15,2) null`, `available_from date null`,
`cv_path varchar(255) null`, `cv_original_name varchar(255) null`, `cv_size int null`,
`consent_at datetime null`, `consent_version varchar(30) null`, `consent_ip varchar(45) null`,
`consent_user_agent varchar(255) null`, `is_talent_pool tinyint(1) default 0`, `talent_pool_note text null`,
`retention_until date null`, `anonymized_at datetime null`, `notes text null`,
`created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at`.
Index: `email`, `phone`, `nik`, `is_talent_pool`, `retention_until`, `anonymized_at`.
(Rule enkripsi kolom PII? MySQL at-rest bukan bagian aplikasi; akses dibatasi RBAC + direktori privat.
Catat sebagai pertimbangan masa depan.)

**recruitment_applications**
`uuid`, `application_code varchar(20) unique` (`APP-000123`), `candidate_id` (RESTRICT),
`job_id` (RESTRICT), `stage_id` (RESTRICT), `status varchar(20) default 'active'`,
`applied_via varchar(20) default 'internal'`, `source_id bigint unsigned null` (SET NULL),
`referrer_employee_id bigint unsigned null` (SET NULL), `expected_salary decimal(15,2) null`,
`available_from date null`, `cover_letter text null`, `notes text null`,
`rejection_reason varchar(40) null`, `rejection_note text null`, `applied_at datetime`,
`closed_at datetime null`, `hired_at datetime null`, `employee_id bigint unsigned null`,
`created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at`.
Constraint: `UNIQUE (candidate_id, job_id)`, `UNIQUE (employee_id)` (NULL boleh banyak).
Index: `job_id,status`, `stage_id`, `source_id`, `applied_at`, `status`.

**recruitment_application_histories**
`application_id` (CASCADE), `from_stage_id null` (SET NULL), `to_stage_id` (RESTRICT), `from_status null`,
`to_status`, `note text null`, `moved_by bigint unsigned null` (SET NULL), `moved_at datetime`,
`created_at`. Index `application_id, moved_at`.

**recruitment_interviews**
`uuid`, `application_id` (CASCADE), `title varchar(150)`, `start_at datetime`, `end_at datetime`,
`mode varchar(20)` (`onsite|online|phone`), `location varchar(255) null`, `meeting_link varchar(500) null`,
`status varchar(20) default 'scheduled'`, `notes text null`, `cancel_reason varchar(500) null`,
`created_by`, `updated_by`, `created_at`, `updated_at`, `deleted_at`.
Index: `application_id`, `start_at`, `status`.

**recruitment_interview_interviewers**
`interview_id` (CASCADE), `user_id` (RESTRICT/CASCADE?), `created_at`. `UNIQUE (interview_id, user_id)`.
FK `user_id` → `users` `CASCADE` (bila user dihapus, keanggotaan pewawancara hilang) atau `SET NULL` tidak
mungkin karena not null; gunakan CASCADE hanya untuk pivot ini (catatan: user biasanya nonaktif, bukan dihapus).

**recruitment_interview_feedbacks**
`interview_id` (CASCADE), `interviewer_user_id`, `recommendation varchar(20)`,
`overall_score tinyint unsigned null` (1–5), `strengths text null`, `concerns text null`,
`submitted_at datetime null`, `created_at`, `updated_at`. `UNIQUE (interview_id, interviewer_user_id)`.

**recruitment_interview_feedback_items**
`feedback_id` (CASCADE), `criterion_id bigint unsigned null` (SET NULL), `criterion_name varchar(150)`,
`score tinyint unsigned` (1–5), `note text null`, `sort_order int default 0`. Index `feedback_id`.

**recruitment_offers**
`uuid`, `offer_number varchar(20) unique` (`OFF-000001`), `application_id` (RESTRICT),
`position_title varchar(200)`, `department_name varchar(200) null`, `work_base_name varchar(200) null`,
`employment_status varchar(50)`, `contract_type varchar(50) null`, `start_date date`, `end_date date null`,
`salary decimal(15,2)`, `salary_notes text null`, `benefits text null`, `offer_expired_at datetime null`,
`status varchar(20) default 'draft'`, `approval_note text null`, `approved_by bigint unsigned null` (SET NULL),
`approved_at datetime null`, `sent_at datetime null`, `responded_at datetime null`, `response_note text null`,
`signed_file_path varchar(255) null`, `signed_original_name varchar(255) null`,
`cancel_reason varchar(500) null`, `notes text null`, `created_by`, `updated_by`, `created_at`, `updated_at`,
`deleted_at`.
Index: `application_id`, `status`, `offer_expired_at`.

**recruitment_offer_histories**
`offer_id` (CASCADE), `from_status varchar(20) null`, `to_status varchar(20)`, `note text null`,
`changed_by bigint unsigned null` (SET NULL), `created_at`.

### 9.3 Integrasi skema & kepemilikan

- File migrasi: **`scripts/2026-12-18-recruitment.sql`** (idempotent: `CREATE TABLE IF NOT EXISTS`,
  `INSERT ... ON DUPLICATE KEY UPDATE` / `INSERT IGNORE`), berisi:
  1. 14 tabel di atas (termasuk `recruitment_offer_histories`);
  2. seed `recruitment_stages`, `recruitment_sources`, `recruitment_settings` (row id=1);
  3. seed `permission_scopes` untuk role yang ada (`superadmin` auto penuh, tidak perlu baris);
  4. (opsional/untuk konsistensi UI lama) baris `permissions` + `role_has_permissions` dengan nama legacy
     `view recruitment jobs`, dst. — **keputusan saat implementasi**; runtime tetap memakai `permission_scopes`.
- `internal/provision/sql/schema.sql` — tambahkan DDL tabel baru (agar instalasi baru punya skema).
- `internal/provision/sql/seed_basic.sql` (atau `seed_auth.sql`) — tambahkan seed stages, sources, settings,
  dan `permission_scopes` role default.
- `internal/platform/dbpolicy/policy.go`: tambah `OwnerRecruitment Owner = "recruitment"`, daftarkan ke-14
  tabel (`ReadAll: true` atau sesuai kebutuhan; minimal pemilik menulis), plus test `policy_test` agar semua
  tabel terdaftar.
- `internal/platform/pagesettings/registry.go`: daftarkan prefix `admin.recruitment` → `OwnerRecruitment`
  (agar page settings halaman rekrutmen sah bila dipakai).
- `internal/auth/catalog.go`: tambah 6 resource baru (§11) + test katalog/scopes.
- `internal/config/config.go`: tambah `RecruitmentStorageDir` (env `RECRUITMENT_STORAGE_DIR`, default
  `./storage/recruitment-private`, di luar `STORAGE_DIR` agar tidak tersaji oleh `/storage/*`). Ini satu-satunya
  file bersama yang disentuh untuk storage privat. Tidak ada `.env` wajib baru (default bekerja).
- `internal/router/router.go`: `recruitment.Mount(r, d)`.

---

## 10. Rancangan API

Semua endpoint admin berada di bawah `RequireAuth` + `RequireManagementReadOnly`, lalu guard scope per
route. Format sukses `{"data": ...}` (atau `{data, links, meta}` untuk daftar berpaginasi).

### 10.1 Endpoint publik (tanpa token) — `/api/careers/*`

| Method | Path | Fungsi |
|---|---|---|
| GET | `/api/careers/settings` | Info perusahaan (nama, logo), `career_page_enabled`, judul, intro, `consent_text`, `privacy_notice` |
| GET | `/api/careers/jobs` | Daftar lowongan open+published (+`closing_date` ≥ hari ini); query `q` |
| GET | `/api/careers/jobs/{slug}` | Detail lowongan publik |
| POST | `/api/careers/jobs/{slug}/apply` | Kirim lamaran (multipart) + CV + consent + honeypot |

Pengamanan: `http.MaxBytesReader` (mis. 12 MB total body), rate limiter in-memory per IP (mis. 5 apply /
10 menit / IP; 30 GET / menit / IP), validasi ekstensi & ukuran CV, honeypot, slug hanya lowongan eligible,
tidak ada detail internal (catatan HR, gaji bila `show_salary=0`, data kandidat lain).

### 10.2 Endpoint admin — Pengaturan, Tahapan, Sumber

| Method | Path | Scope |
|---|---|---|
| GET | `/api/v1/recruitment/settings` | V `recruitment_settings` |
| PUT | `/api/v1/recruitment/settings` | U `recruitment_settings` |
| GET | `/api/v1/recruitment/stages` | V salah satu: settings, jobs, pipeline, candidates |
| POST | `/api/v1/recruitment/stages` | U `recruitment_settings` |
| PUT | `/api/v1/recruitment/stages/{id}` | U `recruitment_settings` |
| DELETE | `/api/v1/recruitment/stages/{id}` | U `recruitment_settings` (hanya bila tak dipakai) |
| PUT | `/api/v1/recruitment/stages/order` | U `recruitment_settings` (body `{ids:[...]}`) |
| GET | `/api/v1/recruitment/sources` | V salah satu: settings, jobs, candidates |
| POST/PUT/DELETE | `/api/v1/recruitment/sources[/{id}]` | U `recruitment_settings` |

### 10.3 Endpoint admin — Lowongan

| Method | Path | Scope |
|---|---|---|
| GET | `/api/v1/recruitment/jobs` | V `recruitment_jobs` |
| GET | `/api/v1/recruitment/jobs/stats` | V `recruitment_jobs` |
| GET | `/api/v1/recruitment/jobs/options` | V salah satu: jobs, pipeline, candidates, offers, reports |
| GET | `/api/v1/recruitment/jobs/{id}` | V `recruitment_jobs` (termasuk `criteria`, ringkasan jumlah pelamar) |
| POST | `/api/v1/recruitment/jobs` | C `recruitment_jobs` |
| PUT | `/api/v1/recruitment/jobs/{id}` | U `recruitment_jobs` |
| DELETE | `/api/v1/recruitment/jobs/{id}` | D `recruitment_jobs` |
| POST | `/api/v1/recruitment/jobs/{id}/submit` | U `recruitment_jobs` |
| POST | `/api/v1/recruitment/jobs/{id}/approve` | U `recruitment_jobs` |
| POST | `/api/v1/recruitment/jobs/{id}/reject` | U `recruitment_jobs` |
| POST | `/api/v1/recruitment/jobs/{id}/publish` | U `recruitment_jobs` |
| POST | `/api/v1/recruitment/jobs/{id}/unpublish` | U `recruitment_jobs` |
| POST | `/api/v1/recruitment/jobs/{id}/close` | U `recruitment_jobs` |
| POST | `/api/v1/recruitment/jobs/{id}/reopen` | U `recruitment_jobs` |
| POST | `/api/v1/recruitment/jobs/{id}/cancel` | U `recruitment_jobs` |

Urutan registrasi: rute statis (`stats`, `options`) sebelum `{id}`.

### 10.4 Endpoint admin — Pipeline & Lamaran

| Method | Path | Scope |
|---|---|---|
| GET | `/api/v1/recruitment/pipeline` | V `recruitment_pipeline` (query `job_id` wajib) |
| GET | `/api/v1/recruitment/candidates` | V `recruitment_candidates` |
| GET | `/api/v1/recruitment/candidates/lookup` | V `recruitment_candidates` |
| GET | `/api/v1/recruitment/candidates/{id}` | V `recruitment_candidates` |
| POST | `/api/v1/recruitment/candidates` | C `recruitment_candidates` |
| PUT | `/api/v1/recruitment/candidates/{id}` | U `recruitment_candidates` |
| DELETE | `/api/v1/recruitment/candidates/{id}` | D `recruitment_candidates` (anonimisasi) |
| POST | `/api/v1/recruitment/candidates/{id}/cv` | U `recruitment_candidates` |
| GET | `/api/v1/recruitment/candidates/{id}/cv` | V `recruitment_candidates` |
| PUT | `/api/v1/recruitment/candidates/{id}/talent-pool` | U `recruitment_candidates` |
| POST | `/api/v1/recruitment/applications` | C `recruitment_pipeline` |
| GET | `/api/v1/recruitment/applications/{id}` | V `recruitment_pipeline` **atau** V `recruitment_candidates` |
| PUT | `/api/v1/recruitment/applications/{id}/stage` | U `recruitment_pipeline` |
| POST | `/api/v1/recruitment/applications/{id}/link-employee` | U `recruitment_pipeline` atau U `recruitment_candidates` |
| GET | `/api/v1/recruitment/applications/{id}/employee-prefill` | V `recruitment_candidates` atau V `employees` |

### 10.5 Endpoint admin — Wawancara & Scorecard

| Method | Path | Scope / otorisasi |
|---|---|---|
| GET | `/api/v1/recruitment/interviews` | V `recruitment_candidates` |
| POST | `/api/v1/recruitment/interviews` | C `recruitment_candidates` |
| GET | `/api/v1/recruitment/interviews/{id}` | V `recruitment_candidates` **atau** pewawancara yang ditugaskan |
| PUT | `/api/v1/recruitment/interviews/{id}` | U `recruitment_candidates` |
| POST | `/api/v1/recruitment/interviews/{id}/status` | U `recruitment_candidates` |
| DELETE | `/api/v1/recruitment/interviews/{id}` | D `recruitment_candidates` |
| GET | `/api/v1/recruitment/interviews/{id}/feedback` | V `recruitment_candidates` **atau** pewawancara yang ditugaskan |
| PUT | `/api/v1/recruitment/interviews/{id}/feedback` | pewawancara yang ditugaskan **atau** U `recruitment_candidates` |
| POST | `/api/v1/recruitment/interviews/{id}/feedback/{feedbackId}/unlock` | U `recruitment_candidates` |

> Otorisasi baris untuk pewawancara: user harus terdaftar di `recruitment_interview_interviewers` untuk
> wawancara tersebut (dan tetap melewati `RequireManagementReadOnly`). Ini memungkinkan atasan/hiring manager
> menilai wawancara tanpa diberi hak ubah kandidat penuh.

### 10.6 Endpoint admin — Penawaran

| Method | Path | Scope |
|---|---|---|
| GET | `/api/v1/recruitment/offers` | V `recruitment_offers` |
| GET | `/api/v1/recruitment/offers/{id}` | V `recruitment_offers` |
| POST | `/api/v1/recruitment/offers` | C `recruitment_offers` |
| PUT | `/api/v1/recruitment/offers/{id}` | U `recruitment_offers` |
| POST | `/api/v1/recruitment/offers/{id}/submit` | U `recruitment_offers` |
| POST | `/api/v1/recruitment/offers/{id}/approve` | U `recruitment_offers` |
| POST | `/api/v1/recruitment/offers/{id}/reject` | U `recruitment_offers` |
| POST | `/api/v1/recruitment/offers/{id}/send` | U `recruitment_offers` |
| POST | `/api/v1/recruitment/offers/{id}/respond` | U `recruitment_offers` |
| POST | `/api/v1/recruitment/offers/{id}/cancel` | U `recruitment_offers` |
| GET | `/api/v1/recruitment/offers/{id}/letter.pdf` | V `recruitment_offers` |
| POST | `/api/v1/recruitment/offers/{id}/signed` | U `recruitment_offers` |
| GET | `/api/v1/recruitment/offers/{id}/signed` | V `recruitment_offers` |

### 10.7 Endpoint admin — Laporan

| Method | Path | Scope |
|---|---|---|
| GET | `/api/v1/recruitment/reports/summary` | V `recruitment_reports` |
| GET | `/api/v1/recruitment/reports/funnel` | V `recruitment_reports` |
| GET | `/api/v1/recruitment/reports/sources` | V `recruitment_reports` |
| GET | `/api/v1/recruitment/reports/aging` | V `recruitment_reports` |
| GET | `/api/v1/recruitment/reports/export` | V `recruitment_reports` (query `type=funnel|sources|aging|candidates`) |

Query filter laporan: `date_from`, `date_to`, `job_id`, `department_id`, `work_base_id`, `source_id`.

---

## 11. RBAC & Katalog Resource

Tambahkan ke `internal/auth/catalog.go` (Module `"recruitment"`):

| Key | Label | AllowCreate | AllowUpdate | AllowDelete |
|---|---|---|---|---|
| `recruitment_jobs` | Rekrutmen — Lowongan | ✔ | ✔ | ✔ |
| `recruitment_pipeline` | Rekrutmen — Pipeline & Lamaran | ✔ | ✔ | ✘ |
| `recruitment_candidates` | Rekrutmen — Kandidat, Wawancara & Scorecard | ✔ | ✔ | ✔ |
| `recruitment_offers` | Rekrutmen — Penawaran Kerja | ✔ | ✔ | ✔ |
| `recruitment_reports` | Rekrutmen — Laporan | ✘ | ✘ | ✘ |
| `recruitment_settings` | Rekrutmen — Pengaturan | ✘ | ✔ | ✘ |

Scope bit: V=1, C=2, U=4, D=8 (`ScopeView|ScopeCreate|ScopeUpdate|ScopeDelete`).

**Seed default role** (di file migrasi & `provision`):

| Role | jobs | pipeline | candidates | offers | reports | settings |
|---|---|---|---|---|---|---|
| `superadmin` | semua (otomatis) | semua | semua | semua | semua | semua |
| `hrmanager` | V C U D | V C U D | V C U D | V C U D | V | V U |
| `hr_ast` | V C U D | V C U D | V C U D | V C U D | V | V |
| `hrbranch` | V C U D | V C U D | V C U D | V C U D | V | V |
| `hrb_ast` | V C U D | V C U D | V C U D | V C U D | V | V |
| `management`, `manajemen` | — | — | — | — | V | — |
| `adm_manager` | — | — | — | — | — | — |

Catatan: penetapan di atas adalah usulan awal agar modul langsung dapat dipakai HR; superadmin dapat
mengubah kapan pun lewat **User Management** (matriks V/C/U/D). Untuk role `management`/`manajemen`, aplikasi
otomatis memaksa view-only. Tidak ada nama role di kode route — hanya scope resource.

Sidebar Admin (`web/src/Layouts/Admin/Sidebar.vue`) menambah grup:

```
Rekrutmen (bx-user-plus)
├─ Lowongan            /admin/recruitment/jobs          resource: recruitment_jobs
├─ Pipeline            /admin/recruitment/pipeline      resource: recruitment_pipeline
├─ Kandidat            /admin/recruitment/candidates    resource: recruitment_candidates
├─ Jadwal Wawancara    /admin/recruitment/interviews    resource: recruitment_candidates
├─ Penawaran           /admin/recruitment/offers        resource: recruitment_offers
├─ Talent Pool         /admin/recruitment/talent-pool   resource: recruitment_candidates
├─ Laporan             /admin/recruitment/reports       resource: recruitment_reports
└─ Pengaturan          /admin/recruitment/settings      resource: recruitment_settings
```

Semua aturan tampilan V/C/U/D di frontend mengikuti `Stores/permission.js`: tombol Create/Update/Delete
dirender `disabled` (bukan hilang) saat V=true tapi aksi false, dan menu/route tidak dirender saat V=false.
Halaman detail (`/admin/recruitment/candidates/:id`, `/admin/recruitment/jobs/:id`) memakai
`meta: { resource: 'recruitment_candidates' | 'recruitment_jobs' }`.

---

## 12. Rancangan UI/UX

Patuh `docs/uistyle.md`: token CSS (`--primary`, `--bg-card`, `--text-main`, `--border-soft`, dll.),
`rounded-md`, kontrol default `h-9` (`--control-h`), target viewport 1366×768 (~688×1146 konten),
komponen `BaseCard`, `BaseButton`, `BaseModal`, `StatusBadge`, `PageTabs`, `SearchableSelect`,
`SearchableMultiSelect`, `Table`, `Stepper`, `Dropdown`, `useNotification`, `useDate`, `useCurrency`.

### 12.1 Halaman Admin

| Route | Halaman | Isi utama |
|---|---|---|
| `/admin/recruitment/jobs` | Daftar Lowongan | Kartu statistik (total/draft/pending/open/closed), filter status/departemen/work base, tabel lowongan (kode, judul, dept, work base, headcount terisi/total, status, closing date, aksi), tombol Tambah; form buat/ubah memakai modal besar atau halaman `jobs/:id` (rekomendasi: halaman/modal lebar dengan section: Informasi, Deskripsi & Persyaratan, Kriteria Wawancara, Publikasi) |
| `/admin/recruitment/jobs/:id` | Detail Lowongan | Ringkasan, status & aksi transisi, kriteria, jumlah pelamar per tahap (tautan ke pipeline), tautan publik `/careers/:slug` + tombol salin |
| `/admin/recruitment/pipeline` | Pipeline (Kanban) | Pilih lowongan (`SearchableSelect`), kolom per tahap (horizontal scroll), kartu kandidat (nama, kode, sumber, umur tahap berwarna), aksi pindah tahap (drag atau menu), tombol jadwalkan/penawaran |
| `/admin/recruitment/candidates` | Kandidat | Statistik ringkas, filter lengkap, tabel kandidat, tombol Tambah kandidat (dengan lookup duplikat), klik ke detail |
| `/admin/recruitment/candidates/:id` | Detail Kandidat & Lamaran | Tab/panel: Profil & CV, Lamaran & Riwayat (pilih lowongan bila >1), Wawancara & Scorecard, Penawaran, Catatan; tombol "Jadikan Karyawan", "Tandai Talent Pool", "Hapus data (anonimisasi)" |
| `/admin/recruitment/interviews` | Jadwal Wawancara | Filter tanggal/status/lowongan/pewawancara; tampilan daftar (default) + toggle kalender sederhana; tombol Tambah (dari lowongan/lamaran) |
| `/admin/recruitment/offers` | Penawaran | Filter status, tabel penawaran, aksi sesuai status, unduh PDF / unggah bertanda tangan |
| `/admin/recruitment/talent-pool` | Talent Pool | Daftar kandidat bertanda talent pool + catatan + retensi + aksi buat lamaran baru |
| `/admin/recruitment/reports` | Laporan | Kartu KPI, tabel funnel, tabel sumber, tabel aging, tombol ekspor Excel, filter rentang tanggal & dimensi |
| `/admin/recruitment/settings` | Pengaturan | Tab/section: Halaman Karier & Privasi, Retensi & SLA, Tahapan Pipeline (urutkan/ubah warna), Sumber Pelamar |

Komponen baru yang diusulkan di `web/src/Pages/Admin/Recruitment/Components/`:
`JobForm`, `JobStatusActions`, `PipelineBoard`, `CandidateFormModal`, `CandidateDetail`, `InterviewFormModal`,
`InterviewFeedbackForm`, `OfferFormModal`, `OfferStatusActions`, `FunnelChart` (bar horizontal CSS/token, bukan
grafik berat), `StageBadge`. Semua mengikuti token & tanpa axios (pakai `useApi`).

### 12.2 Halaman Publik `/careers`

- Layout publik terpisah (`Pages/Careers/Layout.vue`) — header logo+nama perusahaan (`useCompanyStore`),
  footer kebijakan privasi; tidak memuat sidebar/topbar admin; **tanpa login**.
- `/careers` — hero singkat (judul, intro dari pengaturan), daftar kartu lowongan (grid 2 kolom di desktop,
  1 kolom di ponsel), pencarian.
- `/careers/:slug` — detail lowongan + tombol/form lamaran (di halaman yang sama atau `/careers/:slug/apply`).
  Form: field labeled, upload CV (drop/tombol, tampil nama file & ukuran), checkbox consent dengan tautan
  kebijakan privasi, pesan validasi Indonesia; setelah sukses tampilkan layar konfirmasi + kode lamaran.
- `/careers/kebijakan-privasi` — render `privacy_notice` dari pengaturan.
- Jika `career_page_enabled=0` → halaman menampilkan "Halaman karier tidak aktif".
- Router guard: tambah `meta.public: true` (atau pastikan route tanpa `requiresAuth`) dan early-return di
  `router.beforeEach` sebelum cek auth; route publik tidak memakai layout admin.
- Aksesibilitas & mobile: tombol ≥ 44px saat ponsel, kontras token light/dark, label form eksplisit.

### 12.3 Perubahan kecil pada file yang sudah ada

| File | Perubahan |
|---|---|
| `web/src/router/index.js` | Tambah route admin rekrutmen (meta resource) + route publik `/careers*` |
| `web/src/Layouts/Admin/Sidebar.vue` | Tambah grup menu Rekrutmen |
| `web/src/Pages/Admin/Employees/.../Create.vue` (halaman tambah karyawan) | Baca query `from_candidate`/`application`, panggil `employee-prefill`, isi form; setelah store sukses panggil `link-employee` (perubahan minimal, diuji regresi) |
| `internal/router/router.go` | `recruitment.Mount(r, d)` |
| `internal/auth/catalog.go` | 6 resource baru |
| `internal/platform/dbpolicy/policy.go` | `OwnerRecruitment` + 14 tabel |
| `internal/platform/pagesettings/registry.go` | prefix `admin.recruitment` |
| `internal/config/config.go` | `RecruitmentStorageDir` |
| `scripts/` | `2026-12-18-recruitment.sql` |
| `internal/provision/sql/*` | schema + seed |
| `docs/` | PRD ini + catatan rilis/update bila diperlukan |

---

## 13. Rancangan Backend & Integrasi

### 13.1 Struktur paket `internal/modules/recruitment/`

```
recruitment/
├── module.go                 # Mount: route publik + admin + guard scope
├── handlers_settings.go      # settings, stages, sources
├── handlers_jobs.go          # CRUD lowongan, transisi, publish
├── handlers_candidates.go    # kandidat, lookup, CV, talent pool, anonimisasi
├── handlers_pipeline.go      # pipeline, applications, stage move, riwayat, link-employee
├── handlers_interviews.go    # interview, status, feedback, unlock
├── handlers_offers.go        # offer, transisi, PDF, signed
├── handlers_reports.go       # summary, funnel, sources, aging, export
├── handlers_public.go        # /api/careers/* + rate limit + honeypot
├── service_*.go              # logika domain (nyaman diuji tanpa HTTP):
│                             #   slug, transisi status, aturan tahap, retensi/anonimisasi,
│                             #   konflik jadwal, agregasi scorecard, funnel & time-to-hire
├── storage.go                # simpan/hapus berkas privat (CV, offer signed), validasi ekstensi/ukuran
├── notify.go                 # tulis notifications (payload {title,message,url})
├── jobs.go                   # background harian: retensi, auto-close, expire offer, pengingat wawancara
├── pdf.go                    # surat penawaran (fpdf)
├── export.go                 # export Excel (excelize)
├── audit.go                  # writeAudit ke audit_logs (pola commissioning)
├── helpers.go                # paginasi, parsing, validasi lokal (tanpa mengubah paket bersama)
└── *_test.go                 # unit, route/RBAC matrix, integrasi (env-gated), PDF
```

### 13.2 Pola implementasi

- Query memakai GORM `Table(...)`/`Raw` seperti modul lain; gunakan transaksi (`d.DB.Transaction`) untuk
  pindah tahap, pembuatan penawaran, link employee, dan anonimisasi.
- Validasi manual mengembalikan `httpx.Validation(w, map[string][]string{...})` (422) agar konsisten.
- Helper email/telepon dinormalisasi (trim, lowercase email; telepon hanya digit/+ untuk duplikasi).
- Paginasi `httpx.PageParams`; daftar mengembalikan `{data, links, meta}`; opsi `{data:[...]}`.
- Penomoran otomatis (`LOW-000001`, `APP-000123`, `OFF-000001`): insert awal dengan nilai sementara (uuid
  unik), lalu update berdasarkan `id` dalam transaksi yang sama (mis. `fmt.Sprintf("APP-%06d", id)`), atau
  gunakan `uuid` sementara lalu set `code` sesuai id. Untuk lowongan dibuat setelah `id` ada; unik dijamin.
- CV/berkas privat: `RecruitmentStorageDir` (`config.RecruitmentStorageDir`) — subfolder `cv/` dan
  `offers/`; nama file `{uuid}.{ext}`; simpan `cv_original_name`; hapus file saat anonimisasi/ganti CV.
  Endpoint unduh memakai `http.ServeContent` dengan `Content-Disposition: attachment`.
- PDF surat penawaran: fpdf dengan font Unicode? fpdf bawaan tidak mendukung UTF-8 penuh; cek pola
  modul `leave/commissioning` bagaimana PDF Indonesia dibuat (mereka sudah punya `pdf.go`). Ikuti pola yang
  ada; bila perlu gunakan transliterasi/ font TTF yang sudah dipakai modul lain.
- Notifikasi: insert ke `notifications` (`id` deterministik seperti pola `notify.go` leave untuk mencegah
  duplikasi pengingat; atau `uuid` unik). `notifiable_type = auth.UserModelType`.
- Background job: satu goroutine harian 08:00 (timezone config), dimatikan bila
  `HRIS_DISABLE_BACKGROUND_JOBS` diset; idempotent (pengingat unik per wawancara+user+tanggal; expire/close
  berbasis status).

### 13.3 Integrasi dengan modul yang ada

| Modul | Integrasi |
|---|---|
| `org` / konstanta | Baca `work_bases`, `departments`, `positions`, `companies`, konstanta `employment_status`, `contract_type` untuk form & opsi |
| `employees` | Baca `employees` (validasi `referrer_employee_id`, `employee_id`, prefill `employee_code`, cek `nik` dsb. tidak wajib); **tidak menulis** tabel employee dari modul rekrutmen |
| `auth` | Katalog resource, scope middleware, User Management matrix |
| `platform` | `/api/company` publik, `notifications` bell |
| `settings`/`pagesettings` | Registry prefix `admin.recruitment` bila page settings dipakai |
| `updater`/installer | Tidak diubah; rilis normal membawa `hris.exe` + `web/dist` + catatan `.sql` |

---

## 14. Keamanan, Privasi & Kepatuhan

### 14.1 Endpoint publik

- Tanpa token; wajib: `http.MaxBytesReader` pada body, batas ukuran file CV (5 MB), ekstensi whitelist
  `pdf|doc|docx`, nama file UUID (mencegah path traversal), validasi `Content-Type` form multipart.
- Rate limit in-memory per IP (apply 5 / 10 menit; GET 30 / menit) dengan pembersihan entri berkala. Bila
  nanti di belakang proxy/cloudflare, IP dari `auth.ClientIP(r)` (sudah dipakai audit) atau header yang
  ada — konsisten dengan modul lain.
- Honeypot `website`; bila terisi, tolak tanpa menyimpan.
- Lowongan publik hanya menampilkan field yang aman; jangan pernah sertakan `recruiter_user_id`,
  `hiring_manager_user_id`, catatan internal, rentang gaji bila `show_salary=0`.
- Respons error generik; jangan bocorkan apakah email terdaftar (cek duplikat hanya untuk lowongan yang sama
  dengan pesan "Anda sudah melamar lowongan ini" — trade-off kecil yang diterima; alternatif: selalu balas
  sukses tanpa menyimpan duplikat, rekomendasi: balas 422 pesan jelas agar UX wajar).

### 14.2 Penyimpanan berkas

- CV kandidat & salinan penawaran bertanda tangan disimpan di **luar `StorageDir`** (env
  `RECRUITMENT_STORAGE_DIR`, default `./storage/recruitment-private`), tidak dapat diakses lewat `/storage/*`.
  Unduhan hanya lewat endpoint terautentikasi dengan scope.
- Hapus file saat kandidat dianonimisasi atau CV diganti; catat di audit.

### 14.3 Anonimisasi (hapus data pribadi)

Rutin `anonymizeCandidate(tx, candidateID, actor)` dipakai oleh: tombol Hapus (D) dan job retensi harian.
Langkah:
1. Hapus file CV (dan bila ada foto) dari disk; set `cv_path=NULL`, `cv_original_name=NULL`, `cv_size=NULL`.
2. Set `full_name='Kandidat Teranonimisasi'`, `email=NULL`, `phone=NULL`, `nik=NULL`, `birth_date=NULL`,
   `birth_place=NULL`, `gender=NULL`, `address=NULL`, `city=NULL`, `current_company=NULL`,
   `current_position=NULL`, `linkedin_url=NULL`, `expected_salary=NULL`, `available_from=NULL`,
   `notes=NULL`, `talent_pool_note=NULL`, `is_talent_pool=0`, `consent_ip=NULL`, `consent_user_agent=NULL`,
   `anonymized_at=NOW()`, `deleted_at=NOW()`, `updated_by=actor`.
3. Set `cover_letter=NULL`, `notes=NULL` pada semua lamaran kandidat; `rejection_note=NULL`? (catatan HR bisa
   menyebut nama; kosongkan juga).
4. Simpan `recruitment_application_histories.note` yang menyebut nama? Catatan bebas bisa mengandung PII;
   rekomendasi: biarkan riwayat status (untuk statistik) tetapi kosongkan `note` pada riwayat? Trade-off:
   menghapus jejak audit. Rekomendasi: kosongkan `note` riwayat yang terkait kandidat saat anonimisasi
   (audit_logs tetap menunjukkan aksi anonimisasi tanpa PII baru; old_values di audit disimpan tanpa PII
   atau direduksi). Sebutkan sebagai keputusan implementasi ringan: **kosongkan catatan bebas** yang
   dikaitkan ke kandidat.
5. Tulis `audit_logs` action `recruitment.candidate.anonymize`.
- Baris lamaran & riwayat status tetap ada sebagai data statistik agregat (tanpa PII).

### 14.4 Akses & audit

- Semua endpoint admin di balik RBAC V/C/U/D; `management` dipaksa read-only.
- Unduh CV & unduh PDF penawaran dicatat di audit log pengguna.
- Audit log untuk aksi tulis utama (§FR-13).

### 14.5 Consent

- Checkbox wajib di form publik dengan teks dari `recruitment_settings.consent_text` + tautan kebijakan.
- Simpan `consent_at`, `consent_version`, `consent_ip`, `consent_user_agent` pada kandidat (nilai terakhir).
  Bila kandidat internal dibuat HR (tanpa consent publik), field consent NULL dan UI menampilkan
  "Ditambahkan internal HR" (dasar: proses rekrutmen; catat).
- Talent pool: saat HR menandai talent pool, UI menampilkan konfirmasi bahwa consent mencakup penyimpanan
  jangka panjang/perpanjangan retensi; sistem mencatat siapa & kapan.

---

## 15. Kebutuhan Non-Fungsional

| Kategori | Kebutuhan |
|---|---|
| Performa | Daftar berpaginasi (default 15/halaman); pipeline dibatasi per kolom (mis. 100 kartu + total); laporan agregasi via query SQL terindeks; target < 300 ms untuk data wajar (< 10.000 lamaran/tahun pada instance) |
| Keamanan | Lihat §14; tidak ada PII di respons publik; tidak ada data produksi diuji secara destruktif |
| Ketersediaan | Background job tidak boleh membuat server gagal; error dicatat `log.Printf`; job berjalan di goroutine terpisah dengan recover |
| Kompatibilitas | UI light/dark, layar 1366×768; halaman publik responsif ponsel |
| Kemampuan observasi | Log error job/audit; tidak menambah endpoint debug baru |
| Data legacy | Tidak ada; modul baru. Perubahan pada modul lain minimal (prefill route karyawan, router, sidebar, config, catalog) |
| Update/installer | Rilis mengikuti `scripts/build-release.ps1`; catatan rilis menyebut `2026-12-18-recruitment.sql`; installer/provision sudah memuat skema baru |

---

## 16. Rencana Pengujian

### 16.1 Unit test (tanpa DB/HTTP atau in-memory)

- Transisi status lowongan, lamaran, wawancara, penawaran (tabel transisi §8) — termasuk transisi ilegal 422.
- Aturan pindah tahap (terminal, rejection_reason, hire butuh offer accepted/without_offer, reopen).
- Pembuatan slug unik (unicode → ascii, duplikat tambah `-2`), penomoran otomatis.
- Validasi publik: ekstensi/ukuran CV, consent wajib, honeypot, duplicate email+job.
- Perhitungan retensi & kandidat yang memenuhi syarat anonimisasi; anonimisasi menghapus semua field PII.
- Konflik jadwal wawancara; agregasi scorecard (rata-rata per kriteria, distribusi rekomendasi).
- Funnel & time-to-hire dari data riwayat; offer acceptance rate.
- Rate limiter (jendela & pembersihan).

### 16.2 Route & RBAC matrix test (`module_route_test.go`)

- Semua route terdaftar (chi.Walk) — static sebelum `{id}`; tidak ada route mati.
- View-only: GET 200, semua POST/PUT/PATCH/DELETE 403.
- Management: GET sesuai scope, mutasi 403.
- Scope terpisah: user dengan V candidates tetapi tanpa V offers tidak bisa membuka offers.
- Endpoint publik bisa diakses tanpa token; endpoint admin tanpa token 401.
- Pewawancara: PUT feedback milik wawancara yang ditugaskan 200; untuk wawancara orang lain 403 (kecuali punya U).

### 16.3 Integration test (env-gated seperti `HRIS_EMP_IT=1`)

- Alur penuh: buat lowongan draft → ajukan → setujui → publish → GET publik → apply multipart CV → kandidat &
  lamaran & riwayat terbentuk → pindah tahap → jadwalkan wawancara → feedback → buat offer → ajukan →
  setujui → send → accepted → link employee → status hired, `retention_until` NULL, `employee_id` terisi.
- Alur CSV/tidak: publication eligibility, auto-close closing date, expire offer, anonimisasi kandidat
  retensi, anonimisasi tidak menyentuh kandidat dengan lamaran aktif.
- Laporan: funnel, time-to-hire, sources, aging dengan dataset kecil yang dihitung manual.
- PDF: generate surat penawaran → valid PDF (header `%PDF`, non-kosong, halaman >0).
- Excel: ekspor terbaca oleh excelize kembali, kolom benar.
- Provision test: `go test ./internal/provision/` memastikan skema + seed memuat tabel/permission baru.

### 16.4 Frontend & manual

- `go build ./...`, `go test ./internal/auth/ ./internal/platform/dbpolicy/ ./internal/platform/pagesettings/ ./internal/modules/recruitment/ ./internal/provision/`
- `cd web && npm run build`; page sweep halaman admin baru + halaman publik `/careers`; cek light/dark & 1366×768.
- UAT HR: buat lowongan, lamar dari ponsel/publik, pindah tahap, wawancara, offer, jadikan karyawan.

---

## 17. Milestone & Estimasi Pengerjaan (usulan setelah disetujui)

| Tahap | Isi | Keluaran | Perkiraan |
|---|---|---|---|
| **0. Review PRD** | Jawab §20 & setujui ruang lingkup | PRD final | — |
| **1. Fondasi data & RBAC** | `scripts/2026-12-18-recruitment.sql`, `schema.sql`, seed provision, `catalog.go`, `dbpolicy`, `pagesettings`, `RecruitmentStorageDir`, skeleton modul + route/RBAC tests | Backend dapat di-build & teruji route; belum ada UI | ~1–2 hari kerja agent |
| **2. Pengaturan, Lowongan & Halaman Karier** | CRUD settings/stages/sources, jobs + transisi + publish, endpoint publik + form apply + CV privat + rate limit; UI Admin Lowongan & Pengaturan, UI publik `/careers` | Lowongan bisa tayang & menerima lamaran | ~3–4 hari |
| **3. Kandidat, Pipeline, Wawancara & Scorecard** | CRUD kandidat + lookup + CV + talent pool, pipeline kanban, pindah tahap + riwayat, jadwal wawancara + konflik + notifikasi, feedback + agregat; UI terkait | Seleksi berjalan end-to-end | ~4–5 hari |
| **4. Penawaran & Konversi Karyawan** | CRUD offer + transisi + PDF + signed upload, prefill & link employee, perubahan kecil Create.vue | Hiring end-to-end | ~2–3 hari |
| **5. Laporan, Retensi/PDP, Job Harian** | Laporan + Excel, anonimisasi otomatis, auto-close, expire offer, pengingat wawancara, audit log | Modul lengkap v1 | ~2–3 hari |
| **6. Hardening & Rilis** | Uji penuh, uistyle audit, dokumentasi, update `docs/`, catatan rilis, `build-release.ps1 -Version X.Y.Z` | Rilis siap unggah ke update-server | ~1–2 hari |

**Ditunda (P2, di luar v1):** persetujuan lowongan berjenjang, e-signature digital, email/WhatsApp gateway,
integrasi job board API, CV parsing/AI, cek status lamaran publik dengan kode + email, multi-work-base
dalam satu lowongan, laporan biaya rekrutmen, tampilan Supervisor.

---

## 18. Rilis, Update & Migrasi (kepatuhan `CLAUDE.md`)

1. Tidak ada migrasi otomatis: file `scripts/2026-12-18-recruitment.sql` **wajib disebut** di catatan rilis
   update-server agar UI menampilkan peringatan migrasi manual.
2. Sebelum rilis: `internal/provision/sql/schema.sql` + seed diperbarui dan `provision` diuji sehingga
   instalasi baru (`hris.exe provision`/installer) langsung punya tabel & izin rekrutmen.
3. `web/dist` dibangun ulang lewat `npm run build` lalu `scripts/build-release.ps1 -Version X.Y.Z`
   (zip + installer). Tidak ada perubahan pada `internal/updater` atau `installer/hris.iss`.
4. Dokumentasi yang diperbarui: dokumen ini (status), `docs/sistem-update.md` bila menyentuh prosedur rilis
   (tidak wajib bila tidak ada perilaku update baru), catatan singkat modul di `docs/` (mis.
   `docs/rencana-modul-recruitment.md` bila disetujui), dan catatan perubahan.
5. Tidak commit `.env`, `dist/`, `update-staging/`, atau data pelamar uji di storage.

---

## 19. Risiko & Mitigasi

| Risiko | Dampak | Mitigasi |
|---|---|---|
| Spam/bot pada form publik | Data kotor, beban server | Honeypot + rate limit + batas ukuran + validasi ketat |
| CV/PII bocor lewat `/storage/*` | Pelanggaran UU PDP | Direktori privat di luar `StorageDir`, unduh via endpoint berizin, audit akses |
| Consent/retensi tidak sesuai legal | Sanksi administratif | Default konservatif (12 bulan), teks ditinjau HR/legal, anonimisasi otomatis & manual, audit |
| Skema manual terlewat saat update | 500/error fitur | SQL idempotent, provision disinkronkan, catatan rilis menyebut file `.sql`, langkah deploy didokumentasikan |
| Lingkup membengkak (AI, job board, e-sign) | Jadwal molor | Non-goal §3.3 eksplisit; P2 dipisah |
| Perubahan file bersama (router, config, Create.vue) merusak modul lain | Regresi | Perubahan minimal, test regresi modul terkait, review |
| Pewawancara tanpa izin U candidates tidak bisa menilai | Adopsi rendah | Otorisasi baris assigned interviewer di endpoint feedback; seeding role HR |
| Notifikasi/pengingat ganda | Kebisingan | ID deterministik / cek unik per wawancara-user-tanggal |
| Data gaji di offer bersifat sensitif | Kebocoran internal | Akses offers via scope; PDF hanya untuk scope V offers; audit unduh |
| Konflik jadwal wawancara | Double-book | Validasi irisan waktu; 422 dengan detail |
| Slug/penomoran kolisi | Error | Retry/unique index; slug unik dengan suffix |
| Zona waktu | Jam wawancara meleset | Simpan datetime lokal sesuai `APP_TIMEZONE` (Asia/Jakarta) seperti modul lain; tampilan konsisten |

---

## 20. Keputusan Terbuka untuk Review (rekomendasi tersedia)

| # | Pertanyaan | Rekomendasi | Dampak bila berbeda |
|---|---|---|---|
| 1 | Apakah halaman karier publik `/careers` diaktifkan? | **Ya**, default aktif di pengaturan; HR bisa mematikan | Bila tidak: lowongan & lamaran hanya internal (tanpa endpoint publik, tanpa consent publik) |
| 2 | Approval lowongan: satu langkah atau berjenjang (atasan → HR → manajemen)? | **Satu langkah** berbasis izin | Berjenjang menambah tabel approval, role routing, dan UI persetujuan |
| 3 | Retensi default data pelamar | **12 bulan**, dapat diatur 1–60 | Angka lebih pendek/panjang cukup ganti default di seed |
| 4 | Surat penawaran: PDF + unggah salinan bertanda tangan atau e-signature kanvas? | **PDF + unggah salinan** (v1) | E-sign menambah alur tanda tangan kandidat/HP |
| 5 | Role mana yang boleh melihat data kandidat (PII)? | Role HR (`hrmanager`, `hr_ast`, `hrbranch`, `hrb_ast`) + superadmin; `management`/`manajemen` hanya laporan | Bisa diatur superadmin lewat User Management kapan saja; seed menentukan awal |
| 6 | Kandidat boleh melamar ke beberapa lowongan? | **Ya**, satu lamaran per lowongan (duplikat lowongan yang sama ditolak) | Bila satu lamaran saja: ubah aturan & unique key |
| 7 | Sumber `referral`: perlu input kode karyawan di form publik? | **Ya** (opsional, validasi `employee_code`) | Tanpa: HR yang mengisi referrer manual |
| 8 | Notifikasi kandidat (email/WA) | **Tidak** (v1); konfirmasi di layar | Menambah SMTP/WA gateway adalah pekerjaan terpisah |
| 9 | Nama menu & posisi sidebar | **"Rekrutmen"** setelah grup Employee/Leave atau sebelum Laporan | Cukup ubah `Sidebar.vue` |
| 10 | Hak akses ekspor Excel laporan | **Ikut V `recruitment_reports`** (tanpa resource export terpisah) | Bila ingin dipisah: tambah resource `recruitment_export` |
| 11 | Apakah Catatan riwayat lamaran dikosongkan saat anonimisasi? | **Ya** (mengurangi PII bebas) | Bila dipertahankan: risiko PII tersisa di catatan |
| 12 | Apakah lowongan hanya satu work base? | **Ya** (v1) | Multi work base per lowongan menambah pivot `recruitment_job_work_bases` |

---

## 21. Definition of Done (untuk fase implementasi setelah disetujui)

- [ ] Semua FR §7 terimplementasi dengan AC lulus.
- [ ] `go build ./...`, `go vet ./...` lulus; unit + route/RBAC + integration test modul lulus.
- [ ] `go test ./internal/auth/ ./internal/platform/dbpolicy/ ./internal/platform/pagesettings/ ./internal/provision/` lulus (katalog, policy, registry, provision).
- [ ] `scripts/2026-12-18-recruitment.sql` idempotent (dijalankan dua kali aman) dan disebut di catatan rilis.
- [ ] `internal/provision/sql/schema.sql` + seed memuat seluruh tabel, seed stages/sources/settings, scopes role default.
- [ ] Semua resource baru tampil di User Management matrix dan dapat diatur V/C/U/D; view-only & management ditegakkan (backend + UI disabled).
- [ ] `cd web && npm run build` sukses; halaman admin & publik diperiksa di 1366×768, light & dark, tanpa pelanggaran `uistyle.md` (tanpa hardcode warna, tanpa axios).
- [ ] Tidak ada dead route/dead code; route statis sebelum `{id}`; tidak ada perubahan tak perlu pada file bersama.
- [ ] CV & berkas privat tersimpan di luar `StorageDir`; unduhan hanya via endpoint berizin; audit tercatat.
- [ ] Job harian (retensi, auto-close, expire offer, pengingat wawancara) berjalan, idempotent, dapat dimatikan `HRIS_DISABLE_BACKGROUND_JOBS`.
- [ ] Alur "Jadikan Karyawan" teruji end-to-end tanpa mengubah validasi/store modul `employees`.
- [ ] Dokumentasi diperbarui (status PRD, catatan teknis/rilis) dan rilis dibuat lewat `scripts/build-release.ps1` bila sudah diputuskan rilis.

---

## 22. Referensi Riset

- Talenta — *Fitur Modul Recruitment ATS: Screenshot, Pipeline, Assessment, Offer*: https://www.talenta.co/blog/fitur-modul-recruitment-ats/
- LinovHR — *Recruitment Module – Fitur E-Recruitment & ATS*: https://www.linovhr.com/fitur-rekrutmen/
- HashMicro — *HRIS Indonesia: Modul Rekrutmen & ATS*: https://www.hashmicro.com/id/blog/modul-rekrutmen-hris/
- JobStreet — *10 ATS Terbaik di Indonesia 2025*: https://www.jobstreet.com/id/career-advice/ats-terbaik-indonesia-2025/
- Undang-Undang No. 27 Tahun 2022 tentang Pelindungan Data Pribadi (JDIH/BPK): https://peraturan.bpk.go.id/
- SHRM — *Structured Interview* & *Cost-per-Hire / Time-to-Hire* (panduan umum HR): https://www.shrm.org/
- SIOP — panduan wawancara terstruktur & *anchored rating scales*: https://www.siop.org/
- Greenhouse / Lever / Ashby — blog produk & benchmark rekrutmen (fitur ATS, scorecard, analitik): https://www.greenhouse.com/ , https://www.lever.co/ , https://www.ashbyhq.com/

> Beberapa sumber web di atas bersifat ringkasan pencarian/vendor; nomor pasal UU PDP dirujuk dari teks
> resmi UU 27/2022 dan sebaiknya diverifikasi ulang oleh legal sebelum teks kebijakan final dipublikasikan.
