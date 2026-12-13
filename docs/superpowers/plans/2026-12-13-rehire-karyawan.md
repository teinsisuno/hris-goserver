# Rekrut Ulang (Rehire) Karyawan Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Menambah tindakan Rekrut Ulang yang membuat periode kerja dan kontrak baru untuk karyawan nonaktif, lalu mengaktifkannya kembali.

**Architecture:** Satu engine backend `recordRehire` menulis `employee_work_histories` + `employee_contracts` dalam satu transaksi dan menyalakan `employees.is_active`. Satu endpoint `POST /api/v1/employees/{employee}/rehire`. Frontend memakai satu modal `ModalRekrutUlang.vue` dari dua pintu: daftar Pengelolaan Karyawan dan kepala halaman profil. Query terminasi pada daftar dirapikan agar terminasi lama tidak lagi tampil setelah ada periode baru.

**Tech Stack:** Go + chi + gorm/MySQL; Vue 3 + Vite + Tailwind.

**Spec:** `docs/superpowers/specs/2026-12-13-rehire-karyawan-design.md`

## Global Constraints

- Rehire hanya untuk karyawan `is_active = 0`; karyawan aktif ditolak.
- Periode terakhir karyawan harus sudah tertutup (`end_date` tidak NULL).
- `start_date` rehire harus **lebih besar** dari `end_date` periode terakhir.
- `tenure_start_date` = `start_date` rehire (masa kerja dihitung ulang).
- `change_reason` = `rehire`.
- Kontrak baru selalu ditulis: `is_latest = 1`, `status = 'active'`, `version = maks(version)+1`; kontrak lama di-`is_latest = 0`.
- Nomor kontrak otomatis memakai `nextContractNumber` bila kosong; nomor manual harus unik.
- PKWT wajib punya `contract_duration_months > 0`; tanggal berakhir memakai `contractEndDate`.
- Tidak ada perubahan skema database.
- Integration test hanya berjalan dengan `HRIS_EMP_IT=1`; tanpa itu, test harus di-skip.
- Teks UI berbahasa Indonesia.
- **Jangan commit/push kecuali pengguna memintanya.**

## Review Focus

1. Karyawan nonaktif dengan periode terakhir masih terbuka (artefak impor) → harus ditolak, bukan membuat periode baru. Test di Task 1.
2. Tanggal mulai di dalam periode terakhir yang sudah ditutup → harus ditolak sebagai tumpang tindih. Test di Task 1.
3. PKWT tanpa durasi bulan → harus ditolak. Test di Task 1.
4. Kontrak lama masih `is_latest = 1` setelah rehire → tidak boleh; hanya kontrak baru yang latest. Test di Task 1.
5. Terminasi lama masih tampil di daftar setelah rehire → harus hilang dari "Resign Status". Test di Task 2.

---

### Task 1: Engine dan endpoint rehire

**Files:**
- Create: `internal/modules/employees/rehire.go`
- Modify: `internal/modules/employees/module.go`
- Test: `internal/modules/employees/rehire_integration_test.go`

**Interfaces:**
- Consumes: `lockEmployee`, `latestPeriod`, `carriedValues`, `insertWorkHistory`, `syncActivePeriod`, `validDate`, `inList`, `activeEmploymentStatuses`, `nextContractNumber`, `contractEndDate`, `reject`, `readPayload`, `workHistoryData`, `validateWorkFields`, `validateRefIDs`, `respondErrors`, `employeeOr404`, `historyOne`, `loadPeriod`, `respondWorkError`, `userFrom`, `auth.ScopeCreate`.
- Produces: `func (h *handler) recordRehire(employeeID int64, data map[string]any, actor int64) (int64, error)`; `func (h *handler) rehireStore(w http.ResponseWriter, r *http.Request)`; route `POST /api/v1/employees/{employee}/rehire`.

- [ ] **Step 1: Tulis test integrasi yang gagal**

`internal/modules/employees/rehire_integration_test.go` — gate `HRIS_EMP_IT=1`, buka DB seperti `workhistory_historical_integration_test.go`, seed konstanta, lalu buat fixture: satu karyawan nonaktif, satu periode tertutup (`start_date 2025-01-01`, `end_date 2025-12-31`, `employment_status 'resign'`, `contract_type 'pkwt'`), dan satu baris `employee_terminations` yang menunjuk periode itu. Ambil `work_base_id` pertama yang ada; `t.Skip` bila tidak ada.

