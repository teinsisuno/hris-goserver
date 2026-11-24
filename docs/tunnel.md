# Cloudflare Tunnel untuk HRIS Go (akun B / megakomsel.com)

Dokumen ini mencatat pemasangan connector Cloudflare Tunnel **kedua**, khusus
untuk aplikasi HRIS Go. Tunnel lama untuk `tein.my.id` (akun A) **tidak diubah**.

## Arsitektur

```
tein.my.id                      -> tunnel A (akun A) -> service lokal lama (tidak disentuh)
hrismajalengka.megakomsel.com   -> tunnel B (akun B) -> http://127.0.0.1:8090 (hris.exe)
```

Dua connector boleh berjalan bersamaan karena masing-masing punya tunnel UUID,
token, dan koneksi keluar sendiri. cloudflared tidak membuka port lokal.

## Yang sudah dipasang di PC ini

| Item | Nilai |
|------|-------|
| Tunnel ID (akun B) | `65c528d4-b645-4ebb-9697-a604a66aae6f` |
| Public hostname | `hrismajalengka.megakomsel.com` -> `http://127.0.0.1:8090` |
| Nama tunnel (disarankan) | `hris-megakomsel` |
| Token connector | `C:\ProgramData\cloudflared\megakomsel-token` |
| Scheduled task | `Cloudflared HRIS Go (megakomsel)` (jalan saat user login) |
| Metrics lokal | `http://127.0.0.1:20249/metrics` |
| Service akun A | `Cloudflared` — tetap seperti semula |

Connector dijalankan dengan:

```
"C:\Program Files (x86)\cloudflared\cloudflared.exe" tunnel --no-autoupdate --metrics 127.0.0.1:20249 run --token-file C:\ProgramData\cloudflared\megakomsel-token
```

## Public hostname (sudah dikonfigurasi)

Tunnel B sudah punya public hostname dan sudah diverifikasi end-to-end:

- `hrismajalengka.megakomsel.com` -> `http://127.0.0.1:8090`
- CNAME ke `65c528d4-b645-4ebb-9697-a604a66aae6f.cfargotunnel.com`

Mengubah/menambah hostname: dashboard Cloudflare **akun B** ->
**Zero Trust -> Networks -> Tunnels** -> tunnel
`65c528d4-b645-4ebb-9697-a604a66aae6f` -> tab **Public Hostname**.
Service Type `HTTP`, URL `127.0.0.1:8090`.

> Zone `megakomsel.com` harus ada di akun B. Hostname dari zone akun lain
> tidak bisa ditempel ke tunnel ini.

### Catatan: hostname lain

`hris.megakomsel.com` tidak dipakai untuk aplikasi ini — hostname itu masih
melayani aplikasi Nuxt "Absensi" dari origin lain. Aplikasi lama tersebut
tidak diubah.

## Menjalankan / menghentikan

- `start-tunnel.bat` — menjalankan connector (dan otomatis jalan saat login).
- `stop-tunnel.bat` — menghentikan connector.
- Aplikasi tetap dijalankan dengan `start.bat` (port 8090).

> Connector otomatis jalan saat login, tetapi `hris.exe` belum. Setelah reboot,
> jalankan `start.bat` dulu agar domain tidak membalas `502`.

## Opsional: jadikan Windows service (butuh Administrator)

Task di atas berhenti saat user logout. Agar jalan tanpa login, buat service
kedua dengan nama berbeda (jangan pakai `cloudflared service install` biasa,
karena akan menimpa service `Cloudflared` milik akun A):

```powershell
# Jalankan PowerShell sebagai Administrator
New-Service -Name 'Cloudflared-HRIS' `
  -BinaryPathName '"C:\Program Files (x86)\cloudflared\cloudflared.exe" tunnel --no-autoupdate --metrics 127.0.0.1:20249 run --token-file C:\ProgramData\cloudflared\megakomsel-token' `
  -DisplayName 'Cloudflare Tunnel HRIS (megakomsel.com)' `
  -StartupType Automatic
Start-Service 'Cloudflared-HRIS'
schtasks /change /tn "Cloudflared HRIS Go (megakomsel)" /disable
```

## Keamanan

- HRIS berisi data pribadi. Pertimbangkan **Cloudflare Access** (mis. email OTP)
  pada hostname tersebut di dashboard akun B.
- Aplikasi saat ini listen di `:8090` (semua interface). Connector hanya butuh
  localhost; membatasi ke `127.0.0.1:8090` akan mengurangi permukaan serangan
  (ubah `cmd/hris/main.go`).
- Token connector bersifat rahasia. Jangan commit ke git. Jika pernah dibagikan
  ke tempat publik, rotasi token di dashboard.

## Troubleshooting

| Gejala | Penyebab |
|--------|----------|
| `503` dari Cloudflare | Tunnel tidak punya ingress/public hostname |
| `502 Bad Gateway` | Connector jalan, tapi `hris.exe` tidak jalan di port 8090 |
| `ERR Failed to initialize DNS local resolver ... i/o timeout` | Gangguan DNS sesaat saat startup; biasanya non-fatal (connector tetap terhubung). Jika berulang, tambahkan `--edge-ip-version 4` pada action task atau rapikan DNS IPv6 |
| `1033` / connection error | Connector tidak jalan atau token salah |
| Perubahan tidak terasa | Cek `cloudflared_tunnel_ha_connections` di metrics; restart task |

Cek connector:

```powershell
Get-ScheduledTask -TaskName "Cloudflared HRIS Go (megakomsel)" | Select-Object State
Get-ScheduledTaskInfo -TaskName "Cloudflared HRIS Go (megakomsel)" | Select-Object LastTaskResult
Invoke-WebRequest http://127.0.0.1:20249/metrics -UseBasicParsing | Select-Object -Expand Content
```
