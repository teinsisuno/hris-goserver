# Inventaris Baseline M2 — Org

**Tanggal:** 4 Desember 2026
**Paket kerja:** M2-01 (baseline inventory)
**Status:** baseline M2-01 — kode M2 sudah dieksekusi; lihat `docs/rencana-modul-m2-org.md` §15
**Dasar:** `docs/rencana-modul-m2-org.md`
**Metode:** pembacaan route registrasi Go, handler, pemakaian frontend (`grep`), dan pemakaian tabel. Verifikasi runtime (`cmd/routedump`, log akses) masih diperlukan untuk status final route yang ditandai kandidat.

---

## 1. Ringkasan Angka

| Ukuran | Nilai |
|--------|-------|
| Route backend Org | **23** |
| Route backend admin/role/permission | **15** (14 unik; PATCH duplikat PUT) |
| Total route backend M2 | **38** |
| Kandidat dead/duplikat | **9** (6 route + 3 mutasi permission) |
| Permission string lama yang dipakai | **16** |
| Tabel Org | **6** |
| Tabel admin | **3 inti + 3 pivot** |
| Tabel baru | **1** (`permission_scopes`) |
| Penulis lintas modul ke tabel Org | **2 modul, 3 file** |

---

## 2. Route Backend Org

Sumber: `internal/modules/org/module.go:17-71`.

| # | Method | Path | Permission lama | Handler | Status |
|---|--------|------|-----------------|---------|--------|
| 1 | GET | `/api/organization/work-bases/options` | `view work bases` | `workBasesOptions` | Aktif |
| 2 | GET | `/api/organization/work-bases` | `view work bases` | `workBasesIndex` | Aktif |
| 3 | POST | `/api/organization/work-bases` | `manage work bases` | `workBasesStore` | Aktif |
| 4 | PUT | `/api/organization/work-bases/{id}` | `manage work bases` | `workBasesUpdate` | Aktif |
| 5 | DELETE | `/api/organization/work-bases/{id}` | `manage work bases` | `workBasesDestroy` | Kandidat dead — selalu 422 |
| 6 | GET | `/api/organization/work-bases/{id}/points` | `view work bases` | `workBasePointsIndex` | Kandidat dead — list sudah membawa points |
| 7 | POST | `/api/organization/work-bases/{id}/points` | `manage work bases` | `workBasePointsStore` | Aktif |
| 8 | PUT | `/api/organization/work-bases/{id}/points/{point_id}` | `manage work bases` | `workBasePointsUpdate` | Aktif |
| 9 | DELETE | `/api/organization/work-bases/{id}/points/{point_id}` | `manage work bases` | `workBasePointsDestroy` | Aktif |
| 10 | GET | `/api/organization/departments/options` | `view departments` | `departmentsOptions` | Aktif |
| 11 | GET | `/api/organization/departments` | `view departments` | `departmentsIndex` | Aktif |
| 12 | POST | `/api/organization/departments` | `create departments` | `departmentsStore` | Aktif |
| 13 | GET | `/api/organization/departments/{id}` | `view departments` | `departmentsShow` | Kandidat dead |
| 14 | PUT | `/api/organization/departments/{id}` | `edit departments` | `departmentsUpdate` | Aktif |
| 15 | DELETE | `/api/organization/departments/{id}` | `delete departments` | `departmentsDestroy` | Aktif — belum menjaga anak/usage |
| 16 | GET | `/api/organization/positions/options` | `view positions` | `positionsOptions` | Aktif |
| 17 | GET | `/api/organization/positions` | `view positions` | `positionsIndex` | Aktif |
| 18 | POST | `/api/organization/positions` | `create positions` | `positionsStore` | Aktif |
| 19 | GET | `/api/organization/positions/{id}` | `view positions` | `positionsShow` | Kandidat dead |
| 20 | PUT | `/api/organization/positions/{id}` | `edit positions` | `positionsUpdate` | Aktif |
| 21 | DELETE | `/api/organization/positions/{id}` | `delete positions` | `positionsDestroy` | Aktif — belum menjaga incumbent |
| 22 | GET | `/api/organization/company-profile` | `view companies` | `companyProfileShow` | Aktif — profil tunggal |
| 23 | POST | `/api/organization/company-profile` | `manage company profile` | `companyProfileUpdate` | Aktif |

---

## 3. Route Backend Admin/Role/Permission

Sumber: `internal/modules/misc/module.go:115-135`.