Test `TestRecordRehire` berisi subtest:

```go
t.Run("rehires inactive employee", func(t *testing.T) {
    id, err := h.recordRehire(fx.employeeID, map[string]any{
        "start_date": "2026-01-01",
        "work_base_id": fx.workBaseID,
        "employment_status": "contract",
        "contract_type": "pkwt",
        "contract_duration_months": 12,
    }, 0)
    // err == nil; id > 0
    // work history: change_reason == "rehire", tenure_start_date == "2026-01-01",
    //   end_date kosong, periode_aktif == 1, work_base_id == fx.workBaseID
    // contract terbaru: contract_type "pkwt", start_date "2026-01-01",
    //   end_date "2027-01-01", duration_months 12, version 1,
    //   is_latest true, status "active", work_history_id == id
    // employees.is_active == 1
})

t.Run("rejects active employee", func(t *testing.T) {
    // fixture aktif; recordRehire harus error
})

t.Run("rejects start inside previous period", func(t *testing.T) {
    // start_date "2025-12-31" (<= end_date terakhir) harus error
})

t.Run("rejects pkwt without duration", func(t *testing.T) {
    // contract_type "pkwt" tanpa contract_duration_months harus error
})

t.Run("rejects open last period", func(t *testing.T) {
    // set end_date periode terakhir NULL; recordRehire harus error
})
```

- [ ] **Step 2: Jalankan test untuk memastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestRecordRehire -v`
Expected: FAIL — `h.recordRehire undefined` / test belum lolos.

- [ ] **Step 3: Implementasikan `recordRehire` di `internal/modules/employees/rehire.go`**

Signature persis:

```go
func (h *handler) recordRehire(employeeID int64, data map[string]any, actor int64) (int64, error)
```

Algoritma dalam satu `h.deps.DB.Transaction`:

1. `lockEmployee(tx, employeeID)`; tolak bila `employee.IsActive` dengan `reject("employee", "Karyawan masih aktif. Rekrut ulang hanya untuk karyawan yang sudah keluar.")`.
2. `latestPeriod(tx, employee.ID)`; tolak bila `ID == 0` atau `latest.EndDate == ""` dengan pesan yang menyebut Pengakhiran Kerja.
3. Baca `start := stringValue(data["start_date"])`; `validDate(start)`; tolak bila `start <= latest.EndDate` dengan pesan `fmt.Sprintf("Tanggal mulai harus setelah periode kerja terakhir berakhir (%s).", humanDate(latest.EndDate))`.
4. Ambil `status := stringValue(data["employment_status"])`; wajib dan harus `inList(status, activeEmploymentStatuses)`.
5. `assertNoOverlap(tx, employee.ID, start, "", 0, "start_date")`.
6. `contractType := stringValue(data["contract_type"])`; wajib. `months := int(intValue(data["contract_duration_months"]))`; bila `contractType == "pkwt" && months <= 0` tolak dengan field `contract_duration_months`.
7. `values := carriedValues(&latest, data)`; lalu set `values["start_date"] = start`, `values["end_date"] = nil`, `values["actual_end"] = nil`, `values["tenure_start_date"] = start`, `values["change_reason"] = "rehire"`, `values["notes"] = nilIfEmpty(stringValue(data["notes"]))`. Tolak bila `values["work_base_id"] == nil`.
8. `insertWorkHistory(tx, employee.ID, values, actor)`; `syncActivePeriod(tx, employee.ID)`; ambil `newID` dengan `SELECT LAST_INSERT_ID()`.
9. Tulis kontrak memakai helper `writeRehireContract` (lihat bawah).
10. `UPDATE employees SET is_active = 1, updated_by = ?, updated_at = NOW() WHERE id = ?`.
11. Kembalikan `newID`.

Helper berikutnya di file yang sama:

```go
func writeRehireContract(tx *gorm.DB, employee *employeeRow, historyID int64, start, contractType string, months int, number, notes string, actor int64) error
```

Algoritma: hitung `endDate`/`duration` dengan `contractEndDate(start, months)` bila `months > 0`; bila `number == ""` pakai `nextContractNumber(tx, employee.EmployeeCode, start)`, selain itu cek duplikat `contract_number` dan tolak dengan field `contract_number`; `UPDATE employee_contracts SET is_latest = 0 WHERE employee_id = ? AND deleted_at IS NULL`; ambil `COALESCE(MAX(version),0)`; `INSERT INTO employee_contracts (uuid, employee_id, work_history_id, contract_number, contract_type, start_date, end_date, duration_months, document_path, notes, version, is_latest, status, created_by, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, 1, 'active', ?, ?, NOW(), NOW())` dengan `version = maxVersion + 1`.

- [ ] **Step 4: Implementasikan handler `rehireStore` di file yang sama**

Signature:

```go
func (h *handler) rehireStore(w http.ResponseWriter, r *http.Request)
```

Algoritma:
1. `employee, ok := h.employeeOr404(w, r)`.
2. Cek izin kontrak: `user := userFrom(r)`; bila `user == nil || !user.CanScope("employee_contracts", auth.ScopeCreate)` balas 403 "Anda tidak memiliki izin membuat kontrak untuk rekrut ulang."
3. `readPayload`; `data := workHistoryData(p)`.
4. Tambahkan `contract_duration_months` dan `contract_number` dari payload (pola `movementStore`).
5. Validasi: `start_date` wajib valid; `employment_status` dan `contract_type` wajib; PKWT wajib durasi; `validateWorkFields(data)`; `validateRefIDs(data)`; kumpulkan ke `fieldErrors` lalu `respondErrors`.
6. `id, err := h.recordRehire(employee.ID, data, h.currentUserID(r))`; error → `h.respondWorkError(w, err)`.
7. Balas `201` dengan `{"data": h.historyOne(h.loadPeriod(id)), "message": "Karyawan berhasil direkrut ulang."}`.

- [ ] **Step 5: Daftarkan route di `internal/modules/employees/module.go`**

Di grup `RequireCreate("employee_movements")`, setelah route movements:

```go
r.With(auth.RequireCreate("employee_movements")).
    Post("/api/v1/employees/{employee}/rehire", h.rehireStore)
