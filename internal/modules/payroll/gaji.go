package payroll

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
	attendancemodule "hris/internal/modules/attendance"
	bpjsmodule "hris/internal/modules/bpjs"
	employeesmodule "hris/internal/modules/employees"
	leavemodule "hris/internal/modules/leave"
	payrollread "hris/internal/modules/payroll/readservice"
	pphreadservice "hris/internal/modules/pph/readservice"
	schedulemodule "hris/internal/modules/schedule"
)

// ─── Segments & computed rows ─────────────────────────────────────────────

type paySegment struct {
	Key   *string
	Start string
	End   string
	HK    int
}

type payRow struct {
	EmpID        int64
	Segment      *string
	SEG          int
	GajiPokok    float64
	Premi        float64
	Insentif     float64
	TJMasaKerja  float64
	Tunjangan    float64
	HariKerja    int
	Lm           int
	LmCount      int
	LemburCount  int
	Gaji         float64
	UpahLembur   float64
	Revisi       float64
	PremiHadir   float64
	GajiKotor    float64
	BpjsTk       float64
	BpjsKs       float64
	BpjsPen      float64
	Pph          float64
	Cashbon      float64
	Pblt         float64
	GajiBersih   float64
	PotKehadiran float64
	PotonganLain float64
	Components   map[string]float64
}

func resolveSegment(p *PeriodData, requested string) *string {
	if !p.IsSplit {
		return nil
	}
	if requested == "" {
		s := "A"
		return &s
	}
	return &requested
}

func (h *handler) buildSegments(p *PeriodData, segment *string) []paySegment {
	fixed := FixedWorkingDay(h.deps.DB)
	if !p.IsSplit {
		return []paySegment{{Key: nil, Start: p.StartDate, End: p.EndDate, HK: fixed}}
	}
	split := SplitDays(h.deps.DB)
	hkA := split["A"]
	if hkA == 0 {
		hkA = 5
	}
	hkB := split["B"]
	if hkB == 0 {
		hkB = maxInt(0, fixed-hkA)
	}
	segments := []paySegment{
		{Key: strPtr("A"), Start: p.StartDate, End: endOfMonth(p.StartDate), HK: hkA},
		{Key: strPtr("B"), Start: startOfMonth(p.EndDate), End: p.EndDate, HK: hkB},
	}
	if segment != nil {
		out := []paySegment{}
		for _, s := range segments {
			if s.Key != nil && *s.Key == *segment {
				out = append(out, s)
			}
		}
		return out
	}
	return segments
}

func strPtr(s string) *string { return &s }

func (h *handler) holidaysFor(p *PeriodData) map[string]bool {
	return schedulemodule.NewService(h.deps.DB).HolidaysInRange(p.StartDate, p.EndDate)
}

type prepareRow struct {
	Date          string `gorm:"column:date"`
	Status        string `gorm:"column:status"`
	Lm            int    `gorm:"column:lm"`
	LmCount       int    `gorm:"column:lm_count"`
	OvertimeCount int    `gorm:"column:overtime_count"`
}

func (h *handler) preparesBetween(empID int64, start, end string) ([]prepareRow, error) {
	rows := []prepareRow{}
	if start == "" || end == "" || end < start {
		return rows, nil
	}
	refs, err := attendancemodule.NewReadService(h.deps.DB).PreparesBetween(empID, start, end)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		rows = append(rows, prepareRow{
			Date:          ref.Date,
			Status:        ref.Status,
			Lm:            ref.LM,
			LmCount:       ref.LMCount,
			OvertimeCount: ref.OvertimeCount,
		})
	}
	return rows, nil
}

type memberManualFields struct {
	Insentif float64
	Revisi   float64
	PotBank  float64
}

// memberManualByPeriod loads the manual insentif, revisi, and pot_bank columns
// of employee period members for one pay period. Employees without a member
// row default to 0.
// insentifForValues resolves the insentif value for a period member: a
// non-zero manual_insentif wins; when it is 0/null the INSENTIF component
// value from hak komponen (employee_salaries.insentif) is used.
func insentifForValues(values map[string]float64, manual float64) float64 {
	if manual > 0 {
		return manual
	}
	for code, value := range values {
		if strings.EqualFold(strings.TrimSpace(code), "INSENTIF") {
			return value
		}
	}
	return 0
}

func memberManualByPeriod(db *gorm.DB, periodID int64, employeeIDs []int64) (map[int64]memberManualFields, error) {
	out := map[int64]memberManualFields{}
	if periodID <= 0 || len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Insentif   float64 `gorm:"column:manual_insentif"`
		Revisi     float64 `gorm:"column:revisi"`
		PotBank    float64 `gorm:"column:pot_bank"`
	}
	if err := db.Table("employee_period_members").
		Select("employee_id, manual_insentif, revisi, pot_bank").
		Where("pay_period_id = ? AND employee_id IN ?", periodID, employeeIDs).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID] = memberManualFields{
			Insentif: row.Insentif, Revisi: row.Revisi, PotBank: row.PotBank,
		}
	}
	return out, nil
}

// memberRevisiByPeriod loads the manual revisi column of employee period
// members for one pay period. Employees without a member row default to 0.
func memberRevisiByPeriod(db *gorm.DB, periodID int64, employeeIDs []int64) (map[int64]float64, error) {
	manual, err := memberManualByPeriod(db, periodID, employeeIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]float64, len(manual))
	for id, m := range manual {
		out[id] = m.Revisi
	}
	return out, nil
}

func segmentDeductions(isPart1 bool, pph, potongan float64) (float64, float64) {
	if isPart1 {
		return 0, 0
	}
	return pph, potongan
}

// manualPayrollColumns applies the manual member columns of the selected
// period to a payroll row. Normal periods take revisi and pot_bank directly;
// split period segment A uses the same manual values with PPh/potongan lainnya
// zeroed (same as before), while segment B keeps the computed component
// deduction.
func manualPayrollColumns(isSplit bool, segKey string, pphValue, computedPotongan, manualRevisi, manualPotBank float64) (revisi, pph, potonganLain float64) {
	if !isSplit {
		return manualRevisi, pphValue, manualPotBank
	}
	isPart1 := segKey == "A"
	pph, potonganLain = segmentDeductions(isPart1, pphValue, computedPotongan)
	if isPart1 {
		return manualRevisi, pph, manualPotBank
	}
	return 0, pph, potonganLain
}

func pphSnapshot(rows map[int64]pphreadservice.EmployeePPh, employeeID int64) map[string]any {
	row, ok := rows[employeeID]
	if !ok {
		return nil
	}
	return map[string]any{
		"id": row.ID, "config_id": row.PPhConfigID, "amount": row.PPhAmount,
		"deducted": row.PPhDeducted, "is_dtp": row.IsDTP,
	}
}

func pphMethodFor(svc *pphreadservice.ReadService, row pphreadservice.EmployeePPh, fallback *pphreadservice.Config, cache map[int64]string) string {
	if row.PPhConfigID.Valid {
		id := row.PPhConfigID.Int64
		if method, ok := cache[id]; ok {
			return method
		}
		if cfg, err := svc.ConfigByID(id); err == nil && cfg != nil {
			cache[id] = cfg.PPhMethod
			return cfg.PPhMethod
		}
	}
	if fallback != nil {
		return fallback.PPhMethod
	}
	return ""
}

