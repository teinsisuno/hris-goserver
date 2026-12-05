package schedule

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/httpx"
	"hris/internal/platform/konstanta"
)

// ---------- konstanta families (shift_external_code) ----------

type konstantaRow struct {
	ID         int64   `gorm:"column:id"`
	Kode       string  `gorm:"column:kode"`
	ParentKode *string `gorm:"column:parent_kode"`
	Label      string  `gorm:"column:label"`
	Warna      *string `gorm:"column:warna"`
	Urutan     int64   `gorm:"column:urutan"`
	IsActive   bool    `gorm:"column:is_active"`
}

func (h *handler) konstantaRows(activeOnly bool) []konstantaRow {
	src := konstanta.Rows(h.deps.DB, "shift_external_code", activeOnly)
	rows := make([]konstantaRow, 0, len(src))
	for _, r := range src {
		rows = append(rows, konstantaRow{
			ID:         r.ID,
			Kode:       r.Kode,
			ParentKode: r.ParentKode,
			Label:      r.Label,
			Warna:      r.Warna,
			Urutan:     r.Urutan,
			IsActive:   r.IsActive,
		})
	}
	return rows
}

func isFamilyRow(r konstantaRow) bool {
	return r.ParentKode == nil || strings.TrimSpace(*r.ParentKode) == ""
}

func normKode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func buildFamilyMap(rows []konstantaRow) map[string]string {
	out := map[string]string{}
	for _, r := range rows {
		if isFamilyRow(r) {
			key := normKode(r.Kode)
			if _, ok := out[key]; !ok {
				out[key] = r.Kode
			}
		}
	}
	for _, r := range rows {
		if isFamilyRow(r) {
			continue
		}
		parent, ok := out[normKode(*r.ParentKode)]
		if !ok {
			continue
		}
		key := normKode(r.Kode)
		if _, exists := out[key]; !exists {
			out[key] = parent
		}
	}
	return out
}

func familyOf(famMap map[string]string, kode *string) *string {
	if kode == nil {
		return nil
	}
	key := normKode(*kode)
	if key == "" {
		return nil
	}
	if family, ok := famMap[key]; ok {
		return &family
	}
	return nil
}

func familyLabel(rows []konstantaRow, family string) string {
	key := normKode(family)
	for _, r := range rows {
		if isFamilyRow(r) && normKode(r.Kode) == key {
			return r.Label
		}
	}
	return family
}

type familyTreeItem struct {
	ID       int64            `json:"id"`
	Family   string           `json:"family"`
	Label    string           `json:"label"`
	Warna    *string          `json:"warna"`
	Urutan   int64            `json:"urutan"`
	IsActive bool             `json:"is_active"`
	Codes    []familyTreeCode `json:"codes"`
}

type familyTreeCode struct {
	ID          int64   `json:"id"`
	Value       string  `json:"value"`
	Label       string  `json:"label"`
	Warna       *string `json:"warna"`
	Urutan      int64   `json:"urutan"`
	IsActive    bool    `json:"is_active"`
	IsFamilyKey bool    `json:"is_family_key"`
}

func familyTree(rows []konstantaRow) []familyTreeItem {
	out := []familyTreeItem{}
	for _, family := range rows {
		if !isFamilyRow(family) {
			continue
		}
		key := normKode(family.Kode)
		codes := []familyTreeCode{{
			ID: family.ID, Value: family.Kode, Label: family.Label, Warna: family.Warna,
			Urutan: family.Urutan, IsActive: family.IsActive, IsFamilyKey: true,
		}}
		for _, member := range rows {
			if isFamilyRow(member) || member.ParentKode == nil {
				continue
			}
			if normKode(*member.ParentKode) == key {
				codes = append(codes, familyTreeCode{
					ID: member.ID, Value: member.Kode, Label: member.Label, Warna: member.Warna,
					Urutan: member.Urutan, IsActive: member.IsActive, IsFamilyKey: false,
				})
			}
		}
		out = append(out, familyTreeItem{
			ID: family.ID, Family: family.Kode, Label: family.Label, Warna: family.Warna,
			Urutan: family.Urutan, IsActive: family.IsActive, Codes: codes,
		})
	}
	return out
}

// ---------- ShiftFamilyRule ----------

const batasPagi = 12
const batasMalam = 18

