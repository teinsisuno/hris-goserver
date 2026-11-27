# Desain — Deteksi Kehadiran (engine IN/OUT independen)

Tanggal: 2026-11-26
Status: disetujui 2026-11-26

## 1. Maksud dan alasan

Membuat alat bantu **auditor internal** yang menentukan pasangan IN/OUT karyawan
langsung dari scan fingerprint mentah (`att_raw_logs`), tanpa memakai jadwal,
roster, shift, work pattern, atau data kehadiran yang diisi HR (`att_prepares`).

Alasannya: auditor perlu jawaban yang tidak bergantung pada hasil kerja petugas.
Kalau mesin memakai data HR, kesalahan HR ikut terbawa dan tidak bisa dipakai
untuk memeriksa HR itu sendiri. Karena itu mesin hanya boleh melihat:

- timestamp scan mentah,
- identitas karyawan (kode/NIP untuk memetakan siapa yang scan),
- penempatan karyawan pada work base/periode (untuk memilih cakupan audit).

Deteksi dijalankan **sekali di akhir periode**, bukan operasional harian. Sifat
yang paling penting adalah **determinisme**: data mentah dan konfigurasi yang
sama harus selalu menghasilkan hasil yang sama, sehingga audit bisa diulang dan
dipertanggungjawabkan.

## 2. Sasaran

- Mendeteksi sesi kerja normal, lintas tengah malam (overnight), double shift,
  jam tidak teratur, tap tunggal, dan IN/OUT yang hilang.
- Setiap sesi membawa status, tipe, confidence, alasan audit, dan bukti
  (tap mana yang dipakai, skor tiap komponen).
- Hasil disimpan di tabel baru yang bisa dibaca modul lain tanpa menyentuh
  `att_prepares`.
- Halaman baru untuk menjalankan deteksi, melihat matriks hasil, melihat detail
  bukti, dan membandingkan hasil dengan input HR secara terpisah.
- Hasil bisa diuji ulang dan dibandingkan antar-run.

## 3. Bukan sasaran

- Mengisi atau menimpa `att_prepares` / data kehadiran HR.
- Berjalan real-time atau tiap hari.
- Memakai jadwal, roster, shift, atau `hari_kerja` sebagai bukti kehadiran.
  Pola kerja (`sch_work_patterns` → `sch_shifts`) dipakai **hanya** sebagai
  petunjuk arah siang/malam ketika bukti scan seri (dua tap per hari bisa
  dibaca siang atau malam). Petunjuk ini tidak menentukan jam masuk/pulang dan
  tidak menambah/mengurangi bukti, sehingga tetap bukan roster per tanggal.
- Mengklaim akurasi terkalibrasi sebelum diukur terhadap data pembanding.
- Membuat UI pengaturan bobot/konfigurasi (v1 memakai nilai bawaan yang
  tersimpan di snapshot run).

## 4. Anti-sasaran (kegagalan yang tidak boleh terjadi)

- Memaksakan dua tap menjadi pasangan saat bukti tidak cukup.
- Memecah sesi lintas tengah malam menjadi dua hari.
- Memakai data periode yang sedang diaudit untuk membangun profil periode itu
  sendiri.
- Hasil berubah-ubah antar-run tanpa perubahan data/konfigurasi.
- Diam-diam memakai `att_prepares` di dalam engine.

## 5. Batasan

- MySQL yang sama dengan aplikasi; tabel baru berprefix `att_detect_`.
- Go + chi, pola modul yang sudah ada (`internal/modules/<domain>`), GORM/raw SQL.
- Vue 3 + komponen yang sudah ada (`BaseCard`, `PageTabs`, `SelectInput`,
  `Pagination`).
- Identitas karyawan dipetakan dari `employees.employee_code` dan `employees.nip`,
  sama seperti endpoint raw-finger sekarang.
- Cakupan karyawan memakai `scopedEmployeeIDs` (S15): work base → keanggotaan
  periode → filter eksplisit. Untuk data sekarang ini menghasilkan 201 karyawan,
  bukan 222 seperti raw-finger; 21 sisanya tidak punya scan sama sekali.
- Permission yang ada dipakai ulang: lihat = `view attendance logs`,
  jalankan = `edit attendances`; pembanding HR = `view attendances`.
  Permission khusus bisa ditambahkan kemudian tanpa mengubah desain.
