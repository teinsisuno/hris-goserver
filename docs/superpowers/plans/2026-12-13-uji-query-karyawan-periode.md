# Uji Query Karyawan Periode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambah halaman read-only "Uji Query Periode" yang membandingkan karyawan aktif menurut `employee_work_histories` dengan isi `employee_period_members` untuk satu work base dan satu periode payroll.

**Architecture:** Formula aktif diletakkan di `internal/domain/period_employees.go` sebagai satu sumber. Dua endpoint baru di modul `employees` menyajikan pilihan dropdown dan hasil kedua tabel. Halaman Vue baru menampilkan dua tabel berdampingan, tanpa menulis data apa pun.

**Tech Stack:** Go 1.x + chi + GORM + MySQL 8, Vue 3 + Vite, komponen UI yang sudah ada (`BaseCard`, `SelectInput`, `DataTable`, `Badge`).

**Spec:** `docs/superpowers/specs/2026-12-13-uji-query-karyawan-periode-design.md`

## Global Constraints

- Halaman dan endpoint **read-only**; jangan menulis ke tabel mana pun.
- Formula aktif **tidak boleh** memakai `employee_work_histories.periode_aktif`.
- Batas akhir riwayat kerja memakai `COALESCE(actual_end, end_date)`; `NULL` berarti masih berjalan.
- `contract_type = 'harian_lepas'` berarti acuan masa kerja kosong, bukan tanggal mulai.
- `work_base_id` dan `pay_period_id` wajib; kirim `422` bila kosong/tidak dikenal.
- Jangan menambah dependency baru.
- Jangan commit atau push kecuali pengguna meminta.
- Integration test Go membutuhkan `HRIS_EMP_IT=1` dan database lokal dari `.env`.

## Review Focus

- Dua baris riwayat kerja yang tumpang tindih di work base yang sama: tabel kiri menampilkan tepat **satu** baris per karyawan, yaitu baris dengan `start_date`/`id` terbaru.
- Karyawan yang pindah work base di tengah periode: muncul di **setiap** work base tempat ia benar-benar punya baris yang beririsan, bukan hanya penempatan terakhir.
- `actual_end` lebih awal dari `end_date`: karyawan tidak lagi muncul pada periode sesudah `actual_end`, walau `end_date` kontraknya masih panjang.
- Baris HL adalah baris terbaru yang beririsan: kolom Acuan Masa Kerja harus kosong, bukan mewarisi `tenure_start_date`.
- Anggota periode dengan `work_base_id = NULL`: tidak ditampilkan pada halaman ber-work-base; perilaku ini dikunci oleh test agar tidak diam-diam berubah.

---

### Task 1: Endpoint pilihan dropdown

**Files:**
- Create: `internal/modules/employees/period_check.go`
- Modify: `internal/modules/employees/module.go`
- Test: `internal/modules/employees/period_check_integration_test.go`

**Interfaces:**
- Produces: `func (h *handler) periodCheckOptions(w http.ResponseWriter, r *http.Request)`
- Produces: `GET /api/v1/employees/period-check/options` → `{"data":{"work_bases":[{"id","code","name"}],"periods":[{"id","name","period_code","start_date","end_date"}]}}`
- `periods` diurutkan `start_date DESC, id DESC`; `work_bases` hanya `is_active = 1` dan `deleted_at IS NULL`, urut `id`.

- [ ] **Step 1: Tulis test yang gagal**

Buat `period_check_integration_test.go` dengan pola `HRIS_EMP_IT` dari `pay_period_active_integration_test.go`. Seed dua work base (satu aktif, satu nonaktif) dan dua periode `2099-01` / `2099-02` dengan `ON DUPLICATE KEY UPDATE` pada `(period_year, period_month)`, lalu daftarkan `t.Cleanup` untuk menghapusnya. Jangan memakai `2099-03`; itu milik `TestPayPeriodActiveList`.

