package laporan

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

const absensiStaffConfigType = "laporan_absensi_staff"

// Default kelompok karyawan staff: grup POLA KERJA OFFICE STAFF dan
// OFFICE STAFF PRODUKSI (lihat docs/absensi staff.xlsx). HR dapat mengubah
// pilihan ini lewat Pengaturan Umum kelompok Absensi Staff.
var defaultAbsensiStaffGroupCodes = []string{"POLA-OS", "POLA-OSP"}

// absensiStaffGroupCodes membaca pilihan kelompok staff yang berlaku untuk
// semua halaman dalam kelompok Absensi Staff dari report_configs.
func (h *handler) absensiStaffGroupCodes() []string {
	stored := h.loadStoredConfig(absensiStaffConfigType)
	if stored.Exists && stored.Groups != nil {
		return stored.Groups
	}
	return append([]string{}, defaultAbsensiStaffGroupCodes...)
}

type absensiStaffRateRow struct {
	Bucket     string  `json:"bucket"`
	Jabatan    string  `json:"jabatan"`
	UM         float64 `json:"um"`
	SabtuDua   float64 `json:"sabtu_dua"`
	SabtuFull  float64 `json:"sabtu_full"`
	MingguHalf float64 `json:"minggu_half"`
	MingguFull float64 `json:"minggu_full"`
}

type absensiStaffDay struct {
	Date         string  `json:"date"`
	ScanIn       string  `json:"scan_in"`
	ScanOut      string  `json:"scan_out"`
	TotalMinutes int     `json:"total_minutes"`
	TotalJam     string  `json:"total_jam"`
	Ket          string  `json:"ket"`
	Nominal      float64 `json:"nominal"`
	Keterangan   string  `json:"keterangan"`
}

type absensiStaffEmployee struct {
	ID           int64             `json:"id"`
	No           int               `json:"no"`
	NIK          string            `json:"nik"`
	Name         string            `json:"name"`
	Jabatan      string            `json:"jabatan"`
	Bucket       string            `json:"bucket"`
	Rows         []absensiStaffDay `json:"rows"`
	TotalNominal float64           `json:"total_nominal"`
}

type absensiStaffResult struct {
	Employees    []absensiStaffEmployee
	Rates        []absensiStaffRateRow
	TotalNominal float64
}

func defaultAbsensiStaffRates() map[string]absensiStaffRateRow {
	return map[string]absensiStaffRateRow{
		"ALLIN": {
			Bucket: "ALLIN", Jabatan: "ALL IN", UM: 15000,
			SabtuDua: 50000, SabtuFull: 100000, MingguHalf: 100000, MingguFull: 200000,
		},
		"KASHIFT": {
			Bucket: "KASHIFT", Jabatan: "KEPALA SHIFT", UM: 15000,
			SabtuDua: 52522, SabtuFull: 105000, MingguHalf: 105000, MingguFull: 210000,
		},
		"KABAG": {
			Bucket: "KABAG", Jabatan: "KABAG", UM: 15000,
			SabtuDua: 55000, SabtuFull: 110000, MingguHalf: 110000, MingguFull: 220000,
		},
		"PIMPINAN": {
			Bucket: "PIMPINAN", Jabatan: "PIMPINAN", UM: 15000,
			SabtuDua: 60000, SabtuFull: 120000, MingguHalf: 120000, MingguFull: 220000,
		},
	}
}

func absensiStaffRateOrder() []string {
	return []string{"ALLIN", "KASHIFT", "KABAG", "PIMPINAN"}
}