```

- [ ] **Step 6: Jalankan test untuk memastikan lolos**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestRecordRehire -v`
Expected: PASS semua subtest.

- [ ] **Step 7: Pastikan seluruh paket tetap build**

Run: `go build ./...`
Expected: tidak ada error.

---

### Task 2: Sembunyikan terminasi lama di daftar Pengelolaan Karyawan

**Files:**
- Modify: `internal/modules/employees/management_ordering.go`
- Test: `internal/modules/employees/rehire_integration_test.go`

**Interfaces:**
- Consumes: `recordRehire` dari Task 1; `latestTerminations(ids []int64) map[int64]httpx.H` (fungsi yang sudah ada).
- Produces: perilaku baru `latestTerminations` — hanya terminasi karyawan yang masih nonaktif (`employees.is_active = 0`) yang dikembalikan.

- [ ] **Step 1: Tulis test yang gagal**

Tambahkan `TestLatestTerminationsHidesReplacedTermination` di file test Task 1:

```go
// sebelum rehire: latestTerminations berisi terminasi fixture
// newID, _ := h.recordRehire(...) dengan data valid
// sesudah rehire: latestTerminations([]int64{fx.employeeID}) tidak punya entry
```

- [ ] **Step 2: Jalankan test untuk memastikan gagal**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestLatestTerminationsHidesReplacedTermination -v`
Expected: FAIL — terminasi lama masih muncul.

- [ ] **Step 3: Ubah query `latestTerminations`**

Batasi ke karyawan yang masih nonaktif:

```sql
FROM employee_terminations t
JOIN employees e ON e.id = t.employee_id AND e.deleted_at IS NULL AND e.is_active = 0
WHERE t.employee_id IN (...)
  AND t.deleted_at IS NULL
```

Perbarui komentar fungsi: yang dikembalikan adalah terminasi yang **masih berlaku** — karyawan nonaktif — bukan sekadar terminasi terakhir. Predikat ini juga menjaga terminasi yang menunjuk periode lama (artefak impor) tetap tampil; tambahkan `TestLatestTerminationsKeepsOlderPeriodTermination` untuk kasus itu.

- [ ] **Step 4: Jalankan test untuk memastikan lolos**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestLatestTerminationsHidesReplacedTermination -v`
Expected: PASS.

