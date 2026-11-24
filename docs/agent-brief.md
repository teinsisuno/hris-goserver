# Agent Brief — Core Web Sprint

Baca dokumen ini sebelum menulis kode. Kamu mengerjakan SATU modul di `D:\hris-goserver`.

## Konteks

Backend Laravel lama ada di `C:\laragon\www\kusmajalengka2.megakomsel.com` (sumber kebenaran perilaku). Frontend Vue di `D:\hris-goserver\web\src` TIDAK diubah. Database `hris_go` adalah salinan data produksi dan sudah berisi data nyata.

## Struktur

- Entry: `cmd/hris/main.go` → `internal/router/router.go` (sudah memanggil `Mount(r, d)` untuk setiap modul).
- Dependensi bersama: `internal/core.Deps{DB *gorm.DB, Cfg config.Config, Auth *auth.Manager}`.
- Helper: `internal/httpx` (`H`, `JSON`, `Data`, `Err`, `Validation`, `OK`, `PageParams`, `QueryInt`, `Query`, `BoolParam`).
- Auth: `d.Auth.RequireAuth` (middleware), `auth.RequirePermission("nama izin")`, `auth.UserFrom(ctx)`.
- Domain bersama: `internal/domain` (periode, anggota periode, penempatan).

## Batas kepemilikan

- HANYA ubah/tambah file di `internal/modules/<modulmu>/`.
- JANGAN ubah file bersama (`router`, `auth`, `httpx`, `core`, `config`, `db`, `main`). Jika butuh helper baru, tulis helper lokal di paketmu.
- JANGAN menjalankan `git`, migrasi, atau menulis ke database `kusmajalengka`. Hanya baca/tulis `hris_go`.
- JANGAN mengubah frontend.

## Aturan respons (wajib)

1. Bentuk persis seperti Laravel. Empat variasi yang harus dipertahankan:
   - `{data:[...], links:{...}, meta:{current_page,last_page,per_page,total}}`
   - `{paginated:{data,current_page,last_page,total,per_page}, stats:{...}}`
   - `{data:[...]}` atau `{data:{...}}`
   - objek telanjang (mis. `{token,user}`, laporan `{sections,totals}`)
2. Key snake_case. ID tetap number. Boolean tetap boolean asli. Array kosong `[]`, bukan `null` (kecuali Laravel mengembalikan null).
3. Error: 422 `{message, errors:{field:[msg]}}`; 403 `{message}`; 401 `{message}`; 404 `{message}`.
4. Tanggal `YYYY-MM-DD`; timestamp RFC3339.
5. Route statis didaftarkan SEBELUM wildcard `{id}`.
6. Jangan menambah CSRF. Hanya Bearer token.
7. Jangan membalas 500 untuk kasus data kosong/tidak ditemukan. Jika fitur belum bisa diimplementasikan, balas 501 `{message:"Belum diimplementasikan"}` dan catat di laporan akhir.

## Cara kerja

1. Baca route Laravel modulmu + controller + resource + halaman Vue yang memakainya (cari path API di `web\src\Pages`).
2. Implementasikan endpoint dengan query langsung ke `d.DB` (GORM `Raw`/`Table`). Gunakan `map[string]any` untuk bentuk dinamis.
3. Terapkan permission dan `work_base_id` yang sama seperti Laravel.
4. Urutkan pekerjaan berdasarkan nilai demo: endpoint GET yang dipakai halaman utama dulu, lalu CRUD, lalu ekspor/impor.
5. Build: `cd /d/hris-goserver && go build ./...` harus lulus setelah setiap tahap.
6. Uji dengan server unik: `APP_PORT=81XX ./hris.exe` (build dulu `go build -o hris.exe ./cmd/hris`). Login:
   `curl -s -X POST localhost:81XX/api/login -H "Content-Type: application/json" -d '{"email":"superadmin@uranop.com","password":"PassTersulit2026"}'`
   lalu panggil endpoint dengan `-H "Authorization: Bearer <token>"`.
7. Bandingkan bentuk respons dengan Laravel bila perlu (jalankan Laravel di port lain, atau baca resource-nya).

## Laporan akhir

Tulis ringkas: endpoint selesai (jumlah + daftar), endpoint 501, bug lama yang sengaja diperbaiki, dan risiko. Jangan menyalin kode ke laporan.