// loadAbsensiStaffRates membaca tarif bucket dari attendance_configs
// (halaman hitung-lembur-rate-um) dengan fallback default yang sama dengan
// mesin hitung lembur. Bucket PIMPINAN tidak ada di mesin, hanya tampil di
// tabel referensi seperti pada xlsx.
func (h *handler) loadAbsensiStaffRates() (map[string]absensiStaffRateRow, map[int64]bool, map[int64]bool) {
	rates := defaultAbsensiStaffRates()
	kabag := map[int64]bool{}
	kashift := map[int64]bool{}

	var raw string
	h.d.DB.Raw(`SELECT COALESCE(config,'') FROM attendance_configs
		WHERE page = 'hitung-lembur-rate-um' ORDER BY id DESC LIMIT 1`).Scan(&raw)
	if strings.TrimSpace(raw) == "" {
		return rates, kabag, kashift
	}

	var parsed struct {
		BucketMembers map[string][]int64            `json:"bucket_members"`
		Rates         map[string]map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return rates, kabag, kashift
	}
	for bucket, fields := range parsed.Rates {
		key := strings.ToUpper(strings.TrimSpace(bucket))
		row, ok := rates[key]
		if !ok {
			continue
		}
		if v := fields["weekday"]; v > 0 {
			row.UM = v
		}
		if v := fields["sabtu_dua"]; v > 0 {
			row.SabtuDua = v
		}
		if v := fields["sabtu_full"]; v > 0 {
			row.SabtuFull = v
		}
		if v := fields["minggu_half"]; v > 0 {
			row.MingguHalf = v
		}
		if v := fields["minggu_full"]; v > 0 {
			row.MingguFull = v
		}
		rates[key] = row
	}
	for _, id := range parsed.BucketMembers["KABAG"] {
		kabag[id] = true
	}
	for _, id := range parsed.BucketMembers["KASHIFT"] {
		kashift[id] = true
	}
	return rates, kabag, kashift
}

func absensiStaffBucketLabel(bucket string) string {
	switch strings.ToUpper(strings.TrimSpace(bucket)) {
	case "ALLIN":
		return "ALL IN"
	case "KASHIFT":
		return "KEPALA SHIFT"
	case "KABAG":
		return "KABAG"
	case "PIMPINAN":
		return "PIMPINAN"
	}
	return bucket
}

// absensiStaffKet memetakan um_code mesin lembur + jenis hari ke label
// kolom Ket pada xlsx: UM, DUA, FULL, 1/2 HK, L.
func absensiStaffKet(code, date string, holidays map[string]bool) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	weekday := time.Monday
	if t, err := time.Parse("2006-01-02", date); err == nil {
		weekday = t.Weekday()
	}
	isHoliday := holidays[date]
	switch strings.ToLower(code) {
	case "dua":
		return "UM"
	case "half":
		if weekday == time.Saturday && !isHoliday {
			return "DUA"
		}
		return "1/2 HK"
	case "full":
		if weekday == time.Saturday && !isHoliday {
			return "FULL"
		}
		return "L"
	}
	return strings.ToUpper(code)
}

func absensiStaffKeterangan(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "skt", "sakit":
		return "SAKIT"
	case "ct", "cth", "cti", "ctm", "cuti":
		return "CUTI"
	case "itm", "imt", "ipa", "izin":
		return "IZIN"
	}
	return ""
}

func absensiStaffDateRange(start, end string) []string {
	s, err1 := time.Parse("2006-01-02", start)
	e, err2 := time.Parse("2006-01-02", end)
	if err1 != nil || err2 != nil || e.Before(s) {
		return nil
	}
	out := make([]string, 0, int(e.Sub(s).Hours()/24)+1)
	for d := s; !d.After(e); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

func absensiStaffParseDateTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "0000-00-00") {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil && t.Year() > 1900 {
			return t, true
		}
	}
	return time.Time{}, false
}