- [ ] **Step 5: Jalankan seluruh test paket**

Run: `go test ./internal/modules/employees/...`
Expected: PASS (integration test di-skip tanpa env).

---

### Task 3: Komponen `ModalRekrutUlang.vue`

**Files:**
- Create: `web/src/Pages/Admin/Employees/PengelolaanKaryawan/Components/ModalRekrutUlang.vue`

**Interfaces:**
- Consumes: `POST /api/v1/employees/{employee}/rehire` dari Task 1; `GET /api/v1/employees/{employee}/work-histories`; `GET /api/v1/employees/options`; `GET /api/organization/positions/options`; `GET /api/v1/konstanta/options`; `GET /api/v1/settings/salary-grades` (bila `permission.canView('salary_grades')`).
- Produces: komponen dengan props `{ show: Boolean, employee: Object }` dan emit `close`, `success`. Dipakai Task 4 dan Task 5.

- [ ] **Step 1: Buat komponen dengan kontrak berikut**

- `emptyForm()`: `start_date`, `work_base_id`, `department_id`, `position_id`, `employment_status`, `contract_type`, `contract_duration_months`, `payroll_cycle`, `salary_grade_id`, `contract_number`, `notes` — semua string kosong.
- Saat `show` menjadi true: reset form/errors; muat opsi (`loadOptions`) dan periode terakhir (`loadLatestPeriod`) secara paralel; gunakan penanda `hydrating` agar watch `department_id` tidak memicu pemuatan ulang saat prefill.
- `loadLatestPeriod`: ambil `res.data?.[0]`; isi `work_base_id`, `department_id`, `position_id`, `employment_status`, `contract_type`, `payroll_cycle`, `salary_grade_id`; `start_date` default = `max(hari ini, end_date periode terakhir + 1 hari)`. Setelah opsi aktif dimuat, pertahankan `employment_status` hanya bila nilainya ada di `active_employment_statuses`; bila tidak (pengakhiran menulis status terminal), pakai status aktif dari periode sebelumnya atau kosongkan agar validasi wajib terlihat.
- Watch `department_id`: kosongkan `position_id` lalu `loadPositions()`.
- `needsDuration = computed(() => form.contract_type === 'pkwt')`.
- `submit()`: ubah string kosong menjadi `null`, kirim `POST`; 422 → `errors.value = e.response.data.errors`; selain itu `notification.error`; sukses → `notification.success(res.message)` lalu `emit('success', res.data)`.
- Template: `BaseModal` judul **"Rekrut Ulang Karyawan"**, `size="xl"`; banner berisi nama/kode karyawan dan teks "Masa kerja dihitung ulang dari tanggal mulai kontrak baru. Periode dan pengakhiran lama tetap tersimpan sebagai riwayat."; grid field memakai `SearchableSelect`/`SelectInput`/`TextInput` dengan pola yang sama seperti `ModalPeriodeLampau.vue`; footer `Batal` + **"Simpan Rekrut Ulang"** (`:loading="submitting"`).
- Gate field grade dengan `canSeeGrades`; status memakai `active_employment_statuses`; tipe kontrak memakai `data.contract_type` dari `/api/v1/konstanta/options`.
- Tampilkan `errors.*[0]` di tiap field dan `errors.employee?.[0]` bila server menolak.

- [ ] **Step 2: Verifikasi build frontend**

Run: `cd web && npm run build`
Expected: build sukses tanpa error.

---

### Task 4: Tombol Rekrut Ulang di daftar Pengelolaan Karyawan

**Files:**
- Modify: `web/src/Pages/Admin/Employees/PengelolaanKaryawan/Index.vue`

**Interfaces:**
- Consumes: `ModalRekrutUlang.vue` dari Task 3.
- Produces: aksi baris untuk karyawan nonaktif.

- [ ] **Step 1: Hubungkan komponen dan state**

- Import `ModalRekrutUlang` dari `./Components/ModalRekrutUlang.vue`.
- `const canRehire = computed(() => permission.canView('employees') && permission.canCreate('employee_movements') && permission.canCreate('employee_contracts'))` — modal membaca opsi dan periode terakhir lewat endpoint ber-scope `employees`.
- `const rehire = ref({ show: false, employee: null })`.
- `openRehire(row)` / `closeRehire()` / `onRehireSuccess()`; `onRehireSuccess` menutup modal lalu `await fetchRows(pagination.value?.current_page ?? 1, true)`.