- `att_raw_logs.scan_type` (kolom I/O mesin) **diabaikan di v1**: seluruh
  34.254 baris yang ada bernilai NULL karena import format raw tidak dipakai
  sehari-hari. Desain menyisakan tempat untuk memakainya sebagai bukti tipis di
  versi berikutnya, tetapi engine tidak boleh bergantung padanya.

## 6. Pendekatan yang dipertimbangkan

### A. Pipeline penuh 7 tahap (dipilih)

Parser → clustering → profiling → kandidat → DP global → confidence/anomali →
sesi. Sesuai dokumen `deteksi_pintar.md`. Karena dijalankan per periode dan
data sebulan sudah cukup untuk bootstrap profil, kompleksitasnya masih wajar.
Hasilnya bisa dijelaskan per komponen.

### B. Bertahap: geometri + DP dulu, profil menyusul

Sama secara arsitektur, tetapi profil tidak diaktifkan sampai ada cukup sampel.
Ditolak sebagai *pendekatan terpisah* karena kebijakan bobot profil (bagian 8)
sudah menangani cold start tanpa perlu dua jalur kode. Tetap dipakai sebagai
urutan implementasi (bagian 14).

### C. Heuristik per hari (tap pertama IN, terakhir OUT)

Murah, tetapi langsung gagal untuk double shift, shift malam, dan jam tidak
teratur — bertentangan dengan tujuan. Ditolak.

## 7. Arsitektur

Modul baru: `internal/modules/detect`, dipasang di `internal/router/router.go`
setelah modul attendance. Route di bawah `/api/v1/attendance/detect/...`.

```
internal/modules/detect/
  module.go        # Mount + route
  store.go         # DDL tabel + query
  runs.go          # mulai run, status, pemulihan job
  sessions.go      # API baca hasil
  compare.go       # pembanding dengan att_prepares (baca saja)
  engine/
    types.go       # Tap, Cluster, Profile, Session, Evidence
    config.go      # DetectorConfig + DefaultConfig
    parser.go      # normalisasi & dedupe
    cluster.go     # clustering tap
    profile.go     # circular KDE, mode IN/OUT, durasi, prior populasi
    candidate.go   # kandidat pasangan + skor
    dp.go          # minimum-cost path + backtrack
    confidence.go  # confidence + margin
    anomaly.go     # kode anomali
    detector.go    # orkestrasi per karyawan
    *_test.go
```

Engine tidak mengimpor paket attendance dan tidak pernah membaca
`att_prepares` atau roster per tanggal. Satu-satunya masukan dari luar scan
adalah **petunjuk arah** dari pola kerja karyawan: `detect/store.go` membaca
`sch_employee_shift_rosters` untuk menentukan pola dominan, lalu `sch_shifts`
(lewat `work_pattern_id`) untuk daftar shift pola itu. `engine.HintFromShifts`
menyimpulkan `DayOnly`/`NightOnly`, dan `GenerateCandidates` hanya menambah
`MisalignedShiftPenalty` pada pasangan yang arahnya bertentangan. Tanpa pola,
hint kosong dan mesin berperilaku seperti semula.

## 8. Profil perilaku dan kebijakan aktivasinya

### Yang disimpan

Per karyawan:

- Mode jam IN dan OUT terpisah (bukan satu rata-rata), dari circular KDE.
  Karyawan dengan shift pagi dan malam punya dua mode; kandidat dicocokkan ke
  mode terdekat.
- Sebaran durasi sesi (median, simpangan, jumlah sampel).
- Jumlah sampel per mode, reliabilitas, tanggal pembaruan.

### Dari mana sampelnya

Hanya dari sesi `NORMAL_PAIR` yang dihasilkan engine sendiri dan lolos syarat
sampel (lihat cold start di bawah). Tidak ada data HR.

### Sumber sampel dan kapan profil berlaku

- Profil untuk periode **P** dibangun **hanya dari data sebelum P**, langsung
  dari `att_raw_logs` — tidak bergantung pada run yang pernah disimpan.
- Caranya: engine menjalankan **pass bootstrap geometri** (tanpa profil) pada
  jendela `[P.start − HistoryWindowDays, P.start − 1 hari]`, lalu mengambil sesi
  `NORMAL_PAIR` yang lolos syarat sampel sebagai bahan profil. Pass ini
  deterministik dan tidak menyentuh data P.
