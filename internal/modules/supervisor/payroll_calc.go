package supervisor

import (
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/auth"
	payrollread "hris/internal/modules/payroll/readservice"
)

type payrollInput struct {
	FixedDays   float64
	GajiPokok   float64
	Premi       float64
	TjMasaKerja float64
	Tunjangan   float64
	HariKerja   float64
	LemburCount float64
	LMCount     float64
	Groups      []string
	BpjsTk      float64
	BpjsKs      float64
	BpjsPen     float64
	PPh         float64
	Cashbon     float64
	Revisi      float64
}

type payrollRow struct {
	Gaji         float64
	Tunjangan    float64
	TjMasaKerja  float64
	UpahLembur   float64
	PremiHadir   float64
	GajiKotor    float64
	PotKehadiran float64
	Pblt         float64
	GajiBersih   float64
	LM           float64
	LMCount      float64
	LemburCount  float64
	HariKerja    float64
	BpjsTk       float64
	BpjsKs       float64
	BpjsPen      float64
	PPh          float64
	Cashbon      float64
	Revisi       float64
}

func round2Payroll(v float64) float64 {
	return math.Round(v*100) / 100
}

func hasGroup(groups []string, code string) bool {
	for _, g := range groups {
		if strings.EqualFold(strings.TrimSpace(g), code) {
			return true
		}
	}
	return false
}

// calculatePayroll mem-port rumus payroll Supervisor (sama dengan Core).
func calculatePayroll(in payrollInput) payrollRow {
	row := payrollRow{
		HariKerja:   in.HariKerja,
		LemburCount: in.LemburCount,
		LMCount:     in.LMCount,
		BpjsTk:      in.BpjsTk,
		BpjsKs:      in.BpjsKs,
		BpjsPen:     in.BpjsPen,
		PPh:         in.PPh,
		Cashbon:     in.Cashbon,
		Revisi:      in.Revisi,
	}
	fixed := in.FixedDays
	if fixed <= 0 {
		fixed = 25
	}
	row.Gaji = round2Payroll((in.GajiPokok / fixed) * in.HariKerja)
	row.PremiHadir = round2Payroll((in.Premi / fixed) * in.HariKerja)

	hourlyBase := in.GajiPokok + in.TjMasaKerja + in.Tunjangan
	if hasGroup(in.Groups, "GRP-ALLIN") {
		row.UpahLembur = 0
		row.LemburCount = 0
		row.LMCount = 0
	} else {
		if hasGroup(in.Groups, "GRP-SPR") {
			row.LemburCount = 0
		}
		totalJam := row.LemburCount + row.LMCount
		if hourlyBase > 0 && totalJam > 0 {
			row.UpahLembur = math.Ceil((hourlyBase/173)*totalJam/100) * 100
		}
	}

	row.GajiKotor = round2Payroll(row.Gaji + in.Tunjangan + row.UpahLembur + row.PremiHadir + in.Revisi + in.TjMasaKerja)
	missingDays := fixed - in.HariKerja
	if missingDays < 0 {
		missingDays = 0
	}
	row.PotKehadiran = round2Payroll(missingDays * (in.GajiPokok / fixed))

	totalPotongan := in.BpjsTk + in.BpjsKs + in.BpjsPen + in.PPh + in.Cashbon
	before := row.GajiKotor - totalPotongan
	rounded := math.Ceil(before/100) * 100
	row.Pblt = round2Payroll(rounded - before)
	row.GajiBersih = rounded
	return row
}

type hkInput struct {
	FixedDays   float64
	PeriodStart string
	PeriodEnd   string
	WorkStart   string
	AttendDates map[string]string // date -> status
	RosterCodes map[string]string // date -> external_code roster
	Holidays    map[string]bool
	UnpaidDays  float64
}

// computeHariKerja mendekati rumus HK Core/legacy: fixedDays dikurangi hari
// absen, hari kerja tanpa record attendance (roster P/S/ML), dan cuti unpaid.
func computeHariKerja(in hkInput) float64 {
	start, err1 := time.Parse("2006-01-02", in.PeriodStart)
	end, err2 := time.Parse("2006-01-02", in.PeriodEnd)
	if err1 != nil || err2 != nil || end.Before(start) {
		return in.FixedDays
	}
	workStart, err := time.Parse("2006-01-02", in.WorkStart)
	if err != nil || workStart.Before(start) {
		workStart = start
	}
	missing := 0.0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		ds := d.Format("2006-01-02")
		if d.Before(workStart) {
			if d.Weekday() != time.Sunday && !in.Holidays[ds] {
				missing++
			}
			continue
		}
		status, hasAtt := in.AttendDates[ds]
		if !hasAtt {
			code := strings.ToUpper(strings.TrimSpace(in.RosterCodes[ds]))
			if code == "P" || code == "S" || code == "ML" {
				missing++
			}
			continue
		}
		if status == "absent" {
			missing++
		}
	}
	hk := in.FixedDays - missing - in.UnpaidDays
	if hk < 0 {
		hk = 0
	}
	return hk
}

