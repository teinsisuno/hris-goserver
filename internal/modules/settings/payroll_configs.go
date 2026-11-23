package settings

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

var componentTemplates = []string{"nominal", "persentase", "hitungan", "konektor"}
var componentChildren = []string{"tangga_tarif", "tarif_per_jam", "upah_per_jam", "tarif_per_hari", "masa_kerja_bertingkat"}
var konektorSlots = []string{"gaji_pokok", "tunjangan", "tunjangan_masa_kerja", "tunjangan_lain", "premi", "insentif", "extra_1", "extra_2"}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func (h *handler) countRows(query string, args ...any) int64 {
	var n int64
	_ = h.deps.DB.Raw(query, args...).Scan(&n).Error
	return n
}

func (h *handler) loadComponent(id int64) (*salaryComponent, bool) {
	var row salaryComponent
	err := h.deps.DB.Table("salary_components").
		Where("id = ? AND deleted_at IS NULL", id).
		Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) loadComponentByUUID(uuid string) (*salaryComponent, bool) {
	var row salaryComponent
	err := h.deps.DB.Table("salary_components").
		Where("uuid = ?", uuid).
		Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) getComponents(w http.ResponseWriter, _ *http.Request) {
	rows := []salaryComponent{}
	err := h.deps.DB.Table("salary_components").
		Where("deleted_at IS NULL").
		Order("urutan").Order("code").
		Find(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]any, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toMap())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

type componentInput struct {
	Code        string
	Name        string
	Type        string
	Template    string
	Konfigurasi any // map[string]any, []any or nil
	KonfPresent bool
	Urutan      *int64
	IsTaxable   *bool
	IsActive    *bool
	IsDefault   *bool
	Description *string
	DescPresent bool
}

func parseComponentInput(v *verrs, body map[string]any, ignoreID *int64) (*componentInput, bool) {
	in := &componentInput{}

	if s, ok := requiredString(v, body, "code"); ok {
		maxString(v, "code", s, 50)
		in.Code = s
	}
	if s, ok := requiredString(v, body, "name"); ok {
		maxString(v, "name", s, 100)
		in.Name = s
	}
	if s, ok := requiredString(v, body, "type"); ok {
		if !contains([]string{"allowance", "deduction"}, s) {
			v.add("type", "The selected type is invalid.")
		}
		in.Type = s
	}
	if s, ok := requiredString(v, body, "template"); ok {
		if !contains(componentTemplates, s) {
			v.add("template", "The selected template is invalid.")
		}
		in.Template = s
	}

	if raw, exists := body["konfigurasi"]; exists && raw != nil {
		switch raw.(type) {
		case map[string]any, []any:
			in.Konfigurasi = raw
			in.KonfPresent = true
		default:
			v.add("konfigurasi", "The konfigurasi field must be an array.")
		}
	} else if exists {
		in.KonfPresent = true
		in.Konfigurasi = nil
	}

	if u, ok := nullableInt(v, body, "urutan"); ok && u != nil {
		min, max := int64(0), int64(9999)
		checkMinMax(v, "urutan", *u, &min, &max)
		in.Urutan = u
	}
	in.IsTaxable, _ = nullableBool(v, body, "is_taxable")
	in.IsActive, _ = nullableBool(v, body, "is_active")
	in.IsDefault, _ = nullableBool(v, body, "is_default")

	if raw, exists := body["description"]; exists {
		in.DescPresent = true
		if raw != nil {
			s, ok := asString(raw)
			if !ok {
				v.add("description", "The description field must be a string.")
			} else {
				maxString(v, "description", s, 255)
				in.Description = &s
			}
		}
	}

	return in, v.ok()
}

// componentCodeTaken reports whether the code is already used, including
// soft-deleted rows (Laravel's plain `unique` rule does not exclude them).
func (h *handler) componentCodeTaken(code string, ignoreID *int64) bool {
	if ignoreID != nil {
		return h.countRows("SELECT COUNT(*) FROM salary_components WHERE code = ? AND id <> ?", code, *ignoreID) > 0
	}
	return h.countRows("SELECT COUNT(*) FROM salary_components WHERE code = ?", code) > 0
}

