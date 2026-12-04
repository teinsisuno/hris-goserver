# Konfigurasi Database dari .env — Desain (2026-12-04)

## Tujuan

Membuat database bisa diganti dari `.env` dengan cara yang mudah: host, port, nama
database, user, dan password ditulis sebagai field terpisah (gaya Laravel), bukan satu
DSN panjang.

## Kondisi sekarang

- `internal/config/config.go` membaca `DATABASE_DSN` (default `hris_go` lokal).
- `cmd/hris/main.go` dan semua test integrasi memakai `cfg.DSN` → `db.Open`.

Artinya penggantian database secara teknis sudah mungkin, tetapi harus menyunting
DSN utuh.

## Pendekatan yang dipertimbangkan

1. **Tetap hanya `DATABASE_DSN`** — ditolak: tetap menyulitkan, tidak sesuai permintaan.
2. **Field terpisah `DB_*` (dipilih)** — mudah dibaca, familier dari `.env` Laravel lama,
   dan `DATABASE_DSN` tetap bisa menimpa untuk kasus khusus.
3. **Daftar database bernama + variabel aktif** — ditolak: menambah konsep baru yang
   tidak dibutuhkan.

## Desain

`internal/config/config.go`:

- Tambah `buildDSN()` yang menyusun DSN dari:
  - `DB_HOST` (default `127.0.0.1`)
  - `DB_PORT` (default `3306`)
  - `DB_NAME` (default `hris_go`)
  - `DB_USER` (default `root`)
  - `DB_PASSWORD` (default kosong)
- Penyusunan memakai `mysql.NewConfig()` + `FormatDSN()` dari `github.com/go-sql-driver/mysql`
  agar user/password/nama database dengan karakter khusus tetap aman. Parameter koneksi
  dipertahankan sama seperti sekarang: `charset=utf8mb4`, `parseTime=true`, `loc=Local`.
- `Config.DSN = env("DATABASE_DSN", buildDSN())`:
  - `DATABASE_DSN` diisi → dipakai apa adanya (kompatibel dengan `.env` server yang ada).
  - `DATABASE_DSN` kosong → DSN disusun dari `DB_*`.
- Default `DB_*` menghasilkan DSN yang identik dengan default sekarang, jadi perilaku
  tanpa `.env` tidak berubah.

`.env` di mesin ini (gitignored) diubah ke bentuk field terpisah, dengan baris
`DATABASE_DSN` dikomentari sebagai contoh override.

Dokumentasi: `README.md` dan `docs/multi-instance.md` menyebut kedua bentuk.

## Test

`internal/config/config_test.go` (unit, tanpa DB):

- Default lengkap → `root:@tcp(127.0.0.1:3306)/hris_go?...`.
- `DB_*` diisi → DSN memakai nilai tersebut.
- `DATABASE_DSN` diisi → menimpa `DB_*`.
- Password/nama DB dengan karakter khusus tetap valid.

Semua test mengeset variabel lewat `t.Setenv` agar tidak bergantung environment mesin.

## Non-goals

- Ganti mesin database (PostgreSQL/SQLite) — tetap MySQL.
- Ganti database saat aplikasi berjalan (butuh restart).
- Pilihan database lewat UI.
- Mengubah skrip `reset-db` / `start-boot` yang sudah membaca `.env` sendiri.
