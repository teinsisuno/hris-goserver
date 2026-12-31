package supervisor

import (
	"database/sql"
	"fmt"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type prepareInput struct {
	CheckIn     string
	CheckOut    string
	Overtime    int
	LM          int
	LateMinutes int
	Status      string
}

type rosterInput struct {
	WorkStart string
	WorkEnd   string
	IsSun     bool
	IsHoliday bool
	IsSat     bool
}

func normalizePrepareStatus(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "hadir", "present", "h", "p":
		return "present"
	case "", "absent", "absen", "a", "alpa":
		return "absent"
	case "off", "libur_kerja":
		return "off"
	case "holiday", "libur":
		return "holiday"
	case "leave", "cuti", "ct", "cm", "ckm", "ch", "ctm", "ctk", "cth", "cti", "cb":
		return "leave"
	case "izin", "itm", "imt", "ipa", "izn", "i":
		return "izin"
	case "sakit", "skt", "s":
		return "sakit"
	}
	if strings.HasPrefix(s, "c") || strings.HasPrefix(s, "i") || strings.HasPrefix(s, "s") {
		return "leave"
	}
	return ""
}

func clampOvertimeMinutes(v int) int {
	if v < 0 {
		return 0
	}
	if v > 180 {
		return 180
	}
	return v
}

// applySupervisorAttendanceRules menerapkan aturan Supervisor: lembur kerja
// maksimal 180 menit, lembur Minggu/holiday dihapus dan dipindah ke lm.
func applySupervisorAttendanceRules(p prepareInput, r rosterInput) (status string, lembur, lm, late int) {
	if strings.TrimSpace(p.Status) == "" {
		if r.IsSun || r.IsHoliday {
			return "off", 0, 0, p.LateMinutes
		}
		return "absent", 0, 0, p.LateMinutes
	}
	status = normalizePrepareStatus(p.Status)
	late = p.LateMinutes
	switch status {
	case "present":
		lembur = clampOvertimeMinutes(p.Overtime)
		lm = clampOvertimeMinutes(p.LM)
		if r.IsSun || r.IsHoliday {
			lm += lembur
			lembur = 0
		}
	case "absent", "off", "holiday", "leave", "izin", "sakit":
		lembur, lm = 0, 0
	default:
		if p.Status == "" && (r.IsSun || r.IsHoliday) {
			status = "off"
		} else {
			status = "absent"
		}
		lembur, lm = 0, 0
	}
	return status, lembur, lm, late
}

func (h *handler) attendanceImportInfo(w http.ResponseWriter, _ *http.Request) {
	var periods []payPeriod
	_ = h.deps.DB.Table("pay_periods").
		Select("id, name, period_year, period_month, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, is_split").
		Where("deleted_at IS NULL").Order("start_date DESC").Scan(&periods).Error
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{
		"periods": periods,
		"modes":   []string{".bin", ".excel"},
	}})
}

func (h *handler) importAttendance(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data unggahan tidak valid.")
		return
	}
	wb, ok := h.resolveWorkBase(w, r.FormValue("work_base_id"))
	if !ok {
		return
	}
	periodRaw := r.FormValue("payroll_period_id")
	if periodRaw == "" {
		periodRaw = r.FormValue("pay_period_id")
	}
	period, ok := h.resolvePeriod(w, periodRaw)
	if !ok {
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.Validation(w, map[string][]string{"file": {"File wajib diunggah."}})
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	switch ext {
	case ".bin", ".dat":
		var res attImportResult
		err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
			var err error
			res, err = h.withDB(tx).importAttendanceBin(r, wb.ID, period)
			return err
		})
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Import .bin gagal: "+err.Error())
			return
		}
		httpx.JSON(w, http.StatusOK, httpx.H{"data": res, "message": "Import .bin selesai."})
	case ".xls", ".xlsx":
		var res attImportResult
		err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
			var err error
			res, err = h.withDB(tx).importAttendanceExcel(r, file, wb.ID, period)
			return err
		})
		if err != nil {
			httpx.Err(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		httpx.JSON(w, http.StatusOK, httpx.H{"data": res, "message": "Import .excel selesai."})
	default:
		httpx.Err(w, http.StatusUnprocessableEntity, "Format file tidak didukung. Gunakan .bin/.dat atau .xls/.xlsx.")
	}
}