func (h *handler) computeOnTheFly(p *PeriodData, segment *string, workBaseID int64) ([]payRow, error) {
	rows := []payRow{}
	todayStr := today()
	holidays := h.holidaysFor(p)
	segments := h.buildSegments(p, segment)
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)
	if len(memberIDs) == 0 {
		return rows, nil
	}
	infos := loadEmployees(h.deps.DB, memberIDs)
	sort.SliceStable(memberIDs, func(i, j int) bool {
		a, b := infos[memberIDs[i]], infos[memberIDs[j]]
		if a == nil || b == nil {
			return memberIDs[i] < memberIDs[j]
		}
		if a.Nip != b.Nip {
			return a.Nip < b.Nip
		}
		return a.NoUrut < b.NoUrut
	})
	groups := groupCodesFor(h.deps.DB, memberIDs)
	kasbon, err := kasbonForPeriod(h.deps.DB, p.ID)
	if err != nil {
		return nil, err
	}
	bpjsRows, err := bpjsmodule.NewReadService(h.deps.DB).ForPeriod(p.ID, memberIDs)
	if err != nil {
		return nil, err
	}
	pphSvc := pphreadservice.NewReadService(h.deps.DB)
	pphRows, err := pphSvc.ForPeriod(p.ID, workBaseID, memberIDs)
	if err != nil {
		return nil, err
	}
	pphConfig, err := pphSvc.ConfigForDate(p.EndDate)
	if err != nil {
		return nil, err
	}
	pphMethodCache := map[int64]string{}
	salaryCache := map[int64]map[int64]map[string]float64{}
	metaCache := map[int64]map[int64]map[string]payrollread.ComponentMeta{}
	manualByEmp, err := memberManualByPeriod(h.deps.DB, p.ID, memberIDs)
	if err != nil {
		return nil, err
	}
	overtimePay, err := overtimePayByEmployee(h.deps.DB, p.ID, memberIDs)
	if err != nil {
		return nil, err
	}
	mealEmployees, err := mealTemplateEmployees(h.deps.DB, memberIDs)
	if err != nil {
		return nil, err
	}

	for _, empID := range memberIDs {
		groupCode := groups[empID]
		groupCodes := []string{}
		if groupCode != "" {
			groupCodes = append(groupCodes, groupCode)
		}
		for segIdx, seg := range segments {
			segStart, segEnd := seg.Start, seg.End
			effEnd := segEnd
			if effEnd == "" || effEnd > todayStr {
				effEnd = todayStr
			}
			prepares, err := h.preparesBetween(empID, segStart, effEnd)
			if err != nil {
				return nil, err
			}

			hariKerja := 0
			lmSum, lmCountSum, lemburSum := 0, 0, 0
			for _, pr := range prepares {
				lmSum += pr.Lm
				lmCountSum += pr.LmCount
				lemburSum += pr.OvertimeCount
				if isSunday(pr.Date) {
					continue
				}
				if holidays[pr.Date] {
					continue
				}
				if pr.Status == "absent" {
					continue
				}
				hariKerja++
			}

			segmentMonth := ""
			if seg.Key != nil {
				segmentMonth = segStart[:7]
			} else {
				segmentMonth = sprintfYM(p.Year, p.Month)
			}
			target := PeriodByMonth(h.deps.DB, atoiSafe(segmentMonth[:4]), atoiSafe(segmentMonth[5:7]))
			if target == nil {
				target = p
			}
			batch, cached := salaryCache[target.ID]
			metaBatch, metaCached := metaCache[target.ID]
			if !cached || !metaCached {
				batch, err = SalaryValuesBatch(h.deps.DB, memberIDs, target.ID)
				if err != nil {
					return nil, err
				}
				metaBatch, err = payrollread.NewReadService(h.deps.DB).ComponentMeta(memberIDs, target.ID)
				if err != nil {
					return nil, err
				}
				salaryCache[target.ID] = batch
				metaCache[target.ID] = metaBatch
			}
			amounts := payrollread.PayrollAmounts(batch[empID], metaBatch[empID])
			gajiPokok := amounts.GajiPokok
			premi := amounts.Premi
			tjMasaKerja := amounts.TJMasaKerja
			tunjangan := amounts.Tunjangan

			gaji := round2((gajiPokok / float64(FixedWorkingDay(h.deps.DB))) * float64(hariKerja))
			premiHadir := round2((premi / float64(FixedWorkingDay(h.deps.DB))) * float64(hariKerja))

			lm, lmCount, lemburCount := lmSum, lmCountSum, lemburSum
			if containsString(groupCodes, "ALL IN") {
				lm, lmCount, lemburCount = 0, 0, 0
			} else if containsString(groupCodes, "DRIVER") {
				lemburCount = 0
			}
			// Upah lembur diambil dari hasil Hitung Uang Makan & Lembur
			// (employee_overtime), bukan dihitung ulang di Payroll.
			upahLembur := overtimePay[empID]
			if mealEmployees[empID] {
				// Penerima uang makan tidak dapat uang lembur dan LM/LBR = 0.
				lm, lmCount, lemburCount = 0, 0, 0
				upahLembur = 0
			}

			isPart1 := seg.Key != nil && *seg.Key == "A"
			bpjsTk, bpjsKs, bpjsPen := 0.0, 0.0, 0.0
			if !isPart1 {
				b := bpjsRows[empID]
				bpjsTk, bpjsKs, bpjsPen = b.EmployeeJHT, b.EmployeeKesehatan, b.EmployeeJP
			}

			m := manualByEmp[empID]
			segKey := ""
			if seg.Key != nil {
				segKey = *seg.Key
			}
			pphRow, hasPph := pphRows[empID]
			pphValue := 0.0
			if hasPph {
				pphValue = pphRow.PPhDeducted
			}
			revisi, pph, potonganLain := manualPayrollColumns(p.IsSplit, segKey, pphValue, amounts.PotonganLain, m.Revisi, m.PotBank)
			gajiKotor := round2(gaji + tunjangan + upahLembur + premiHadir + revisi + tjMasaKerja)
			if hasPph && !isPart1 && pphMethodFor(pphSvc, pphRow, pphConfig, pphMethodCache) == "gross_up" && !pphRow.IsDTP {
				gajiKotor = round2(gajiKotor + pphRow.PPhAmount)
			}
			cashbon := kasbon[empID]
			beforeRounding := gajiKotor - (bpjsTk + bpjsKs + bpjsPen + pph + cashbon + potonganLain)
			rounded := ceil100(beforeRounding)
			pblt := round2(rounded - beforeRounding)

			rows = append(rows, payRow{
				EmpID: empID, Segment: seg.Key, SEG: segIdx,
				GajiPokok: gajiPokok, Premi: premi,
				Insentif: insentifForValues(batch[empID], m.Insentif),
				TJMasaKerja: tjMasaKerja, Tunjangan: tunjangan,
				HariKerja: hariKerja, Lm: lm, LmCount: lmCount, LemburCount: lemburCount,
				Gaji: gaji, UpahLembur: upahLembur, Revisi: revisi, PremiHadir: premiHadir,
				GajiKotor: gajiKotor, BpjsTk: bpjsTk, BpjsKs: bpjsKs, BpjsPen: bpjsPen,
				Pph: pph, Cashbon: cashbon, Pblt: pblt, GajiBersih: rounded,
				PotonganLain: potonganLain, Components: batch[empID],
			})
		}
	}
	return rows, nil
}

func sprintfYM(y, m int) string {
	return strconv.Itoa(y) + "-" + pad2(m)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func atoiSafe(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func isSunday(date string) bool {
	t, ok := parseDate(date)
	return ok && t.Weekday() == time.Sunday
}

// ─── Response mapping ─────────────────────────────────────────────────────

func joinYearLabel(date string) string {
	t, ok := parseDate(date)
	if !ok {
		return "-"
	}
	return t.Format("02-Jan-2006")
}

func (h *handler) mapOnTheFlyRow(row payRow, info *EmployeeInfo, groupCode string) map[string]any {
	if info == nil {
		info = &EmployeeInfo{ID: row.EmpID}
	}
	code := info.Code
	if code == "" {
		code = info.Nip
	}
	if code == "" {
		code = "-"
	}
	groups := []string{}
	if groupCode != "" {
		groups = append(groups, groupCode)
	}
	return map[string]any{
		"id":                  -(row.EmpID*10 + int64(row.SEG) + 1),
		"employee_id":         row.EmpID,
		"employee_code":       code,
		"name":                strOrDash(info.Name),
		"department":          strOrDash(info.Department),
		"position":            strOrDash(info.Position),
		"gender":              strOrDash(info.Gender),
		"join_year":           joinYearLabel(info.JoinDate),
		"groups":              groups,
		"bank_name":           strOrDash(info.BankName),
		"bank_account_number": strOrDash(info.BankAccountNo),
		"bank_account_name":   strOrDash(info.BankAccountName),
		"bank_cabang":         info.BankCabang,
		"notes":               "",
		"gaji_pokok":          row.GajiPokok,
		"premi":               row.Premi,
		"insentif":            row.Insentif,
		"tj_masa_kerja":       row.TJMasaKerja,
		"tunjangan":           row.Tunjangan,
		"hari_kerja":          row.HariKerja,
		"lm":                  row.Lm,
		"lm_count":            row.LmCount,
		"lembur_count":        row.LemburCount,
		"gaji":                row.Gaji,
		"upah_lembur":         row.UpahLembur,
		"revisi":              row.Revisi,
		"premi_hadir":         row.PremiHadir,
		"pblt":                row.Pblt,
		"total":               row.GajiKotor,
		"bpjs_tk":             row.BpjsTk,
		"bpjs_ks":             row.BpjsKs,
		"bpjs_pen":            row.BpjsPen,
		"cashbon":             row.Cashbon,
		"potongan_lain":       row.PotonganLain,
		"pot_bank":            row.PotonganLain,
		"pph":                 row.Pph,
		"gaji_bersih":         row.GajiBersih,
	}
}

func (h *handler) employeeGroupCode(empID int64) string {
	codes := groupCodesFor(h.deps.DB, []int64{empID})
	return codes[empID]
}

func employeeCodeOf(info *EmployeeInfo) string {
	if info == nil {
		return "-"
	}
	if info.Code != "" {
		return info.Code
	}
	if info.Nip != "" {
		return info.Nip
	}
	return "-"
}

// ─── GET /gaji-karyawan ───────────────────────────────────────────────────

func (h *handler) requirePayrollGroup(w http.ResponseWriter) bool {
	if _, err := payrollread.NewReadService(h.deps.DB).PayrollGroupLabel(); err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Tab payroll belum diatur di Group Karyawan.",
			"errors":  httpx.H{"group_label": []string{err.Error()}},
		})
		return false
	}
	return true
}