func absensiStaffDurationHM(minutes int) string {
	if minutes < 0 {
		minutes = 0
	}
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

type absensiStaffPrep struct {
	CheckIn  string
	CheckOut string
	Status   string
}

type absensiStaffOvertime struct {
	UMCode  string
	Nominal float64
	Bucket  string
}

// absensiStaffIDs mengembalikan himpunan employee_id periode yang menjadi
// anggota kelompok karyawan staff terpilih.
func (h *handler) absensiStaffIDs(memberIDs []int64, start, end string, groupCodes []string) map[int64]bool {
	out := map[int64]bool{}
	if len(memberIDs) == 0 || len(groupCodes) == 0 {
		return out
	}
	var ids []int64
	h.d.DB.Raw(`SELECT DISTINCT gm.employee_id
		FROM employee_group_members gm
		JOIN employee_group_masters m ON m.id = gm.employee_group_master_id
		WHERE gm.deleted_at IS NULL AND m.deleted_at IS NULL
		  AND m.code IN ?
		  AND (gm.start_date IS NULL OR gm.start_date <= ?)
		  AND (gm.end_date IS NULL OR gm.end_date >= ?)`,
		groupCodes, end, start).Scan(&ids)

	members := map[int64]bool{}
	for _, id := range memberIDs {
		members[id] = true
	}
	for _, id := range ids {
		if members[id] {
			out[id] = true
		}
	}
	return out
}

// loadAbsensiStaffEmployees mengembalikan karyawan periode/work base yang
// masuk kelompok staff (sesuai Pengaturan Umum Absensi Staff), urut nama.
func (h *handler) loadAbsensiStaffEmployees(f *filters) []employeeInfo {
	start, end := f.Period.StartDate, f.Period.EndDate
	members := h.loadEmployees(f.Period, f.WorkBaseID)
	if len(members) == 0 {
		return []employeeInfo{}
	}
	memberIDs := make([]int64, 0, len(members))
	for i := range members {
		memberIDs = append(memberIDs, members[i].ID)
	}
	staffIDs := h.absensiStaffIDs(memberIDs, start, end, h.absensiStaffGroupCodes())
	employees := make([]employeeInfo, 0, len(staffIDs))
	for i := range members {
		if staffIDs[members[i].ID] {
			employees = append(employees, members[i])
		}
	}
	sort.SliceStable(employees, func(i, j int) bool {
		return strings.ToUpper(employees[i].Name) < strings.ToUpper(employees[j].Name)
	})
	return employees
}

func resolveAbsensiStaffBucket(empID int64, stored string, kabag, kashift map[int64]bool) string {
	bucket := strings.ToUpper(strings.TrimSpace(stored))
	if bucket == "" {
		switch {
		case kabag[empID]:
			bucket = "KABAG"
		case kashift[empID]:
			bucket = "KASHIFT"
		default:
			bucket = "ALLIN"
		}
	}
	return bucket
}

func (h *handler) buildAbsensiStaff(f *filters) absensiStaffResult {
	res := absensiStaffResult{
		Employees: []absensiStaffEmployee{},
	}
	rates, kabag, kashift := h.loadAbsensiStaffRates()
	for _, key := range absensiStaffRateOrder() {
		res.Rates = append(res.Rates, rates[key])
	}

	start, end := f.Period.StartDate, f.Period.EndDate
	dates := absensiStaffDateRange(start, end)
	if len(dates) == 0 {
		return res
	}

	employees := h.loadAbsensiStaffEmployees(f)
	if len(employees) == 0 {
		return res
	}

	ids := make([]int64, 0, len(employees))
	for i := range employees {
		ids = append(ids, employees[i].ID)
	}

	// att_prepares: scan masuk/pulang, status, dan total jam (murni selisih scan).
	preps := map[string]absensiStaffPrep{}
	var prepareRows []struct {
		EmployeeID int64          `gorm:"column:employee_id"`
		Date       string         `gorm:"column:date"`
		CheckIn    sql.NullString `gorm:"column:check_in"`
		CheckOut   sql.NullString `gorm:"column:check_out"`
		Status     string         `gorm:"column:status"`
	}
	if err := h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
			DATE_FORMAT(check_in,'%Y-%m-%d %H:%i:%s') AS check_in,
			DATE_FORMAT(check_out,'%Y-%m-%d %H:%i:%s') AS check_out,
			COALESCE(status,'') AS status
		FROM att_prepares
		WHERE deleted_at IS NULL AND employee_id IN ? AND date BETWEEN ? AND ?`,
		ids, start, end).Scan(&prepareRows).Error; err == nil {
		for _, r := range prepareRows {
			key := fmt.Sprintf("%d|%s", r.EmployeeID, r.Date)
			entry := absensiStaffPrep{Status: r.Status}
			if r.CheckIn.Valid {
				entry.CheckIn = r.CheckIn.String
			}
			if r.CheckOut.Valid {
				entry.CheckOut = r.CheckOut.String
			}
			preps[key] = entry
		}
	}

	// employee_overtime: um_code, nominal, dan bucket (jabatan) dari komponen.
	overtimes := map[string]absensiStaffOvertime{}
	storedBuckets := map[int64]string{}
	var overtimeRows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Date       string  `gorm:"column:date"`
		UMCode     string  `gorm:"column:um_code"`
		Nominal    float64 `gorm:"column:nominal"`
		Bucket     string  `gorm:"column:bucket"`
	}
	if err := h.d.DB.Raw(`SELECT employee_id, DATE_FORMAT(date,'%Y-%m-%d') AS date,
			COALESCE(um_code,'') AS um_code,
			COALESCE(nominal,0) AS nominal,
			COALESCE(JSON_UNQUOTE(JSON_EXTRACT(komponen,'$.bucket')),'') AS bucket
		FROM employee_overtime
		WHERE deleted_at IS NULL AND pay_periode_id = ? AND employee_id IN ?
		  AND date BETWEEN ? AND ?`,
		f.PeriodID, ids, start, end).Scan(&overtimeRows).Error; err == nil {
		for _, r := range overtimeRows {
			key := fmt.Sprintf("%d|%s", r.EmployeeID, r.Date)
			entry := overtimes[key]
			if r.UMCode != "" {
				entry.UMCode = r.UMCode
			}
			entry.Nominal += r.Nominal
			if r.Bucket != "" {
				entry.Bucket = strings.ToUpper(strings.TrimSpace(r.Bucket))
			}
			overtimes[key] = entry
			if r.Bucket != "" && storedBuckets[r.EmployeeID] == "" {
				storedBuckets[r.EmployeeID] = strings.ToUpper(strings.TrimSpace(r.Bucket))
			}
		}
	}

	holidays := map[string]bool{}
	var holidayDates []string
	if err := h.d.DB.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d')
		FROM sch_holidays WHERE deleted_at IS NULL AND date BETWEEN ? AND ?`,
		start, end).Scan(&holidayDates).Error; err == nil {
		for _, d := range holidayDates {
			holidays[d] = true
		}
	}

	for i := range employees {
		emp := &employees[i]
		bucket := resolveAbsensiStaffBucket(emp.ID, storedBuckets[emp.ID], kabag, kashift)
		if _, ok := rates[bucket]; !ok {
			bucket = "ALLIN"
		}

		row := absensiStaffEmployee{
			ID: emp.ID, No: i + 1, NIK: emp.NIP, Name: emp.Name,
			Jabatan: absensiStaffBucketLabel(bucket), Bucket: bucket,
			Rows: make([]absensiStaffDay, 0, len(dates)),
		}

		for _, date := range dates {
			key := fmt.Sprintf("%d|%s", emp.ID, date)
			day := absensiStaffDay{Date: date, TotalJam: "00:00"}

			if p, ok := preps[key]; ok {
				day.Keterangan = absensiStaffKeterangan(p.Status)
				inTime, hasIn := absensiStaffParseDateTime(p.CheckIn)
				outTime, hasOut := absensiStaffParseDateTime(p.CheckOut)
				if hasIn {
					day.ScanIn = inTime.Format("15:04")
				}
				if hasOut {
					day.ScanOut = outTime.Format("15:04")
				}
				if hasIn && hasOut {
					diff := outTime.Sub(inTime)
					if diff < 0 {
						diff += 24 * time.Hour
					}
					day.TotalMinutes = int(diff.Minutes())
					day.TotalJam = absensiStaffDurationHM(day.TotalMinutes)
				}
			}

			if ot, ok := overtimes[key]; ok {
				day.Ket = absensiStaffKet(ot.UMCode, date, holidays)
				day.Nominal = round2(ot.Nominal)
			}

			row.TotalNominal += day.Nominal
			row.Rows = append(row.Rows, day)
		}
		row.TotalNominal = round2(row.TotalNominal)
		res.TotalNominal += row.TotalNominal
		res.Employees = append(res.Employees, row)
	}
	res.TotalNominal = round2(res.TotalNominal)
	return res
}