```go
func TestPeriodCheckOptions(t *testing.T) {
    if os.Getenv("HRIS_EMP_IT") != "1" { t.Skip("set HRIS_EMP_IT=1") }
    cfg := config.Load()
    gdb, err := db.Open(cfg.DSN)
    if err != nil { t.Fatalf("db: %v", err) }
    h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

    activeWB, inactiveWB, older, newer := seedPeriodCheckOptions(t, gdb)

    rec := httptest.NewRecorder()
    h.periodCheckOptions(rec, httptest.NewRequest(http.MethodGet, "/api/v1/employees/period-check/options", nil))
    if rec.Code != http.StatusOK {
        t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
    }
    // decode {"data":{"work_bases":[...],"periods":[...]}}
    // - work_bases memuat activeWB, tidak memuat inactiveWB
    // - periods memuat older & newer; elemen pertama = newer
    // - elemen period pertama punya period_code berformat "PAY-2099-XX"
}
```

- [ ] **Step 2: Jalankan test, pastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPeriodCheckOptions -v`
Expected: FAIL — `h.periodCheckOptions` belum ada.

- [ ] **Step 3: Implementasikan handler dan route**

Di `period_check.go`, tulis `periodCheckOptions`:

```go
func (h *handler) periodCheckOptions(w http.ResponseWriter, r *http.Request) {
    // SELECT id, code, name FROM work_bases
    // WHERE deleted_at IS NULL AND is_active = 1 ORDER BY id
    // SELECT id, name, period_year, period_month,
    //   DATE_FORMAT(start_date,'%Y-%m-%d'), DATE_FORMAT(end_date,'%Y-%m-%d')
    // FROM pay_periods WHERE deleted_at IS NULL
    // ORDER BY start_date DESC, id DESC
    // period_code = fmt.Sprintf("PAY-%d-%02d", year, month)
}
```

Daftarkan route di `module.go`, di dalam grup `RequireView("employees")`, **sebelum** `r.Get("/api/v1/employees/{employee}", ...)`:

```go
r.Get("/api/v1/employees/period-check/options", h.periodCheckOptions)
```

- [ ] **Step 4: Jalankan test, pastikan lulus**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPeriodCheckOptions -v`
Expected: PASS.

- [ ] **Step 5: Commit (hanya bila pengguna meminta)**

```bash
git add internal/modules/employees/period_check.go internal/modules/employees/period_check_integration_test.go internal/modules/employees/module.go
git commit -m "feat(employees): tambah opsi uji query karyawan periode"
```

---

### Task 2: Endpoint hasil query + Karyawan Periode

**Files:**
- Create: `internal/domain/period_employees.go`
- Modify: `internal/modules/employees/period_check.go`
- Modify: `internal/modules/employees/module.go`
- Test: `internal/modules/employees/period_check_integration_test.go`

**Interfaces:**
- Consumes: `h.payPeriodRange(id) (start, end string, ok bool)`, `h.exists(table, id)`, `h.deps.DB`, `loadAllKonstanta(db)`, `nullString`, `nullInt`, `fieldErrors`, `respondErrors`, `httpx.JSON`.
- Produces:
  - `type PeriodEmployeeRow struct { EmployeeID int64; EmployeeCode string; NIP sql.NullString; Name string; ContractType sql.NullString; StartDate sql.NullString; EndDate sql.NullString; TenureStartDate sql.NullString; WorkBaseID sql.NullInt64 }` (kolom GORM sesuai `json` di bawah)
  - `type PeriodMemberRow struct { EmployeeID int64; EmployeeCode string; NIP sql.NullString; Name string }`
  - `func ActiveEmployeesInPeriod(db *gorm.DB, start, end string, workBaseID int64) ([]PeriodEmployeeRow, error)`
  - `func PeriodMembersForWorkBase(db *gorm.DB, periodID, workBaseID int64) ([]PeriodMemberRow, error)`
  - `func (h *handler) periodCheck(w http.ResponseWriter, r *http.Request)`
  - `GET /api/v1/employees/period-check?work_base_id=…&pay_period_id=…` → `{"data":{"period":{id,name,period_code,start_date,end_date},"work_base":{id,code,name},"active":[…],"members":[…]}}`
  - `active[]` memuat `employee_id`, `employee_code`, `nip`, `name`, `contract_type`, `contract_type_label`, `start_date`, `end_date`, `tenure_start_date`, `work_base_id`.
  - `members[]` memuat `employee_id`, `employee_code`, `nip`, `name`.

- [ ] **Step 1: Tulis test yang gagal**