func (h *handler) gajiIndex(w http.ResponseWriter, r *http.Request) {
	if !h.requirePayrollGroup(w) {
		return
	}
	periodID := queryInt64(r, "period_id")
	workBaseID := queryInt64(r, "work_base_id")
	requestedSegment := strings.TrimSpace(r.URL.Query().Get("segment"))
	errors := map[string][]string{}
	if periodID == 0 {
		errors["period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID == 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — payroll selalu diambil per buku."}
	}
	if requestedSegment != "" && requestedSegment != "A" && requestedSegment != "B" {
		errors["segment"] = []string{"Segment hanya boleh A atau B."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	p, ok := LoadPeriod(h.deps.DB, periodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	if !workBaseExists(h.deps.DB, workBaseID) {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	segment := resolveSegment(p, requestedSegment)

	status, _ := h.recordStatus(p, segment, workBaseID).(string)
	if status == "draft" || status == "generated" || status == "locked" {
		h.gajiOnRecord(w, p, segment, workBaseID)
		return
	}
	h.gajiOnTheFly(w, p, segment, workBaseID)
}

func periodPayload(p *PeriodData, segment *string) map[string]any {
	return map[string]any{
		"id":                 p.ID,
		"name":               p.Name,
		"is_split":           p.IsSplit,
		"segment":            segmentValue(segment),
		"end_date":           nullIfEmpty(p.EndDate),
		"tanggal_penggajian": nullIfEmpty(p.TanggalGaji),
	}
}

func segmentValue(segment *string) any {
	if segment == nil {
		return nil
	}
	return *segment
}

func (h *handler) gajiOnTheFly(w http.ResponseWriter, p *PeriodData, segment *string, workBaseID int64) {
	rows, err := h.computeOnTheFly(p, segment, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung kasbon: "+err.Error())
		return
	}
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)
	infos := loadEmployees(h.deps.DB, memberIDs)
	groupMap := groupCodesFor(h.deps.DB, memberIDs)
	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, h.mapOnTheFlyRow(row, infos[row.EmpID], groupMap[row.EmpID]))
	}
	data = h.appendExtraEmployees(data, p.ID, segment, workBaseID)

	count, groups := excludedSummary(h.deps.DB, p.ID, workBaseID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"mode":          "on_the_fly",
		"record_status": h.recordStatus(p, segment, workBaseID),
		"data":          data,
		"excluded":      httpx.H{"count": count, "groups": groups},
		"period":        periodPayload(p, segment),
	})
}

type payRecordRow struct {
	ID             int64   `gorm:"column:id"`
	EmployeeID     int64   `gorm:"column:employee_id"`
	Segment        string  `gorm:"column:segment"`
	GajiPokok      float64 `gorm:"column:gaji_pokok"`
	Premi          float64 `gorm:"column:premi"`
	Insentif       float64 `gorm:"column:insentif"`
	TJMasaKerja    float64 `gorm:"column:tj_masa_kerja"`
	Tunjangan      float64 `gorm:"column:tunjangan"`
	HariKerja      int     `gorm:"column:hari_kerja"`
	Lm             int     `gorm:"column:lm"`
	LmCount        int     `gorm:"column:lm_count"`
	LemburCount    int     `gorm:"column:lembur_count"`
	Gaji           float64 `gorm:"column:gaji"`
	UpahLembur     float64 `gorm:"column:upah_lembur"`
	PremiHadir     float64 `gorm:"column:premi_hadir"`
	Revisi         float64 `gorm:"column:revisi"`
	GajiKotor      float64 `gorm:"column:gaji_kotor"`
	BpjsTk         float64 `gorm:"column:bpjs_tk"`
	BpjsKs         float64 `gorm:"column:bpjs_ks"`
	BpjsPen        float64 `gorm:"column:bpjs_pen"`
	Pph            float64 `gorm:"column:pph"`
	Cashbon        float64 `gorm:"column:cashbon"`
	PotKehadiran   float64 `gorm:"column:pot_kehadiran"`
	PotonganLain   float64 `gorm:"column:potongan_lain"`
	ConfigSnapshot string  `gorm:"column:config_snapshot"`
	Pblt           float64 `gorm:"column:pblt"`
	GajiBersih     float64 `gorm:"column:gaji_bersih"`
	Notes          string  `gorm:"column:notes"`
	Status         string  `gorm:"column:status"`
}

func (h *handler) gajiOnRecord(w http.ResponseWriter, p *PeriodData, segment *string, workBaseID int64) {
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)
	records := []payRecordRow{}
	if len(memberIDs) > 0 {
		q := h.deps.DB.Table("pay_records pr").
			Select(`pr.id, pr.employee_id, COALESCE(pr.segment,'') AS segment,
				pr.gaji_pokok, pr.premi, pr.insentif, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja,
				pr.lm, pr.lm_count, pr.lembur_count, pr.gaji, pr.upah_lembur, pr.premi_hadir,
				pr.revisi, pr.gaji_kotor, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen, pr.pph,
				pr.cashbon, pr.pot_kehadiran, pr.potongan_lain, pr.pblt, pr.gaji_bersih,
				COALESCE(pr.notes,'') AS notes, pr.status`).
			Joins("JOIN employees e ON e.id = pr.employee_id").
			Where("pr.pay_period_id = ? AND pr.deleted_at IS NULL AND pr.employee_id IN ?", p.ID, memberIDs)
		if p.IsSplit && segment != nil {
			q = q.Where("pr.segment = ?", *segment)
		}
		// Jangan telan error query: dulu error kolom (skema tertinggal) membuat
		// daftar karyawan tampak kosong dan hanya extra employee yang muncul.
		if err := q.Order("(e.no_urut IS NULL), e.no_urut ASC, e.nip ASC, pr.id ASC").
			Scan(&records).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data payroll: "+err.Error())
			return
		}
	}

	infos := loadEmployees(h.deps.DB, memberIDs)
	groupMap := groupCodesFor(h.deps.DB, memberIDs)
	data := make([]map[string]any, 0, len(records))
	for _, rec := range records {
		data = append(data, h.mapOnRecordRow(rec, infos[rec.EmployeeID], groupMap[rec.EmployeeID]))
	}
	data = h.appendExtraEmployees(data, p.ID, segment, workBaseID)

	count, groups := excludedSummary(h.deps.DB, p.ID, workBaseID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"mode":          "on_record",
		"record_status": h.recordStatus(p, segment, workBaseID),
		"data":          data,
		"excluded":      httpx.H{"count": count, "groups": groups},
		"period":        periodPayload(p, segment),
	})
}

func (h *handler) mapOnRecordRow(rec payRecordRow, info *EmployeeInfo, groupCode string) map[string]any {
	if info == nil {
		info = &EmployeeInfo{ID: rec.EmployeeID}
	}
	groups := []string{}
	if groupCode != "" {
		groups = append(groups, groupCode)
	}
	return map[string]any{
		"id":                  rec.ID,
		"employee_id":         rec.EmployeeID,
		"employee_code":       employeeCodeOf(info),
		"name":                strOrDash(info.Name),
		"department":          strOrDash(info.Department),
		"position":            strOrDash(info.Position),
		"gender":              strOrDash(info.Gender),
		"join_year":           joinYearLabel(info.JoinDate),
		"groups":              groups,
		"bank_name":           strOrDash(info.BankName),
		"bank_account_number": strOrDash(info.BankAccountNo),
		"bank_account_name":   strOrDash(info.BankAccountName),
		"bank_cabang":         info.BankCabang,
		"notes":               rec.Notes,
		"gaji_pokok":          rec.GajiPokok,
		"premi":               rec.Premi,
		"insentif":            rec.Insentif,
		"tj_masa_kerja":       rec.TJMasaKerja,
		"tunjangan":           rec.Tunjangan,
		"hari_kerja":          rec.HariKerja,
		"lm":                  rec.Lm,
		"lm_count":            rec.LmCount,
		"lembur_count":        rec.LemburCount,
		"gaji":                rec.Gaji,
		"upah_lembur":         rec.UpahLembur,
		"revisi":              rec.Revisi,
		"premi_hadir":         rec.PremiHadir,
		"pblt":                rec.Pblt,
		"total":               rec.GajiKotor,
		"bpjs_tk":             rec.BpjsTk,
		"bpjs_ks":             rec.BpjsKs,
		"bpjs_pen":            rec.BpjsPen,
		"cashbon":             rec.Cashbon,
		"potongan_lain":       rec.PotonganLain,
		"pot_bank":            rec.PotonganLain,
		"pph":                 rec.Pph,
		"gaji_bersih":         rec.GajiBersih,
	}
}