- Sampel harus **selesai sebelum P**: `out_time < P.start 00:00`. Sesi overnight
  yang OUT-nya jatuh di hari pertama P tidak dipakai, agar tidak ada data
  periode audit yang ikut menilai dirinya sendiri.
- Sampel boleh berasal dari work base mana pun untuk karyawan yang sama; pola
  jam mengikuti orang, bukan lokasi.
- Periode yang **tidak punya histori sama sekali** dalam jendela berjalan
  geometri murni dan ditandai `NO_PROFILE`; hasilnya lebih banyak masuk audit.
  Ini disengaja, bukan bug. Dengan data sekarang, periode seperti itu adalah
  **September 2026**; Oktober sudah punya September sebagai histori.
- Profil yang dipakai suatu run dibekukan dalam snapshot (`att_detect_profiles`
  dengan `run_id`), sehingga mengulang periode yang sama memberi hasil sama.

### Bobot profil

`w = n / (n + 8)`, dibatasi maksimum 0.8, dengan `n` = jumlah sampel pada mode
terdekat dalam jendela histori.

| n | w |
|---|---|
| 0 | 0.00 |
| 5 | 0.38 |
| 10 | 0.56 |
| 20 | 0.71 |
| 40 | 0.83 → dibatasi 0.80 |

Tidak ada saklar on/off. Karyawan dengan sedikit sampel tetap terbantu sedikit,
tanpa mendominasi geometri.

### Skor ketika profil belum ada (cold start dan bootstrap)

- Komponen yang tidak punya masukan (kecocokan IN, kecocokan OUT, konsistensi
  historis) **dihilangkan**, bukan diberi nilai 0 atau 0.5. Bobot komponen yang
  tersisa dinormalisasi ulang ke 1.
- Confidence yang dilaporkan dikoreksi cakupan:
  `confidence = evidence × (0.6 + 0.4 × coverage)`, dengan `coverage` = jumlah
  bobot komponen yang tersedia (0.45 tanpa profil). Karena itu run tanpa profil
  praktis tidak pernah auto-accept; hasilnya dibatasi maksimum 0.84.
- Kelayakan sampel bootstrap **tidak** memakai confidence yang dilaporkan,
  melainkan skor geometri internal:
  - `NORMAL_PAIR`,
  - skor geometri ternormalisasi ≥ `BootstrapMinGeometryScore` (0.85),
  - margin jalur terbaik vs kedua ≥ `BootstrapMinMargin` (0.25),
  - kedua tap lengkap dan durasi dalam batas wajar.
- Dengan aturan ini bootstrap tetap bisa membentuk profil pertama, sementara
  hasil yang dilaporkan ke auditor tetap konservatif.

### Prior populasi

Dipakai hanya sebagai penopang tipis (bobot 0.25) ketika data per karyawan
kosong **dan** ada histori sebelum P. Prior berasal dari sebaran jam seluruh
karyawan di work base yang sama, bukan dari HR. Bila tidak ada histori sama
sekali (Oktober), prior populasi tidak dipakai.

### Peluruhan

Sampel diberi bobot menurun terhadap umur (half-life bawaan 90 hari) supaya
perubahan pola diserap bertahap, bukan dicap anomali selamanya.

## 9. Pipeline engine

### Tahap 1 — Normalisasi (`parser.go`)

- Baca `att_raw_logs` untuk karyawan dalam cakupan dan horizon
  `[periode.start - buffer, periode.end + buffer]` (buffer bawaan 1 hari, agar
  sesi yang melewati batas periode tetap bisa dipasangkan).
- Hanya sesi dengan `work_date` di dalam `[periode.start, periode.end]` yang
  disimpan. Tap di buffer dipakai untuk melengkapi pasangan, tetapi sesi yang
  tanggal kerjanya jatuh di hari buffer dibuang dan dihitung di ringkasan run.
- Urutkan berdasarkan `scan_datetime`, lalu `id` (deterministik).
- Tandai duplikat: tap dengan timestamp sama atau berjarak < `DuplicateWindow`
  (2 menit).
- Simpan timestamp asli; dedupe hanya untuk perhitungan, bukan menghapus bukti.
- Log yang kode-nya tidak cocok ke karyawan dalam cakupan diabaikan dan dihitung
  sebagai `unmapped_taps` di ringkasan run.

### Tahap 2 — Clustering (`cluster.go`)