type attImportResult struct {
	Inserted int    `json:"inserted"`
	Updated  int    `json:"updated"`
	Skipped  int    `json:"skipped"`
	Mode     string `json:"mode"`
	BatchID  string `json:"batch_id"`
}

type attendanceUpsert struct {
	WorkBaseID  int64
	PayPeriodID int64
	EmployeeID  int64
	Code, Name  string
	Date        string
	Status      string
	CheckIn     string
	CheckOut    string
	ActualIn    string
	ActualOut   string
	Lembur      int
	LM          int
	Late        int
	IsSun       bool
	IsHoliday   bool
	IsSat       bool
	Source      string
	Actor       *auth.User
	BatchID     string
}

func (h *handler) upsertAttendanceRow(u attendanceUpsert) (string, error) {
	existing := struct {
		ID           int64
		UUID         string
		IsHRModified bool
	}{}
	if err := h.deps.DB.Raw(`SELECT id, uuid, is_hr_modified FROM spv_att_snapshoot
		WHERE work_base_id = ? AND employee_id = ? AND date = ?`,
		u.WorkBaseID, u.EmployeeID, u.Date).Scan(&existing).Error; err != nil {
		return "", err
	}
	lemburCalc := math.Round(float64(u.Lembur)/60*100) / 100
	lmCalc := math.Round(float64(u.LM)/60*100) / 100
	event := "CREATE"
	if existing.ID > 0 {
		if existing.IsHRModified {
			return "skip", nil
		}
		err := h.deps.DB.Exec(`UPDATE spv_att_snapshoot SET
			employee_code = ?, name = ?, status = ?, check_in = NULLIF(?, ''), check_out = NULLIF(?, ''),
			actual_in = NULLIF(?, ''), actual_out = NULLIF(?, ''), late_duration = ?, lembur = ?, lm = ?,
			lembur_calc = ?, lm_calc = ?, is_sun = ?, is_sat = ?, is_holiday = ?, data_source = ?,
			updated_at = NOW() WHERE id = ?`,
			u.Code, u.Name, u.Status, u.CheckIn, u.CheckOut, u.ActualIn, u.ActualOut,
			u.Late, u.Lembur, u.LM, lemburCalc, lmCalc, u.IsSun, u.IsSat, u.IsHoliday, u.Source, existing.ID).Error
		if err != nil {
			return "", err
		}
		event = "UPDATE"
		if err := h.writeAudit(nil, auditEntry{
			WorkBaseID: u.WorkBaseID, PayPeriodID: &u.PayPeriodID, Actor: u.Actor,
			Action: "UPDATE", Table: "spv_att_snapshoot", RecordID: existing.ID, RecordUUID: existing.UUID,
			BatchID: u.BatchID, Source: u.Source, NewValues: map[string]any{
				"status": u.Status, "lembur": u.Lembur, "lm": u.LM, "data_source": u.Source,
			},
		}); err != nil {
			return "", err
		}
		return "update", nil
	}
	uuid := newUUID()
	err := h.deps.DB.Exec(`INSERT INTO spv_att_snapshoot
		(uuid, work_base_id, pay_period_id, employee_id, employee_code, name, date, status,
		 check_in, check_out, actual_in, actual_out, late_duration, lembur, lm, lembur_calc, lm_calc,
		 is_sun, is_sat, is_holiday, data_source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''),
		 ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuid, u.WorkBaseID, u.PayPeriodID, u.EmployeeID, u.Code, u.Name, u.Date, u.Status,
		u.CheckIn, u.CheckOut, u.ActualIn, u.ActualOut, u.Late, u.Lembur, u.LM, lemburCalc, lmCalc,
		u.IsSun, u.IsSat, u.IsHoliday, u.Source).Error
	if err != nil {
		return "", err
	}
	var id int64
	_ = h.deps.DB.Raw(`SELECT id FROM spv_att_snapshoot WHERE uuid = ?`, uuid).Scan(&id).Error
	if err := h.writeAudit(nil, auditEntry{
		WorkBaseID: u.WorkBaseID, PayPeriodID: &u.PayPeriodID, Actor: u.Actor,
		Action: event, Table: "spv_att_snapshoot", RecordID: id, RecordUUID: uuid,
		BatchID: u.BatchID, Source: u.Source, NewValues: map[string]any{
			"employee_id": u.EmployeeID, "date": u.Date, "status": u.Status,
			"lembur": u.Lembur, "lm": u.LM, "data_source": u.Source,
		},
	}); err != nil {
		return "", err
	}
	return "insert", nil
}

type attRosterRow struct {
	EmployeeID int64
	Date       string
	WorkStart  sql.NullString `gorm:"column:work_hour_start"`
	WorkEnd    sql.NullString `gorm:"column:work_hour_end"`
	IsSun      bool
	IsHoliday  bool
	IsSat      bool
}

func (h *handler) scopeRosters(workBaseID, periodID int64) map[string]attRosterRow {
	var rosters []attRosterRow
	_ = h.deps.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		work_hour_start, work_hour_end, is_sun, is_holiday, is_sat
		FROM spv_schedule_roster
		WHERE work_base_id = ? AND pay_period_id = ? AND deleted_at IS NULL`,
		workBaseID, periodID).Scan(&rosters).Error
	out := map[string]attRosterRow{}
	for _, rr := range rosters {
		out[fmt.Sprintf("%d|%s", rr.EmployeeID, rr.Date)] = rr
	}
	return out
}