func (h *handler) recordStatus(p *PeriodData, segment *string, workBaseID int64) any {
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)
	if len(memberIDs) == 0 {
		return nil
	}
	var statuses []string
	q := h.deps.DB.Table("pay_records").Select("status").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", p.ID, memberIDs)
	if p.IsSplit && segment != nil {
		q = q.Where("segment = ?", *segment)
	}
	q.Pluck("status", &statuses)
	has := func(s string) bool {
		for _, x := range statuses {
			if x == s {
				return true
			}
		}
		return false
	}
	if has("locked") {
		return "locked"
	}
	if has("generated") {
		return "generated"
	}
	if has("draft") {
		return "draft"
	}
	if len(statuses) > 0 {
		return statuses[0]
	}
	return nil
}

// ─── Extra employees ──────────────────────────────────────────────────────

func (h *handler) appendExtraEmployees(data []map[string]any, periodID int64, segment *string, workBaseID int64) []map[string]any {
	cfgIncluded := includedGroupCodes(h.deps.DB)
	if !containsString(cfgIncluded, "ALL IN") {
		return data
	}
	// Extra employees carry no period/work-base columns, so they are only shown
	// for the primary book and for periods that actually have payroll members.
	if len(payrollMemberIDs(h.deps.DB, periodID, workBaseID)) == 0 {
		return data
	}
	// Extra employees carry no work-base column, so they belong to the primary
	// book only (they used to leak into every book tab).
	if primary := primaryWorkBaseID(h.deps.DB); primary > 0 && workBaseID != primary {
		return data
	}
	// On split payroll they are part of the section that holds ALL IN; do not
	// duplicate them into the other segment.
	if segment != nil {
		sec := sectionForSegment(h.deps.DB, *segment)
		if sec == nil || !containsString(sec.Codes, "ALL IN") {
			return data
		}
	}

	var rows []struct {
		ID           int64  `gorm:"column:id"`
		Nama         string `gorm:"column:nama"`
		Kode         string `gorm:"column:kode"`
		Account      string `gorm:"column:account"`
		Gender       string `gorm:"column:gender"`
		StatusPtkp   string `gorm:"column:status_ptkp"`
		KomponenGaji string `gorm:"column:komponen_gaji"`
		CreatedDate  string `gorm:"column:created_date"`
	}
	h.deps.DB.Table("extra_employees").
		Select(`id, nama, COALESCE(kode,'') AS kode, COALESCE(account,'') AS account,
			COALESCE(gender,'') AS gender, COALESCE(status_ptkp,'') AS status_ptkp,
			COALESCE(komponen_gaji,'{}') AS komponen_gaji,
			COALESCE(DATE_FORMAT(created_at,'%Y-%m-%d'),'') AS created_date`).
		Order("id").Scan(&rows)
	period, _ := LoadPeriod(h.deps.DB, periodID)
	for _, row := range rows {
		// Never project an extra employee into a payroll period that ended before
		// the person was recorded — their "period" starts at creation.
		if period != nil && period.EndDate != "" && row.CreatedDate != "" && row.CreatedDate > period.EndDate {
			continue
		}
		var g map[string]any
		_ = json.Unmarshal([]byte(row.KomponenGaji), &g)
		if g == nil {
			g = map[string]any{}
		}
		num := func(key string) float64 { v, _ := asFloat(g[key]); return v }
		data = append(data, map[string]any{
			"id":                  -(90000000 + row.ID),
			"employee_id":         row.ID,
			"employee_code":       strOrDash(row.Kode),
			"name":                strOrDash(row.Nama),
			"department":          "-",
			"position":            "-",
			"gender":              strOrDash(row.Gender),
			"status_ptkp":         strOrDash(row.StatusPtkp),
			"join_year":           "-",
			"is_extra":            true,
			"groups":              []string{"ALL IN"},
			"bank_name":           "-",
			"bank_account_number": strOrDash(row.Account),
			"bank_account_name":   strOrDash(row.Nama),
			"bank_cabang":         "-",
			"notes":               "",
			"gaji_pokok":          num("gaji_pokok"),
			"premi":               num("premi"),
			"tj_masa_kerja":       num("tj_mk"),
			"tunjangan":           num("tunjangan"),
			"hari_kerja":          0,
			"lm":                  0,
			"lm_count":            0,
			"lembur_count":        0,
			"gaji":                0,
			"upah_lembur":         0,
			"revisi":              0,
			"premi_hadir":         0,
			"pblt":                0,
			"total":               num("total_gaji"),
			"bpjs_tk":             0,
			"bpjs_ks":             0,
			"bpjs_pen":            0,
			"cashbon":             num("cashbon"),
			"pot_bank":            0,
			"pph":                 0,
			"gaji_bersih":         num("total_terima"),
		})
	}
	return data
}

// ─── Snapshot / lifecycle ─────────────────────────────────────────────────

