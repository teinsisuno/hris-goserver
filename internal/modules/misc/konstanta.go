package misc

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"hris/internal/auth"
	"hris/internal/httpx"
)

const shiftExternalGroup = "shift_external_code"

var shiftCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var konstantaColors = map[string]bool{
	"primary": true, "success": true, "warning": true, "danger": true, "neutral": true,
}

type konstantaRow struct {
	ID         int64          `gorm:"column:id"`
	UUID       sql.NullString `gorm:"column:uuid"`
	Grup       string         `gorm:"column:grup"`
	Kode       string         `gorm:"column:kode"`
	ParentKode sql.NullString `gorm:"column:parent_kode"`
	Label      string         `gorm:"column:label"`
	Urutan     int64          `gorm:"column:urutan"`
	Warna      sql.NullString `gorm:"column:warna"`
	IsActive   bool           `gorm:"column:is_active"`
	CreatedBy  sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy  sql.NullInt64  `gorm:"column:updated_by"`
	CreatedAt  sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt  sql.NullTime   `gorm:"column:updated_at"`
}

func (row konstantaRow) fullMap() httpx.H {
	return httpx.H{
		"id":          row.ID,
		"uuid":        nullStr(row.UUID),
		"grup":        row.Grup,
		"kode":        row.Kode,
		"parent_kode": nullStr(row.ParentKode),
		"label":       row.Label,
		"urutan":      row.Urutan,
		"warna":       nullStr(row.Warna),
		"is_active":   row.IsActive,
		"created_by":  nullInt(row.CreatedBy),
		"updated_by":  nullInt(row.UpdatedBy),
		"created_at":  nullTime(row.CreatedAt),
		"updated_at":  nullTime(row.UpdatedAt),
	}
}

func (h *handler) konstantaRows(grup string, activeOnly bool) []konstantaRow {
	rows := []konstantaRow{}
	q := h.deps.DB.Table("konstanta")
	if grup != "" {
		q = q.Where("grup = ?", grup)
	}
	if activeOnly {
		q = q.Where("is_active = 1")
	}
	_ = q.Order("urutan ASC").Order("id ASC").Find(&rows).Error
	return rows
}

func (h *handler) konstantaIndex(w http.ResponseWriter, r *http.Request) {
	grup := r.URL.Query().Get("grup")
	activeOnly := true
	if v := r.URL.Query().Get("active_only"); v != "" {
		activeOnly = !(v == "0" || strings.EqualFold(v, "false") || strings.EqualFold(v, "off"))
	}
	rows := h.konstantaRows(grup, activeOnly)
	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.fullMap())
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) konstantaOptions(w http.ResponseWriter, r *http.Request) {
	grup := strings.TrimSpace(r.URL.Query().Get("grup"))
	if grup != "" {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": h.konstantaOptionsFor(grup)})
		return
	}

	var groups []string
	_ = h.deps.DB.Table("konstanta").Select("grup").Group("grup").Order("grup ASC").Scan(&groups).Error
	data := map[string]any{}
	for _, name := range groups {
		data[name] = h.konstantaOptionsFor(name)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}

func (h *handler) konstantaOptionsFor(grup string) []httpx.H {
	rows := h.konstantaRows(grup, true)
	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		out = append(out, httpx.H{"value": row.Kode, "label": row.Label, "warna": nullStr(row.Warna)})
	}
	return out
}

func (h *handler) usageMap(table string) map[string]int64 {
	rows := []struct {
		Kode  string `gorm:"column:kode"`
		Total int64  `gorm:"column:total"`
	}{}
	_ = h.deps.DB.Table(table).
		Select("UPPER(TRIM(external_code)) AS kode, COUNT(*) AS total").
		Where("external_code IS NOT NULL").
		Group("UPPER(TRIM(external_code))").Scan(&rows).Error
	out := map[string]int64{}
	for _, row := range rows {
		out[row.Kode] = row.Total
	}
	return out
}