Tambahkan `TestPeriodCheckData` di file test yang sama. Seed periode P (2099-05-01..2099-05-31) dan Q (2099-06-01..2099-06-30), work base A dan B, lalu karyawan berikut (semua `deleted_at IS NULL`):

| Fixture | Riwayat kerja | Membership P/A | Harapan |
|---|---|---|---|
| `hl` | A, 2099-05-01..2099-05-31, `harian_lepas`, tenure 2099-05-01 | tidak | aktif, acuan `""` |
| `pkwt` | A, 2099-05-01..2099-05-10 HL; A, 2099-05-11..NULL PKWT, tenure 2099-05-11 | ya | aktif baris PKWT, acuan 2099-05-11 |
| `memberonly` | A, 2099-06-01..NULL PKWT, tenure 2099-06-01 | ya | tidak aktif di P; ada di members |
| `activeonly` | A, 2099-05-05..2099-05-06 PKWT, tenure 2099-05-05 | tidak | aktif; tidak ada di members |
| `overlap` | A, 2099-05-01..2099-05-31; A, 2099-05-15..2099-05-20 (keduanya PKWT) | tidak | satu baris, `start_date` 2099-05-15 |
| `actualend` | A, 2099-05-01..2099-05-31, `actual_end` 2099-05-10 | tidak | aktif di P; **tidak** aktif di Q |
| `otherwb` | B, 2099-05-01..NULL PKWT | tidak | tidak ada di hasil A; ada saat query B |
| `nullmember` | A, 2099-05-01..NULL PKWT | ya, `work_base_id = NULL` | tidak ada di `members` A |

Assertions:

```go
// panggil h.periodCheck dengan work_base_id=A, pay_period_id=P
// activeByID := map[int64]row
// - activeByID[hl] ada, TenureStartDate kosong
// - activeByID[pkwt].StartDate == "2099-05-11", TenureStartDate == "2099-05-11"
// - activeByID[memberonly] tidak ada; activeByID[activeonly] ada
// - activeByID[overlap].StartDate == "2099-05-15"
// - activeByID[otherwb] tidak ada
// - members hanya berisi pkwt dan memberonly (bukan activeonly, bukan nullmember)
// lalu panggil dengan pay_period_id=Q:
// - activeByID[actualend] tidak ada
// - panggil dengan work_base_id=B, pay_period_id=P: activeByID[otherwb] ada
// - work_base_id kosong / pay_period_id kosong / tidak dikenal -> 422
```

- [ ] **Step 2: Jalankan test, pastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPeriodCheckData -v`
Expected: FAIL — `h.periodCheck` dan helper domain belum ada.

- [ ] **Step 3: Implementasikan helper domain**

Di `internal/domain/period_employees.go`, tulis query aktif berikut. Argumen berurutan: `workBaseID, end, start, end, start`.

```sql
SELECT e.id AS employee_id, e.employee_code, e.nip, e.name,
       wh.contract_type,
       DATE_FORMAT(wh.start_date,'%Y-%m-%d') AS start_date,
       DATE_FORMAT(COALESCE(wh.actual_end, wh.end_date),'%Y-%m-%d') AS end_date,
       CASE WHEN wh.contract_type = 'harian_lepas' THEN NULL
            ELSE DATE_FORMAT(COALESCE(wh.tenure_start_date, wh.start_date),'%Y-%m-%d') END
         AS tenure_start_date,
       wh.work_base_id
FROM employees e
JOIN employee_work_histories wh
  ON wh.employee_id = e.id
 AND wh.deleted_at IS NULL
 AND wh.work_base_id = ?
 AND wh.start_date <= ?
 AND (COALESCE(wh.actual_end, wh.end_date) IS NULL
      OR COALESCE(wh.actual_end, wh.end_date) >= ?)
WHERE e.deleted_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM employee_work_histories later
    WHERE later.employee_id = wh.employee_id
      AND later.deleted_at IS NULL
      AND later.work_base_id = wh.work_base_id
      AND later.start_date <= ?
      AND (COALESCE(later.actual_end, later.end_date) IS NULL
           OR COALESCE(later.actual_end, later.end_date) >= ?)
      AND (later.start_date > wh.start_date
           OR (later.start_date = wh.start_date AND later.id > wh.id))
  )
