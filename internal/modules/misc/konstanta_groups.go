package misc

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/httpx"
)

// ---------------------------------------------------------------------------
// Registry grup konstanta sistem (selain shift_external_code)
// ---------------------------------------------------------------------------

type konstantaUsage struct {
	Table string
	Field string
	Label string
}

type konstantaGroup struct {
	Key         string
	Label       string
	Description string
	Usage       []konstantaUsage
}

var konstantaGroups = []konstantaGroup{
	{
		Key: "employment_status", Label: "Status Kepegawaian",
		Description: "Status hubungan kerja karyawan.",
		Usage: []konstantaUsage{
			{"employee_work_histories", "employment_status", "Riwayat kerja"},
		},
	},
	{
		Key: "termination_type", Label: "Jenis Pengakhiran",
		Description: "Jenis berakhirnya hubungan kerja.",
		Usage: []konstantaUsage{
			{"employee_work_histories", "employment_status", "Riwayat kerja"},
			{"employee_terminations", "termination_type", "Pengakhiran"},
		},
	},
	{
		Key: "payroll_cycle", Label: "Siklus Gaji",
		Description: "Periode penggajian karyawan.",
		Usage: []konstantaUsage{
			{"employee_work_histories", "payroll_cycle", "Riwayat kerja"},
		},
	},
	{
		Key: "contract_type", Label: "Jenis Kontrak",
		Description: "Jenis kontrak kerja.",
		Usage: []konstantaUsage{
			{"employee_work_histories", "contract_type", "Riwayat kerja"},
			{"employee_contracts", "contract_type", "Kontrak"},
		},
	},
	{
		Key: "contract_status", Label: "Status Kontrak",
		Description: "Status dokumen kontrak.",
		Usage: []konstantaUsage{
			{"employee_contracts", "status", "Kontrak"},
		},
	},
	{
		Key: "change_reason", Label: "Alasan Perubahan",
		Description: "Alasan perubahan riwayat kerja.",
		Usage: []konstantaUsage{
			{"employee_work_histories", "change_reason", "Riwayat kerja"},
		},
	},
	{
		Key: "salary_change_type", Label: "Jenis Perubahan Gaji",
		Description: "Jenis perubahan nominal gaji.",
		Usage: []konstantaUsage{
			{"employee_salaries", "change_type", "Riwayat gaji"},
		},
	},
}

func findKonstantaGroup(key string) *konstantaGroup {
	for i := range konstantaGroups {
		if konstantaGroups[i].Key == key {
			return &konstantaGroups[i]
		}
	}
	return nil
}

var konstantaKodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func validKonstantaKode(kode string) bool {
	return kode != "" && len(kode) <= 50 && konstantaKodePattern.MatchString(kode)
}

var konstantaGroupColors = map[string]bool{
	"primary": true, "success": true, "warning": true,
	"danger": true, "neutral": true, "info": true,
}

type konstantaInput struct {
	Kode     string
	Label    string
	Urutan   *int64
	Warna    *string
	IsActive *bool
}

func parseKonstantaBody(r *http.Request) (*konstantaInput, *httpError) {
	var raw map[string]json.RawMessage
	if herr := decodeJSON(r, &raw); herr != nil {
		return nil, herr
	}
	in := &konstantaInput{}
	if v, ok := raw["kode"]; ok {
		_ = json.Unmarshal(v, &in.Kode)
	}
	if v, ok := raw["label"]; ok {
		_ = json.Unmarshal(v, &in.Label)
	}
	if v, ok := raw["urutan"]; ok {
		var n *int64
		if json.Unmarshal(v, &n) == nil {
			in.Urutan = n
		}
	}
	if v, ok := raw["warna"]; ok {
		var s *string
		if json.Unmarshal(v, &s) == nil {
			in.Warna = s
		}
	}
	if v, ok := raw["is_active"]; ok {
		var b *bool
		if json.Unmarshal(v, &b) == nil {
			in.IsActive = b
		}
	}
	in.Kode = strings.TrimSpace(in.Kode)
	in.Label = strings.TrimSpace(in.Label)
	return in, nil
}