- [ ] **Step 2: Tambahkan tombol di kolom Aksi**

Di dalam `<template #item.actions>`, sebelum tombol panah "Buka profil":

```html
<button
  v-if="canRehire && !item.is_active"
  class="ui-row-action ui-row-action-primary"
  title="Rekrut Ulang"
  @click.stop="openRehire(item)"
>
  <i class="bx bx-user-plus text-lg"></i>
</button>
```

- [ ] **Step 3: Pasang modal di template**

```html
<ModalRekrutUlang
  :show="rehire.show"
  :employee="rehire.employee"
  @close="closeRehire"
  @success="onRehireSuccess"
/>
```

- [ ] **Step 4: Verifikasi build**

Run: `cd web && npm run build`
Expected: build sukses.

---

### Task 5: Tombol Rekrut Ulang di halaman profil `/admin/employees/{id}`

**Files:**
- Modify: `web/src/Pages/Admin/Employees/Karyawan/Show.vue`

**Interfaces:**
- Consumes: `ModalRekrutUlang.vue` dari Task 3; `fetchEmployee` dan `TabRiwayatKerja.refresh()` yang sudah ada.
- Produces: tombol **Rekrut Ulang** di kepala halaman untuk karyawan nonaktif.

- [ ] **Step 1: Hubungkan state dan modal**

- Import `ModalRekrutUlang` dari `../PengelolaanKaryawan/Components/ModalRekrutUlang.vue`.
- `const canRehire = computed(() => !employee.value?.is_active && permission.canCreate('employee_movements') && permission.canCreate('employee_contracts'))`.
- `const rehire = ref(false)`; `const riwayatRef = ref(null)`.
- `async function onRehireSuccess() { rehire.value = false; await fetchEmployee(); riwayatRef.value?.refresh?.() }`.

- [ ] **Step 2: Tambahkan tombol di toolbar header**

Setelah `Dropdown` Pengakhiran, di blok toolbar `v-else`:

```html
<BaseButton v-if="canRehire" variant="primary" @click="rehire = true">
  <template #icon-left><i class="bx bx-user-plus text-base"></i></template>
  Rekrut Ulang
</BaseButton>
```

- [ ] **Step 3: Pasang ref pada tab dan modal**

- `<TabRiwayatKerja ref="riwayatRef" ... />`.
- `<ModalRekrutUlang :show="rehire" :employee="employee" @close="rehire = false" @success="onRehireSuccess" />` di akhir template.

- [ ] **Step 4: Verifikasi build**

Run: `cd web && npm run build`
Expected: build sukses.

---

### Task 6: Verifikasi akhir

- [ ] **Step 1: Build dan test backend**

Run: `go build ./... && go test ./internal/modules/employees/...`
Expected: build sukses; unit test PASS; integration di-skip tanpa `HRIS_EMP_IT=1`.

- [ ] **Step 2: Jalankan integration test rehire**

Run: `HRIS_EMP_IT=1 go test ./internal/modules/employees -run 'TestRecordRehire|TestLatestTerminationsHidesReplacedTermination' -v`
Expected: PASS.

- [ ] **Step 3: Build frontend**

Run: `cd web && npm run build`
Expected: build sukses.

- [ ] **Step 4: Smoke test manual**

Setelah server dijalankan ulang dan aset frontend di-build:

1. Buka `/admin/employees/pengelolaan-karyawan`; pilih work base; baris karyawan nonaktif menampilkan tombol **Rekrut Ulang** di kolom Aksi.
2. Klik tombol; modal terisi dari periode terakhir; simpan → baris berubah aktif, "Resign Status" menjadi "Masih aktif".
3. Buka profil karyawan nonaktif `/admin/employees/{id}`; tombol **Rekrut Ulang** tampil di kepala halaman; simpan → badge "Aktif", data kepegawaian dan tab Riwayat Pekerjaan memuat periode baru.
4. Buka tab Kontrak; kontrak baru tampil sebagai kontrak terbaru (`Berlaku`), kontrak lama tidak lagi bertanda latest.
5. Coba rehire karyawan aktif lewat API → 422; coba tanggal mulai di dalam periode terakhir → 422; coba PKWT tanpa durasi → 422.