func (h *handler) absensiStaffExportGroup(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "export grup absensi staff")
	if !ok {
		return
	}

	absRes := h.buildAbsensiStaff(f)
	if len(absRes.Employees) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data absensi staff untuk diekspor pada periode & buku ini.")
		return
	}
	lemburRes := h.buildLemburStaff(f)
	resumeRes := h.buildResumeUmStaff(f)
	rekapRes := h.buildRekapAbsensiStaff(f)

	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	h.buildAbsensiStaffSheet(x, "Laporan Absensi Staff", absRes)
	h.buildLemburStaffSheet(x, "UM dan Lembur Staff", lemburRes)
	h.buildResumeUmStaffSheet(x, "Resume UM Staff", resumeRes)
	h.buildRekapAbsensiStaffSheet(x, "Rekap Absensi Staff", f.Period, rekapRes)

	filename := "Absensi_Staff_" + safeFile(f.Period.Name) + ".xlsx"
	h.sendWorkbook(w, x, filename)
}

func (h *handler) absensiStaffData(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan absensi staff")
	if !ok {
		return
	}
	res := h.buildAbsensiStaff(f)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":          res.Employees,
		"rates":         res.Rates,
		"total_nominal": res.TotalNominal,
		"period":        h.payrollPeriodPayload(f.Period, ""),
	})
}