func validateKonstantaInput(in *konstantaInput) map[string][]string {
	errs := map[string][]string{}
	if in.Kode == "" {
		errs["kode"] = []string{"Kode wajib diisi."}
	} else if !validKonstantaKode(in.Kode) {
		errs["kode"] = []string{"Kode hanya boleh huruf, angka, garis bawah, atau strip (maksimal 50)."}
	}
	if in.Label == "" {
		errs["label"] = []string{"Nama wajib diisi."}
	} else if utf8.RuneCountInString(in.Label) > 100 {
		errs["label"] = []string{"Nama maksimal 100 karakter."}
	}
	if in.Urutan != nil && (*in.Urutan < 0 || *in.Urutan > 9999) {
		errs["urutan"] = []string{"Urutan harus antara 0 dan 9999."}
	}
	if in.Warna != nil && *in.Warna != "" && !konstantaGroupColors[*in.Warna] {
		errs["warna"] = []string{"Warna tidak dikenal."}
	}
	return errs
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

func (h *handler) konstantaGroupFromURL(r *http.Request) (*konstantaGroup, *httpError) {
	key := chi.URLParam(r, "grup")
	g := findKonstantaGroup(key)
	if g == nil {
		return nil, fail(http.StatusNotFound, "Grup konstanta tidak dikenal.")
	}
	return g, nil
}

func (h *handler) konstantaUsageBy(g *konstantaGroup, kode string) ([]httpx.H, int64, error) {
	out := make([]httpx.H, 0, len(g.Usage))
	var total int64
	for _, u := range g.Usage {
		var n int64
		if err := h.deps.DB.Raw("SELECT COUNT(*) FROM `"+u.Table+"` WHERE `"+u.Field+"` = ?", kode).Scan(&n).Error; err != nil {
			return nil, 0, err
		}
		if n == 0 {
			continue
		}
		total += n
		out = append(out, httpx.H{"label": u.Label, "count": n})
	}
	return out, total, nil
}

func (h *handler) konstantaGroupRowPayload(g *konstantaGroup, row konstantaRow) (httpx.H, error) {
	by, total, err := h.konstantaUsageBy(g, row.Kode)
	if err != nil {
		return nil, err
	}
	return httpx.H{
		"id":        row.ID,
		"kode":      row.Kode,
		"label":     row.Label,
		"urutan":    row.Urutan,
		"warna":     nullStr(row.Warna),
		"is_active": row.IsActive,
		"usage":     httpx.H{"total": total, "by": by},
	}, nil
}

func (h *handler) konstantaGroupRowsFor(g *konstantaGroup) ([]konstantaRow, error) {
	rows := []konstantaRow{}
	err := h.deps.DB.Table("konstanta").
		Where("grup = ?", g.Key).
		Order("urutan ASC, id ASC").Find(&rows).Error
	return rows, err
}

func (h *handler) konstantaGroupPayload(g *konstantaGroup) httpx.H {
	return httpx.H{"key": g.Key, "label": g.Label, "description": g.Description}
}

func (h *handler) konstantaGroupsIndex(w http.ResponseWriter, r *http.Request) {
	out := make([]httpx.H, 0, len(konstantaGroups))
	for i := range konstantaGroups {
		g := &konstantaGroups[i]
		var total int64
		if err := h.deps.DB.Table("konstanta").Where("grup = ?", g.Key).Count(&total).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konstanta.")
			return
		}
		out = append(out, httpx.H{
			"key": g.Key, "label": g.Label, "description": g.Description, "total": total,
		})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": out})
}

func (h *handler) konstantaGroupRows(w http.ResponseWriter, r *http.Request) {
	g, herr := h.konstantaGroupFromURL(r)
	if herr != nil {
		herr.write(w)
		return
	}
	rows, err := h.konstantaGroupRowsFor(g)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konstanta.")
		return
	}
	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		payload, err := h.konstantaGroupRowPayload(g, row)
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung pemakaian konstanta.")
			return
		}
		out = append(out, payload)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"group": h.konstantaGroupPayload(g),
		"rows":  out,
	}})
}

func (h *handler) findKonstantaInGroup(g *konstantaGroup, id int64) (*konstantaRow, *httpError) {
	var row konstantaRow
	err := h.deps.DB.Table("konstanta").
		Where("id = ? AND grup = ?", id, g.Key).Take(&row).Error
	if err != nil {
		return nil, fail(http.StatusNotFound, "Konstanta tidak ditemukan pada grup ini.")
	}
	return &row, nil
}

func (h *handler) findKonstantaByUUID(g *konstantaGroup, uuid string) (*konstantaRow, *httpError) {
	var row konstantaRow
	err := h.deps.DB.Table("konstanta").
		Where("uuid = ? AND grup = ?", uuid, g.Key).Take(&row).Error
	if err != nil {
		return nil, fail(http.StatusInternalServerError, "Konstanta gagal disimpan.")
	}
	return &row, nil
}

func (h *handler) nextKonstantaUrutan(g *konstantaGroup) (int64, error) {
	var max sql.NullInt64
	if err := h.deps.DB.Table("konstanta").Select("MAX(urutan)").
		Where("grup = ?", g.Key).Scan(&max).Error; err != nil {
		return 0, err
	}
	next := max.Int64 + 10
	if next > 9999 {
		next = 9999
	}
	return next, nil
}