type payRecordInsert struct {
	ID             int64   `gorm:"column:id;primaryKey"`
	UUID           string  `gorm:"column:uuid"`
	PayPeriodID    int64   `gorm:"column:pay_period_id"`
	EmployeeID     int64   `gorm:"column:employee_id"`
	Segment        *string `gorm:"column:segment"`
	Status         string  `gorm:"column:status"`
	GajiPokok      float64 `gorm:"column:gaji_pokok"`
	Premi          float64 `gorm:"column:premi"`
	Insentif       float64 `gorm:"column:insentif"`
	TJMasaKerja    float64 `gorm:"column:tj_masa_kerja"`
	Tunjangan      float64 `gorm:"column:tunjangan"`
	HariKerja      int     `gorm:"column:hari_kerja"`
	DeductDay      float64 `gorm:"column:deduct_day"`
	Lm             int     `gorm:"column:lm"`
	LmCount        int     `gorm:"column:lm_count"`
	LemburCount    int     `gorm:"column:lembur_count"`
	Gaji           float64 `gorm:"column:gaji"`
	UpahLembur     float64 `gorm:"column:upah_lembur"`
	PremiHadir     float64 `gorm:"column:premi_hadir"`
	Revisi         float64 `gorm:"column:revisi"`
	GajiKotor      float64 `gorm:"column:gaji_kotor"`
	BpjsTk         float64 `gorm:"column:bpjs_tk"`
	BpjsKs         float64 `gorm:"column:bpjs_ks"`
	BpjsPen        float64 `gorm:"column:bpjs_pen"`
	Pph            float64 `gorm:"column:pph"`
	Cashbon        float64 `gorm:"column:cashbon"`
	PotKehadiran   float64 `gorm:"column:pot_kehadiran"`
	PotonganLain   float64 `gorm:"column:potongan_lain"`
	ConfigSnapshot string  `gorm:"column:config_snapshot"`
	Pblt           float64 `gorm:"column:pblt"`
	GajiBersih     float64 `gorm:"column:gaji_bersih"`
	CreatedBy      *int64  `gorm:"column:created_by"`
	UpdatedBy      *int64  `gorm:"column:updated_by"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (h *handler) userID(r *http.Request) *int64 {
	if u := auth.UserFrom(r.Context()); u != nil {
		return &u.ID
	}
	return nil
}

func (h *handler) existingRecordID(tx *gorm.DB, periodID, empID int64, segment *string) int64 {
	var id int64
	q := tx.Table("pay_records").Select("id").
		Where("pay_period_id = ? AND employee_id = ? AND deleted_at IS NULL", periodID, empID)
	if segment == nil {
		q = q.Where("segment IS NULL")
	} else {
		q = q.Where("segment = ?", *segment)
	}
	_ = q.Order("id").Limit(1).Scan(&id).Error
	return id
}

func (h *handler) validatePeriodWorkBase(w http.ResponseWriter, r *http.Request) (*PeriodData, int64, string, bool) {
	if !h.requirePayrollGroup(w) {
		return nil, 0, "", false
	}
	body := decodeBody(r)
	errors := map[string][]string{}
	periodID, _ := asInt(body["period_id"])
	workBaseID, _ := asInt(body["work_base_id"])
	segment, _ := asString(body["segment"])
	if periodID <= 0 {
		errors["period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — payroll selalu diambil per buku."}
	}
	if segment != "" && segment != "A" && segment != "B" {
		errors["segment"] = []string{"Segment hanya boleh A atau B."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return nil, 0, "", false
	}
	p, ok := LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return nil, 0, "", false
	}
	if !workBaseExists(h.deps.DB, int64(workBaseID)) {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return nil, 0, "", false
	}
	return p, int64(workBaseID), segment, true
}

func (h *handler) snapshotJSON(p *PeriodData, components map[string]float64, totals map[string]any, pph map[string]any) string {
	payload := map[string]any{
		"computed_at": dateTimeNow(),
		"payroll": map[string]any{
			"fixed_working_day": FixedWorkingDay(h.deps.DB),
			"split_days":        SplitDays(h.deps.DB),
			"config":            payrollConfig(h.deps.DB),
		},
		"totals": totals,
	}
	if components != nil {
		payload["components"] = components
	}
	if pph != nil {
		payload["pph"] = pph
	}
	encoded, _ := json.Marshal(payload)
	return string(encoded)
}

func (h *handler) gajiSimpan(w http.ResponseWriter, r *http.Request) {
	p, workBaseID, requestedSegment, ok := h.validatePeriodWorkBase(w, r)
	if !ok {
		return
	}
	segment := resolveSegment(p, requestedSegment)
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)

	var existing []struct {
		ID     int64  `gorm:"column:id"`
		Status string `gorm:"column:status"`
	}
	q := h.deps.DB.Table("pay_records").Select("id, status").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", p.ID, memberIDs)
	if p.IsSplit && segment != nil {
		q = q.Where("segment = ?", *segment)
	}
	if len(memberIDs) > 0 {
		q.Scan(&existing)
	}
	for _, rec := range existing {
		if rec.Status == "generated" || rec.Status == "locked" {
			httpx.Err(w, http.StatusForbidden, "Payroll sudah final/dikunci. Simpan ulang hanya untuk status draft.")
			return
		}
	}

	rows, err := h.computeOnTheFly(p, segment, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung kasbon: "+err.Error())
		return
	}
	pphMissing := 0
	pphRows, _ := pphreadservice.NewReadService(h.deps.DB).ForPeriod(p.ID, workBaseID, memberIDs)
	for _, empID := range memberIDs {
		if _, ok := pphRows[empID]; !ok {
			pphMissing++
		}
	}
	uid := h.userID(r)
	saved := 0
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			existingID := h.existingRecordID(tx, p.ID, row.EmpID, row.Segment)
			values := map[string]any{
				"status": "draft", "gaji_pokok": row.GajiPokok, "premi": row.Premi,
				"insentif": row.Insentif, "tj_masa_kerja": row.TJMasaKerja,
				"tunjangan": row.Tunjangan, "deduct_day": 0,
				"hari_kerja": row.HariKerja, "lm": row.Lm, "lm_count": row.LmCount,
				"lembur_count": row.LemburCount, "gaji": row.Gaji, "upah_lembur": row.UpahLembur,
				"premi_hadir": row.PremiHadir, "revisi": row.Revisi, "gaji_kotor": row.GajiKotor,
				"bpjs_tk": row.BpjsTk, "bpjs_ks": row.BpjsKs, "bpjs_pen": row.BpjsPen,
				"pph": row.Pph, "cashbon": row.Cashbon, "pot_kehadiran": 0, "potongan_lain": row.PotonganLain,
				"pblt": row.Pblt, "gaji_bersih": row.GajiBersih,
				"config_snapshot": h.snapshotJSON(p, row.Components, map[string]any{
					"gaji_kotor": row.GajiKotor, "pph": row.Pph, "potongan_lain": row.PotonganLain, "gaji_bersih": row.GajiBersih,
				}, pphSnapshot(pphRows, row.EmpID)),
				"updated_at": time.Now(),
			}
			if uid != nil {
				values["updated_by"] = *uid
			}
			if existingID > 0 {
				if err := tx.Table("pay_records").Where("id = ?", existingID).Updates(values).Error; err != nil {
					return err
				}
			} else {
				rec := payRecordInsert{
					UUID: uuid(), PayPeriodID: p.ID, EmployeeID: row.EmpID, Segment: row.Segment,
					Status: "draft", GajiPokok: row.GajiPokok, Premi: row.Premi, Insentif: row.Insentif,
					TJMasaKerja: row.TJMasaKerja, Tunjangan: row.Tunjangan, HariKerja: row.HariKerja,
					Lm: row.Lm, LmCount: row.LmCount,
					LemburCount: row.LemburCount, Gaji: row.Gaji, UpahLembur: row.UpahLembur,
					PremiHadir: row.PremiHadir, Revisi: row.Revisi, GajiKotor: row.GajiKotor,
					BpjsTk: row.BpjsTk, BpjsKs: row.BpjsKs, BpjsPen: row.BpjsPen, Pph: row.Pph,
					Cashbon: row.Cashbon, PotonganLain: row.PotonganLain, Pblt: row.Pblt, GajiBersih: row.GajiBersih,
					ConfigSnapshot: h.snapshotJSON(p, row.Components, map[string]any{"gaji_kotor": row.GajiKotor, "pph": row.Pph, "potongan_lain": row.PotonganLain, "gaji_bersih": row.GajiBersih}, pphSnapshot(pphRows, row.EmpID)),
					CreatedBy:      uid, UpdatedBy: uid, CreatedAt: time.Now(), UpdatedAt: time.Now(),
				}
				if err := tx.Table("pay_records").Create(&rec).Error; err != nil {
					return err
				}
			}
			saved++
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan snapshot payroll.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":           "Snapshot berhasil disimpan untuk " + strconv.Itoa(saved) + " karyawan (status draft).",
		"mode":              "on_the_fly",
		"record_status":     "draft",
		"pph_missing_count": pphMissing,
	})
}

type finalRecord struct {
	ID          int64   `gorm:"column:id"`
	EmployeeID  int64   `gorm:"column:employee_id"`
	Segment     string  `gorm:"column:segment"`
	GajiPokok   float64 `gorm:"column:gaji_pokok"`
	Premi       float64 `gorm:"column:premi"`
	TJMasaKerja float64 `gorm:"column:tj_masa_kerja"`
	Tunjangan   float64 `gorm:"column:tunjangan"`
	Status      string  `gorm:"column:status"`
}

func (h *handler) gajiFinalisasi(w http.ResponseWriter, r *http.Request) {
	p, workBaseID, requestedSegment, ok := h.validatePeriodWorkBase(w, r)
	if !ok {
		return
	}
	segment := resolveSegment(p, requestedSegment)
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)
	infos := loadEmployees(h.deps.DB, memberIDs)

	if p.EndDate != "" && today() <= p.EndDate {
		httpx.Err(w, http.StatusForbidden, "Periode belum berakhir — finalisasi hanya bisa dilakukan setelah end_date.")
		return
	}

	records := []finalRecord{}
	if len(memberIDs) > 0 {
		q := h.deps.DB.Table("pay_records").
			Select(`id, employee_id, COALESCE(segment,'') AS segment, gaji_pokok, premi,
				tj_masa_kerja, tunjangan, status`).
			Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", p.ID, memberIDs)
		if p.IsSplit && segment != nil {
			q = q.Where("segment = ?", *segment)
		}
		q.Order("id").Scan(&records)
	}
	if len(records) == 0 {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data payroll untuk difinalisasi. Klik Simpan dulu untuk membuat snapshot.")
		return
	}
	seenEmployees := map[int64]bool{}
	for _, rec := range records {
		// Hanya status locked yang menutup finalisasi. Status generated boleh
		// difinalisasi ulang supaya koreksi attendance/BPJS/PPh setelah
		// finalisasi — tetapi sebelum lock — ikut masuk ke snapshot final.
		if rec.Status == "locked" {
			httpx.Err(w, http.StatusForbidden, "Payroll sudah dikunci. Buka kunci dulu sebelum finalisasi ulang.")
			return
		}
		seenEmployees[rec.EmployeeID] = true
	}
	missingRecords := make([]string, 0)
	for _, empID := range memberIDs {
		if seenEmployees[empID] {
			continue
		}
		name := strconv.FormatInt(empID, 10)
		if info := infos[empID]; info != nil && info.Name != "" {
			name = info.Name
		}
		missingRecords = append(missingRecords, name)
	}
	if len(missingRecords) > 0 {
		if len(missingRecords) > 20 {
			missingRecords = missingRecords[:20]
		}
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Simpan payroll dulu untuk semua anggota sebelum finalisasi.",
			"errors":  httpx.H{"payroll": []string{"Belum punya snapshot: " + strings.Join(missingRecords, ", ")}},
		})
		return
	}

	fixedDays := FixedWorkingDay(h.deps.DB)
	split := SplitDays(h.deps.DB)
	kasbon, err := kasbonForPeriod(h.deps.DB, p.ID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung kasbon: "+err.Error())
		return
	}
	bpjsRows, err := bpjsmodule.NewReadService(h.deps.DB).ForPeriod(p.ID, memberIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat iuran BPJS: "+err.Error())
		return
	}
	groups := map[int64]string{}
	empIDs := make([]int64, 0, len(records))
	for _, rec := range records {
		empIDs = append(empIDs, rec.EmployeeID)
	}
	groups = groupCodesFor(h.deps.DB, empIDs)
	overtimePay, err := overtimePayByEmployee(h.deps.DB, p.ID, empIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data uang lembur: "+err.Error())
		return
	}
	mealEmployees, err := mealTemplateEmployees(h.deps.DB, empIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data uang makan: "+err.Error())
		return
	}
	pphSvc := pphreadservice.NewReadService(h.deps.DB)
	pphRows, err := pphSvc.ForPeriod(p.ID, workBaseID, empIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat hasil PPh: "+err.Error())
		return
	}
	pphConfig, err := pphSvc.ConfigForDate(p.EndDate)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat konfigurasi PPh: "+err.Error())
		return
	}
	pphMethodCache := map[int64]string{}
	missingPPh := make([]string, 0)
	for _, rec := range records {
		if _, ok := pphRows[rec.EmployeeID]; !ok {
			name := strconv.FormatInt(rec.EmployeeID, 10)
			if info := infos[rec.EmployeeID]; info != nil && info.Name != "" {
				name = info.Name
			}
			missingPPh = append(missingPPh, name)
		}
	}
	if len(missingPPh) > 0 {
		if len(missingPPh) > 20 {
			missingPPh = missingPPh[:20]
		}
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"message": "Generate PPh periode ini dulu sebelum finalisasi payroll.",
			"errors":  httpx.H{"pph": []string{"Belum ada hasil PPh untuk: " + strings.Join(missingPPh, ", ")}},
		})
		return
	}
	manualByEmp, err := memberManualByPeriod(h.deps.DB, p.ID, empIDs)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data manual karyawan: "+err.Error())
		return
	}
	salaryCache := map[int64]map[int64]map[string]float64{}
	metaCache := map[int64]map[int64]map[string]payrollread.ComponentMeta{}

	month1End := endOfMonth(p.StartDate)
	month2Start := startOfMonth(p.EndDate)
	processed := 0

	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, rec := range records {
			segStart, segEnd, hkSegment := p.StartDate, p.EndDate, fixedDays
			isPart1 := false
			if p.IsSplit {
				hkA := split["A"]
				if hkA == 0 {
					hkA = 5
				}
				hkB := split["B"]
				if hkB == 0 {
					hkB = maxInt(0, fixedDays-hkA)
				}
				if rec.Segment == "B" {
					segStart, segEnd, hkSegment = month2Start, p.EndDate, hkB
				} else {
					segStart, segEnd, hkSegment = p.StartDate, month1End, hkA
				}
				isPart1 = rec.Segment == "A"
			}

			prepares, err := h.preparesBetween(rec.EmployeeID, segStart, segEnd)
			if err != nil {
				return err
			}
			hasPrepare := map[string]bool{}
			absen := 0
			lmSum, lmCountSum, lemburSum := 0, 0, 0
			for _, pr := range prepares {
				hasPrepare[pr.Date] = true
				if pr.Status == "absent" {
					absen++
				}
				lmSum += pr.Lm
				lmCountSum += pr.LmCount
				lemburSum += pr.OvertimeCount
			}

			// Missing roster: working days (P/S/ML) without an att_prepare row.
			missing := 0
			rosterMap := h.rosterMap(rec.EmployeeID, segStart, segEnd)
			cursor, cOk := parseDate(segStart)
			last, lOk := parseDate(segEnd)
			if cOk && lOk {
				for !cursor.After(last) {
					d := formatDate(cursor)
					code := rosterMap[d]
					if !hasPrepare[d] && (code == "P" || code == "S" || code == "ML") {
						missing++
					}
					cursor = cursor.AddDate(0, 0, 1)
				}
			}
			absen += missing

			// Unpaid approved leave inside the segment.
			unpaid, err := h.unpaidLeaveDays(rec.EmployeeID, segStart, segEnd)
			if err != nil {
				return err
			}
			deductDay := unpaid + absen
			hariKerja := maxInt(0, hkSegment-deductDay)

			segmentMonth := sprintfYM(p.Year, p.Month)
			if rec.Segment != "" {
				segmentMonth = segStart[:7]
			}
			target := PeriodByMonth(h.deps.DB, atoiSafe(segmentMonth[:4]), atoiSafe(segmentMonth[5:7]))
			if target == nil {
				target = p
			}
			batch, cached := salaryCache[target.ID]
			metaBatch, metaCached := metaCache[target.ID]
			if !cached || !metaCached {
				batch, err = SalaryValuesBatch(h.deps.DB, empIDs, target.ID)
				if err != nil {
					return err
				}
				metaBatch, err = payrollread.NewReadService(h.deps.DB).ComponentMeta(empIDs, target.ID)
				if err != nil {
					return err
				}
				salaryCache[target.ID] = batch
				metaCache[target.ID] = metaBatch
			}
			amounts := payrollread.PayrollAmounts(batch[rec.EmployeeID], metaBatch[rec.EmployeeID])
			gajiPokok := amounts.GajiPokok
			premi := amounts.Premi
			tjMasaKerja := amounts.TJMasaKerja
			tunjangan := amounts.Tunjangan

			gaji := round2((gajiPokok / float64(fixedDays)) * float64(hariKerja))
			groupCodes := []string{}
			if g := groups[rec.EmployeeID]; g != "" {
				groupCodes = append(groupCodes, g)
			}
			lm, lmCount, lemburCount := lmSum, lmCountSum, lemburSum
			if containsString(groupCodes, "ALL IN") {
				lm, lmCount, lemburCount = 0, 0, 0
			} else if containsString(groupCodes, "DRIVER") {
				lemburCount = 0
			}
			// Upah lembur diambil dari hasil Hitung Uang Makan & Lembur
			// (employee_overtime), bukan dihitung ulang di Payroll.
			upahLembur := overtimePay[rec.EmployeeID]
			if mealEmployees[rec.EmployeeID] {
				// Penerima uang makan tidak dapat uang lembur dan LM/LBR = 0.
				lm, lmCount, lemburCount = 0, 0, 0
				upahLembur = 0
			}
			premiHadir := round2((premi / float64(fixedDays)) * float64(hariKerja))

			bpjsTk, bpjsKs, bpjsPen := 0.0, 0.0, 0.0
			if !isPart1 {
				b := bpjsRows[rec.EmployeeID]
				bpjsTk, bpjsKs, bpjsPen = b.EmployeeJHT, b.EmployeeKesehatan, b.EmployeeJP
			}
			m := manualByEmp[rec.EmployeeID]
			pphRow := pphRows[rec.EmployeeID]
			pphValue := pphRow.PPhDeducted
			revisi, pph, potonganLain := manualPayrollColumns(p.IsSplit, rec.Segment, pphValue, amounts.PotonganLain, m.Revisi, m.PotBank)
			gajiKotor := round2(gaji + tunjangan + upahLembur + premiHadir + revisi + tjMasaKerja)
			if !isPart1 && pphMethodFor(pphSvc, pphRow, pphConfig, pphMethodCache) == "gross_up" && !pphRow.IsDTP {
				gajiKotor = round2(gajiKotor + pphRow.PPhAmount)
			}
			cashbon := kasbon[rec.EmployeeID]
			potKehadiran := round2(float64(deductDay) * (gajiPokok / float64(fixedDays)))
			beforeRounding := gajiKotor - (bpjsTk + bpjsKs + bpjsPen + pph + cashbon + potonganLain)
			rounded := ceil100(beforeRounding)
			pblt := round2(rounded - beforeRounding)

			if err := tx.Table("pay_records").Where("id = ?", rec.ID).Updates(map[string]any{
				"gaji_pokok": gajiPokok, "premi": premi,
				"insentif": insentifForValues(batch[rec.EmployeeID], m.Insentif),
				"tj_masa_kerja": tjMasaKerja,
				"tunjangan":     tunjangan, "hari_kerja": hariKerja, "deduct_day": deductDay,
				"lm": lm, "lm_count": lmCount, "lembur_count": lemburCount, "gaji": gaji,
				"upah_lembur": upahLembur, "premi_hadir": premiHadir, "revisi": revisi,
				"gaji_kotor": gajiKotor, "bpjs_tk": bpjsTk, "bpjs_ks": bpjsKs, "bpjs_pen": bpjsPen,
				"pph": pph, "cashbon": cashbon, "pot_kehadiran": potKehadiran,
				"potongan_lain": potonganLain, "pblt": pblt,
				"gaji_bersih": rounded, "status": "generated",
				"config_snapshot": h.snapshotJSON(p, batch[rec.EmployeeID], map[string]any{
					"gaji_kotor": gajiKotor, "bpjs_tk": bpjsTk, "bpjs_ks": bpjsKs, "bpjs_pen": bpjsPen,
					"pph": pph, "cashbon": cashbon, "potongan_lain": potonganLain, "gaji_bersih": rounded,
				}, map[string]any{
					"id": pphRow.ID, "config_id": pphRow.PPhConfigID, "amount": pphRow.PPhAmount,
					"deducted": pphRow.PPhDeducted, "is_dtp": pphRow.IsDTP,
					"method": pphMethodFor(pphSvc, pphRow, pphConfig, pphMethodCache),
				}),
				"updated_at": time.Now(),
				"updated_by": h.userID(r),
			}).Error; err != nil {
				return err
			}
			processed++
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal finalisasi payroll.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":       "Payroll berhasil difinalisasi untuk " + strconv.Itoa(processed) + " karyawan.",
		"mode":          "on_record",
		"record_status": "generated",
	})
}

func (h *handler) rosterMap(empID int64, start, end string) map[string]string {
	out := map[string]string{}
	days := schedulemodule.NewService(h.deps.DB).RosterRange([]int64{empID}, start, end)
	for date, day := range days[empID] {
		if day.ExternalCode != nil {
			out[date] = *day.ExternalCode
		}
	}
	return out
}

func (h *handler) unpaidLeaveDays(empID int64, segStart, segEnd string) (int, error) {
	return leavemodule.NewReadService(h.deps.DB).UnpaidLeaveDays(empID, segStart, segEnd)
}

func (h *handler) gajiLock(w http.ResponseWriter, r *http.Request) {
	p, workBaseID, requestedSegment, ok := h.validatePeriodWorkBase(w, r)
	if !ok {
		return
	}
	segment := resolveSegment(p, requestedSegment)
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)
	var statuses []string
	q := h.deps.DB.Table("pay_records").Select("status").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", p.ID, memberIDs)
	if p.IsSplit && segment != nil {
		q = q.Where("segment = ?", *segment)
	}
	if len(memberIDs) > 0 {
		q.Pluck("status", &statuses)
	}
	if len(statuses) == 0 {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data payroll untuk dikunci.")
		return
	}
	if len(statuses) < len(memberIDs) {
		httpx.Err(w, http.StatusForbidden, "Lengkapi dan finalisasi semua anggota sebelum mengunci payroll.")
		return
	}
	for _, s := range statuses {
		if s != "generated" {
			httpx.Err(w, http.StatusForbidden, "Finalisasi dulu sebelum mengunci payroll.")
			return
		}
	}
	updates := h.deps.DB.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", p.ID, memberIDs)
	if p.IsSplit && segment != nil {
		updates = updates.Where("segment = ?", *segment)
	}
	if err := updates.Updates(map[string]any{"status": "locked", "locked_at": time.Now(), "updated_at": time.Now()}).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal mengunci payroll.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Payroll berhasil dikunci.", "mode": "on_record", "record_status": "locked",
	})
}

func (h *handler) gajiUnlock(w http.ResponseWriter, r *http.Request) {
	if !h.requirePayrollGroup(w) {
		return
	}
	body := decodeBody(r)
	periodID, _ := asInt(body["period_id"])
	workBaseID, _ := asInt(body["work_base_id"])
	requestedSegment, _ := asString(body["segment"])
	password, _ := asString(body["password"])
	errors := map[string][]string{}
	if periodID <= 0 {
		errors["period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih — payroll selalu diambil per buku."}
	}
	if strings.TrimSpace(password) == "" {
		errors["password"] = []string{"Password wajib diisi."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	p, ok := LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	segment := resolveSegment(p, requestedSegment)
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, int64(workBaseID))
	var count int64
	q := h.deps.DB.Table("pay_records").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", p.ID, memberIDs)
	if p.IsSplit && segment != nil {
		q = q.Where("segment = ?", *segment)
	}
	if len(memberIDs) == 0 {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data payroll.")
		return
	}
	q.Count(&count)
	if count == 0 {
		httpx.Err(w, http.StatusNotFound, "Tidak ada data payroll.")
		return
	}
	var stored sql.NullString
	h.deps.DB.Table("system_settings").Select("value").
		Where("`key` = ? AND deleted_at IS NULL", "payroll_lock_password").Limit(1).Scan(&stored)
	if !stored.Valid || stored.String == "" {
		httpx.Err(w, http.StatusForbidden, "Password salah.")
		return
	}
	if strings.HasPrefix(stored.String, "$2") {
		if bcrypt.CompareHashAndPassword([]byte(stored.String), []byte(password)) != nil {
			httpx.Err(w, http.StatusForbidden, "Password salah.")
			return
		}
	} else if stored.String != password {
		httpx.Err(w, http.StatusForbidden, "Password salah.")
		return
	} else if hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost); err == nil {
		var uid int64
		if u := h.userID(r); u != nil {
			uid = *u
		}
		_ = h.upsertSystemSetting("payroll", "payroll_lock_password", string(hash), "string", uid, dbNow())
	}
	updates := h.deps.DB.Table("pay_records").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ? AND status = ?", p.ID, memberIDs, "locked")
	if p.IsSplit && segment != nil {
		updates = updates.Where("segment = ?", *segment)
	}
	if err := updates.Updates(map[string]any{"status": "generated", "locked_at": nil, "updated_at": time.Now()}).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuka kunci payroll.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Payroll berhasil dibuka kuncinya (status generated).",
		"mode":    "on_record", "record_status": "generated",
	})
}

func (h *handler) gajiSyncMissing(w http.ResponseWriter, r *http.Request) {
	p, workBaseID, requestedSegment, ok := h.validatePeriodWorkBase(w, r)
	if !ok {
		return
	}
	segment := resolveSegment(p, requestedSegment)
	memberIDs := payrollMemberIDs(h.deps.DB, p.ID, workBaseID)

	var locked int64
	q := h.deps.DB.Table("pay_records").
		Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ? AND status = ?", p.ID, memberIDs, "locked")
	if p.IsSplit && segment != nil {
		q = q.Where("segment = ?", *segment)
	}
	if len(memberIDs) > 0 {
		q.Count(&locked)
	}
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden, "Payroll periode ini sudah dikunci. Buka kunci dulu sebelum menambahkan record.")
		return
	}

	existing := map[int64]bool{}
	if len(memberIDs) > 0 {
		var ids []int64
		eq := h.deps.DB.Table("pay_records").Select("employee_id").
			Where("pay_period_id = ? AND deleted_at IS NULL AND employee_id IN ?", p.ID, memberIDs)
		if p.IsSplit && segment != nil {
			eq = eq.Where("segment = ?", *segment)
		}
		eq.Pluck("employee_id", &ids)
		for _, id := range ids {
			existing[id] = true
		}
	}

	rows, err := h.computeOnTheFly(p, segment, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menghitung kasbon: "+err.Error())
		return
	}
	created, skipped := 0, 0
	pphRows, _ := pphreadservice.NewReadService(h.deps.DB).ForPeriod(p.ID, workBaseID, memberIDs)
	uid := h.userID(r)
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			if existing[row.EmpID] {
				skipped++
				continue
			}
			rec := payRecordInsert{
				UUID: uuid(), PayPeriodID: p.ID, EmployeeID: row.EmpID, Segment: row.Segment,
				Status: "draft", GajiPokok: row.GajiPokok, Premi: row.Premi, Insentif: row.Insentif,
				TJMasaKerja: row.TJMasaKerja, Tunjangan: row.Tunjangan, HariKerja: row.HariKerja,
				Lm: row.Lm, LmCount: row.LmCount,
				LemburCount: row.LemburCount, Gaji: row.Gaji, UpahLembur: row.UpahLembur,
				PremiHadir: row.PremiHadir, Revisi: row.Revisi, GajiKotor: row.GajiKotor,
				BpjsTk: row.BpjsTk, BpjsKs: row.BpjsKs, BpjsPen: row.BpjsPen, Pph: row.Pph,
				Cashbon: row.Cashbon, PotonganLain: row.PotonganLain, Pblt: row.Pblt, GajiBersih: row.GajiBersih,
				ConfigSnapshot: h.snapshotJSON(p, row.Components, map[string]any{"gaji_kotor": row.GajiKotor, "pph": row.Pph, "potongan_lain": row.PotonganLain, "gaji_bersih": row.GajiBersih}, pphSnapshot(pphRows, row.EmpID)),
				CreatedBy:      uid, UpdatedBy: uid, CreatedAt: time.Now(), UpdatedAt: time.Now(),
			}
			if err := tx.Table("pay_records").Create(&rec).Error; err != nil {
				return err
			}
			created++
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menambahkan record payroll.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": strconv.Itoa(created) + " karyawan baru ditambahkan; " + strconv.Itoa(skipped) + " sudah ada (diabaikan).",
		"created": created, "skipped": skipped,
	})
}

func (h *handler) gajiUpahLembur(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var rec struct {
		ID           int64   `gorm:"column:id"`
		EmployeeID   int64   `gorm:"column:employee_id"`
		PayPeriodID  int64   `gorm:"column:pay_period_id"`
		Status       string  `gorm:"column:status"`
		GajiPokok    float64 `gorm:"column:gaji_pokok"`
		TJMasaKerja  float64 `gorm:"column:tj_masa_kerja"`
		Tunjangan    float64 `gorm:"column:tunjangan"`
		Lm           int     `gorm:"column:lm"`
		LmCount      int     `gorm:"column:lm_count"`
		LemburCount  int     `gorm:"column:lembur_count"`
		Gaji         float64 `gorm:"column:gaji"`
		PremiHadir   float64 `gorm:"column:premi_hadir"`
		Revisi       float64 `gorm:"column:revisi"`
		BpjsTk       float64 `gorm:"column:bpjs_tk"`
		BpjsKs       float64 `gorm:"column:bpjs_ks"`
		BpjsPen      float64 `gorm:"column:bpjs_pen"`
		Cashbon      float64 `gorm:"column:cashbon"`
		PotonganLain float64 `gorm:"column:potongan_lain"`
		Pph          float64 `gorm:"column:pph"`
	}
	err := h.deps.DB.Table("pay_records").
		Select(`id, employee_id, pay_period_id, status, gaji_pokok, tj_masa_kerja, tunjangan, lm, lm_count,
			lembur_count, gaji, premi_hadir, revisi, bpjs_tk, bpjs_ks, bpjs_pen, cashbon, potongan_lain, pph`).
		Where("id = ? AND deleted_at IS NULL", id).Take(&rec).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if rec.Status == "locked" {
		httpx.Err(w, http.StatusForbidden, "Payroll sudah dikunci.")
		return
	}
	body := decodeBody(r)
	fields := []string{"lm", "lm_count", "lembur_count"}
	for _, f := range fields {
		if v, present := body[f]; present {
			n, ok := asInt(v)
			if !ok || n < 0 {
				invalid(w, f, "Nilai lembur tidak boleh negatif.")
				return
			}
			switch f {
			case "lm":
				rec.Lm = n
			case "lm_count":
				rec.LmCount = n
			case "lembur_count":
				rec.LemburCount = n
			}
		}
	}

	gc := h.employeeGroupCode(rec.EmployeeID)
	if gc == "ALL IN" {
		rec.LemburCount = 0
		rec.LmCount = 0
	} else if gc == "DRIVER" {
		rec.LemburCount = 0
	}
	overtimePay, err := overtimePayByEmployee(h.deps.DB, rec.PayPeriodID, []int64{rec.EmployeeID})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data uang lembur.")
		return
	}
	mealEmployees, err := mealTemplateEmployees(h.deps.DB, []int64{rec.EmployeeID})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat data uang makan.")
		return
	}
	upahLembur := overtimePay[rec.EmployeeID]
	if mealEmployees[rec.EmployeeID] {
		// Penerima uang makan tidak dapat uang lembur dan LM/LBR = 0.
		rec.Lm = 0
		rec.LmCount = 0
		rec.LemburCount = 0
		upahLembur = 0
	}
	gajiKotor := round2(rec.Gaji + rec.Tunjangan + upahLembur + rec.PremiHadir + rec.Revisi + rec.TJMasaKerja)
	beforeRounding := gajiKotor - rec.BpjsTk - rec.BpjsKs - rec.BpjsPen - rec.Cashbon - rec.PotonganLain - rec.Pph
	rounded := ceil100(beforeRounding)
	pblt := round2(rounded - beforeRounding)
	updates := map[string]any{
		"lm": rec.Lm, "lm_count": rec.LmCount, "lembur_count": rec.LemburCount,
		"upah_lembur": upahLembur, "gaji_kotor": gajiKotor, "pblt": pblt,
		"gaji_bersih": rounded, "updated_at": time.Now(),
	}
	if u := auth.UserFrom(r.Context()); u != nil {
		updates["updated_by"] = u.ID
	}
	if err := h.deps.DB.Table("pay_records").Where("id = ?", id).Updates(updates).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan data lembur.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Data lembur berhasil diupdate.",
		"data": httpx.H{
			"id": id, "lm": rec.Lm, "lm_count": rec.LmCount, "lembur_count": rec.LemburCount,
			"cashbon": rec.Cashbon, "upah_lembur": upahLembur, "pblt": pblt,
			"total": gajiKotor, "gaji_bersih": rounded,
		},
	})
}

func (h *handler) gajiTransferInfo(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var rec struct {
		ID         int64          `gorm:"column:id"`
		EmployeeID int64          `gorm:"column:employee_id"`
		Status     string         `gorm:"column:status"`
		Notes      sql.NullString `gorm:"column:notes"`
	}
	err := h.deps.DB.Table("pay_records").Select("id, employee_id, status, notes").
		Where("id = ? AND deleted_at IS NULL", id).Take(&rec).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	if rec.Status == "locked" {
		httpx.Err(w, http.StatusForbidden, "Payroll sudah dikunci.")
		return
	}
	body := decodeBody(r)
	if v, present := body["bank_cabang"]; present {
		s, _ := asString(v)
		if len(s) > 100 {
			invalid(w, "bank_cabang", "Cabang maksimal 100 karakter.")
			return
		}
		if err := h.setEmployeeBankCabang(rec.EmployeeID, s, h.userID(r)); err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan cabang bank.")
			return
		}
	}
	if v, present := body["notes"]; present {
		var notes any
		if v == nil {
			notes = nil
		} else {
			s, _ := asString(v)
			if len(s) > 500 {
				invalid(w, "notes", "Keterangan maksimal 500 karakter.")
				return
			}
			notes = s
			rec.Notes = sql.NullString{String: s, Valid: true}
		}
		_ = h.deps.DB.Table("pay_records").Where("id = ?", id).
			Updates(map[string]any{"notes": notes, "updated_at": time.Now()}).Error
	}
	var bankCabang string
	_ = h.deps.DB.Table("employee_profiles").Select("COALESCE(bank_cabang,'')").
		Where("employee_id = ? AND deleted_at IS NULL", rec.EmployeeID).Limit(1).Scan(&bankCabang)
	notes := ""
	if rec.Notes.Valid {
		notes = rec.Notes.String
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Data transfer berhasil diupdate.",
		"data": httpx.H{
			"id": id, "employee_id": rec.EmployeeID, "bank_cabang": bankCabang, "notes": notes,
		},
	})
}

func (h *handler) setEmployeeBankCabang(employeeID int64, value string, uid *int64) error {
	return employeesmodule.NewService(h.deps.DB).UpdateBankCabang(employeeID, value, uid)
}

func (h *handler) gajiBulkUpdateCabang(w http.ResponseWriter, r *http.Request) {
	body := decodeBody(r)
	periodID, _ := asInt(body["period_id"])
	workBaseID, _ := asInt(body["work_base_id"])
	segment, _ := asString(body["segment"])
	bankCabang, _ := asString(body["bank_cabang"])
	errors := map[string][]string{}
	if periodID <= 0 {
		errors["period_id"] = []string{"Periode payroll wajib dipilih."}
	}
	if workBaseID <= 0 {
		errors["work_base_id"] = []string{"Work base wajib dipilih."}
	}
	if segment != "" && segment != "A" && segment != "B" {
		errors["segment"] = []string{"Segment hanya boleh A atau B."}
	}
	if strings.TrimSpace(bankCabang) == "" {
		errors["bank_cabang"] = []string{"Cabang wajib diisi."}
	}
	if len(errors) > 0 {
		httpx.Validation(w, errors)
		return
	}
	if len(bankCabang) > 100 {
		invalid(w, "bank_cabang", "Cabang maksimal 100 karakter.")
		return
	}
	p, ok := LoadPeriod(h.deps.DB, int64(periodID))
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	if workBaseID > 0 && !workBaseExists(h.deps.DB, int64(workBaseID)) {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	query := h.deps.DB.Table("pay_records").Where("pay_period_id = ? AND deleted_at IS NULL", p.ID)
	if workBaseID > 0 {
		query = query.Where("employee_id IN ?", payrollMemberIDs(h.deps.DB, p.ID, int64(workBaseID)))
	}
	if segment != "" {
		query = query.Where("segment = ?", segment)
	}
	var locked int64
	query.Where("status = ?", "locked").Count(&locked)
	if locked > 0 {
		httpx.Err(w, http.StatusForbidden, "Payroll sudah dikunci — tidak bisa bulk update.")
		return
	}
	// The locked filter above must not leak into the read below: rebuild the
	// query from scratch (old bug: mutating builder returned zero employees).
	readQuery := h.deps.DB.Table("pay_records").Select("employee_id").
		Where("pay_period_id = ? AND deleted_at IS NULL", p.ID)
	if workBaseID > 0 {
		readQuery = readQuery.Where("employee_id IN ?", payrollMemberIDs(h.deps.DB, p.ID, int64(workBaseID)))
	}
	if segment != "" {
		readQuery = readQuery.Where("segment = ?", segment)
	}
	var employeeIDs []int64
	readQuery.Pluck("employee_id", &employeeIDs)
	seen := map[int64]bool{}
	uniqueIDs := employeeIDs[:0]
	for _, id := range employeeIDs {
		if !seen[id] {
			seen[id] = true
			uniqueIDs = append(uniqueIDs, id)
		}
	}
	uid := h.userID(r)
	updated, failed := 0, 0
	for _, empID := range uniqueIDs {
		if err := h.setEmployeeBankCabang(empID, bankCabang, uid); err != nil {
			failed++
			continue
		}
		updated++
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message":       "Cabang berhasil diupdate untuk " + strconv.Itoa(updated) + " karyawan; gagal " + strconv.Itoa(failed) + ".",
		"updated_count": updated,
		"failed_count":  failed,
	})
}
