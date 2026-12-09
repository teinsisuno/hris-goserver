# Desain — Deteksi Manual Sync per Pola (registry + helper)

Tanggal: 2026-12-09
Status: menunggu persetujuan

## 1. Maksud dan alasan

Fetch Data Manual Sync mendeteksi IN/OUT dari scan mentah dengan satu algoritma
di `manualsync.go`. Pemilik ingin:

1. proses deteksi dipecah per pola kerja menjadi helper/file sendiri, supaya
   aturan tiap pola mudah diperbaiki atau ditambah;
2. peran IN/OUT ditentukan oleh **range shift** (`check_in_start/end`,
   `check_out_start/end`, `check_out_overnight_start/end`), bukan hanya jarak ke
   jam kerja.

Jendela luar tetap dari **Pengaturan → Deteksi** (`detection_default` /
`detection_windows`): itulah yang menyaring scan menjadi `window_logs`.

## 2. Sasaran

- Registry `patternDetectors`: pola → fungsi detektor.
- Satu file per pola + test; pola baru = tambah file + satu baris registry +
  test.
- Fetch memanggil satu pintu: `detectManual(detectInput)`.
- Penyaringan dua lapis:
  1. `window_logs` = scan di jendela Pengaturan (termasuk dini hari bila jendela
     overnight);
  2. IN/OUT = scan di `window_logs` yang masuk range shift, lalu dipilih yang
     terdekat ke jam kerja.
- `check_in`/`check_out` menyimpan hasil akhir; `time_scan_result` menyimpan
  `raw_logs`, `window_logs`, `auto_detect`, `detection_window`, dan penanda
  manual.

## 3. Bukan sasaran

- Mengubah cara jendela Pengaturan disusun atau UI-nya.
- Menyatukan dengan detektor Sync Kehadiran (`detectForPattern`).
- Menambah aturan khusus per pola (mis. FLEX-SHIFT hari libur) pada perubahan
  ini; file pola hanya disiapkan sebagai titik sambung.
- Migrasi DB atau perubahan API/UI.

## 4. Anti-sasaran

- Fetch harus diubah setiap kali pola baru ditambah.
- Detektor menyentuh DB atau state global.
- Deteksi memakai scan yang berada di luar `window_logs`.

## 5. Batasan

- Paket `internal/modules/attendance`, Go.
- Detektor murni: semua masukan lewat `detectInput`; tidak ada query DB.
- Resolusi jendela (`detectionWindow`: config + `shiftFamily`) tetap di Fetch.
- `raw_logs` = semua scan pada tanggal itu, tanpa filter.
- `window_logs` = subset `raw_logs` yang lolos jendela Pengaturan; bila jendela
  overnight, scan dini hari tanggal +1 ikut serta.

## 6. Pendekatan

| Pendekatan | Alasan |
|---|---|
| **A. Registry + file per pola (dipilih)** | Tiap pola terisolasi, mudah dites dan ditambah; Fetch tidak perlu disentuh lagi. |
| B. Satu helper dengan `switch pattern` | Ringkas, tetapi membengkak dan sulit dites terpisah. |
| C. Subpackage/plugin per pola | Berlebihan untuk fungsi murni; menambah lapisan adaptasi tipe. |

## 7. Desain

### 7.1 Tipe dan registry — `manualsync_detect.go`

```go
type detectInput struct {
    Date       string
    Pattern    string
    RawLogs    []rawLog      // semua scan tanggal itu (bukti/audit)
    WindowLogs []rawLog      // scan di jendela Pengaturan
    Window     detectWindow
    Shift      *rosterRow
    IsHoliday  bool
    IsSunday   bool
}

type detectResult struct {
    In, Out *time.Time
}

type patternDetector func(detectInput) detectResult

var patternDetectors = map[string]patternDetector{
    "FIXED":      detectFixed,
    "SHIFT":      detectShift,
    "LONGSHIFT":  detectShift,
    "FLEX-SHIFT": detectFlexShift,
}

func detectManual(in detectInput) detectResult {
    if fn, ok := patternDetectors[in.Pattern]; ok {
        return fn(in)
    }
    return detectDefault(in)
}
```

### 7.2 Aturan deteksi (dua lapis)

Untuk setiap karyawan+tanggal, dengan `logs = WindowLogs`:

**IN**
1. Ambil scan di `logs` yang berada dalam
   `[shift.check_in_start, shift.check_in_end]`.
2. Pilih yang paling dekat ke `shift.work_hour_start`.
3. Bila range check-in **tidak diisi** → fallback perilaku lama: scan terdekat
   ke `work_hour_start` di seluruh `logs`.
4. Bila range diisi tetapi tidak ada scan di dalamnya → IN kosong.

**OUT**
1. Untuk shift overnight, pakai
   `[shift.check_out_overnight_start, shift.check_out_overnight_end]`; bila
   range overnight kosong, pakai `[shift.check_out_start, shift.check_out_end]`.
2. Untuk shift biasa, pakai `[shift.check_out_start, shift.check_out_end]`.
3. Pilih yang paling dekat ke `shift.work_hour_end`; untuk overnight target
   digeser ke tanggal +1.