ORDER BY e.no_urut, e.name
```

Query anggota:

```sql
SELECT e.id AS employee_id, e.employee_code, e.nip, e.name
FROM employee_period_members m
JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
WHERE m.pay_period_id = ? AND m.work_base_id = ?
ORDER BY e.no_urut, e.name
```

`m.work_base_id = ?` sengaja exact match; membership dengan `NULL` tidak ikut.

- [ ] **Step 4: Implementasikan handler dan route**

`periodCheck`:

1. Baca `work_base_id` dan `pay_period_id` dengan `parseInt`.
2. Kumpulkan `fieldErrors`: keduanya wajib; work base harus `h.exists("work_bases", id)`; `h.payPeriodRange(id)` harus `ok`. Bila ada error → `respondErrors`.
3. Ambil metadata periode (`id, name, period_year, period_month` + tanggal) dan work base (`id, code, name`).
4. `domain.ActiveEmployeesInPeriod(h.deps.DB, start, end, workBaseID)` dan `domain.PeriodMembersForWorkBase(h.deps.DB, payPeriodID, workBaseID)`.
5. `k := loadAllKonstanta(h.deps.DB)`; label kontrak dari `k.contract.labelFor(row.ContractType.String)`.
6. `httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{...}})`.

Daftarkan route di `module.go` dalam grup `RequireView("employees")`, sebelum `{employee}`:

```go
r.Get("/api/v1/employees/period-check", h.periodCheck)
```

- [ ] **Step 5: Jalankan test, pastikan lulus**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run 'TestPeriodCheck(Options|Data)' -v`
Expected: PASS kedua test.

- [ ] **Step 6: Commit (hanya bila pengguna meminta)**

```bash
git add internal/domain/period_employees.go internal/modules/employees/period_check.go internal/modules/employees/period_check_integration_test.go internal/modules/employees/module.go
git commit -m "feat(employees): endpoint uji query karyawan periode"
```

---

### Task 3: Halaman Vue "Uji Query Periode"

**Files:**
- Create: `web/src/Pages/Admin/Employees/PeriodCheck/Index.vue`
- Modify: `web/src/router/index.js`
- Modify: `web/src/Layouts/Admin/Sidebar.vue`

**Interfaces:**
- Consumes: `GET /api/v1/employees/period-check/options` dan `GET /api/v1/employees/period-check?work_base_id=…&pay_period_id=…` dari Task 1–2.
- Produces: route `/admin/employees/uji-periode`, name `employees.period-check`, `meta: { title: 'Uji Query Periode', resource: 'employees' }`.
- Produces: item sidebar di grup **Data Karyawan**:
  `{ title: 'Uji Query Periode', icon: 'bx bx-test-tube', route: '/admin/employees/uji-periode', permission: 'view employees', resource: 'employees' }`.

- [ ] **Step 1: Buat halaman**

`Index.vue` memakai `useApi().get`, `useNotificationStore`, `BaseCard`, `SelectInput`, `DataTable`, dan `Badge`. Import dari `web/src/Pages/Admin/Employees/PeriodCheck/Index.vue`:

```js
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import BaseCard from '../../../../Components/BaseCard.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import Badge from '../../../../Components/Badge.vue'
```

Perilaku:

- `onMounted`: `get('/api/v1/employees/period-check/options')`.
- Default `workBaseId` = `String(work_bases[0].id)`; default `periodId` = periode yang mencakup hari ini, lalu periode terakhir dengan `start_date <= hari ini`, lalu `periods[0]`. Nilai select disimpan sebagai **string** karena `SelectInput` mengirim string.
- `watch([workBaseId, periodId])` memanggil data endpoint; kosongkan tabel bila salah satu belum dipilih.
- Satu `search` ref; `filteredActive` dan `filteredMembers` menyaring `name`/`nip` di klien.
- `memberIds`/`activeIds` sebagai `Set`; hitung `activeOnly` dan `membersOnly`.
- Sebelum dikirim ke `DataTable`, tambahkan `id: employee_id` pada tiap baris agar key tabel stabil (`DataTable` memakai `item.id`); NIP/nama bisa kosong atau kembar.
- Header: `ui-page-head` + `ui-page-title` "Uji Query Periode" dan `ui-page-sub` yang menyebut halaman ini read-only.
- Baris kontrol: dua `SelectInput` (Work Base, Periode) di dalam `BaseCard`.
- Ringkasan: `X aktif · Y anggota · A hanya di query · B hanya di Karyawan Periode`.
- Kotak pencarian tunggal di atas kedua tabel.
- Grid `grid grid-cols-1 lg:grid-cols-2 gap-4`.
- Tabel kiri: `headers` NIP, Nama, Kontrak, Mulai, Berakhir, Acuan Masa Kerja. Slot `#item.name` menampilkan `Badge` "tanpa anggota" bila `!memberIds.has(item.employee_id)`. Slot tanggal memakai `formatDate` lokal (`toLocaleDateString('id-ID', { day:'numeric', month:'short', year:'numeric' })`) dan `—` untuk null.
- Tabel kanan: `headers` Nama, NIP saja. Slot `#item.name` menampilkan `Badge` "tanpa aktif" bila `!activeIds.has(item.employee_id)`.
- Keduanya `:show-search="false"`, `:loading="loading"`, `empty-text` yang sesuai.
- Tanggal dan label tidak diubah di backend; halaman hanya memformat.