- Gabungkan tap berurutan yang berjarak < `ClusterWindow` (10 menit) menjadi satu
  aktivitas.
- `TapCluster`: waktu pertama, waktu terakhir, jumlah tap, daftar timestamp.
- Clustering tidak boleh menggabungkan tap yang jelas terpisah hanya karena
  kebetulan berdekatan; parameter disimpan di snapshot untuk dituning.

### Tahap 3 — Profiling (`profile.go`)

- Bangun profil dari sesi tepercaya sebelum periode (bagian 8).
- Hitung mode IN/OUT dengan circular KDE.
- Hitung skor kecocokan kandidat terhadap mode terdekat.

### Tahap 4 — Kandidat (`candidate.go`)

- Kandidat pasangan hanya dari **dua cluster berurutan** (tidak melompati
  cluster, agar bukti tidak hilang).
- Batas durasi `[MinSessionDuration, MaxSessionDuration]` (bawaan 2–18 jam).
- Setiap kandidat diberi komponen skor:
  - kecocokan jam IN dengan profil,
  - kecocokan jam OUT dengan profil,
  - kewajaran durasi,
  - konsistensi perilaku historis,
  - kualitas data (jumlah tap, duplikat, kelengkapan),
  - kesesuaian urutan.
- Simpan **beberapa kandidat per posisi** (`map[int][]PairCandidate`), bukan satu,
  untuk menghitung margin terhadap jalur terbaik kedua.

### Tahap 5 — DP global (`dp.go`)

- Minimum-cost path atas seluruh cluster kronologis per karyawan.
- Transisi:
  - `StepSingle`: satu cluster tak berpasangan, biaya `UnmatchedPenalty + roleCost`.
  - `StepPair`: dua cluster berurutan, biaya `Σ w_i · (1 - skor_i)`.
- `DP[i] = min(DP[i-1] + C_single(i), DP[i-2] + C_pair(i-1, i))`, dengan dukungan
  banyak kandidat pasangan.
- Double shift muncul alami sebagai dua sesi; tidak ada tipe khusus.
- Simpan jalur terbaik dan jalur terbaik kedua untuk margin.

### Tahap 6 — Confidence dan anomali (`confidence.go`, `anomaly.go`)

- Confidence menggabungkan kualitas bukti kandidat terpilih dengan margin antara
  jalur terbaik dan kedua. Dua jalur yang hampir sama menurunkan confidence.
- Ambang operasional:
  - ≥ 0.85 auto-accept,
  - 0.65–0.84 diterima dengan peringatan,
  - < 0.65 wajib audit.
- Kode anomali: `DUPLICATE_TAP`, `UNUSUAL_DURATION`, `UNUSUAL_IN_TIME`,
  `UNUSUAL_OUT_TIME`, `MISSING_IN`, `MISSING_OUT`, `AMBIGUOUS_SEQUENCE`,
  `AMBIGUOUS_ROLE`, `LOW_HISTORY`, `NO_PROFILE`.
- Anomali adalah penanda pemeriksaan, bukan putusan bahwa absensi salah.

### Tahap 7 — Sesi (`detector.go`)

Status: `NORMAL_PAIR`, `SINGLE_IN`, `SINGLE_OUT`, `SINGLE_UNKNOWN`.
Tipe: `MORNING`, `OVERNIGHT`, `IRREGULAR`, `UNKNOWN`.

Work date:

| Kondisi | Work date |
|---|---|
| Pasangan normal/overnight | tanggal IN |
| Single IN | tanggal tap IN |
| Single OUT | tanggal tap OUT |
| Single unknown | tanggal tap |

#### Klasifikasi tap tunggal

- Dengan profil atau prior populasi: hitung jarak melingkar ke mode IN terdekat
  dan mode OUT terdekat.
- Klasifikasikan sebagai IN (atau OUT) bila jarak ke mode itu ≤
  `SingleModeMaxDistance` (90 menit atau 2σ, mana yang lebih besar) **dan**
  selisih jarak ke mode lawan ≥ `SingleAmbiguityGap` (30 menit).
- Di luar itu, atau tap berada di antara dua mode, hasilnya `SINGLE_UNKNOWN`
  dengan alasan `AMBIGUOUS_ROLE`.
- Tanpa profil dan tanpa prior populasi: selalu `SINGLE_UNKNOWN` +
  `LOW_HISTORY`. Tidak pernah dipaksa.

## 10. Model data

