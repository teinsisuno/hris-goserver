# HRIS Go — Rewrite

Backend Go pengganti Laravel untuk HRIS kusmajalengka. Frontend Vue dipertahankan.

## Menjalankan

Cara tercepat di Windows — **klik dua kali**:

- `start.bat` — menyalakan server (build otomatis jika perlu) dan membuka browser.
- `stop.bat` — mematikan server yang berjalan di port 8090.
- `start-tunnel.bat` — menyalakan connector Cloudflare Tunnel untuk `hrismajalengka.megakomsel.com` (lihat `docs/tunnel.md`).
- `stop-tunnel.bat` — menghentikan connector tunnel tersebut.

Atau lewat PowerShell:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\run.ps1
```

Atau manual:

```bash
# 1. database (sekali) — salinan produksi ada di database hris_go
#    reset: bash scripts/reset-db.sh   atau   powershell -File scripts\reset-db.ps1

# 2. build frontend (sekali / setelah ubah web/src)
cd web && npm install && npm run build && cd ..

# 3. build & jalankan server
go build -o hris.exe ./cmd/hris
./hris.exe            # http://127.0.0.1:8090
```

Login: `superadmin@uranop.com` / `PassTersulit2026`.

## Struktur

- `cmd/hris` — entrypoint.
- `internal/auth` — token Sanctum-compatible, password bcrypt, permission spatie.
- `internal/httpx` — helper respons.
- `internal/domain` — periode, Karyawan Periode, penempatan.
- `internal/modules/<domain>` — handler per modul; `Mount(r, deps)` mendaftarkan route.
- `web/` — sumber Vue (salinan dari aplikasi lama) + build Vite.
- `scripts/` — ekstraksi path, sweep kontrak, smoke test.

## Verifikasi

```bash
node scripts/extract-paths.mjs   # 404 path API frontend
node scripts/sweep.mjs           # status semua GET non-Supervisor
node scripts/smoke.mjs           # alur demo
```

## Dokumen

- `docs/superpowers/specs/2026-11-23-hris-go-rewrite-design.md` — desain.
- `docs/superpowers/plans/2026-11-23-core-web-sprint.md` — rencana sprint.
- `docs/agent-brief.md` — aturan kerja agen modul.
- `docs/status-board.md` — status per modul.