func (h *handler) konstantaShiftCodes(w http.ResponseWriter, r *http.Request) {
	rows := h.konstantaRows(shiftExternalGroup, false)
	shiftUsage := h.usageMap("sch_shifts")
	rosterUsage := h.usageMap("sch_employee_shift_rosters")

	familyLabels := map[string]string{}
	for _, row := range rows {
		if strings.TrimSpace(row.ParentKode.String) == "" {
			familyLabels[strings.ToUpper(strings.TrimSpace(row.Kode))] = row.Label
		}
	}

	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		out = append(out, konstantaPayload(row, shiftUsage, rosterUsage, familyLabels))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func konstantaPayload(row konstantaRow, shift, roster map[string]int64, familyLabels map[string]string) httpx.H {
	kode := strings.ToUpper(strings.TrimSpace(row.Kode))
	isFamily := strings.TrimSpace(row.ParentKode.String) == ""
	var familyLabel any
	if isFamily {
		familyLabel = row.Label
	} else {
		parent := strings.ToUpper(strings.TrimSpace(row.ParentKode.String))
		if label, ok := familyLabels[parent]; ok {
			familyLabel = label
		} else {
			familyLabel = row.ParentKode.String
		}
	}
	return httpx.H{
		"id":           row.ID,
		"kode":         row.Kode,
		"parent_kode":  nullStr(row.ParentKode),
		"label":        row.Label,
		"warna":        nullStr(row.Warna),
		"urutan":       row.Urutan,
		"is_active":    row.IsActive,
		"is_family":    isFamily,
		"family_label": familyLabel,
		"usage": httpx.H{
			"shifts":  shift[kode],
			"rosters": roster[kode],
		},
	}
}

type shiftCodeInput struct {
	Kode      string
	Label     string
	Parent    *string
	ParentSet bool
	Urutan    *int64
	UrutanSet bool
	Warna     *string
	WarnaSet  bool
	IsActive  *bool
	ActiveSet bool
}

func parseShiftCodeBody(r *http.Request) (*shiftCodeInput, *httpError) {
	var raw map[string]json.RawMessage
	if herr := decodeJSON(r, &raw); herr != nil {
		return nil, herr
	}
	in := &shiftCodeInput{}
	if v, ok := raw["kode"]; ok {
		_ = json.Unmarshal(v, &in.Kode)
	}
	if v, ok := raw["label"]; ok {
		_ = json.Unmarshal(v, &in.Label)
	}
	if v, ok := raw["parent_kode"]; ok {
		in.ParentSet = true
		var s *string
		if json.Unmarshal(v, &s) == nil && s != nil && strings.TrimSpace(*s) != "" {
			upper := strings.ToUpper(strings.TrimSpace(*s))
			in.Parent = &upper
		}
	}
	if v, ok := raw["urutan"]; ok {
		in.UrutanSet = true
		var n *int64
		if json.Unmarshal(v, &n) == nil {
			in.Urutan = n
		}
	}
	if v, ok := raw["warna"]; ok {
		in.WarnaSet = true
		var s *string
		if json.Unmarshal(v, &s) == nil {
			in.Warna = s
		}
	}
	if v, ok := raw["is_active"]; ok {
		in.ActiveSet = true
		var b *bool
		if json.Unmarshal(v, &b) == nil {
			in.IsActive = b
		}
	}
	in.Kode = strings.ToUpper(strings.TrimSpace(in.Kode))
	in.Label = strings.TrimSpace(in.Label)
	return in, nil
}

func (h *handler) validateShiftCode(in *shiftCodeInput, existingID int64) map[string][]string {
	fields := map[string][]string{}
	if in.Kode == "" {
		fields["kode"] = []string{"The kode field is required."}
	} else if len(in.Kode) > 50 {
		fields["kode"] = []string{"The kode may not be greater than 50 characters."}
	} else if !shiftCodePattern.MatchString(in.Kode) {
		fields["kode"] = []string{"The kode format is invalid."}
	} else {
		var count int64
		q := h.deps.DB.Table("konstanta").Where("grup = ? AND kode = ?", shiftExternalGroup, in.Kode)
		if existingID > 0 {
			q = q.Where("id <> ?", existingID)
		}
		_ = q.Count(&count).Error
		if count > 0 {
			fields["kode"] = []string{"The kode has already been taken."}
		}
	}
	if in.Label == "" {
		fields["label"] = []string{"The label field is required."}
	} else if len([]rune(in.Label)) > 100 {
		fields["label"] = []string{"The label may not be greater than 100 characters."}
	}
	if in.Parent != nil {
		if *in.Parent == in.Kode {
			fields["parent_kode"] = []string{"Sebuah kode tidak bisa menjadi anggota keluarganya sendiri."}
		} else {
			var count int64
			_ = h.deps.DB.Table("konstanta").
				Where("grup = ? AND kode = ? AND parent_kode IS NULL", shiftExternalGroup, *in.Parent).
				Count(&count).Error
			if count == 0 {
				fields["parent_kode"] = []string{"The selected parent kode is invalid."}
			}
		}
	}
	if in.UrutanSet && in.Urutan != nil && (*in.Urutan < 0 || *in.Urutan > 9999) {
		fields["urutan"] = []string{"The urutan must be between 0 and 9999."}
	}
	if in.WarnaSet && in.Warna != nil && !konstantaColors[*in.Warna] {
		fields["warna"] = []string{"The selected warna is invalid."}
	}
	return fields
}

func (h *handler) nextShiftUrutan(parent *string) int64 {
	var max sql.NullInt64
	if parent == nil {
		_ = h.deps.DB.Table("konstanta").Select("MAX(urutan)").
			Where("grup = ?", shiftExternalGroup).Scan(&max).Error
		return max.Int64 + 10
	}
	var familyUrutan sql.NullInt64
	_ = h.deps.DB.Table("konstanta").Select("urutan").
		Where("grup = ? AND kode = ?", shiftExternalGroup, *parent).Scan(&familyUrutan).Error
	var next sql.NullInt64
	_ = h.deps.DB.Table("konstanta").Select("MIN(urutan)").
		Where("grup = ? AND urutan > ?", shiftExternalGroup, familyUrutan.Int64).Scan(&next).Error
	if next.Valid && next.Int64 > 0 {
		return next.Int64 - 1
	}
	return familyUrutan.Int64 + 10
}

func (h *handler) konstantaStoreShiftCode(w http.ResponseWriter, r *http.Request) {
	in, herr := parseShiftCodeBody(r)
	if herr != nil {
		herr.write(w)
		return
	}
	if fields := h.validateShiftCode(in, 0); len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	urutan := h.nextShiftUrutan(in.Parent)
	if in.UrutanSet && in.Urutan != nil {
		urutan = *in.Urutan
	}
	warna := any(nil)
	if in.Warna != nil {
		warna = *in.Warna
	}
	active := true
	if in.ActiveSet && in.IsActive != nil {
		active = *in.IsActive
	}
	user := auth.UserFrom(r.Context())
	parent := any(nil)
	if in.Parent != nil {
		parent = *in.Parent
	}
	err := h.deps.DB.Exec(`INSERT INTO konstanta
		(uuid, grup, kode, parent_kode, label, urutan, warna, is_active, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuidV4(), shiftExternalGroup, in.Kode, parent, in.Label, urutan, warna, active, user.ID, user.ID).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konstanta gagal disimpan.")
		return
	}
	var id int64
	_ = h.deps.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id).Error
	rows := h.konstantaRows(shiftExternalGroup, false)
	familyLabels := map[string]string{}
	for _, row := range rows {
		if strings.TrimSpace(row.ParentKode.String) == "" {
			familyLabels[strings.ToUpper(strings.TrimSpace(row.Kode))] = row.Label
		}
	}
	for _, row := range rows {
		if row.ID == id {
			httpx.JSON(w, http.StatusCreated, httpx.H{"data": konstantaPayload(row, h.usageMap("sch_shifts"), h.usageMap("sch_employee_shift_rosters"), familyLabels)})
			return
		}
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"data": httpx.H{}})
}

func (h *handler) findShiftCode(id int64) (*konstantaRow, *httpError) {
	var row konstantaRow
	err := h.deps.DB.Table("konstanta").
		Where("id = ? AND grup = ?", id, shiftExternalGroup).Take(&row).Error
	if err != nil {
		return nil, fail(http.StatusNotFound, "Baris ini bukan bagian dari keluarga kode eksternal.")
	}
	return &row, nil
}

func (h *handler) konstantaUpdateShiftCode(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	existing, herr := h.findShiftCode(id)
	if herr != nil {
		herr.write(w)
		return
	}
	in, herr := parseShiftCodeBody(r)
	if herr != nil {
		herr.write(w)
		return
	}
	if fields := h.validateShiftCode(in, id); len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	if in.Kode != existing.Kode {
		httpx.Validation(w, map[string][]string{"kode": {
			"Kode tidak bisa diubah setelah dibuat — nilai ini yang tersimpan di shift dan roster. Buat kode baru, lalu pindahkan pemakaiannya.",
		}})
		return
	}

	parent := existing.ParentKode.String
	if in.ParentSet {
		if in.Parent == nil {
			parent = ""
		} else {
			parent = *in.Parent
		}
	}
	if parent != "" && parent != existing.Kode {
		var members int64
		_ = h.deps.DB.Table("konstanta").
			Where("grup = ? AND parent_kode = ?", shiftExternalGroup, existing.Kode).Count(&members).Error
		if members > 0 {
			httpx.Validation(w, map[string][]string{"parent_kode": {
				"Keluarga \"" + existing.Label + "\" masih punya " + strconv.FormatInt(members, 10) +
					" kode. Pindahkan anggotanya lebih dulu bila ingin menjadikannya anggota keluarga lain.",
			}})
			return
		}
	}

	urutan := existing.Urutan
	if in.UrutanSet && in.Urutan != nil {
		urutan = *in.Urutan
	}
	parentVal := any(nil)
	if parent != "" {
		parentVal = parent
	}
	warnaVal := nullStr(existing.Warna)
	if in.WarnaSet {
		warnaVal = nil
		if in.Warna != nil {
			warnaVal = *in.Warna
		}
	}
	active := existing.IsActive
	if in.ActiveSet && in.IsActive != nil {
		active = *in.IsActive
	}
	user := auth.UserFrom(r.Context())
	err := h.deps.DB.Table("konstanta").Where("id = ?", id).Updates(map[string]any{
		"parent_kode": parentVal,
		"label":       in.Label,
		"urutan":      urutan,
		"warna":       warnaVal,
		"is_active":   active,
		"updated_by":  user.ID,
		"updated_at":  nowTime(),
	}).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konstanta gagal disimpan.")
		return
	}
	row, herr := h.findShiftCode(id)
	if herr != nil {
		herr.write(w)
		return
	}
	rows := h.konstantaRows(shiftExternalGroup, false)
	familyLabels := map[string]string{}
	for _, item := range rows {
		if strings.TrimSpace(item.ParentKode.String) == "" {
			familyLabels[strings.ToUpper(strings.TrimSpace(item.Kode))] = item.Label
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": konstantaPayload(*row, h.usageMap("sch_shifts"), h.usageMap("sch_employee_shift_rosters"), familyLabels)})
}

func (h *handler) konstantaDestroyShiftCode(w http.ResponseWriter, r *http.Request) {
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	existing, herr := h.findShiftCode(id)
	if herr != nil {
		herr.write(w)
		return
	}
	var members int64
	_ = h.deps.DB.Table("konstanta").
		Where("grup = ? AND parent_kode = ?", shiftExternalGroup, existing.Kode).Count(&members).Error
	if members > 0 {
		httpx.Validation(w, map[string][]string{"kode": {
			"Keluarga \"" + existing.Label + "\" masih punya " + strconv.FormatInt(members, 10) +
				" kode. Pindahkan atau hapus anggotanya lebih dulu.",
		}})
		return
	}
	shift := h.usageMap("sch_shifts")[strings.ToUpper(strings.TrimSpace(existing.Kode))]
	roster := h.usageMap("sch_employee_shift_rosters")[strings.ToUpper(strings.TrimSpace(existing.Kode))]
	if shift > 0 || roster > 0 {
		httpx.Validation(w, map[string][]string{"kode": {
			"Kode \"" + existing.Kode + "\" masih dipakai " + strconv.FormatInt(shift, 10) + " shift dan " +
				strconv.FormatInt(roster, 10) + " baris roster. Nonaktifkan saja — menghapusnya membuat jadwal lama kehilangan keluarganya.",
		}})
		return
	}
	if err := h.deps.DB.Exec("DELETE FROM konstanta WHERE id = ?", id).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konstanta gagal dihapus.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Kode \"" + existing.Kode + "\" berhasil dihapus."})
}