func (h *handler) importAttendanceBin(r *http.Request, workBaseID int64, period payPeriod) (attImportResult, error) {
	res := attImportResult{Mode: "bin", BatchID: newUUID()}
	type member struct {
		EmployeeID   int64
		EmployeeCode string
		Name         string
	}
	var members []member
	if err := h.deps.DB.Raw(`SELECT employee_id, COALESCE(employee_code,'') AS employee_code, name
		FROM spv_employee WHERE work_base_id = ? AND pay_period_id = ? AND deleted_at IS NULL
		ORDER BY name`, workBaseID, period.ID).Scan(&members).Error; err != nil {
		return res, err
	}
	if len(members) == 0 {
		return res, nil
	}
	rosters := h.scopeRosters(workBaseID, period.ID)
	ids := make([]int64, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.EmployeeID)
	}
	type prepRow struct {
		EmployeeID  int64
		Date        string
		CheckIn     sql.NullString
		CheckOut    sql.NullString
		Overtime    int
		LM          int
		LateMinutes int
		Status      sql.NullString
	}
	var preps []prepRow
	_ = h.deps.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
		check_in, check_out, COALESCE(overtime,0) AS overtime, COALESCE(lm,0) AS lm,
		COALESCE(late_minutes,0) AS late_minutes, status
		FROM att_prepares
		WHERE deleted_at IS NULL AND employee_id IN ? AND date BETWEEN ? AND ?`,
		ids, period.Start(), period.End()).Scan(&preps).Error
	prepByKey := map[string]prepRow{}
	for _, p := range preps {
		prepByKey[fmt.Sprintf("%d|%s", p.EmployeeID, p.Date)] = p
	}
	start, err1 := time.Parse("2006-01-02", period.Start())
	end, err2 := time.Parse("2006-01-02", period.End())
	if err1 != nil || err2 != nil {
		return res, fmt.Errorf("tanggal periode tidak valid")
	}
	actor := actorFrom(r)
	for _, m := range members {
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			dateStr := d.Format("2006-01-02")
			key := fmt.Sprintf("%d|%s", m.EmployeeID, dateStr)
			rr := rosters[key]
			pp := prepByKey[key]
			status, lembur, lm, late := applySupervisorAttendanceRules(prepareInput{
				CheckIn: pp.CheckIn.String, CheckOut: pp.CheckOut.String,
				Overtime: pp.Overtime, LM: pp.LM, LateMinutes: pp.LateMinutes, Status: pp.Status.String,
			}, rosterInput{
				WorkStart: derefSQL(rr.WorkStart), WorkEnd: derefSQL(rr.WorkEnd),
				IsSun: rr.IsSun, IsHoliday: rr.IsHoliday, IsSat: rr.IsSat,
			})
			actualStart, actualEnd := "", ""
			if rr.WorkStart.Valid && rr.WorkStart.String != "" {
				actualStart = dateStr + " " + normalizeTimeHHMM(rr.WorkStart.String) + ":00"
			}
			if rr.WorkEnd.Valid && rr.WorkEnd.String != "" {
				actualEnd = dateStr + " " + normalizeTimeHHMM(rr.WorkEnd.String) + ":00"
			}
			outcome, err := h.upsertAttendanceRow(attendanceUpsert{
				WorkBaseID: workBaseID, PayPeriodID: period.ID, EmployeeID: m.EmployeeID,
				Code: m.EmployeeCode, Name: m.Name, Date: dateStr, Status: status,
				CheckIn: pp.CheckIn.String, CheckOut: pp.CheckOut.String,
				ActualIn: actualStart, ActualOut: actualEnd,
				Lembur: lembur, LM: lm, Late: late,
				IsSun: rr.IsSun, IsHoliday: rr.IsHoliday, IsSat: rr.IsSat,
				Source: "core", Actor: actor, BatchID: res.BatchID,
			})
			if err != nil {
				return res, err
			}
			switch outcome {
			case "insert":
				res.Inserted++
			case "update":
				res.Updated++
			default:
				res.Skipped++
			}
		}
	}
	_ = h.writeAudit(nil, auditEntry{
		WorkBaseID: workBaseID, PayPeriodID: &period.ID, Actor: actor, Action: "IMPORT",
		Table: "spv_att_snapshoot", BatchID: res.BatchID, Source: "bin", NewValues: map[string]any{
			"inserted": res.Inserted, "updated": res.Updated, "skipped": res.Skipped,
		},
	})
	return res, nil
}

func derefSQL(v sql.NullString) string {
	if v.Valid {
		return v.String
	}
	return ""
}

func (h *handler) importAttendanceExcel(r *http.Request, file io.Reader, workBaseID int64, period payPeriod) (attImportResult, error) {
	res := attImportResult{Mode: "excel", BatchID: newUUID()}
	f, err := excelize.OpenReader(file)
	if err != nil {
		return res, fmt.Errorf("File Excel tidak valid.")
	}
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return res, fmt.Errorf("File Excel kosong.")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return res, fmt.Errorf("Gagal membaca Excel.")
	}
	punches := normalizeScanFormat(rows)
	if len(punches) == 0 {
		return res, fmt.Errorf("Tidak ada scan yang dikenali di file Excel.")
	}
	type member struct {
		EmployeeID   int64
		EmployeeCode string
		Name         string
		NIP          string
	}
	var members []member
	if err := h.deps.DB.Raw(`SELECT employee_id, COALESCE(employee_code,'') AS employee_code,
		name, COALESCE(nip,'') AS nip
		FROM spv_employee WHERE work_base_id = ? AND pay_period_id = ? AND deleted_at IS NULL`, workBaseID, period.ID).Scan(&members).Error; err != nil {
		return res, err
	}
	byPin := map[string]member{}
	for _, m := range members {
		if m.NIP != "" {
			byPin[m.NIP] = m
		}
		if m.EmployeeCode != "" {
			byPin[m.EmployeeCode] = m
		}
	}
	type dayScans struct {
		member member
		date   string
		first  string
		last   string
	}
	agg := map[string]*dayScans{}
	order := []string{}
	for _, p := range punches {
		m, ok := byPin[p.Pin]
		if !ok {
			continue
		}
		if p.Date < period.Start() || p.Date > period.End() {
			continue
		}
		key := fmt.Sprintf("%d|%s", m.EmployeeID, p.Date)
		d, ok := agg[key]
		if !ok {
			d = &dayScans{member: m, date: p.Date, first: p.Time, last: p.Time}
			agg[key] = d
			order = append(order, key)
		}
		if p.Time < d.first {
			d.first = p.Time
		}
		if p.Time > d.last {
			d.last = p.Time
		}
	}
	rosters := h.scopeRosters(workBaseID, period.ID)
	actor := actorFrom(r)
	importedKeys := map[string]bool{}
	for _, key := range order {
		d := agg[key]
		importedKeys[key] = true
		rr := rosters[key]
		dateStr := d.date
		checkIn := dateStr + " " + d.first + ":00"
		checkOut := ""
		if d.last != d.first {
			checkOut = dateStr + " " + d.last + ":00"
		}
		actualStart, actualEnd := "", ""
		if rr.WorkStart.Valid && rr.WorkStart.String != "" {
			actualStart = dateStr + " " + normalizeTimeHHMM(rr.WorkStart.String) + ":00"
		}
		if rr.WorkEnd.Valid && rr.WorkEnd.String != "" {
			actualEnd = dateStr + " " + normalizeTimeHHMM(rr.WorkEnd.String) + ":00"
		}
		outcome, err := h.upsertAttendanceRow(attendanceUpsert{
			WorkBaseID: workBaseID, PayPeriodID: period.ID, EmployeeID: d.member.EmployeeID,
			Code: d.member.EmployeeCode, Name: d.member.Name, Date: dateStr, Status: "present",
			CheckIn: checkIn, CheckOut: checkOut, ActualIn: actualStart, ActualOut: actualEnd,
			IsSun: rr.IsSun, IsHoliday: rr.IsHoliday, IsSat: rr.IsSat,
			Source: "excel", Actor: actor, BatchID: res.BatchID,
		})
		if err != nil {
			return res, err
		}
		switch outcome {
		case "insert":
			res.Inserted++
		case "update":
			res.Updated++
		default:
			res.Skipped++
		}
	}
	// Baris scope (work_base+periode) yang tidak ada di file Excel → absent,
	// kecuali baris yang sudah diubah HR.
	for _, m := range members {
		var existing []struct {
			ID           int64
			Date         string
			IsHRModified bool
		}
		_ = h.deps.DB.Raw(`SELECT id, DATE_FORMAT(date,'%Y-%m-%d') AS date, is_hr_modified
			FROM spv_att_snapshoot
			WHERE work_base_id = ? AND pay_period_id = ? AND employee_id = ? AND deleted_at IS NULL`,
			workBaseID, period.ID, m.EmployeeID).Scan(&existing).Error
		for _, e := range existing {
			if e.IsHRModified {
				continue
			}
			if importedKeys[fmt.Sprintf("%d|%s", m.EmployeeID, e.Date)] {
				continue
			}
			if err := h.deps.DB.Exec(`UPDATE spv_att_snapshoot SET status = 'absent',
				check_in = NULL, check_out = NULL, lembur = 0, lm = 0, lembur_calc = 0, lm_calc = 0,
				data_source = 'excel', updated_at = NOW() WHERE id = ?`, e.ID).Error; err == nil {
				res.Updated++
			}
		}
	}
	_ = h.writeAudit(nil, auditEntry{
		WorkBaseID: workBaseID, PayPeriodID: &period.ID, Actor: actor, Action: "IMPORT",
		Table: "spv_att_snapshoot", BatchID: res.BatchID, Source: "excel", NewValues: map[string]any{
			"inserted": res.Inserted, "updated": res.Updated, "skipped": res.Skipped,
		},
	})
	return res, nil
}