func (h *handler) storeComponent(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	in, ok := parseComponentInput(v, body, nil)
	if ok && h.componentCodeTaken(in.Code, nil) {
		v.add("code", "The code has already been taken.")
	}
	if !v.ok() {
		v.send(w)
		return
	}
	if done := h.assertKonfigurasi(w, v, in, nil); done {
		return
	}
	if !v.ok() {
		v.send(w)
		return
	}

	uuid := newUUID()
	now := dbNow()
	var konf any
	if in.Konfigurasi != nil {
		encoded, _ := json.Marshal(in.Konfigurasi)
		konf = string(encoded)
	} else if in.KonfPresent {
		konf = nil
	}
	var desc any
	if in.Description != nil {
		desc = *in.Description
	}
	err = h.deps.DB.Exec(`INSERT INTO salary_components
		(uuid, scope_type, version, code, name, type, is_taxable, is_active, is_default, template, konfigurasi, urutan, description, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid, in.Code, in.Name, in.Type,
		boolOr(in.IsTaxable, true), boolOr(in.IsActive, true), boolOr(in.IsDefault, false),
		in.Template, konf, intOr(in.Urutan, 0), desc, now, now).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	row, _ := h.loadComponentByUUID(uuid)
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Komponen dibuat.", "data": row.toMap()})
}

func (h *handler) updateComponent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	current, found := h.loadComponent(id)
	if !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	in, ok := parseComponentInput(v, body, &id)
	if ok && h.componentCodeTaken(in.Code, &id) {
		v.add("code", "The code has already been taken.")
	}
	if !v.ok() {
		v.send(w)
		return
	}
	if done := h.assertKonfigurasi(w, v, in, &id); done {
		return
	}
	if !v.ok() {
		v.send(w)
		return
	}

	sets := []string{"code = ?", "name = ?", "type = ?", "template = ?"}
	args := []any{in.Code, in.Name, in.Type, in.Template}
	if in.KonfPresent {
		if in.Konfigurasi == nil {
			sets = append(sets, "konfigurasi = NULL")
		} else {
			encoded, _ := json.Marshal(in.Konfigurasi)
			sets = append(sets, "konfigurasi = ?")
			args = append(args, string(encoded))
		}
	}
	if in.Urutan != nil {
		sets = append(sets, "urutan = ?")
		args = append(args, *in.Urutan)
	}
	if in.IsTaxable != nil {
		sets = append(sets, "is_taxable = ?")
		args = append(args, *in.IsTaxable)
	}
	if in.IsActive != nil {
		sets = append(sets, "is_active = ?")
		args = append(args, *in.IsActive)
	}
	if in.IsDefault != nil {
		sets = append(sets, "is_default = ?")
		args = append(args, *in.IsDefault)
	}
	if in.DescPresent {
		if in.Description == nil {
			sets = append(sets, "description = NULL")
		} else {
			sets = append(sets, "description = ?")
			args = append(args, *in.Description)
		}
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, dbNow(), id)

	if err := h.deps.DB.Exec("UPDATE salary_components SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	_ = current
	row, _ := h.loadComponent(id)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Komponen diperbarui.", "data": row.toMap()})
}

func (h *handler) destroyComponent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if _, found := h.loadComponent(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	if h.countRows("SELECT COUNT(*) FROM employee_salary_components WHERE salary_component_id = ?", id) > 0 {
		httpx.JSON(w, http.StatusConflict, httpx.H{"message": "Komponen ini sudah dipakai di data gaji karyawan. " +
			"Tutup saja (nonaktifkan) supaya riwayat periode lama tidak ikut hilang."})
		return
	}

	_ = h.deps.DB.Exec("UPDATE salary_components SET deleted_at = ?, updated_at = ? WHERE id = ?", dbNow(), dbNow(), id).Error
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Komponen dihapus."})
}

// assertKonfigurasi validates the template-specific `konfigurasi` payload.
// It returns true when it has already written an error response.
func (h *handler) assertKonfigurasi(w http.ResponseWriter, v *verrs, in *componentInput, ignoreID *int64) bool {
	template := in.Template
	if template == "" {
		template = "nominal"
	}
	konf, _ := in.Konfigurasi.(map[string]any)

	switch template {
	case "persentase":
		persen, ok := konf["persen"]
		if !ok || persen == nil {
			v.add("konfigurasi.persen", "The konfigurasi.persen field is required.")
		} else if f, okNum := asFloat(persen); !okNum {
			v.add("konfigurasi.persen", "The konfigurasi.persen field must be a number.")
		} else {
			if f < 0 {
				v.add("konfigurasi.persen", "The konfigurasi.persen field must be at least 0.")
			}
			if f > 100 {
				v.add("konfigurasi.persen", "The konfigurasi.persen field must not be greater than 100.")
			}
		}

		dasarRaw, exists := konf["dasar"]
		dasar, isArr := dasarRaw.([]any)
		if !exists || dasarRaw == nil {
			v.add("konfigurasi.dasar", "The konfigurasi.dasar field is required.")
		} else if !isArr {
			v.add("konfigurasi.dasar", "The konfigurasi.dasar field must be an array.")
		} else if len(dasar) == 0 {
			v.add("konfigurasi.dasar", "The konfigurasi.dasar field must have at least 1 items.")
		} else {
			ids := make([]int64, 0, len(dasar))
			for i, el := range dasar {
				field := fmt.Sprintf("konfigurasi.dasar.%d", i)
				id, okInt := asInt(el)
				if !okInt {
					v.add(field, fmt.Sprintf("The %s field must be an integer.", field))
					continue
				}
				if h.countRows("SELECT COUNT(*) FROM salary_components WHERE id = ?", id) == 0 {
					v.add(field, fmt.Sprintf("The selected %s is invalid.", field))
					continue
				}
				ids = append(ids, id)
			}
			if len(ids) > 0 {
				var invalidCodes []string
				type ref struct {
					ID       int64  `gorm:"column:id"`
					Code     string `gorm:"column:code"`
					Template string `gorm:"column:template"`
				}
				var rows []ref
				_ = h.deps.DB.Raw("SELECT id, code, template FROM salary_components WHERE id IN ? AND template <> 'nominal' AND deleted_at IS NULL", ids).Scan(&rows).Error
				for _, row := range rows {
					invalidCodes = append(invalidCodes, row.Code)
				}
				if len(invalidCodes) > 0 {
					v.add("konfigurasi.dasar", "Dasar hanya boleh komponen bertemplate nominal. Bermasalah: "+strings.Join(invalidCodes, ", "))
				}
				if ignoreID != nil {
					for _, id := range ids {
						if id == *ignoreID {
							v.add("konfigurasi.dasar", "Sebuah komponen tidak boleh memakai dirinya sendiri sebagai dasar.")
							break
						}
					}
				}
			}
		}

	case "hitungan":
		child, ok := konf["child"]
		if !ok || child == nil {
			v.add("konfigurasi.child", "The konfigurasi.child field is required.")
		} else if s, okStr := asString(child); !okStr || !contains(componentChildren, s) {
			v.add("konfigurasi.child", "The selected konfigurasi.child is invalid.")
		}

	case "konektor":
		kolomRaw, exists := konf["kolom"]
		var kolom string
		switch {
		case !exists || kolomRaw == nil:
			v.add("konfigurasi.kolom", "Komponen konektor harus menunjuk salah satu slot nilai.")
		default:
			s, okStr := asString(kolomRaw)
			if !okStr {
				v.add("konfigurasi.kolom", "Komponen konektor harus menunjuk salah satu slot nilai.")
			} else if !contains(konektorSlots, s) {
				v.add("konfigurasi.kolom", "Slot nilai yang dipilih tidak dikenal.")
			} else {
				kolom = s
			}
		}

		if kolom != "" {
			owner := h.konektorOwner(kolom, ignoreID)
			if owner != nil {
				httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
					"message": fmt.Sprintf("Slot `%s` sudah dipakai komponen \"%s\". Satu slot hanya untuk satu komponen — pakai slot lain, atau ganti nama komponen yang sudah ada.", kolom, owner.Name),
					"errors": httpx.H{
						"konfigurasi.kolom": []string{fmt.Sprintf("Slot `%s` sudah dipakai komponen \"%s\".", kolom, owner.Name)},
					},
				})
				return true
			}
			if ignoreID != nil {
				if current, ok := h.loadComponent(*ignoreID); ok && current.Template == "konektor" {
					currentSlot := konfigurasiKolom(current.Konfigurasi)
					if currentSlot != "" && currentSlot != kolom {
						httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
							"message": fmt.Sprintf("Slot komponen ini (`%s`) tidak bisa dipindah. Nama tampilannya boleh diganti, tapi slotnya menempel permanen supaya angka yang sudah tersimpan tidak berpindah arti.", currentSlot),
							"errors":  httpx.H{"konfigurasi.kolom": []string{"Slot komponen tidak bisa dipindah."}},
						})
						return true
					}
				}
			}
		}
	}

	if ignoreID != nil {
		if current, ok := h.loadComponent(*ignoreID); ok && current.Template == "konektor" && template != "konektor" {
			slot := konfigurasiKolom(current.Konfigurasi)
			if slot != "" && h.countRows("SELECT COUNT(*) FROM employee_salaries WHERE "+slot+" <> 0 AND deleted_at IS NULL") > 0 {
				httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
					"message": fmt.Sprintf("Kolom `%s` sudah berisi nilai gaji karyawan, jadi template komponen ini tidak bisa dipindah — angkanya tidak akan ikut pindah dan hanya berhenti terbaca. Tutup saja komponennya (nonaktifkan) lalu buat komponen baru.", slot),
					"errors":  httpx.H{"template": []string{"Template tidak bisa diubah karena kolomnya sudah berisi nilai."}},
				})
				return true
			}
		}
	}

	return false
}

type konektorOwnerRow struct {
	ID          int64  `gorm:"column:id"`
	Name        string `gorm:"column:name"`
	Konfigurasi []byte `gorm:"column:konfigurasi"`
}

func (h *handler) konektorOwner(kolom string, ignoreID *int64) *konektorOwnerRow {
	var rows []konektorOwnerRow
	_ = h.deps.DB.Raw("SELECT id, name, konfigurasi FROM salary_components WHERE template = 'konektor' AND deleted_at IS NULL").Scan(&rows).Error
	for i := range rows {
		if ignoreID != nil && rows[i].ID == *ignoreID {
			continue
		}
		if konfigurasiKolom(rows[i].Konfigurasi) == kolom {
			return &rows[i]
		}
	}
	return nil
}

func konfigurasiKolom(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	s, _ := m["kolom"].(string)
	if contains(konektorSlots, s) {
		return s
	}
	return ""
}

func boolOr(b *bool, fallback bool) bool {
	if b == nil {
		return fallback
	}
	return *b
}

func intOr(i *int64, fallback int64) int64 {
	if i == nil {
		return fallback
	}
	return *i
}

// ---------- BPJS (payroll-configs/bpjs) ----------

func (h *handler) getBpjs(w http.ResponseWriter, _ *http.Request) {
	rows := []bpjsConfig{}
	err := h.deps.DB.Table("bpjs_configs").Where("deleted_at IS NULL").Order("id").Find(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]any, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toMap())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) updateBpjs(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	configs, ok := requiredArray(v, body, "configs")
	if ok {
		for i, item := range configs {
			obj, isMap := item.(map[string]any)
			if !isMap {
				v.add(fmt.Sprintf("configs.%d", i), fmt.Sprintf("The configs.%d field must be an array.", i))
				continue
			}
			idRaw, exists := obj["id"]
			if !exists || idRaw == nil {
				v.add(fmt.Sprintf("configs.%d.id", i), fmt.Sprintf("The configs.%d.id field is required.", i))
			} else if id, okID := asInt(idRaw); !okID {
				v.add(fmt.Sprintf("configs.%d.id", i), fmt.Sprintf("The configs.%d.id field must be an integer.", i))
			} else if h.countRows("SELECT COUNT(*) FROM bpjs_configs WHERE id = ?", id) == 0 {
				v.add(fmt.Sprintf("configs.%d.id", i), fmt.Sprintf("The selected configs.%d.id is invalid.", i))
			}
			for _, field := range []string{"company_percentage", "employee_percentage"} {
				key := fmt.Sprintf("configs.%d.%s", i, field)
				raw, exists := obj[field]
				if !exists || raw == nil {
					v.add(key, fmt.Sprintf("The %s field is required.", display(key)))
				} else if _, okNum := asFloat(raw); !okNum {
					v.add(key, fmt.Sprintf("The %s field must be a number.", display(key)))
				}
			}
		}
	}
	if !v.ok() {
		v.send(w)
		return
	}

	// The legacy handler writes `company_percentage` / `employee_percentage`,
	// columns that do not exist on bpjs_configs (rates live per-program in
	// jht_*/jp_*/kesehatan_*). There is no unambiguous mapping, so the write is
	// reported as not implemented rather than silently corrupting rates.
	httpx.JSON(w, http.StatusNotImplemented, httpx.H{"message": "Belum diimplementasikan"})
}

// ---------- Work patterns ----------

func (h *handler) getWorkPatterns(w http.ResponseWriter, _ *http.Request) {
	rows := []workPattern{}
	err := h.deps.DB.Table("sch_work_patterns").
		Where("is_active = 1 AND deleted_at IS NULL").
		Order("id").
		Find(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]any, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toMap())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) workPatternMap(id int64) any {
	var row workPattern
	if err := h.deps.DB.Table("sch_work_patterns").Where("id = ?", id).Take(&row).Error; err != nil || row.ID == 0 {
		return nil
	}
	return row.toMap()
}