4. Bila range yang berlaku **tidak diisi** → fallback perilaku lama: scan
   terdekat ke `work_hour_end` di seluruh `logs`.
5. Bila range diisi tetapi tidak ada scan di dalamnya → OUT kosong.

**Aturan window**
- Range yang melewati tengah malam (`selesai ≤ mulai`) digeser ke tanggal +1.
- Range overnight yang jam mulainya < 12:00 digeser ke tanggal +1.
- IN dan OUT tidak boleh memakai scan yang sama.
- Tanpa shift (`Shift == nil`) → IN/OUT kosong.

Catatan: karena `logs` hanya berisi `window_logs`, scan OUT dini hari hanya bisa
terpilih bila jendela Pengaturan untuk keluarga shift tersebut sudah overnight.
Bila belum, OUT dini hari akan kosong — sesuai keputusan bahwa jendela luar
tetap dari Pengaturan.

### 7.3 File per pola

| File | Isi awal |
|---|---|
| `manualsync_detect_fixed.go` | `detectFixed` → aturan dua lapis |
| `manualsync_detect_shift.go` | `detectShift` → aturan dua lapis |
| `manualsync_detect_flex_shift.go` | `detectFlexShift` → aturan dua lapis (titik sambung aturan libur/Minggu) |
| `manualsync_detect_test.go` | Tabel uji lintas pola |

Helper bersama `nearestInShiftRange` dan `nearestToTarget` ada di
`manualsync_detect.go`. `detectionWindow`, `detectionIsOvernight`,
`detectionRangeForDate`, dan `logsWithinWindow` tetap menjadi primitif Fetch.

### 7.4 Integrasi Fetch — `manualsync.go`

Loop `fetchManualSync` tetap:

1. menghitung `rawLogs` (semua scan tanggal itu),
2. menyusun `windowLogs` dari jendela Pengaturan (termasuk dini hari bila
   overnight),
3. memanggil `detectManual(detectInput{...})`,
4. menyimpan:
   - `att_manual_detect.check_in` / `check_out` = hasil `detectManual`;
   - `time_scan_result.raw_logs` = `rawLogs`;
   - `time_scan_result.window_logs` = `windowLogs`;
   - `time_scan_result.auto_detect` = salinan hasil (log id + jam, `method` =
     pola);
   - `time_scan_result.detection_window` = `{start,end,overnight}`;
   - `manual_in` / `manual_out` = penanda koreksi manual yang dipertahankan.

Aturan simpan/timpa:

- **Tanpa Timpa**: nilai lama yang sudah terisi dipertahankan; hanya sisi yang
  masih kosong diisi hasil deteksi. Baris berstatus `lengkap` tidak lagi
  dilewati; status lama dipertahankan bila tidak ada sisi yang berubah.
- **Dengan Timpa**: `check_in`/`check_out` langsung di-update dengan hasil
  deteksi — termasuk menjadi `NULL` bila deteksi kosong — tanpa langkah
  menghapus data lebih dulu. Penanda `manual_in`/`manual_out` lama tidak
  dipertahankan karena seluruh data diganti. Status dihitung ulang seperti
  baris baru: `draft` bila IN dan OUT ada, `perhatian` bila tidak.

Baris lama tanpa `window_logs` tetap memakai `all_logs` di tampilan.

### 7.5 Tampilan

`GET /manual-sync/data` tidak berubah: radio memakai `window_logs`, detail "Raw
scan (N)" memakai `raw_logs`, dan `check_in_log_id`/`check_out_log_id` dicari
dengan mencocokkan jam hasil deteksi ke `window_logs`. Karena hasil deteksi
selalu berasal dari `window_logs`, pencocokan tetap berhasil.

## 8. Pengujian

- Registry: setiap pola terdaftar memanggil detektornya; pola tak dikenal jatuh
  ke default.
- Shift siang, check-in 06:00–10:00, check-out 16:00–20:00:
  scan 05:10, 07:55, 12:00, 17:10, 23:30 (jendela 05:00–23:00) → IN 07:55,
  OUT 17:10; scan di luar jendela tidak dipakai.
- Scan di dalam jendela tetapi di luar range shift tidak dipakai sebagai IN/OUT.
- Shift malam, check-in 20:00–23:59, checkout overnight 00:00–08:00:
  22:05 & 02:00 (+1) → IN 22:05, OUT 02:00 (+1).
- Range check-in kosong → fallback terdekat di seluruh `window_logs`.
- Range diisi tetapi tanpa scan → sisi kosong.
- Tanpa shift → `nil, nil`.
- IN dan OUT tidak memakai scan yang sama.
- Integration test Fetch yang ada tetap lolos (seed shift sudah mengisi range
  check-in/out).

## 9. Verifikasi

- `go build ./...`
- `go vet ./internal/modules/attendance/`
- `go test ./internal/modules/attendance/ -count=1`
- `HRIS_ATT_IT=1 go test ./internal/modules/attendance -run 'ManualSync' -v`
- Tidak ada perubahan UI, API, atau migrasi DB.

## 10. Yang diserahkan ke pelaksana

- Nama/isi komentar tiap file pola.
- Penataan test tabel agar mudah menambah kasus per pola.
- Penentuan aturan khusus pertama per pola (di luar perubahan ini).
