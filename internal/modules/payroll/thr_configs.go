package payroll

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

// ---------- THR configs ----------

func (h *handler) loadThr(id int64) (*thrConfig, bool) {
	var row thrConfig
	err := h.deps.DB.Table("thr_configs").Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) loadThrByUUID(uuid string) (*thrConfig, bool) {
	var row thrConfig
	err := h.deps.DB.Table("thr_configs").Where("uuid = ?", uuid).Take(&row).Error
	if err != nil || row.ID == 0 {
		return nil, false
	}
	return &row, true
}

func (h *handler) getThr(w http.ResponseWriter, _ *http.Request) {
	rows := []thrConfig{}
	err := h.deps.DB.Table("thr_configs").Where("deleted_at IS NULL").Order("min_months").Find(&rows).Error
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

type thrInput struct {
	MinMonths  int64
	MaxMonths  *int64
	IsProrated *bool
	Percentage float64
	IsActive   *bool
}

func parseThrInput(v *verrs, body map[string]any) *thrInput {
	in := &thrInput{}
	min, okMin := requiredInt(v, body, "min_months")
	if okMin {
		if min < 0 {
			v.add("min_months", "The min months field must be at least 0.")
		} else {
			in.MinMonths = min
		}
	}

	if raw, exists := body["max_months"]; exists && raw != nil {
		max, okMax := cfgInt(raw)
		if !okMax {
			v.add("max_months", "The max months field must be an integer.")
		} else if okMin && max <= min {
			v.add("max_months", "The max months field must be greater than min months.")
		} else {
			in.MaxMonths = &max
		}
	}

	if raw, exists := body["is_prorated"]; exists {
		b, okBool := cfgBool(raw)
		if !okBool {
			v.add("is_prorated", "The is prorated field must be true or false.")
		} else {
			in.IsProrated = &b
		}
	}
	if raw, exists := body["is_active"]; exists {
		b, okBool := cfgBool(raw)
		if !okBool {
			v.add("is_active", "The is active field must be true or false.")
		} else {
			in.IsActive = &b
		}
	}

	pct, okPct := requiredNumeric(v, body, "percentage")
	if okPct {
		if pct < 0 {
			v.add("percentage", "The percentage field must be at least 0.")
		} else {
			in.Percentage = pct
		}
	}
	return in
}

func (h *handler) storeThr(w http.ResponseWriter, r *http.Request) {
	body, err := decodeConfigBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	in := parseThrInput(v, body)
	if !v.ok() {
		v.send(w)
		return
	}

	uuid := newConfigUUID()
	now := dbNow()
	var maxMonths any
	if in.MaxMonths != nil {
		maxMonths = *in.MaxMonths
	}
	isProrated := boolOr(in.IsProrated, false)
	isActive := boolOr(in.IsActive, true)
	err = h.deps.DB.Exec(`INSERT INTO thr_configs
		(uuid, scope_type, version, min_months, max_months, is_prorated, percentage, is_active, created_at, updated_at)
		VALUES (?, 'instance', 1, ?, ?, ?, ?, ?, ?, ?)`,
		uuid, in.MinMonths, maxMonths, isProrated, in.Percentage, isActive, now, now).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, err.Error())
		return
	}

	row, _ := h.loadThrByUUID(uuid)
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "THR config created", "data": row.toMap()})
}

func (h *handler) updateThr(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if _, found := h.loadThr(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}

	body, err := decodeConfigBody(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "The given data was invalid.")
		return
	}
	v := newV()
	in := parseThrInput(v, body)
	if !v.ok() {
		v.send(w)
		return
	}

	var maxMonths any
	if in.MaxMonths != nil {
		maxMonths = *in.MaxMonths
	}
	sets := []string{"min_months = ?", "percentage = ?", "updated_at = ?"}
	args := []any{in.MinMonths, in.Percentage, dbNow()}
	if _, exists := body["max_months"]; exists {
		sets = append(sets, "max_months = ?")
		args = append(args, maxMonths)
	}
	if in.IsProrated != nil {
		sets = append(sets, "is_prorated = ?")
		args = append(args, *in.IsProrated)
	}
	if in.IsActive != nil {
		sets = append(sets, "is_active = ?")
		args = append(args, *in.IsActive)
	}
	args = append(args, id)
	if err := h.deps.DB.Exec("UPDATE thr_configs SET "+joinComma(sets)+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi THR.")
		return
	}

	row, _ := h.loadThr(id)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "THR config updated", "data": row.toMap()})
}

func (h *handler) destroyThr(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	if _, found := h.loadThr(id); !found {
		httpx.Err(w, http.StatusNotFound, "Not Found")
		return
	}
	now := dbNow()
	if err := h.deps.DB.Exec("UPDATE thr_configs SET deleted_at = ?, updated_at = ? WHERE id = ?", now, now, id).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus konfigurasi THR.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "THR config deleted"})
}