func (h *handler) konstantaGroupStore(w http.ResponseWriter, r *http.Request) {
	g, herr := h.konstantaGroupFromURL(r)
	if herr != nil {
		herr.write(w)
		return
	}
	in, herr := parseKonstantaBody(r)
	if herr != nil {
		herr.write(w)
		return
	}
	if errs := validateKonstantaInput(in); len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}

	var taken int64
	if err := h.deps.DB.Table("konstanta").Where("grup = ? AND kode = ?", g.Key, in.Kode).Count(&taken).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konstanta gagal disimpan.")
		return
	}
	if taken > 0 {
		httpx.Validation(w, map[string][]string{"kode": {"Kode sudah dipakai di grup ini."}})
		return
	}

	urutan, err := h.nextKonstantaUrutan(g)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konstanta gagal disimpan.")
		return
	}
	if in.Urutan != nil {
		urutan = *in.Urutan
	}
	warna := any(nil)
	if in.Warna != nil && *in.Warna != "" {
		warna = *in.Warna
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	user := auth.UserFrom(r.Context())
	uuid := uuidV4()
	err = h.deps.DB.Exec(`INSERT INTO konstanta
		(uuid, grup, kode, parent_kode, label, urutan, warna, is_active, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuid, g.Key, in.Kode, in.Label, urutan, warna, active, user.ID, user.ID).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konstanta gagal disimpan.")
		return
	}
	// Look the row up by its Go-generated uuid: LAST_INSERT_ID() is
	// connection-scoped and the pool may serve the SELECT from another connection.
	row, herr := h.findKonstantaByUUID(g, uuid)
	if herr != nil {
		herr.write(w)
		return
	}
	payload, err := h.konstantaGroupRowPayload(g, *row)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung pemakaian konstanta.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"data": payload})
}

func (h *handler) konstantaGroupUpdate(w http.ResponseWriter, r *http.Request) {
	g, herr := h.konstantaGroupFromURL(r)
	if herr != nil {
		herr.write(w)
		return
	}
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	existing, herr := h.findKonstantaInGroup(g, id)
	if herr != nil {
		herr.write(w)
		return
	}
	in, herr := parseKonstantaBody(r)
	if herr != nil {
		herr.write(w)
		return
	}
	if in.Kode == "" {
		in.Kode = existing.Kode
	} else if in.Kode != existing.Kode {
		httpx.Validation(w, map[string][]string{"kode": {
			"Kode tidak bisa diubah setelah dibuat karena sudah dipakai data historis. Buat kode baru bila perlu.",
		}})
		return
	}
	if errs := validateKonstantaInput(in); len(errs) > 0 {
		httpx.Validation(w, errs)
		return
	}

	urutan := existing.Urutan
	if in.Urutan != nil {
		urutan = *in.Urutan
	}
	warna := nullStr(existing.Warna)
	if in.Warna != nil {
		warna = nil
		if *in.Warna != "" {
			warna = *in.Warna
		}
	}
	active := existing.IsActive
	if in.IsActive != nil {
		active = *in.IsActive
	}
	user := auth.UserFrom(r.Context())
	err := h.deps.DB.Table("konstanta").Where("id = ? AND grup = ?", id, g.Key).Updates(map[string]any{
		"label":      in.Label,
		"urutan":     urutan,
		"warna":      warna,
		"is_active":  active,
		"updated_by": user.ID,
		"updated_at": nowTime(),
	}).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konstanta gagal disimpan.")
		return
	}
	row, herr := h.findKonstantaInGroup(g, id)
	if herr != nil {
		herr.write(w)
		return
	}
	payload, err := h.konstantaGroupRowPayload(g, *row)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung pemakaian konstanta.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": payload})
}

func (h *handler) konstantaGroupDestroy(w http.ResponseWriter, r *http.Request) {
	g, herr := h.konstantaGroupFromURL(r)
	if herr != nil {
		herr.write(w)
		return
	}
	id, herr := idParam(r, "id")
	if herr != nil {
		herr.write(w)
		return
	}
	existing, herr := h.findKonstantaInGroup(g, id)
	if herr != nil {
		herr.write(w)
		return
	}
	by, total, err := h.konstantaUsageBy(g, existing.Kode)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa pemakaian konstanta.")
		return
	}
	if total > 0 {
		labels := make([]string, 0, len(by))
		for _, item := range by {
			labels = append(labels, fmt.Sprintf("%s (%d)", item["label"], item["count"]))
		}
		httpx.Validation(w, map[string][]string{"kode": {fmt.Sprintf(
			"Kode \"%s\" masih dipakai %d data: %s. Nonaktifkan saja.",
			existing.Kode, total, strings.Join(labels, ", "))}})
		return
	}
	if err := h.deps.DB.Exec("DELETE FROM konstanta WHERE id = ? AND grup = ?", id, g.Key).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Konstanta gagal dihapus.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": fmt.Sprintf("Kode \"%s\" berhasil dihapus.", existing.Kode)})
}