Semua tabel dibuat dengan `CREATE TABLE IF NOT EXISTS` saat modul dipasang,
mengikuti pola `attendance_jobs`.

### `att_detect_runs`

| Kolom | Keterangan |
|---|---|
| id, uuid | identitas |
| work_base_id, pay_period_id | cakupan |
| start_date, end_date | rentang audit |
| status | queued/running/done/failed |
| phase, processed, total, message | progres |
| config_snapshot JSON | konfigurasi + versi engine |
| input_watermark | jumlah tap + max(scan_datetime) + max(updated_at) saat run mulai |
| data_warnings JSON | mis. `DATA_INCOMPLETE`, `DATA_CHANGED_SINCE_RUN` |
| summary JSON | jumlah karyawan/sesi/audit, `unmapped_taps`, sesi buffer dibuang |
| created_by, created_at, updated_at, finished_at | jejak |

Indeks: `(work_base_id, pay_period_id, status)`.

### `att_detect_sessions`

| Kolom | Keterangan |
|---|---|
| id, uuid, run_id | identitas |
| employee_id, employee_code | karyawan |
| work_date | tanggal sesi |
| seq | urutan sesi dalam tanggal |
| in_time, out_time, duration_seconds | hasil |
| status, type | klasifikasi |
| confidence, needs_audit | keputusan |
| in_tap_ids, out_tap_ids JSON | bukti tap |
| evidence JSON | skor tiap komponen |
| tap_count | jumlah tap mentah |
| created_at | — |

Unik: `(run_id, employee_id, work_date, seq)`.

### `att_detect_profiles`

Snapshot profil per run: `run_id`, `employee_id`, `computed_before` (tanggal),
`in_modes JSON`, `out_modes JSON`, `duration JSON`, `samples`, `reliability`,
`population_prior JSON`, `created_at`.

### `att_detect_anomalies`

`run_id`, `session_id`, `employee_id`, `work_date`, `code`, `severity`,
`message`, `created_at`. Indeks `(run_id, code)` agar bisa difilter.
`audit_reasons` juga disalin ke sesi untuk tampilan cepat.

### Semantik run ulang

- Hasil run **tidak dihapus**. Run baru menulis baris baru dengan `run_id` baru;
  run lama ditandai `superseded` dalam transaksi yang sama.
- Run aktif untuk suatu scope = run `done` terbaru. API sesi memakai run aktif
  kecuali `run_id` lama diminta eksplisit.
- Semua baris sesi/anomali/profil tetap disimpan, sehingga perbandingan
  antar-run dan penelusuran audit tetap mungkin. Volumenya kecil (ratusan ribu
  baris untuk setahun).
- Satu scope hanya boleh punya satu run aktif; duplikat → 409.

### Data tidak lengkap dan data berubah

- Saat mulai, engine memeriksa cakupan tanggal scan. Bila scan terakhir belum
  mencapai `periode.end`, atau ada celah ≥ 2 hari di dekat akhir periode, run
  tetap dijalankan tetapi menulis peringatan `DATA_INCOMPLETE` yang tampil di
  halaman. Tidak diblokir karena auditor boleh menjalankan di tengah periode.
- Saat run diulang, `input_watermark` dibandingkan. Bila data mentah berubah,
  run lama ditandai `stale` agar hasil lama tidak dikutip sebagai final.

## 11. API

Semua di bawah `/api/v1/attendance/detect`, memakai `RequireAuth` dan permission
seperti bagian 5.

| Method | Path | Fungsi |
|---|---|---|
| GET | `/runs?work_base_id&pay_period_id` | riwayat run |
| POST | `/runs` | mulai run `{work_base_id, pay_period_id}` → `{uuid}` |
| GET | `/runs/{uuid}` | status + ringkasan progres |
| GET | `/sessions?run_id&page&per_page&search&status&needs_audit` | matriks karyawan × tanggal + sesi |
| GET | `/sessions/{id}` | detail bukti satu sesi |
| GET | `/compare?run_id&page&per_page&search` | selisih dengan `att_prepares` (baca saja) |
| GET | `/compare/export` | ekspor selisih (opsional, fase berikut) |

Periode dipakai ulang dari endpoint `attendance/logs/raw-finger/periods`.
Bentuk respons sesi mengikuti pola raw-finger: `dates`, `data` per karyawan,
`meta`, ditambah ringkasan run. Ringkasan run memuat jumlah karyawan, sesi per
status/tipe, jumlah perlu audit, `unmapped_taps`, sesi buffer yang dibuang, dan
`data_warnings`.

