package supervisor

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type pullScope struct {
	WorkBaseID  int64
	PayPeriodID int64
}

type pullResult struct {
	BatchID  string `json:"batch_id"`
	Inserted int    `json:"inserted"`
	Updated  int    `json:"updated"`
	Skipped  int    `json:"skipped"`
}

func mergeDecision(existingIsHRModified bool, exists bool) string {
	if !exists {
		return "insert"
	}
	if existingIsHRModified {
		return "skip"
	}
	return "update"
}

type syncMember struct {
	EmployeeID  int64  `gorm:"column:employee_id"`
	EmployeeCode string `gorm:"column:employee_code"`
	NIP         string `gorm:"column:nip"`
	Name        string `gorm:"column:name"`
	GroupsJSON  string `gorm:"column:groups_json"`
	SalaryJSON  string `gorm:"column:salary_json"`
}

type syncHistory struct {
	DepartmentID     sql.NullInt64  `gorm:"column:department_id"`
	DepartmentName   sql.NullString `gorm:"column:department_name"`
	PositionID       sql.NullInt64  `gorm:"column:position_id"`
	PositionName     sql.NullString `gorm:"column:position_name"`
	EmploymentStatus sql.NullString `gorm:"column:employment_status"`
	ContractType     sql.NullString `gorm:"column:contract_type"`
	StartDate        sql.NullString `gorm:"column:start_date"`
}

type syncProfile struct {
	Gender           string         `gorm:"column:gender"`
	BankName         sql.NullString `gorm:"column:bank_name"`
	BankAccountNo    sql.NullString `gorm:"column:bank_account_number"`
	BankAccountName  sql.NullString `gorm:"column:bank_account_name"`
	NPWP             sql.NullString `gorm:"column:npwp"`
	PTKP             sql.NullString `gorm:"column:ptkp"`
}

type syncContract struct {
	ID             int64          `gorm:"column:id"`
	ContractNumber sql.NullString `gorm:"column:contract_number"`
	ContractType   sql.NullString `gorm:"column:contract_type"`
	Status         sql.NullString `gorm:"column:status"`
	StartDate      sql.NullString `gorm:"column:start_date"`
	EndDate        sql.NullString `gorm:"column:end_date"`
	IsLatest       bool           `gorm:"column:is_latest"`
	Notes          sql.NullString `gorm:"column:notes"`
}

type salarySnapshotLite struct {
	Components []struct {
		Code    string  `json:"code"`
		Nominal float64 `json:"nominal"`
	} `json:"components"`
	Segments []struct {
		Components []struct {
			Code    string  `json:"code"`
			Nominal float64 `json:"nominal"`
		} `json:"components"`
	} `json:"segments"`
}

func parseGroupCodes(raw string) (string, string) {
	if strings.TrimSpace(raw) == "" {
		return "", ""
	}
	var groups []struct {
		Code  string `json:"code"`
		Name  string `json:"name"`
		Label string `json:"label"`
	}
	if err := json.Unmarshal([]byte(raw), &groups); err != nil || len(groups) == 0 {
		return "", ""
	}
	codes := make([]string, 0, len(groups))
	name := ""
	for _, g := range groups {
		if g.Code != "" {
			codes = append(codes, g.Code)
		}
		if name == "" {
			if g.Name != "" {
				name = g.Name
			} else {
				name = g.Label
			}
		}
	}
	return strings.Join(codes, ","), name
}

func parseSalaryValues(raw string) (gajiPokok, premi, tjMasaKerja, tunjangan float64) {
	if strings.TrimSpace(raw) == "" {
		return 0, 0, 0, 0
	}
	var snap salarySnapshotLite
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return 0, 0, 0, 0
	}
	comps := snap.Components
	if len(comps) == 0 && len(snap.Segments) > 0 {
		comps = snap.Segments[len(snap.Segments)-1].Components
	}
	for _, c := range comps {
		switch strings.ToUpper(c.Code) {
		case "GAJI_POKOK":
			gajiPokok = c.Nominal
		case "PREMI":
			premi = c.Nominal
		case "TUNJANGAN_MASA_KERJA":
			tjMasaKerja = c.Nominal
		case "TUNJANGAN":
			tunjangan = c.Nominal
		}
	}
	return
}