func jamKeMenit(jam *string) (int, bool) {
	if jam == nil {
		return 0, false
	}
	s := strings.TrimSpace(*jam)
	if s == "" {
		return 0, false
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return h*60 + m, true
}

func expectedFamilyFromHours(start, end *string) *string {
	mulai, ok := jamKeMenit(start)
	if !ok {
		return nil
	}
	selesai, okSelesai := jamKeMenit(end)
	if mulai == 0 && (!okSelesai || selesai == 0) {
		return nil
	}
	var fam string
	if mulai < batasPagi*60 {
		fam = "P"
	} else if mulai < batasMalam*60 {
		fam = "S"
	} else {
		fam = "ML"
	}
	return &fam
}

func familyFromName(name *string) *string {
	if name == nil {
		return nil
	}
	nama := strings.ToUpper(strings.TrimSpace(*name))
	if nama == "" {
		return nil
	}
	for _, pair := range []struct{ kata, family string }{
		{"PAGI", "P"}, {"SIANG", "S"}, {"SORE", "S"}, {"MALAM", "ML"}, {"MINGGU", "M"}, {"LIBUR", "L"},
	} {
		if strings.Contains(nama, pair.kata) {
			f := pair.family
			return &f
		}
	}
	return nil
}

func shiftWarnings(s shift, famMap map[string]string, rows []konstantaRow) []warning {
	harapan := expectedFamilyFromHours(s.WorkHourStart, s.WorkHourEnd)
	warnings := []warning{}
	if harapan == nil {
		return warnings
	}
	jam := rentangJam(s)
	label := func(f string) string { return familyLabel(rows, f) }

	if s.ExternalCode == nil || strings.TrimSpace(*s.ExternalCode) == "" {
		warnings = append(warnings, warning{
			Kode: "kode_kosong",
			Pesan: "Kode eksternal belum diisi, padahal jam kerjanya " + jam +
				" (keluarga " + label(*harapan) + ").",
		})
	} else if kodeFam := familyOf(famMap, s.ExternalCode); kodeFam == nil {
		warnings = append(warnings, warning{
			Kode: "kode_tak_dikenal",
			Pesan: "Kode eksternal \"" + *s.ExternalCode + "\" belum terdaftar, sehingga keluarganya tidak diketahui. Jam kerjanya " +
				jam + " (keluarga " + label(*harapan) + ").",
		})
	} else if *kodeFam != *harapan {
		warnings = append(warnings, warning{
			Kode: "kode_tidak_cocok",
			Pesan: "Kode eksternal \"" + *s.ExternalCode + "\" masuk keluarga " + label(*kodeFam) +
				", tetapi jam kerjanya " + jam + " (keluarga " + label(*harapan) + ").",
		})
	}

	namaFam := familyFromName(&s.Name)
	if namaFam != nil && *namaFam != *harapan {
		warnings = append(warnings, warning{
			Kode: "nama_tidak_cocok",
			Pesan: "Nama \"" + s.Name + "\" menyiratkan keluarga " + label(*namaFam) +
				", tetapi jam kerjanya " + jam + " (keluarga " + label(*harapan) + ").",
		})
	}
	return warnings
}

func rentangJam(s shift) string {
	mulai := "—"
	selesai := "—"
	if s.WorkHourStart != nil && len(*s.WorkHourStart) >= 5 {
		mulai = (*s.WorkHourStart)[:5]
	}
	if s.WorkHourEnd != nil && len(*s.WorkHourEnd) >= 5 {
		selesai = (*s.WorkHourEnd)[:5]
	}
	return mulai + "–" + selesai
}

// ---------- endpoints ----------

func (h *handler) loadShifts(extraWhere string, args ...any) []shift {
	var rows []shift
	q := h.deps.DB.Table("sch_shifts").Select(shiftCols).Where("deleted_at IS NULL")
	if extraWhere != "" {
		q = q.Where(extraWhere, args...)
	}
	q.Order("id").Find(&rows)
	if rows == nil {
		rows = []shift{}
	}
	famRows := h.konstantaRows(false)
	famMap := buildFamilyMap(famRows)
	for i := range rows {
		rows[i].FamilyWarnings = shiftWarnings(rows[i], famMap, famRows)
	}
	return rows
}

func (h *handler) getShifts(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": h.loadShifts("")})
}

func (h *handler) getShiftFamilies(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": familyTree(h.konstantaRows(true))})
}

func validateShift(h *handler, m map[string]any, ignoreID int64) (map[string]any, vErrors) {
	verr := vErrors{}
	vals := map[string]any{}

	if present(m, "work_pattern_id") {
		if v, ok := asInt(m["work_pattern_id"]); ok && v > 0 {
			if !h.recordExists("sch_work_patterns", v) {
				verr.add("work_pattern_id", "The selected work pattern id is invalid.")
			} else {
				vals["work_pattern_id"] = v
			}
		} else {
			vals["work_pattern_id"] = nil
		}
	}

	code, ok := asString(m["code"])
	if !present(m, "code") {
		verr.add("code", "The code field is required.")
	} else if !ok || strings.TrimSpace(code) == "" {
		verr.add("code", "The code field must be a string.")
	} else {
		code = strings.TrimSpace(code)
		vals["code"] = code
		var n int64
		q := h.deps.DB.Table("sch_shifts").Where("code = ? AND deleted_at IS NULL", code)
		if ignoreID > 0 {
			q = q.Where("id <> ?", ignoreID)
		}
		q.Count(&n)
		if n > 0 {
			verr.add("code", "The code has already been taken.")
		}
	}

	name, ok := asString(m["name"])
	if !present(m, "name") {
		verr.add("name", "The name field is required.")
	} else if !ok || strings.TrimSpace(name) == "" {
		verr.add("name", "The name field must be a string.")
	} else {
		vals["name"] = name
	}

	if present(m, "external_code") {
		if s, ok := asString(m["external_code"]); ok {
			vals["external_code"] = s
		} else {
			vals["external_code"] = nil
		}
	}

	for _, key := range []string{"work_hour_start", "work_hour_end"} {
		if !present(m, key) {
			verr.add(key, "The "+strings.ReplaceAll(key, "_", " ")+" field is required.")
			continue
		}
		vals[key] = timePtr(m[key])
	}

	for _, key := range []string{
		"check_in_start", "check_in_end", "check_out_start", "check_out_end",
		"check_out_overnight_start", "check_out_overnight_end",
	} {
		if present(m, key) {
			vals[key] = timePtr(m[key])
		}
	}

	for _, key := range []string{"is_overnight", "has_overtime", "has_modifier", "is_dayoff", "is_weekend", "is_active"} {
		if present(m, key) {
			if b, ok := asBool(m[key]); ok {
				vals[key] = b
			}
		}
	}

	for _, key := range []string{"tolerance_minutes", "min_work_hours"} {
		if !present(m, key) {
			continue
		}
		v, ok := asInt(m[key])
		if !ok {
			verr.add(key, "The "+strings.ReplaceAll(key, "_", " ")+" must be an integer.")
			continue
		}
		vals[key] = v
	}

	if present(m, "metadata") {
		switch m["metadata"].(type) {
		case map[string]any, []any:
			raw, _ := jsonColumn(m["metadata"])
			vals["metadata"] = raw
		default:
			verr.add("metadata", "The metadata must be an array.")
		}
	}

	return vals, verr
}

func (h *handler) shiftResponse(w http.ResponseWriter, message string, id int64) {
	rows := h.loadShifts("id = ?", id)
	if len(rows) == 0 {
		notFound(w)
		return
	}
	success(w, message, rows[0])
}

func (h *handler) storeShift(w http.ResponseWriter, r *http.Request) {
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"code": {"Payload tidak valid."}})
		return
	}
	vals, verr := validateShift(h, m, 0)
	if verr.respond(w) {
		return
	}
	uid := uuidV4()
	vals["uuid"] = uid
	if id := actorID(r); id > 0 {
		vals["created_by"] = id
		vals["updated_by"] = id
	}
	vals["created_at"] = gorm.Expr("NOW()")
	vals["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_shifts").Create(vals).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan shift.")
		return
	}
	id, _ := h.firstID("SELECT id FROM sch_shifts WHERE uuid = ?", uid)
	h.shiftResponse(w, "Shift berhasil ditambahkan", id)
}