| # | Method | Path | Permission lama | Handler | Status |
|---|--------|------|-----------------|---------|--------|
| 1 | GET | `/api/admins` | `manage admins` | `adminsIndex` | Aktif |
| 2 | POST | `/api/admins` | `manage admins` | `adminsStore` | Aktif |
| 3 | GET | `/api/admins/{id}` | `manage admins` | `adminsShow` | Kandidat dead |
| 4 | PUT | `/api/admins/{id}` | `manage admins` | `adminsUpdate` | Aktif |
| 5 | PATCH | `/api/admins/{id}` | `manage admins` | `adminsUpdate` | Duplikat PUT |
| 6 | DELETE | `/api/admins/{id}` | `manage admins` | `adminsDestroy` | Aktif |
| 7 | POST | `/api/admins/{id}/sync-roles` | `manage admins` | `adminsSyncRoles` | Aktif |
| 8 | GET | `/api/roles` | `manage admins` | `rolesIndex` | Aktif |
| 9 | POST | `/api/roles` | `manage admins` | `rolesStore` | Aktif |
| 10 | PUT | `/api/roles/{id}` | `manage admins` | `rolesUpdate` | Aktif |
| 11 | DELETE | `/api/roles/{id}` | `manage admins` | `rolesDestroy` | Aktif |
| 12 | GET | `/api/permissions` | `manage admins` | `permissionsIndex` | Aktif |
| 13 | POST | `/api/permissions` | `manage admins` | `permissionsStore` | Kandidat dihapus |
| 14 | PUT | `/api/permissions/{id}` | `manage admins` | `permissionsUpdate` | Kandidat dihapus |
| 15 | DELETE | `/api/permissions/{id}` | `manage admins` | `permissionsDestroy` | Kandidat dihapus |

---

## 4. Halaman Frontend

| Halaman | Route | File | API utama | Permission route |
|---------|-------|------|-----------|------------------|
| Profil Perusahaan | `/admin/organization/company-profile` | `Pages/Admin/Company/Profile.vue` | `/api/organization/company-profile` | `manage company profile` |
| Admin | `/admin/organization/admins` | `Pages/Admin/Organization/Admins/Index.vue` | `/api/admins`, `/api/roles`, `/api/permissions` | `manage admins` |
| Departemen | `/admin/organization/departments` | `Pages/Admin/Organization/Departments/Index.vue` | `/api/organization/departments` | `view departments` |
| Jabatan | `/admin/organization/positions` | `Pages/Admin/Organization/Positions/Index.vue` | `/api/organization/positions` | `view positions` |
| Work Base | `/admin/organization/work-bases` | `Pages/Admin/Organization/WorkBases/Index.vue` | `/api/organization/work-bases` | `view work bases` |

---

## 5. Tabel dan Pemilik

| Tabel | Pemilik | Catatan |
|-------|---------|---------|
| `companies` | Org | Profil tunggal |
| `branches` | Org | Profil tunggal |
| `work_bases` | Org | `branch_id` legacy, tidak dipakai |
| `work_base_points` | Org | Titik lokasi |
| `departments` | Org | Hierarki |
| `positions` | Org | Jabatan |
| `users` | Org | User Management |
| `roles` | Org | User Management |
| `permissions` | Org | Katalog read-only |
| `model_has_roles` | Org | Pivot |
| `role_has_permissions` | Org | Legacy |
| `model_has_permissions` | Org | Legacy |
| `permission_scopes` | Org | Baru — V/C/U/D role/user |

---

## 6. Penulis Lintas Modul

| File | Tabel | Tindakan M2 |
|------|-------|-------------|
| `internal/modules/employees/import.go:1037-1120` | `departments`, `positions` | Pindah ke service Org |
| `internal/modules/employees/import_2026.go:207-287` | `departments`, `positions` | Pindah ke service Org |
| `internal/modules/employeedata/workinggroups.go:355-373` | `departments`, `positions` | Pindah ke service Org |

---

## 7. Kandidat Dead/Duplikat

| ID | Temuan | Tindakan |
|----|--------|----------|
| M2-C1 | `DELETE /work-bases/{id}` selalu 422 | Hapus route + handler |
| M2-C2 | `GET /work-bases/{id}/points` tidak dipakai | Hapus route + handler |
| M2-C3 | `GET /departments/{id}` tidak dipakai | Hapus route + handler |
| M2-C4 | `GET /positions/{id}` tidak dipakai | Hapus route + handler |
| M2-C5 | `GET /api/admins/{id}` tidak dipakai | Hapus route + handler |
| M2-C6 | `PATCH /api/admins/{id}` duplikat PUT | Hapus setelah verifikasi |
| M2-C7 | `branches[]` response company profile | Hapus dari response |
| M2-C8 | `branch_id` response work base | Hapus dari response |
| M2-C9 | `POST/PUT/DELETE /api/permissions` | Katalog read-only; hapus route |

---

## 8. Verifikasi yang Harus Dijalankan

```bash
go test ./...
go vet ./...
gofmt -l .
cd web && npm run build
node --test src/utils/permissionScopes.test.js
```

**Log akses** untuk route kandidat harus diperiksa sebelum penghapusan final.

---

**Status:** baseline M2-01. Detail rencana ada di `docs/rencana-modul-m2-org.md`.
