package supervisor

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

func (h *handler) readonlyQuery(w http.ResponseWriter, r *http.Request, query string, args ...any) {
	var rows []map[string]any
	if err := h.deps.DB.Raw(query, args...).Scan(&rows).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data: "+err.Error())
		return
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": rows})
}

func (h *handler) masterDepartments(w http.ResponseWriter, r *http.Request) {
	q := `SELECT id, code, name, is_active FROM departments WHERE deleted_at IS NULL`
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		q += ` AND (name LIKE '%` + strings.ReplaceAll(search, "'", "''") + `%' OR code LIKE '%` + strings.ReplaceAll(search, "'", "''") + `%')`
	}
	q += ` ORDER BY name`
	h.readonlyQuery(w, r, q)
}

func (h *handler) masterPositions(w http.ResponseWriter, r *http.Request) {
	h.readonlyQuery(w, r, `SELECT id, department_id, code, name, is_active
		FROM positions WHERE deleted_at IS NULL ORDER BY name`)
}

func (h *handler) masterBpjsConfigs(w http.ResponseWriter, r *http.Request) {
	h.readonlyQuery(w, r, `SELECT id, scope_type, scope_id, effective_date, end_date, version, is_active,
		jht_employer, jht_employee, jkk, jkm, jp_employer, jp_employee,
		kesehatan_employer, kesehatan_employee, max_wage_cap, description
		FROM bpjs_configs WHERE deleted_at IS NULL ORDER BY id DESC`)
}

func (h *handler) masterPphConfigs(w http.ResponseWriter, r *http.Request) {
	h.readonlyQuery(w, r, `SELECT id, scope_type, scope_id, effective_date, end_date, version, is_active,
		calculation_method, pph_method, description FROM pph_configs
		WHERE deleted_at IS NULL ORDER BY id DESC`)
}

func (h *handler) masterThrConfigs(w http.ResponseWriter, r *http.Request) {
	h.readonlyQuery(w, r, `SELECT id, effective_date, end_date, version, min_months, max_months,
		is_prorated, percentage, is_active FROM thr_configs
		WHERE deleted_at IS NULL ORDER BY id DESC`)
}

func (h *handler) masterScanDetection(w http.ResponseWriter, r *http.Request) {
	h.readonlyQuery(w, r, `SELECT id, scope_type, scope_id, effective_date, end_date, version, page,
		CAST(config AS CHAR) AS config FROM attendance_configs
		WHERE deleted_at IS NULL ORDER BY id DESC`)
}

func (h *handler) employeeBpjsMemberships(w http.ResponseWriter, r *http.Request) {
	q := `SELECT id, employee_id, pay_period_id, bpjs_ketenagakerjaan_no, bpjs_kesehatan_no,
		has_bpjs_tk, has_bpjs_ks, has_bpjs_pen, status_ketenagakerjaan, status_kesehatan
		FROM employee_bpjs WHERE deleted_at IS NULL`
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := "%" + strings.ReplaceAll(search, "'", "''") + "%"
		q += ` AND employee_id IN (SELECT id FROM employees WHERE name LIKE '` + like + `' OR employee_code LIKE '` + like + `')`
	}
	q += ` ORDER BY employee_id`
	h.readonlyQuery(w, r, q)
}

func (h *handler) employeeBpjsMembershipShow(w http.ResponseWriter, r *http.Request) {
	h.readonlyQuery(w, r, `SELECT id, employee_id, pay_period_id, bpjs_ketenagakerjaan_no, bpjs_kesehatan_no,
		has_bpjs_tk, has_bpjs_ks, has_bpjs_pen, status_ketenagakerjaan, status_kesehatan,
		date_joined_ketenagakerjaan, date_joined_kesehatan, notes
		FROM employee_bpjs WHERE deleted_at IS NULL AND employee_id = ? LIMIT 1`, chi.URLParam(r, "id"))
}

func (h *handler) employeePphList(w http.ResponseWriter, r *http.Request) {
	q := `SELECT ep.id, ep.employee_id, ep.work_base_id, ep.pay_period_id, ep.ptkp_status, ep.npwp,
		ep.pph_amount, ep.pph_deducted, ep.is_dtp, e.name AS employee_name, e.nip
		FROM employee_pph ep LEFT JOIN employees e ON e.id = ep.employee_id
		WHERE ep.deleted_at IS NULL`
	args := []any{}
	if wb := r.URL.Query().Get("work_base_id"); wb != "" {
		q += ` AND ep.work_base_id = ?`
		args = append(args, wb)
	}
	q += ` ORDER BY ep.id DESC LIMIT 200`
	h.readonlyQuery(w, r, q, args...)
}

func (h *handler) employeeCompensations(w http.ResponseWriter, r *http.Request) {
	h.readonlyQuery(w, r, `SELECT id, employee_contract_id, amount, potongan, comp_group, paid_at, notes
		FROM employee_compensations WHERE deleted_at IS NULL ORDER BY id DESC LIMIT 200`)
}