func (h *handler) pullScope(ctx context.Context, tx *gorm.DB, scope pullScope, source string, actor *auth.User) (pullResult, error) {
	res := pullResult{BatchID: newUUID()}
	var period payPeriod
	if err := tx.Table("pay_periods").
		Select("id, name, period_year, period_month, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date, is_split").
		Where("id = ? AND deleted_at IS NULL", scope.PayPeriodID).Take(&period).Error; err != nil {
		return res, fmt.Errorf("periode tidak ditemukan: %w", err)
	}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}

	var members []syncMember
	if err := tx.Raw(`SELECT m.employee_id,
			e.employee_code, COALESCE(e.nip,'') AS nip, e.name,
			COALESCE(CAST(m.`+"`groups`"+` AS CHAR),'') AS groups_json,
			COALESCE(CAST(m.salary_snapshot AS CHAR),'') AS salary_json
		FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		WHERE m.pay_period_id = ? AND m.work_base_id = ?
		ORDER BY e.no_urut, e.name`, scope.PayPeriodID, scope.WorkBaseID).Scan(&members).Error; err != nil {
		return res, err
	}

	// 1) spv_wp_shift (work pattern + shift) + roster + employee/contract + leave.
	if err := h.pullWpShift(tx, scope, &res, actor, source); err != nil {
		return res, err
	}
	for _, m := range members {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if err := h.pullEmployee(tx, scope, period, m, &res, actor, source); err != nil {
			return res, err
		}
		if err := h.pullContracts(tx, scope, m, &res, actor, source); err != nil {
			return res, err
		}
	}
	if err := h.pullRoster(tx, scope, period, members, &res, actor, source); err != nil {
		return res, err
	}
	if err := h.pullLeave(tx, scope, period, members, &res, actor, source); err != nil {
		return res, err
	}

	payPeriodID := scope.PayPeriodID
	if err := h.writeAudit(tx, auditEntry{
		WorkBaseID:  scope.WorkBaseID,
		PayPeriodID: &payPeriodID,
		Actor:       actor,
		Action:      "PULL",
		Table:       "spv_batch",
		BatchID:     res.BatchID,
		Source:      source,
		NewValues: map[string]any{
			"inserted": res.Inserted,
			"updated":  res.Updated,
			"skipped":  res.Skipped,
		},
	}); err != nil {
		return res, err
	}
	return res, nil
}