func (h *handler) updateShift(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_shifts", id) {
		notFound(w)
		return
	}
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"code": {"Payload tidak valid."}})
		return
	}
	vals, verr := validateShift(h, m, id)
	if verr.respond(w) {
		return
	}
	if actorID(r) > 0 {
		vals["updated_by"] = actorID(r)
	}
	vals["updated_at"] = gorm.Expr("NOW()")
	if err := h.deps.DB.Table("sch_shifts").Where("id = ?", id).Updates(vals).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memperbarui shift.")
		return
	}
	h.shiftResponse(w, "Shift berhasil diperbarui", id)
}

func (h *handler) destroyShift(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if !h.recordExists("sch_shifts", id) {
		notFound(w)
		return
	}
	var rosterCount, detailCount int64
	h.deps.DB.Table("sch_employee_shift_rosters").
		Where("shift_id = ? AND deleted_at IS NULL", id).Count(&rosterCount)
	h.deps.DB.Table("sch_work_pattern_details").
		Where("shift_id = ?", id).Count(&detailCount)
	if rosterCount > 0 || detailCount > 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"Shift tidak bisa dihapus karena dipakai %d baris roster dan %d detail pola kerja. Nonaktifkan shift ini sebagai gantinya.",
			rosterCount, detailCount))
		return
	}
	updates := map[string]any{"deleted_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()")}
	if actorID(r) > 0 {
		updates["updated_by"] = actorID(r)
	}
	h.deps.DB.Table("sch_shifts").Where("id = ?", id).Updates(updates)
	successNoData(w, "Shift berhasil dihapus")
}