### Aturan pembanding HR

- `att_prepares` unik per `(employee_id, date)` dan hanya menyimpan satu pasangan
  `check_in`/`check_out`.
- Untuk tiap tanggal, sesi deteksi dicocokkan ke pasangan HR dengan total selisih
  `|in − check_in| + |out − check_out|` terkecil; bila seri, pakai `seq`
  terkecil.
- `CompareToleranceMinutes` bawaan 5 menit menentukan "cocok" vs "beda jam".
- Sesi deteksi yang tidak terpilih = `EXTRA_SESSION`. Bila HR punya jam tetapi
  tidak ada sesi yang cocok = `MISSING_IN_DETECTION`; sebaliknya =
  `MISSING_IN_HR`.
- Baris HR tanpa jam (cuti/absent) tetap dibandingkan: bila ada scan, ditandai
  `HR_HAS_NO_TIME`.
- Untuk `SINGLE_OUT` yang `work_date`-nya tanggal OUT, pembanding mencari baris
  HR pada tanggal yang sama lalu `D−1`; tanggal yang dipakai dicatat di hasil.
- Perbandingan hanya memakai `check_in`/`check_out`, tidak memakai jadwal.

Pemulihan job: saat modul dipasang, run berstatus queued/running dari proses
sebelumnya ditandai `failed` ("proses terputus"). Run berjalan di goroutine
dengan `recover()`; kegagalan disimpan ke `message`.

## 12. Halaman dan menu

- Menu **Deteksi Kehadiran**, grup **Kehadiran**, setelah Raw Finger,
  ikon `bx bx-scan`, permission `view attendance logs`.
- Route: `/admin/attendance/deteksi`, name `attendance.deteksi`.
- Daftarkan di `Sidebar.vue`, `router/index.js`, `scripts/pages.json`.
- Tata letak:
  - Tab work base (pola `PageTabs`).
  - Pilih periode payroll + tombol **Jalankan Deteksi**.
  - Strip status run (queued/running/progress/selesai dengan ringkasan:
    total karyawan, sesi, perlu audit).
  - Matriks karyawan × tanggal. Sel berisi chip IN/OUT; beberapa sesi pada
    tanggal yang sama ditumpuk. Warna: hijau (confidence tinggi), kuning
    (peringatan), merah (wajib audit).
  - Filter: status, perlu audit, pencarian nama/NIP.
  - Klik sel/sesi → panel detail: tap mentah, komponen skor, alasan audit,
    mode profil yang dipakai.
  - Tab **Selisih dengan HR**: tabel karyawan/tanggal, hasil deteksi vs
    `check_in`/`check_out` HR, jenis selisih (cocok, beda jam, hilang di
    deteksi, hilang di HR, beda sesi). Tab ini hanya tampil bagi pemilik
    `view attendances`; engine tidak membacanya.
  - Riwayat run: waktu, pelaksana, status, jumlah sesi/audit, tautan.

## 13. Konfigurasi awal

Disimpan di `engine/config.go`, disalin ke `config_snapshot` tiap run.

| Parameter | Bawaan |
|---|---|
| DuplicateWindow | 2 menit |
| ClusterWindow | 10 menit |
| MinSessionDuration | 2 jam |
| MaxSessionDuration | 18 jam |
| Buffer hari di ujung periode | 1 hari |
| HistoryWindowDays | 90 hari |
| Peluruhan sampel (half-life) | 90 hari |
| AutoAcceptThreshold | 0.85 |
| AuditThreshold | 0.65 |
| Maximum profile weight | 0.80 |
| Population prior weight | 0.25 |
| Bobot komponen confidence | IN 20%, OUT 20%, durasi 20%, perilaku 15%, urutan 15%, kualitas data 10% |
| UnmatchedPenalty (biaya single) | 1.5 (pasangan 0–1) |
| SingleModeMaxDistance | 90 menit atau 2σ, mana yang lebih besar |
| SingleAmbiguityGap | 30 menit |
| CompareToleranceMinutes | 5 menit |
| BootstrapMinGeometryScore | 0.85 |
| BootstrapMinMargin | 0.25 |
| NoProfileConfidenceCap | 0.84 |