func (h *handler) absensiStaffExport(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan absensi staff")
	if !ok {
		return
	}
	res := h.buildAbsensiStaff(f)
	if len(res.Employees) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data absensi staff untuk diekspor pada periode & buku ini.")
		return
	}
	filename := "Absensi_Staff_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeAbsensiStaffWorkbook(w, res, filename)
}

func (h *handler) writeAbsensiStaffWorkbook(w http.ResponseWriter, res absensiStaffResult, filename string) {
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	h.buildAbsensiStaffSheet(x, "Sheet1", res)
	h.sendWorkbook(w, x, filename)
}

func (h *handler) buildAbsensiStaffSheet(x *excelize.File, sheet string, res absensiStaffResult) {
	prepareSheetName(x, sheet)

	border := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
	headStyle, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10},
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	refLeft, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	refMoney, _ := x.NewStyle(&excelize.Style{
		Border:       border,
		CustomNumFmt: strPtr(`"Rp" #,##0`),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	noteStyle, _ := x.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FF0000"},
	})
	cellLeft, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	cellCenter, _ := x.NewStyle(&excelize.Style{
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	cellMoney, _ := x.NewStyle(&excelize.Style{
		Border:       border,
		CustomNumFmt: strPtr(`"Rp" #,##0`),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	totalCenter, _ := x.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Border:    border,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	totalMoney, _ := x.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true},
		Border:       border,
		CustomNumFmt: strPtr(`"Rp" #,##0`),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})

	// ── Tabel referensi tarif (baris 1-7, sama seperti xlsx) ──
	_ = x.SetCellValue(sheet, "C1", "JABATAN")
	_ = x.MergeCell(sheet, "C1", "C2")
	_ = x.SetCellValue(sheet, "E1", "UM           (11 JAM KERJA)")
	_ = x.MergeCell(sheet, "E1", "E2")
	_ = x.SetCellValue(sheet, "F1", "LEMBUR SABTU/ TANGGAL MERAH")
	_ = x.MergeCell(sheet, "F1", "G1")
	_ = x.SetCellValue(sheet, "F2", "2  (8 JAM KERJA)")
	_ = x.SetCellValue(sheet, "G2", "FULL (10 JAM KERJA)")
	_ = x.SetCellValue(sheet, "H1", "LEMBUR MINGGU")
	_ = x.MergeCell(sheet, "H1", "I1")
	_ = x.SetCellValue(sheet, "H2", "1/2 HR (4 JAM KERJA)")
	_ = x.SetCellValue(sheet, "I2", "L (8JAM KERJA)")
	_ = x.SetCellStyle(sheet, "C1", "I2", headStyle)

	rowNum := 3
	for _, rate := range res.Rates {
		_ = x.SetCellValue(sheet, fmt.Sprintf("C%d", rowNum), rate.Jabatan)
		_ = x.SetCellValue(sheet, fmt.Sprintf("E%d", rowNum), rate.UM)
		_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", rowNum), rate.SabtuDua)
		_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), rate.SabtuFull)
		_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", rowNum), rate.MingguHalf)
		_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), rate.MingguFull)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("C%d", rowNum), fmt.Sprintf("C%d", rowNum), refLeft)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("E%d", rowNum), fmt.Sprintf("I%d", rowNum), refMoney)
		rowNum++
	}
	_ = x.SetCellValue(sheet, "C7", "TOLERANSI MAKSIMAL 10 MENIT")
	_ = x.SetCellStyle(sheet, "C7", "C7", noteStyle)

	// ── Blok per karyawan ──
	const headerRowHeight = 18
	blockHeader := []string{
		"NO", "NIK", "Nama", "Jabatan", "Tanggal", "Scan Masuk", "Scan Pulang",
		"Ket(Um,Dua,Full,1/2 Hk,L)", "Total Jam", "Nominal", "Keterangan",
	}

	rowNum = 8
	for _, emp := range res.Employees {
		for i, title := range blockHeader {
			cell := fmt.Sprintf("%s%d", colName(i+1), rowNum)
			_ = x.SetCellValue(sheet, cell, title)
		}
		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("K%d", rowNum), headStyle)
		_ = x.SetRowHeight(sheet, rowNum, headerRowHeight)
		rowNum++

		for _, day := range emp.Rows {
			_ = x.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), emp.No)
			_ = x.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), emp.NIK)
			_ = x.SetCellValue(sheet, fmt.Sprintf("C%d", rowNum), emp.Name)
			_ = x.SetCellValue(sheet, fmt.Sprintf("D%d", rowNum), emp.Jabatan)
			_ = x.SetCellValue(sheet, fmt.Sprintf("E%d", rowNum), day.Date)
			_ = x.SetCellValue(sheet, fmt.Sprintf("F%d", rowNum), day.ScanIn)
			_ = x.SetCellValue(sheet, fmt.Sprintf("G%d", rowNum), day.ScanOut)
			_ = x.SetCellValue(sheet, fmt.Sprintf("H%d", rowNum), day.Ket)
			_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), day.TotalJam)
			if day.Nominal > 0 {
				_ = x.SetCellValue(sheet, fmt.Sprintf("J%d", rowNum), day.Nominal)
			}
			_ = x.SetCellValue(sheet, fmt.Sprintf("K%d", rowNum), day.Keterangan)

			_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("B%d", rowNum), cellCenter)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("C%d", rowNum), fmt.Sprintf("E%d", rowNum), cellLeft)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("F%d", rowNum), fmt.Sprintf("I%d", rowNum), cellCenter)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("J%d", rowNum), fmt.Sprintf("J%d", rowNum), cellMoney)
			_ = x.SetCellStyle(sheet, fmt.Sprintf("K%d", rowNum), fmt.Sprintf("K%d", rowNum), cellLeft)
			rowNum++
		}

		_ = x.SetCellValue(sheet, fmt.Sprintf("I%d", rowNum), "TOTAL")
		_ = x.SetCellValue(sheet, fmt.Sprintf("J%d", rowNum), emp.TotalNominal)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("H%d", rowNum), cellCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("I%d", rowNum), fmt.Sprintf("I%d", rowNum), totalCenter)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("J%d", rowNum), fmt.Sprintf("J%d", rowNum), totalMoney)
		_ = x.SetCellStyle(sheet, fmt.Sprintf("K%d", rowNum), fmt.Sprintf("K%d", rowNum), cellLeft)
		rowNum += 3 // dua baris kosong pemisah antar karyawan
	}

	_ = x.SetColWidth(sheet, "A", "A", 5.5)
	_ = x.SetColWidth(sheet, "B", "B", 10)
	_ = x.SetColWidth(sheet, "C", "C", 30)
	_ = x.SetColWidth(sheet, "D", "D", 16)
	_ = x.SetColWidth(sheet, "E", "E", 13)
	_ = x.SetColWidth(sheet, "F", "F", 12)
	_ = x.SetColWidth(sheet, "G", "G", 12)
	_ = x.SetColWidth(sheet, "H", "H", 24)
	_ = x.SetColWidth(sheet, "I", "I", 10)
	_ = x.SetColWidth(sheet, "J", "J", 14)
	_ = x.SetColWidth(sheet, "K", "K", 16)
}
