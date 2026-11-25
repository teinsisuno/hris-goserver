# Desain: Deploy Multi-Instance (Boyolali & Karangjati)

Tanggal: 2026-11-25
Status: disetujui & dieksekusi 2026-11-25

## Tujuan

Menjalankan dua instance HRIS baru — **Boyolali** dan **Karangjati** — dengan cara
yang sama seperti **Majalengka**: satu clone per instance, ditarik dari origin
repo yang sama (`https://github.com/teinsisuno/hris-goserver.git`), dengan
database, port, dan Scheduled Task sendiri. Ketiga instance harus bisa berjalan
bersamaan di satu PC dan di-update lewat `update.bat` masing-masing.

## Keputusan (dari pengguna)

| Hal | Keputusan |
|-----|-----------|
| Port | Boyolali `8091`, Karangjati `8092` (Majalengka tetap `8090`) |
| Akses publik | Lokal/LAN saja. Cloudflare Tunnel tidak diubah/ditambah |
| Script | Ubah script repo agar membaca `APP_PORT` dari `.env`, commit & push ke `origin/master` |
| Isi DB baru | Skema penuh + data dasar auth (login langsung bisa) |

## Pendekatan yang dipertimbangkan

1. **Script repo dibuat env-driven lalu clone per instance (dipilih).** Satu
   sumber kode dan script; `update.bat` tetap bersih; Majalengka tidak berubah
   karena default tetap 8090.
2. **Salinan script lokal per instance (`local/`, di-.gitignore).** Origin tidak
   berubah, tetapi tiap instance punya salinan `start/stop/update` yang harus
   dirawat sendiri — rawan drift saat update.
3. **Branch/varian terpisah per situs.** Ditolak: bertentangan dengan "satu
   sumber pull repo yang sama".

## Desain

### 1. Perubahan repo (di Majalengka, lalu push)

- `start.bat`, `stop.bat`, `update.bat`: baca `APP_PORT` dari `.env`
  (`findstr /b /c:"APP_PORT="`), default `8090` bila tidak ada. Semua literal
  `8090` diganti `%APP_PORT%`.
- Judul jendela server memuat port (`HRIS Go Server 8091`) agar tiga jendela
  mudah dibedakan.
- `scripts/start-boot.bat`: log per instance
  (`%WINDIR%\Temp\hris-boot-<namafolder>.log`) agar log tiga instance tidak
  bercampur.
- Tambah `docs/multi-instance.md` (runbook) dan catatan singkat di `README.md`.

### 2. Instance

| Folder | Port | Database | Scheduled Task |
|--------|------|----------|----------------|
| `D:\aplikasi-hris\hris-majalengka` | 8090 | `hris_go` | `HRIS Go Server` (tidak diubah) |
| `D:\aplikasi-hris\hris-boyolali` | 8091 | `hris-byl` (baru) | `HRIS Go Server (Boyolali)` |
| `D:\aplikasi-hris\hris-karangjati` | 8092 | `hris-krj` (sudah ada, kosong) | `HRIS Go Server (Karangjati)` |

- `git clone <origin>` ke dua folder kosong yang sudah ada.
- `.env` per instance: `APP_PORT` + `DATABASE_DSN` ke DB masing-masing
  (password root MySQL yang sama).
- Build: salin `web/node_modules` dari Majalengka (lockfile identik) lalu
  `npm run build`; `go build -o hris.exe ./cmd/hris`.
- Scheduled Task dibuat dengan mengimpor XML task `HRIS Go Server`, mengganti
  nama dan path. Mempertahankan run-as Administrator + logon S4U yang sudah ada
  (tidak perlu password).

### 3. Database

- `hris-krj` sudah ada (0 tabel); `hris-byl` dibuat baru
  (`utf8mb4` / `utf8mb4_unicode_ci`).
- Skema: `mysqldump --no-data --routines --triggers hris_go` → import ke kedua DB.
- Data dasar auth (dengan data) dari `hris_go`: `users`, `roles`, `permissions`,
  `model_has_roles`, `role_has_permissions`, `model_has_permissions`.
  Login `superadmin@uranop.com` langsung berfungsi.
- **Tidak** disalin: karyawan, absensi, payroll, `companies`, `branches`,
  `work_bases`, periode, dan `personal_access_tokens`.
- Profil perusahaan, cabang, work base, dan karyawan diisi lewat UI oleh
  pengguna tiap situs.

### 4. Verifikasi

- `GET /api/health` di 8090, 8091, 8092 → 200.
- Login superadmin di 8091 dan 8092 → dapat token.
- Ketiga port `LISTENING` bersamaan.
- Server Majalengka di 8090 tetap sehat dan tidak di-restart.

## Non-goals

- Cloudflare Tunnel / domain publik untuk dua instance baru.
- Mengisi master data (perusahaan, cabang, work base, karyawan) tiap situs.
- Mengubah database `hris_go` atau mematikan server Majalengka yang sedang jalan.

## Risiko

- Perubahan script di-push ke `origin/master` (sudah disetujui). Default 8090
  menjaga perilaku Majalengka; tetap diuji setelah perubahan.
- Salin `web/node_modules` mengasumsikan `package-lock.json` identik (berasal
  dari commit yang sama). Bila build gagal, fallback `npm install`.
- Task baru berjalan sebagai Administrator (S4U), sama seperti task Majalengka.
- DB baru sengaja kosong: beberapa layar akan kosong sampai master data diisi.

## Yang diserahkan ke pelaksana

Urutan eksekusi, penanganan error, dan penyesuaian kecil (mis. fallback
`npm install`, pengecekan port sebelum start) diserahkan ke pelaksana.