Angka ini titik awal, bukan hasil kalibrasi. Semua perubahan harus tercatat di
snapshot run.

## 14. Urutan implementasi

1. Skema tabel + modul kosong + route + pemulihan job.
2. Parser, dedupe, clustering (+ unit test).
3. Kandidat + skor geometri (+ unit test).
4. DP global + backtrack, termasuk double shift (+ unit test 8 skenario).
5. Confidence + anomali + klasifikasi single dan work date.
6. Profil perilaku: circular KDE, bobot, bootstrap, prior populasi (+ unit test).
7. API run/sessions/detail + halaman matriks dan detail.
8. Tab pembanding HR.
9. Benchmark terhadap Rekap Hadir (pembanding manual, bukan masukan engine).

## 15. Pengujian

Unit test engine minimal mencakup skenario:

| Masukan | Harapan |
|---|---|
| 08:00, 17:00 | 1 sesi normal |
| 22:00, 06:00 (+1) | 1 sesi overnight, work date tanggal IN |
| 07:00, 15:00, 23:00, 07:00 (+1) | 2 sesi |
| 08:00 saja | 1 single, bukan dipaksa |
| 17:00 saja tanpa histori | `SINGLE_UNKNOWN` + audit |
| 06:00, 14:00 | 1 sesi normal |
| 09:00, 18:00 | sesi irregular |
| 23:00, 07:00, 15:00 | overnight + single |

Tambahan:

- determinisme: input sama dijalankan dua kali → hasil identik,
- tap duplikat tidak menggandakan sesi,
- bobot profil benar pada n = 0/5/10/20,
- profil tidak memakai data periode yang sedang diaudit,
- sesi lintas batas periode tetap dipasangkan,
- sesi yang tanggal kerjanya jatuh di hari buffer tidak ikut tersimpan,
- tap tunggal di antara dua mode menghasilkan `SINGLE_UNKNOWN` + `AMBIGUOUS_ROLE`,
- run tanpa profil tidak pernah menghasilkan confidence > 0.84.

Metrik yang diukur terhadap Rekap Hadir (setelah implementasi): pairing
precision/recall, session accuracy, single classification accuracy, false
auto-accept rate, audit rate. Klaim akurasi hanya boleh keluar setelah angka ini
ada.

Catatan bahan uji dari data sekarang:

- Periode yang punya raw log: September, Oktober, November 2026 (November baru
  sampai 16 Nov). Agustus tidak bisa dipakai karena tidak ada raw log periode
  itu.
- Uji cold start: run periode September harus menghasilkan `NO_PROFILE`; run
  periode Oktober harus memakai profil yang dibangun dari September.

## 16. Yang diserahkan ke pembangun

- Nilai bobot dan ambang di atas masih titik awal; tuning berdasarkan data uji.
- Bentuk visual chip/warna dan panel detail mengikuti komponen UI yang ada.
- Ekspor Excel pembanding (fase berikut).
- Penambahan permission khusus bila diperlukan.
- Optimasi kinerja bila jumlah karyawan/tap jauh lebih besar dari perkiraan
  (201 karyawan × ~30 hari; DP per karyawan sangat ringan).

## 17. Keputusan yang diambil sebagai usulan

1. Engine penuh 7 tahap, dengan kebijakan bobot profil yang menangani cold start
   (bukan dua jalur kode terpisah).
2. Halaman deteksi tetap buta terhadap HR; pembanding dibuat sebagai tab
   terpisah yang hanya membaca `att_prepares` setelah deteksi selesai.
3. Prior populasi dipakai tipis untuk cold start, bukan data HR.
4. Nama menu "Deteksi Kehadiran" dan route `/admin/attendance/deteksi`.
5. Permission memakai yang sudah ada.
6. Profil selalu dihitung ulang dari raw log sebelum P; tidak bergantung pada run
   yang pernah disimpan.
7. Hasil run tidak dihapus; run lama ditandai `superseded`, run aktif = `done`
   terbaru.
8. Cakupan karyawan memakai `scopedEmployeeIDs` (201 untuk data sekarang).
9. Periode tanpa profil menurut data sekarang adalah **September 2026**, bukan
   Oktober — Oktober memakai September sebagai histori.
10. `scan_type` diabaikan di v1 karena seluruh barisnya NULL.
11. `input_watermark` + `data_warnings` hanya memberi peringatan data tidak
    lengkap/berubah; run tidak diblokir.
