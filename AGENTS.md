# AGENTS.md

Semua agent yang bekerja di `D:\hris-goserver` wajib membaca dan mematuhi `CLAUDE.md` serta
`docs/sistem-update.md` sebelum melakukan perubahan.

Ringkasan aturan rilis/update:
- Versi build hanya dari `internal/buildinfo` (ldflags via `scripts/build-release.ps1 -Version X.Y.Z`).
- Paket update = zip `hris-windows-X.Y.Z.zip` berisi `hris.exe` + `web/dist/**`; unggah ke
  update-server aplikasi `hris`, platform `windows`.
- Perubahan skema DB: tambah `scripts/*.sql`, perbarui `internal/provision/sql/*`, sebut nama file
  `.sql` di catatan rilis (UI menampilkan peringatan migrasi manual).
- Setelah ubah frontend, jalankan `cd web && npm run build`.
- Update perilaku sistem update/installer → perbarui `docs/sistem-update.md` dan
  `docs/perubahan-sistem-update.md`.
- Jangan commit `.env`, `dist/`, `update-staging/`.