func (h *handler) pullEmployee(tx *gorm.DB, scope pullScope, period payPeriod, m syncMember, res *pullResult, actor *auth.User, source string) error {
	var hist syncHistory
	_ = tx.Raw(`SELECT wh.department_id, d.name AS department_name,
			wh.position_id, p.name AS position_name,
			wh.employment_status, wh.contract_type,
			DATE_FORMAT(wh.start_date, '%Y-%m-%d') AS start_date
		FROM employee_work_histories wh
		LEFT JOIN departments d ON d.id = wh.department_id
		LEFT JOIN positions p ON p.id = wh.position_id
		WHERE wh.employee_id = ? AND wh.deleted_at IS NULL AND wh.work_base_id = ?
		  AND wh.start_date <= ?
		  AND (COALESCE(wh.actual_end, wh.end_date) IS NULL
		       OR COALESCE(wh.actual_end, wh.end_date) >= DATE_ADD(?, INTERVAL 1 DAY))
		ORDER BY wh.start_date DESC, wh.id DESC LIMIT 1`,
		m.EmployeeID, scope.WorkBaseID, period.End(), period.Start()).Scan(&hist).Error

	var joinDate sql.NullString
	_ = tx.Raw(`SELECT DATE_FORMAT(MIN(start_date), '%Y-%m-%d')
		FROM employee_work_histories WHERE employee_id = ? AND deleted_at IS NULL`, m.EmployeeID).Scan(&joinDate).Error

	var prof syncProfile
	_ = tx.Raw(`SELECT COALESCE(gender,'') AS gender, bank_name, bank_account_number,
			bank_account_name, npwp, ptkp
		FROM employee_profiles WHERE employee_id = ? AND deleted_at IS NULL
		ORDER BY id DESC LIMIT 1`, m.EmployeeID).Scan(&prof).Error

	var contractStatus sql.NullString
	_ = tx.Raw(`SELECT status FROM employee_contracts
		WHERE employee_id = ? AND deleted_at IS NULL
		ORDER BY is_latest DESC, end_date DESC, id DESC LIMIT 1`, m.EmployeeID).Scan(&contractStatus).Error
	if !contractStatus.Valid || contractStatus.String == "" {
		contractStatus = hist.ContractType
	}

	groupCode, groupName := parseGroupCodes(m.GroupsJSON)
	gajiPokok, premi, tjMasa, tunjangan := parseSalaryValues(m.SalaryJSON)

	existing := struct {
		ID           int64
		UUID         string
		IsHRModified bool
	}{}
	err := tx.Raw(`SELECT id, uuid, is_hr_modified FROM spv_employee
		WHERE work_base_id = ? AND pay_period_id = ? AND employee_id = ?`,
		scope.WorkBaseID, scope.PayPeriodID, m.EmployeeID).Scan(&existing).Error
	if err != nil {
		return err
	}
	exists := existing.ID > 0
	decision := mergeDecision(existing.IsHRModified, exists)
	newMap := map[string]any{
		"employee_code": m.EmployeeCode, "nip": m.NIP, "name": m.Name,
		"department_name": hist.DepartmentName.String, "position_name": hist.PositionName.String,
		"employment_status": hist.EmploymentStatus.String, "contract_status": contractStatus.String,
		"join_date": joinDate.String, "gender": prof.Gender,
		"bank_name": prof.BankName.String, "bank_account_number": prof.BankAccountNo.String,
		"bank_account_name": prof.BankAccountName.String, "npwp": prof.NPWP.String, "ptkp": prof.PTKP.String,
		"group_code": groupCode, "group_name": groupName, "group_component": m.GroupsJSON,
		"gaji_pokok": gajiPokok, "premi": premi, "tj_masa_kerja": tjMasa, "tunjangan": tunjangan,
	}
	switch decision {
	case "skip":
		res.Skipped++
		return nil
	case "update":
		if err := tx.Exec(`UPDATE spv_employee SET
			employee_code=?, nip=?, name=?, department_id=?, department_name=?, position_id=?, position_name=?,
			join_date=NULLIF(?, ''), employment_status=?, contract_status=?, gender=?,
			bank_name=NULLIF(?, ''), bank_account_number=NULLIF(?, ''), bank_account_name=NULLIF(?, ''),
			npwp=NULLIF(?, ''), ptkp=NULLIF(?, ''), group_code=NULLIF(?, ''), group_name=NULLIF(?, ''),
			group_component=NULLIF(?, ''), gaji_pokok=?, premi=?, tj_masa_kerja=?, tunjangan=?,
			updated_at=NOW()
			WHERE id = ?`,
			m.EmployeeCode, m.NIP, m.Name, nullInt(hist.DepartmentID), nullStr(hist.DepartmentName), nullInt(hist.PositionID), nullStr(hist.PositionName),
			joinDate.String, hist.EmploymentStatus.String, contractStatus.String, prof.Gender,
			prof.BankName.String, prof.BankAccountNo.String, prof.BankAccountName.String,
			prof.NPWP.String, prof.PTKP.String, groupCode, groupName, m.GroupsJSON,
			gajiPokok, premi, tjMasa, tunjangan, existing.ID).Error; err != nil {
			return err
		}
		res.Updated++
		return h.writeAudit(tx, auditEntry{
			WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
			Action: "UPDATE", Table: "spv_employee", RecordID: existing.ID, RecordUUID: existing.UUID,
			BatchID: res.BatchID, Source: source, NewValues: newMap,
		})
	default:
		u := newUUID()
		if err := tx.Exec(`INSERT INTO spv_employee
			(uuid, work_base_id, pay_period_id, employee_id, employee_code, nip, name,
			 department_id, department_name, position_id, position_name, join_date, employment_status,
			 contract_status, gender, bank_name, bank_account_number, bank_account_name, npwp, ptkp,
			 group_code, group_name, group_component, gaji_pokok, premi, tj_masa_kerja, tunjangan,
			 created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''),
			 NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''),
			 ?, ?, ?, ?, NOW(), NOW())`,
			u, scope.WorkBaseID, scope.PayPeriodID, m.EmployeeID, m.EmployeeCode, m.NIP, m.Name,
			nullInt(hist.DepartmentID), nullStr(hist.DepartmentName), nullInt(hist.PositionID), nullStr(hist.PositionName),
			joinDate.String, hist.EmploymentStatus.String, contractStatus.String, prof.Gender,
			prof.BankName.String, prof.BankAccountNo.String, prof.BankAccountName.String,
			prof.NPWP.String, prof.PTKP.String, groupCode, groupName, m.GroupsJSON,
			gajiPokok, premi, tjMasa, tunjangan).Error; err != nil {
			return err
		}
		var id int64
		_ = tx.Raw(`SELECT id FROM spv_employee WHERE uuid = ?`, u).Scan(&id).Error
		res.Inserted++
		return h.writeAudit(tx, auditEntry{
			WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
			Action: "CREATE", Table: "spv_employee", RecordID: id, RecordUUID: u,
			BatchID: res.BatchID, Source: source, NewValues: newMap,
		})
	}
}