type payrollResult struct {
	Count   int `json:"count"`
	Skipped int `json:"skipped"`
}

type payrollMember struct {
	EmployeeID     int64   `gorm:"column:employee_id"`
	EmployeeCode   *string `gorm:"column:employee_code"`
	Name           string  `gorm:"column:name"`
	Gender         *string `gorm:"column:gender"`
	DepartmentName *string `gorm:"column:department_name"`
	PositionName   *string `gorm:"column:position_name"`
	JoinDate       *string `gorm:"column:join_date"`
	BankName       *string `gorm:"column:bank_name"`
	BankAccountNo  *string `gorm:"column:bank_account_number"`
	BankAccountNm  *string `gorm:"column:bank_account_name"`
	GroupCode      *string `gorm:"column:group_code"`
	GroupComponent *string `gorm:"column:group_component"`
	GajiPokok      float64 `gorm:"column:gaji_pokok"`
	Premi          float64 `gorm:"column:premi"`
	TjMasaKerja    float64 `gorm:"column:tj_masa_kerja"`
	Tunjangan      float64 `gorm:"column:tunjangan"`
}

func (h *handler) calculatePayrollScope(tx *gorm.DB, workBaseID, payPeriodID int64, actor *auth.User) (payrollResult, error) {
	res := payrollResult{}
	var period payPeriod
	if err := tx.Table("pay_periods").
		Select("id, name, period_year, period_month, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, is_split").
		Where("id = ? AND deleted_at IS NULL", payPeriodID).Take(&period).Error; err != nil {
		return res, err
	}
	var members []payrollMember
	if err := tx.Raw(`SELECT employee_id, employee_code, name, gender, department_name, position_name,
			join_date, bank_name, bank_account_number, bank_account_name, group_code, group_component,
			gaji_pokok, premi, tj_masa_kerja, tunjangan
		FROM spv_employee WHERE work_base_id = ? AND pay_period_id = ? AND deleted_at IS NULL`,
		workBaseID, payPeriodID).Scan(&members).Error; err != nil {
		return res, err
	}
	fixedDays := payrollread.FixedWorkingDay(tx)
	batchID := newUUID()
	holidays := map[string]bool{}
	var holidayRows []struct {
		Date string `gorm:"column:date"`
	}
	_ = tx.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS date FROM sch_holidays
		WHERE deleted_at IS NULL AND date BETWEEN ? AND ?`, period.Start(), period.End()).Scan(&holidayRows).Error
	for _, hr := range holidayRows {
		holidays[hr.Date] = true
	}
	for _, m := range members {
		var agg struct {
			Present     int     `gorm:"column:present"`
			LemburMin   float64 `gorm:"column:lembur_min"`
			LMMin       float64 `gorm:"column:lm_min"`
			LemburCount float64 `gorm:"column:lembur_count"`
			LMCount     float64 `gorm:"column:lm_count"`
		}
		_ = tx.Raw(`SELECT
				COALESCE(SUM(CASE WHEN status = 'present' THEN 1 ELSE 0 END),0) AS present,
				COALESCE(SUM(lembur),0) AS lembur_min,
				COALESCE(SUM(lm),0) AS lm_min,
				COALESCE(SUM(lembur_calc),0) AS lembur_count,
				COALESCE(SUM(lm_calc),0) AS lm_count
			FROM spv_att_snapshoot
			WHERE work_base_id = ? AND pay_period_id = ? AND employee_id = ? AND deleted_at IS NULL`,
			workBaseID, payPeriodID, m.EmployeeID).Scan(&agg).Error
		groups := strings.Split(derefStr(m.GroupCode), ",")
		attendDates := map[string]string{}
		var attRows []struct {
			Date   string `gorm:"column:date"`
			Status string `gorm:"column:status"`
		}
		_ = tx.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS date, status FROM spv_att_snapshoot
			WHERE work_base_id = ? AND pay_period_id = ? AND employee_id = ? AND deleted_at IS NULL`,
			workBaseID, payPeriodID, m.EmployeeID).Scan(&attRows).Error
		for _, ar := range attRows {
			attendDates[ar.Date] = ar.Status
		}
		rosterCodes := map[string]string{}
		var rosterRows []struct {
			Date string `gorm:"column:date"`
			Code string `gorm:"column:external_code"`
		}
		_ = tx.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS date, COALESCE(external_code,'') AS external_code
			FROM spv_schedule_roster WHERE work_base_id = ? AND pay_period_id = ? AND employee_id = ? AND deleted_at IS NULL`,
			workBaseID, payPeriodID, m.EmployeeID).Scan(&rosterRows).Error
		for _, rr := range rosterRows {
			rosterCodes[rr.Date] = rr.Code
		}
		var unpaid struct {
			Total float64 `gorm:"column:total"`
		}
		_ = tx.Raw(`SELECT COALESCE(SUM(lr.days_requested),0) AS total
			FROM spv_leave_request lr
			JOIN leave_types lt ON lt.code = lr.leave_type_code AND lt.deleted_at IS NULL
			WHERE lr.work_base_id = ? AND lr.employee_id = ? AND lr.deleted_at IS NULL
			  AND lr.status = 'approved' AND COALESCE(lt.is_paid,0) = 0
			  AND lr.start_date <= ? AND lr.end_date >= ?`,
			workBaseID, m.EmployeeID, period.End(), period.Start()).Scan(&unpaid).Error
		workStart := period.Start()
		if jd := derefStr(m.JoinDate); jd != "" && jd > workStart {
			workStart = jd
		}
		hariKerja := computeHariKerja(hkInput{
			FixedDays: float64(fixedDays), PeriodStart: period.Start(), PeriodEnd: period.End(),
			WorkStart: workStart, AttendDates: attendDates, RosterCodes: rosterCodes,
			Holidays: holidays, UnpaidDays: unpaid.Total,
		})
		var bpjsRow struct {
			JHT       float64 `gorm:"column:employee_jht"`
			Kesehatan float64 `gorm:"column:employee_kesehatan"`
			JP        float64 `gorm:"column:employee_jp"`
		}
		_ = tx.Raw(`SELECT COALESCE(employee_jht,0) AS employee_jht,
				COALESCE(employee_kesehatan,0) AS employee_kesehatan,
				COALESCE(employee_jp,0) AS employee_jp
			FROM employee_bpjs WHERE employee_id = ? AND deleted_at IS NULL
			ORDER BY (pay_period_id = ?) DESC, id DESC LIMIT 1`, m.EmployeeID, payPeriodID).Scan(&bpjsRow).Error
		var pphRow struct {
			PPh float64 `gorm:"column:pph_amount"`
		}
		_ = tx.Raw(`SELECT COALESCE(pph_amount,0) AS pph_amount FROM employee_pph
			WHERE employee_id = ? AND pay_period_id = ? AND deleted_at IS NULL
			ORDER BY id DESC LIMIT 1`, m.EmployeeID, payPeriodID).Scan(&pphRow).Error
		row := calculatePayroll(payrollInput{
			FixedDays: float64(fixedDays),
			GajiPokok: m.GajiPokok, Premi: m.Premi, TjMasaKerja: m.TjMasaKerja, Tunjangan: m.Tunjangan,
			HariKerja: hariKerja, LemburCount: agg.LemburCount, LMCount: agg.LMCount, Groups: groups,
			BpjsTk: bpjsRow.JHT, BpjsKs: bpjsRow.Kesehatan, BpjsPen: bpjsRow.JP, PPh: pphRow.PPh,
		})
		existing := struct {
			ID           int64
			UUID         string
			IsHRModified bool
			BpjsTk       float64 `gorm:"column:bpjs_tk"`
			BpjsKs       float64 `gorm:"column:bpjs_ks"`
			BpjsPen      float64 `gorm:"column:bpjs_pen"`
			Pph          float64 `gorm:"column:pph"`
			Cashbon      float64 `gorm:"column:cashbon"`
			Revisi       float64 `gorm:"column:revisi"`
		}{}
		_ = tx.Raw(`SELECT id, uuid, is_hr_modified, bpjs_tk, bpjs_ks, bpjs_pen, pph, cashbon, revisi
			FROM spv_payroll_snapshoot
			WHERE work_base_id = ? AND pay_period_id = ? AND employee_id = ? AND segment = ''`,
			workBaseID, payPeriodID, m.EmployeeID).Scan(&existing).Error
		if existing.ID > 0 && existing.IsHRModified {
			res.Skipped++
			continue
		}
		if existing.ID > 0 {
			// Pertahankan potongan/revisi yang sudah ada (mis. hasil import) saat hitung ulang.
			row = calculatePayroll(payrollInput{
				FixedDays: float64(fixedDays),
				GajiPokok: m.GajiPokok, Premi: m.Premi, TjMasaKerja: m.TjMasaKerja, Tunjangan: m.Tunjangan,
				HariKerja: hariKerja, LemburCount: agg.LemburCount, LMCount: agg.LMCount, Groups: groups,
				BpjsTk: existing.BpjsTk, BpjsKs: existing.BpjsKs, BpjsPen: existing.BpjsPen,
				PPh: existing.Pph, Cashbon: existing.Cashbon, Revisi: existing.Revisi,
			})
		}
		groupCodesJSON := ""
		if m.GroupComponent != nil {
			groupCodesJSON = *m.GroupComponent
		}
		if existing.ID > 0 {
			if err := tx.Exec(`UPDATE spv_payroll_snapshoot SET
				employee_code = ?, employee_name = ?, gender = ?, department_name = ?, position_name = ?,
				join_date = ?, bank_name = ?, bank_account_number = ?, bank_account_name = ?, group_codes = ?,
				gaji_pokok = ?, premi = ?, tj_masa_kerja = ?, tunjangan = ?, hari_kerja = ?, lm = ?,
				lm_count = ?, lembur_count = ?, gaji = ?, upah_lembur = ?, premi_hadir = ?, revisi = ?,
				gaji_kotor = ?, bpjs_tk = ?, bpjs_ks = ?, bpjs_pen = ?, pph = ?, cashbon = ?,
				pot_kehadiran = ?, pblt = ?, gaji_bersih = ?, status = 'draft', updated_at = NOW()
				WHERE id = ?`,
				derefStr(m.EmployeeCode), m.Name, derefStr(m.Gender), derefStr(m.DepartmentName),
				derefStr(m.PositionName), m.JoinDate, derefStr(m.BankName), derefStr(m.BankAccountNo),
				derefStr(m.BankAccountNm), groupCodesJSON, m.GajiPokok, m.Premi, m.TjMasaKerja, m.Tunjangan,
				row.HariKerja, agg.LMMin/60, row.LMCount, row.LemburCount, row.Gaji, row.UpahLembur,
				row.PremiHadir, row.Revisi, row.GajiKotor, row.BpjsTk, row.BpjsKs, row.BpjsPen, row.PPh,
				row.Cashbon, row.PotKehadiran, row.Pblt, row.GajiBersih, existing.ID).Error; err != nil {
				return res, err
			}
			res.Count++
			continue
		}
		u := newUUID()
		if err := tx.Exec(`INSERT INTO spv_payroll_snapshoot
			(uuid, work_base_id, pay_period_id, employee_id, segment, section, group_codes,
			 employee_code, employee_name, gender, department_name, position_name, join_date,
			 bank_name, bank_account_number, bank_account_name,
			 gaji_pokok, premi, tj_masa_kerja, tunjangan, hari_kerja, deduct_day, lm, lm_count, lembur_count,
			 gaji, upah_lembur, premi_hadir, revisi, gaji_kotor,
			 bpjs_tk, bpjs_ks, bpjs_pen, pph, cashbon, pot_kehadiran, pblt, gaji_bersih,
			 status, created_at, updated_at)
			VALUES (?, ?, ?, ?, '', NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?,
			 ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'draft', NOW(), NOW())`,
			u, workBaseID, payPeriodID, m.EmployeeID, groupCodesJSON,
			derefStr(m.EmployeeCode), m.Name, derefStr(m.Gender), derefStr(m.DepartmentName),
			derefStr(m.PositionName), m.JoinDate, derefStr(m.BankName), derefStr(m.BankAccountNo),
			derefStr(m.BankAccountNm), m.GajiPokok, m.Premi, m.TjMasaKerja, m.Tunjangan,
			row.HariKerja, agg.LMMin/60, row.LMCount, row.LemburCount,
			row.Gaji, row.UpahLembur, row.PremiHadir, row.Revisi, row.GajiKotor,
			row.BpjsTk, row.BpjsKs, row.BpjsPen, row.PPh, row.Cashbon, row.PotKehadiran,
			row.Pblt, row.GajiBersih).Error; err != nil {
			return res, err
		}
		res.Count++
	}
	_ = h.writeAudit(tx, auditEntry{
		WorkBaseID: workBaseID, PayPeriodID: &payPeriodID, Actor: actor,
		Action: "CALCULATE", Table: "spv_payroll_snapshoot", BatchID: batchID,
		Source: "calculate", NewValues: map[string]any{"count": res.Count, "skipped": res.Skipped},
	})
	_ = fmt.Sprint
	return res, nil
}