- [ ] **Step 2: Daftarkan route**

Di `web/src/router/index.js`:

```js
const PeriodCheckIndex = () => import('../Pages/Admin/Employees/PeriodCheck/Index.vue')
```

Tambahkan sebelum `employees/:id`:

```js
{ path: 'employees/uji-periode', name: 'employees.period-check', component: PeriodCheckIndex, meta: { title: 'Uji Query Periode', resource: 'employees' } },
```

- [ ] **Step 3: Tambahkan submenu**

Di `web/src/Layouts/Admin/Sidebar.vue`, grup **Data Karyawan**, setelah "Daftar Karyawan":

```js
{ title: 'Uji Query Periode', icon: 'bx bx-test-tube', route: '/admin/employees/uji-periode', permission: 'view employees', resource: 'employees' },
```

- [ ] **Step 4: Build frontend**

Run: `npm --prefix web run build` (dari root repo; jika Vite tidak menemukan konfigurasi, jalankan `cd web && npm run build`)
Expected: build selesai tanpa error.

- [ ] **Step 5: Verifikasi manual dengan data AMALIA**

Jalankan aplikasi lokal, buka **Data Karyawan → Uji Query Periode**, pilih work base tempat AMALIA (id 139) berada dan periode **Juli 2026**:

- Tabel kiri memuat AMALIA ZAKIAH dengan kontrak **PKWT**, Mulai **13 Jul 2026**, Berakhir **13 Sep 2026**, Acuan **13 Jul 2026**.
- Tabel kanan memuat **AMALIA ZAKIAH / 4732** bila ia anggota periode Juli; bila tidak, baris kiri bertanda "tanpa anggota".
- Ganti periode ke **Mei 2026**: AMALIA tetap muncul di kiri (baris HL), Acuan `—`.
- Ganti ke **September 2026**: Acuan `—` (baris HL 14 Sep–4 Okt).
- Ganti ke **Oktober 2026**: Acuan **5 Okt 2026**.

- [ ] **Step 6: Commit (hanya bila pengguna meminta)**

```bash
git add web/src/Pages/Admin/Employees/PeriodCheck/Index.vue web/src/router/index.js web/src/Layouts/Admin/Sidebar.vue
git commit -m "feat(employees): halaman uji query karyawan periode"
```

---

## Self-Review

- **Spec coverage:** formula aktif (Task 2), acuan masa kerja HL (Task 2), dua tabel + kolom kanan Nama/NIP (Task 3), ringkasan selisih (Task 3), opsi dropdown (Task 1), read-only (semua task), permission `view employees` (Task 1–3).
- **Type consistency:** `PeriodEmployeeRow`/`PeriodMemberRow` dipakai oleh handler dan test; nama field JSON sama di test dan halaman. `period_check` memakai `ActiveEmployeesInPeriod` dan `PeriodMembersForWorkBase` persis seperti Interfaces.
- **Review Focus tests:** tumpang tindih (fixture `overlap`), pindah work base (fixture `otherwb`), `actual_end` (fixture `actualend` + periode Q), HL (fixture `hl` dan `pkwt`), membership NULL (fixture `nullmember`).
- **Proportion:** plan hanya menetapkan signature, SQL, fixture, dan assertion; body handler dan halaman ditulis implementer.