func (h *handler) pullContracts(tx *gorm.DB, scope pullScope, m syncMember, res *pullResult, actor *auth.User, source string) error {
	var rows []syncContract
	if err := tx.Raw(`SELECT id, contract_number, contract_type, status,
			DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date,
			is_latest, notes
		FROM employee_contracts WHERE employee_id = ? AND deleted_at IS NULL
		ORDER BY start_date, id`, m.EmployeeID).Scan(&rows).Error; err != nil {
		return err
	}
	for _, c := range rows {
		existing := struct {
			ID           int64
			UUID         string
			IsHRModified bool
		}{}
		if err := tx.Raw(`SELECT id, uuid, is_hr_modified FROM spv_employee_contract
			WHERE work_base_id = ? AND source_contract_id = ?`,
			scope.WorkBaseID, c.ID).Scan(&existing).Error; err != nil {
			return err
		}
		exists := existing.ID > 0
		decision := mergeDecision(existing.IsHRModified, exists)
		newMap := map[string]any{
			"contract_number": c.ContractNumber.String, "contract_type": c.ContractType.String,
			"contract_status": c.Status.String, "start_date": c.StartDate.String,
			"end_date": c.EndDate.String, "is_latest": c.IsLatest, "notes": c.Notes.String,
		}
		switch decision {
		case "skip":
			res.Skipped++
		case "update":
			if err := tx.Exec(`UPDATE spv_employee_contract SET
				employee_code=?, name=?, contract_number=NULLIF(?, ''), contract_type=?, contract_status=?,
				start_date=NULLIF(?, ''), end_date=NULLIF(?, ''), is_latest=?, notes=?, updated_at=NOW()
				WHERE id = ?`,
				m.EmployeeCode, m.Name, c.ContractNumber.String, c.ContractType.String, c.Status.String,
				c.StartDate.String, c.EndDate.String, c.IsLatest, c.Notes.String, existing.ID).Error; err != nil {
				return err
			}
			res.Updated++
			if err := h.writeAudit(tx, auditEntry{
				WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
				Action: "UPDATE", Table: "spv_employee_contract", RecordID: existing.ID,
				RecordUUID: existing.UUID, BatchID: res.BatchID, Source: source, NewValues: newMap,
			}); err != nil {
				return err
			}
		case "insert":
			u := newUUID()
			if err := tx.Exec(`INSERT INTO spv_employee_contract
				(uuid, work_base_id, pay_period_id, employee_id, employee_code, name, source_contract_id,
				 contract_number, contract_type, contract_status, start_date, end_date, is_latest, notes,
				 created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, NOW(), NOW())`,
				u, scope.WorkBaseID, scope.PayPeriodID, m.EmployeeID, m.EmployeeCode, m.Name, c.ID,
				c.ContractNumber.String, c.ContractType.String, c.Status.String,
				c.StartDate.String, c.EndDate.String, c.IsLatest, c.Notes.String).Error; err != nil {
				return err
			}
			var id int64
			_ = tx.Raw(`SELECT id FROM spv_employee_contract WHERE uuid = ?`, u).Scan(&id).Error
			res.Inserted++
			if err := h.writeAudit(tx, auditEntry{
				WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
				Action: "CREATE", Table: "spv_employee_contract", RecordID: id, RecordUUID: u,
				BatchID: res.BatchID, Source: source, NewValues: newMap,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

type syncWPShift struct {
	ID               int64          `gorm:"column:id"`
	Code             string         `gorm:"column:code"`
	Name             string         `gorm:"column:name"`
	WorkPatternType  sql.NullString `gorm:"column:work_pattern_type"`
	ExternalCode     sql.NullString `gorm:"column:external_code"`
	WorkHourStart    sql.NullString `gorm:"column:work_hour_start"`
	WorkHourEnd      sql.NullString `gorm:"column:work_hour_end"`
	BreakStart       sql.NullString `gorm:"column:break_start"`
	BreakEnd         sql.NullString `gorm:"column:break_end"`
	IsActive         bool           `gorm:"column:is_active"`
	Details          string         `gorm:"column:details"`
}

func (h *handler) pullWpShift(tx *gorm.DB, scope pullScope, res *pullResult, actor *auth.User, source string) error {
	var shifts []syncWPShift
	if err := tx.Raw(`SELECT id, code, name, NULL AS work_pattern_type, external_code,
			work_hour_start, work_hour_end, NULL AS break_start, NULL AS break_end, is_active,
			'' AS details
		FROM sch_shifts WHERE deleted_at IS NULL ORDER BY code`).Scan(&shifts).Error; err != nil {
		return err
	}
	var patterns []syncWPShift
	if err := tx.Raw(`SELECT id, code, name, employee_type AS work_pattern_type, NULL AS external_code,
			NULL AS work_hour_start, NULL AS work_hour_end, NULL AS break_start, NULL AS break_end,
			is_active, '' AS details
		FROM sch_work_patterns WHERE deleted_at IS NULL ORDER BY code`).Scan(&patterns).Error; err != nil {
		return err
	}
	for i := range patterns {
		type detailRow struct {
			WorkPatternID int64  `json:"work_pattern_id"`
			ShiftID       *int64 `json:"shift_id"`
			Name          string `json:"name"`
			DayNumber     int    `json:"day_number"`
			DayType       string `json:"day_type"`
			IsWorkday     bool   `json:"is_workday"`
			IsHalfDay     bool   `json:"is_half_day"`
		}
		var details []detailRow
		_ = tx.Raw(`SELECT work_pattern_id, shift_id, name, day_number, day_type, is_workday, is_half_day
			FROM sch_work_pattern_details WHERE work_pattern_id = ? ORDER BY day_number, id`, patterns[i].ID).Scan(&details).Error
		b, _ := json.Marshal(details)
		patterns[i].Details = string(b)
	}
	for _, recordType := range []string{"shift", "work_pattern"} {
		list := shifts
		if recordType == "work_pattern" {
			list = patterns
		}
		for _, s := range list {
			existing := struct {
				ID           int64
				UUID         string
				IsHRModified bool
			}{}
			if err := tx.Raw(`SELECT id, uuid, is_hr_modified FROM spv_wp_shift
				WHERE work_base_id = ? AND record_type = ? AND code = ?`,
				scope.WorkBaseID, recordType, s.Code).Scan(&existing).Error; err != nil {
				return err
			}
			exists := existing.ID > 0
			decision := mergeDecision(existing.IsHRModified, exists)
			newMap := map[string]any{
				"record_type": recordType, "code": s.Code, "name": s.Name,
				"work_pattern_type": s.WorkPatternType.String, "external_code": s.ExternalCode.String,
				"work_hour_start": s.WorkHourStart.String, "work_hour_end": s.WorkHourEnd.String,
				"details": s.Details, "is_active": s.IsActive,
			}
			switch decision {
			case "skip":
				res.Skipped++
			case "update":
				if err := tx.Exec(`UPDATE spv_wp_shift SET source_id=?, name=?, work_pattern_type=?,
					external_code=NULLIF(?, ''), work_hour_start=NULLIF(?, ''), work_hour_end=NULLIF(?, ''),
					break_start=NULLIF(?, ''), break_end=NULLIF(?, ''), details=NULLIF(?, ''),
					is_active=?, updated_at=NOW() WHERE id = ?`,
					s.ID, s.Name, s.WorkPatternType.String, s.ExternalCode.String,
					s.WorkHourStart.String, s.WorkHourEnd.String, s.BreakStart.String, s.BreakEnd.String,
					s.Details, s.IsActive, existing.ID).Error; err != nil {
					return err
				}
				res.Updated++
				if err := h.writeAudit(tx, auditEntry{
					WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
					Action: "UPDATE", Table: "spv_wp_shift", RecordID: existing.ID, RecordUUID: existing.UUID,
					BatchID: res.BatchID, Source: source, NewValues: newMap,
				}); err != nil {
					return err
				}
			case "insert":
				u := newUUID()
				if err := tx.Exec(`INSERT INTO spv_wp_shift
					(uuid, work_base_id, record_type, source_id, code, name, work_pattern_type,
					 external_code, work_hour_start, work_hour_end, break_start, break_end, details,
					 is_active, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''),
					 NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, NOW(), NOW())`,
					u, scope.WorkBaseID, recordType, s.ID, s.Code, s.Name, s.WorkPatternType.String,
					s.ExternalCode.String, s.WorkHourStart.String, s.WorkHourEnd.String,
					s.BreakStart.String, s.BreakEnd.String, s.Details, s.IsActive).Error; err != nil {
					return err
				}
				var id int64
				_ = tx.Raw(`SELECT id FROM spv_wp_shift WHERE uuid = ?`, u).Scan(&id).Error
				res.Inserted++
				if err := h.writeAudit(tx, auditEntry{
					WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
					Action: "CREATE", Table: "spv_wp_shift", RecordID: id, RecordUUID: u,
					BatchID: res.BatchID, Source: source, NewValues: newMap,
				}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type syncRoster struct {
	ID               int64          `gorm:"column:id"`
	EmployeeID       int64          `gorm:"column:employee_id"`
	ShiftID          sql.NullInt64  `gorm:"column:shift_id"`
	WorkPatternID    sql.NullInt64  `gorm:"column:work_pattern_id"`
	Date             string         `gorm:"column:date"`
	ShiftCode        sql.NullString `gorm:"column:shift_code"`
	WorkPatternType  sql.NullString `gorm:"column:work_pattern_type"`
	ExternalCode     sql.NullString `gorm:"column:external_code"`
	ShiftExternal    sql.NullString `gorm:"column:shift_external_code"`
	WorkHourStart    sql.NullString `gorm:"column:work_hour_start"`
	WorkHourEnd      sql.NullString `gorm:"column:work_hour_end"`
	WorkPatternCode  sql.NullString `gorm:"column:work_pattern_code"`
	IsHoliday        bool           `gorm:"column:is_holiday"`
	IsSat            bool           `gorm:"column:is_sat"`
	IsSun            bool           `gorm:"column:is_sun"`
	IsHalfDay        bool           `gorm:"column:is_half_day"`
}

func timeHHMM(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	s := strings.TrimSpace(v.String)
	if len(s) >= 5 {
		return s[:5]
	}
	return s
}

func (h *handler) pullRoster(tx *gorm.DB, scope pullScope, period payPeriod, members []syncMember, res *pullResult, actor *auth.User, source string) error {
	if len(members) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(members))
	byID := map[int64]syncMember{}
	for _, m := range members {
		ids = append(ids, m.EmployeeID)
		byID[m.EmployeeID] = m
	}
	var rows []syncRoster
	if err := tx.Raw(`SELECT r.id, r.employee_id, r.shift_id, r.work_pattern_id,
			DATE_FORMAT(r.date, '%Y-%m-%d') AS date, r.shift_code, r.work_pattern_type, r.external_code,
			s.external_code AS shift_external_code,
			s.work_hour_start, s.work_hour_end, wp.code AS work_pattern_code,
			r.is_holiday, r.is_sat, r.is_sun, r.is_half_day
		FROM sch_employee_shift_rosters r
		LEFT JOIN sch_shifts s ON s.id = r.shift_id
		LEFT JOIN sch_work_patterns wp ON wp.id = r.work_pattern_id
		WHERE r.deleted_at IS NULL AND r.employee_id IN ?
		  AND r.date BETWEEN ? AND ?
		ORDER BY r.date, r.employee_id`, ids, period.Start(), period.End()).Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		m := byID[r.EmployeeID]
		ext := r.ExternalCode.String
		if ext == "" {
			ext = r.ShiftExternal.String
		}
		origStart, origEnd := timeHHMM(r.WorkHourStart), timeHHMM(r.WorkHourEnd)
		dateObj, _ := time.Parse("2006-01-02", r.Date)
		start, end, remapped := remapShift(ext, dateObj, origStart, origEnd)
		existing := struct {
			ID           int64
			UUID         string
			IsHRModified bool
		}{}
		if err := tx.Raw(`SELECT id, uuid, is_hr_modified FROM spv_schedule_roster
			WHERE work_base_id = ? AND employee_id = ? AND date = ?`,
			scope.WorkBaseID, r.EmployeeID, r.Date).Scan(&existing).Error; err != nil {
			return err
		}
		exists := existing.ID > 0
		decision := mergeDecision(existing.IsHRModified, exists)
		newMap := map[string]any{
			"date": r.Date, "shift_code": r.ShiftCode.String, "external_code": ext,
			"work_hour_start": start, "work_hour_end": end, "is_remapped": remapped,
			"is_holiday": r.IsHoliday, "is_sat": r.IsSat, "is_sun": r.IsSun,
		}
		isRemapped := 0
		if remapped {
			isRemapped = 1
		}
		switch decision {
		case "skip":
			res.Skipped++
		case "update":
			if err := tx.Exec(`UPDATE spv_schedule_roster SET
				employee_code=?, name=?, work_pattern_id=?, work_pattern_code=?, shift_id=?, shift_code=?,
				external_code=?, original_shift_code=?, original_work_hour_start=NULLIF(?, ''),
				original_work_hour_end=NULLIF(?, ''), work_hour_start=NULLIF(?, ''), work_hour_end=NULLIF(?, ''),
				is_remapped=?, is_sun=?, is_sat=?, is_holiday=?, is_half_day=?, updated_at=NOW()
				WHERE id = ?`,
				m.EmployeeCode, m.Name, nullInt(r.WorkPatternID), r.WorkPatternCode.String,
				nullInt(r.ShiftID), r.ShiftCode.String, ext, r.ShiftCode.String,
				origStart, origEnd, start, end, isRemapped, r.IsSun, r.IsSat, r.IsHoliday, r.IsHalfDay,
				existing.ID).Error; err != nil {
				return err
			}
			res.Updated++
			if err := h.writeAudit(tx, auditEntry{
				WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
				Action: "UPDATE", Table: "spv_schedule_roster", RecordID: existing.ID,
				RecordUUID: existing.UUID, BatchID: res.BatchID, Source: source, NewValues: newMap,
			}); err != nil {
				return err
			}
		case "insert":
			u := newUUID()
			if err := tx.Exec(`INSERT INTO spv_schedule_roster
				(uuid, work_base_id, pay_period_id, employee_id, employee_code, name, date,
				 work_pattern_id, work_pattern_code, shift_id, shift_code, external_code,
				 original_shift_code, original_work_hour_start, original_work_hour_end,
				 work_hour_start, work_hour_end, is_remapped, is_sun, is_sat, is_holiday, is_half_day,
				 source, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''),
				 NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, 'core', NOW(), NOW())`,
				u, scope.WorkBaseID, scope.PayPeriodID, r.EmployeeID, m.EmployeeCode, m.Name, r.Date,
				nullInt(r.WorkPatternID), r.WorkPatternCode.String, nullInt(r.ShiftID), r.ShiftCode.String,
				ext, r.ShiftCode.String, origStart, origEnd, start, end, isRemapped,
				r.IsSun, r.IsSat, r.IsHoliday, r.IsHalfDay).Error; err != nil {
				return err
			}
			var id int64
			_ = tx.Raw(`SELECT id FROM spv_schedule_roster WHERE uuid = ?`, u).Scan(&id).Error
			res.Inserted++
			if err := h.writeAudit(tx, auditEntry{
				WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
				Action: "CREATE", Table: "spv_schedule_roster", RecordID: id, RecordUUID: u,
				BatchID: res.BatchID, Source: source, NewValues: newMap,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

type syncLeave struct {
	ID              int64          `gorm:"column:id"`
	EmployeeID      int64          `gorm:"column:employee_id"`
	LeaveTypeID     sql.NullInt64  `gorm:"column:leave_type_id"`
	LeaveTypeCode   sql.NullString `gorm:"column:leave_type_code"`
	LeaveTypeName   sql.NullString `gorm:"column:leave_type_name"`
	LeavePeriodID   sql.NullInt64  `gorm:"column:leave_period_id"`
	StartDate       sql.NullString `gorm:"column:start_date"`
	EndDate         sql.NullString `gorm:"column:end_date"`
	DaysRequested   float64        `gorm:"column:days_requested"`
	SisaCuti        sql.NullFloat64 `gorm:"column:sisa_cuti"`
	Reason          sql.NullString `gorm:"column:reason"`
	Note            sql.NullString `gorm:"column:note"`
	Status          sql.NullString `gorm:"column:status"`
	ApprovedBy      sql.NullInt64  `gorm:"column:approved_by"`
	ApprovedAt      sql.NullString `gorm:"column:approved_at"`
	RejectionReason sql.NullString `gorm:"column:rejection_reason"`
}

func (h *handler) pullLeave(tx *gorm.DB, scope pullScope, period payPeriod, members []syncMember, res *pullResult, actor *auth.User, source string) error {
	if len(members) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(members))
	byID := map[int64]syncMember{}
	for _, m := range members {
		ids = append(ids, m.EmployeeID)
		byID[m.EmployeeID] = m
	}
	var rows []syncLeave
	if err := tx.Raw(`SELECT lr.id, lr.employee_id, lr.leave_type_id,
			lt.code AS leave_type_code, lt.name AS leave_type_name, lr.leave_period_id,
			DATE_FORMAT(lr.start_date, '%Y-%m-%d') AS start_date,
			DATE_FORMAT(lr.end_date, '%Y-%m-%d') AS end_date,
			COALESCE(lr.days_requested, 0) AS days_requested, lr.sisa_cuti, lr.reason, lr.note,
			lr.status, lr.approved_by, lr.approved_at, lr.rejection_reason
		FROM leave_requests lr
		LEFT JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.deleted_at IS NULL AND lr.employee_id IN ?
		  AND lr.start_date <= ? AND lr.end_date >= ?
		ORDER BY lr.start_date, lr.id`, ids, period.End(), period.Start()).Scan(&rows).Error; err != nil {
		return err
	}
	for _, l := range rows {
		m := byID[l.EmployeeID]
		existing := struct {
			ID           int64
			UUID         string
			IsHRModified bool
		}{}
		if err := tx.Raw(`SELECT id, uuid, is_hr_modified FROM spv_leave_request
			WHERE work_base_id = ? AND source_id = ?`, scope.WorkBaseID, l.ID).Scan(&existing).Error; err != nil {
			return err
		}
		exists := existing.ID > 0
		decision := mergeDecision(existing.IsHRModified, exists)
		newMap := map[string]any{
			"employee_id": l.EmployeeID, "leave_type_code": l.LeaveTypeCode.String,
			"start_date": l.StartDate.String, "end_date": l.EndDate.String,
			"days_requested": l.DaysRequested, "sisa_cuti": l.SisaCuti.Float64,
			"status": l.Status.String,
		}
		switch decision {
		case "skip":
			res.Skipped++
		case "update":
			if err := tx.Exec(`UPDATE spv_leave_request SET
				employee_code=?, name=?, leave_type_id=?, leave_type_code=?, leave_type_name=?,
				leave_period_id=?, start_date=NULLIF(?, ''), end_date=NULLIF(?, ''), days_requested=?,
				sisa_cuti=?, saldo_rekap=?, reason=?, note=?, status=?, approved_by=?, approved_at=?,
				rejection_reason=?, updated_at=NOW() WHERE id = ?`,
				m.EmployeeCode, m.Name, nullInt(l.LeaveTypeID), l.LeaveTypeCode.String, l.LeaveTypeName.String,
				nullInt(l.LeavePeriodID), l.StartDate.String, l.EndDate.String, l.DaysRequested,
				nullFloat(l.SisaCuti), nullFloat(l.SisaCuti), l.Reason.String, l.Note.String, l.Status.String,
				nullInt(l.ApprovedBy), l.ApprovedAt.String, l.RejectionReason.String, existing.ID).Error; err != nil {
				return err
			}
			res.Updated++
			if err := h.writeAudit(tx, auditEntry{
				WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
				Action: "UPDATE", Table: "spv_leave_request", RecordID: existing.ID,
				RecordUUID: existing.UUID, BatchID: res.BatchID, Source: source, NewValues: newMap,
			}); err != nil {
				return err
			}
		case "insert":
			u := newUUID()
			if err := tx.Exec(`INSERT INTO spv_leave_request
				(uuid, work_base_id, leave_period_id, employee_id, employee_code, name,
				 leave_type_id, leave_type_code, leave_type_name, start_date, end_date, days_requested,
				 sisa_cuti, saldo_rekap, reason, note, status, approved_by, approved_at, rejection_reason,
				 source_id, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
				u, scope.WorkBaseID, nullInt(l.LeavePeriodID), l.EmployeeID, m.EmployeeCode, m.Name,
				nullInt(l.LeaveTypeID), l.LeaveTypeCode.String, l.LeaveTypeName.String,
				l.StartDate.String, l.EndDate.String, l.DaysRequested, nullFloat(l.SisaCuti), nullFloat(l.SisaCuti),
				l.Reason.String, l.Note.String, l.Status.String, nullInt(l.ApprovedBy), l.ApprovedAt.String,
				l.RejectionReason.String, l.ID).Error; err != nil {
				return err
			}
			var id int64
			_ = tx.Raw(`SELECT id FROM spv_leave_request WHERE uuid = ?`, u).Scan(&id).Error
			res.Inserted++
			if err := h.writeAudit(tx, auditEntry{
				WorkBaseID: scope.WorkBaseID, PayPeriodID: &scope.PayPeriodID, Actor: actor,
				Action: "CREATE", Table: "spv_leave_request", RecordID: id, RecordUUID: u,
				BatchID: res.BatchID, Source: source, NewValues: newMap,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *handler) updateDataPeriods(w http.ResponseWriter, _ *http.Request) {
	var periods []payPeriod
	if err := h.deps.DB.Table("pay_periods").
		Select("id, name, period_year, period_month, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, is_split").
		Where("deleted_at IS NULL").Order("start_date DESC").Scan(&periods).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat periode: "+err.Error())
		return
	}
	if periods == nil {
		periods = []payPeriod{}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": periods})
}

func (h *handler) updateData(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkBaseID  int64 `json:"work_base_id"`
		PayPeriodID int64 `json:"pay_period_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Data yang dikirim tidak valid.")
		return
	}
	wb, ok := h.resolveWorkBase(w, strconv.FormatInt(body.WorkBaseID, 10))
	if !ok {
		return
	}
	period, ok := h.resolvePeriod(w, strconv.FormatInt(body.PayPeriodID, 10))
	if !ok {
		return
	}
	var res pullResult
	err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		res, err = h.pullScope(r.Context(), tx, pullScope{WorkBaseID: wb.ID, PayPeriodID: period.ID}, "manual", actorFrom(r))
		return err
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		httpx.Err(w, http.StatusInternalServerError, "Tarik data gagal: "+err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": res})
}

func nullInt(v sql.NullInt64) any {
	if !v.Valid {
		return nil
	}
	return v.Int64
}

func nullStr(v sql.NullString) any {
	if !v.Valid || v.String == "" {
		return nil
	}
	return v.String
}

func nullFloat(v sql.NullFloat64) any {
	if !v.Valid {
		return nil
	}
	return v.Float64
}
