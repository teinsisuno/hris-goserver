package leave

import (
	"crypto/sha1"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const importExpiredMessage = "Pratinjau sudah kedaluwarsa atau bukan milik Anda. Unggah ulang berkasnya."

type importRow struct {
	Row           int     `json:"row"`
	Nip           string  `json:"nip"`
	Nama          string  `json:"nama"`
	EmployeeID    *int64  `json:"employee_id"`
	Tanggal       *string `json:"tanggal"`
	StatusKode    string  `json:"status_kode"`
	LeaveTypeID   *int64  `json:"leave_type_id"`
	LeaveType     *string `json:"leave_type"`
	LeavePeriodID *int64  `json:"leave_period_id"`
	LeavePeriod   *string `json:"leave_period"`
	Keterangan    string  `json:"keterangan"`
	Status        string  `json:"status"`
	Message       string  `json:"message"`
	Portion       float64 `json:"-"`
	IsWorking     bool    `json:"-"`
}

type importSummary struct {
	Total    int `json:"total"`
	Siap     int `json:"siap"`
	Dilewati int `json:"dilewati"`
	Gagal    int `json:"gagal"`
	Baris    int `json:"baris"`
}

type importParser struct {
	db        *gorm.DB
	resolver  *DayResolver
	rows      []importRow
	summary   importSummary
	headerErr string

	typeCache   map[string]*LeaveType
	empByName   map[string][]employeeRef
	empLoaded   bool
	periodCache []LeavePeriod
	periodReady bool
	claimedDays map[string]bool
}

type employeeRef struct {
	ID   int64
	Name string
}

func newImportParser(db *gorm.DB, resolver *DayResolver) *importParser {
	return &importParser{
		db: db, resolver: resolver, typeCache: map[string]*LeaveType{},
		rows: []importRow{}, claimedDays: map[string]bool{},
	}
}

func (p *importParser) analyze(path, ext string) {
	switch strings.ToLower(ext) {
	case "csv":
		p.analyzeCSV(path)
	case "xlsx":
		p.analyzeXLSX(path)
	case "xls":
		p.headerErr = "Format .xls belum didukung. Simpan berkas sebagai .xlsx atau .csv."
	default:
		p.headerErr = "Header tidak dikenali. Kolom pertama harus NIP, NAMA, DARI (TANGGAL AWAL), SAMPAI (TANGGAL AKHIR), STATUS, KETERANGAN."
	}
}

func headerRecognized(row []string) bool {
	get := func(i int) string {
		if i >= len(row) {
			return ""
		}
		return strings.ToUpper(strings.Join(strings.Fields(row[i]), " "))
	}
	return strings.Contains(get(0), "NIP") && strings.Contains(get(1), "NAMA") &&
		strings.Contains(get(2), "DARI") && strings.Contains(get(3), "SAMPAI") && strings.Contains(get(4), "STATUS")
}

func (p *importParser) analyzeXLSX(path string) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		p.headerErr = "Berkas tidak dapat dibaca."
		return
	}
	defer f.Close()

	for _, sheet := range f.GetSheetList() {
		rows, err := xlsxRows(f, sheet)
		if err != nil || len(rows) == 0 {
			continue
		}
		if !headerRecognized(rows[0]) {
			continue
		}
		for i := 1; i < len(rows); i++ {
			p.catatBaris(rows[i], i+1)
		}
		return
	}
	p.headerErr = "Header tidak dikenali. Kolom pertama harus NIP, NAMA, DARI (TANGGAL AWAL), SAMPAI (TANGGAL AKHIR), STATUS, KETERANGAN."
}

// xlsxRows reads a sheet with raw cell values so a date cell arrives as its
// Excel serial number instead of the text Excel displays. The displayed text
// follows the cell's number format — a US mm-dd-yy cell renders "11-07-26",
// which parseImportDate would read day-first as 11 July instead of 7 November.
func xlsxRows(f *excelize.File, sheet string) ([][]string, error) {
	return f.GetRows(sheet, excelize.Options{RawCellValue: true})
}

func (p *importParser) analyzeCSV(path string) {
	file, err := os.Open(path)
	if err != nil {
		p.headerErr = "Berkas tidak dapat dibaca."
		return
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		p.headerErr = "Berkas tidak dapat dibaca."
		return
	}
	if len(records) == 0 || !headerRecognized(records[0]) {
		p.headerErr = "Header tidak dikenali. Kolom pertama harus NIP, NAMA, DARI (TANGGAL AWAL), SAMPAI (TANGGAL AKHIR), STATUS, KETERANGAN."
		return
	}
	for i := 1; i < len(records); i++ {
		p.catatBaris(records[i], i+1)
	}
}

func cell(row []string, i int) string {
	if i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func (p *importParser) catatBaris(row []string, rowNo int) {
	const (
		kolomNip        = 0
		kolomNama       = 1
		kolomDari       = 2
		kolomSampai     = 3
		kolomStatus     = 4
		kolomKeterangan = 5
	)

	empty := true
	for _, i := range []int{kolomNip, kolomNama, kolomDari, kolomSampai, kolomStatus} {
		if cell(row, i) != "" {
			empty = false
			break
		}
	}
	if empty {
		return
	}

	p.summary.Baris++
	nip := normalisasiNip(cell(row, kolomNip))
	nama := cell(row, kolomNama)
	statusRaw := strings.ToUpper(cell(row, kolomStatus))
	keterangan := cell(row, kolomKeterangan)

	dari, okDari := parseImportDate(cell(row, kolomDari))
	sampai := dari
	if s, ok := parseImportDate(cell(row, kolomSampai)); ok {
		sampai = s
	}

	var msgs []string
	if nama == "" {
		msgs = append(msgs, "Nama karyawan kosong.")
	}
	if statusRaw == "" {
		msgs = append(msgs, "Status kosong.")
	}
	if !okDari {
		msgs = append(msgs, "Tanggal awal tidak terbaca.")
	} else if okDari && sampai.Before(dari) {
		msgs = append(msgs, "Tanggal akhir lebih awal daripada tanggal awal.")
	} else if int(sampai.Sub(dari).Hours()/24) >= 366 {
		msgs = append(msgs, "Rentang tanggal lebih dari 366 hari — periksa kembali barisnya.")
	}

	var employeeID *int64
	if nama != "" {
		infos := p.findEmployee(nip, nama)
		if infos == nil {
			if nip != "" {
				msgs = append(msgs, fmt.Sprintf("Karyawan dengan NIP %s tidak ditemukan.", nip))
			} else {
				msgs = append(msgs, fmt.Sprintf("Karyawan bernama \"%s\" tidak ditemukan atau namanya ganda.", nama))
			}
		} else {
			employeeID = infos
		}
	}

	typ := p.findType(statusRaw)
	if statusRaw != "" && typ == nil {
		msgs = append(msgs, fmt.Sprintf("Status \"%s\" tidak dikenali.", statusRaw))
	}

	var tanggalStr *string
	if okDari {
		s := dari.Format("2006-01-02")
		tanggalStr = &s
	}

	if len(msgs) > 0 {
		p.record(importRow{
			Row:         rowNo,
			Nip:         nip,
			Nama:        nama,
			EmployeeID:  employeeID,
			Tanggal:     tanggalStr,
			StatusKode:  statusRaw,
			LeaveTypeID: idOf(typ),
			LeaveType:   nameOf(typ),
			Keterangan:  keterangan,
			Status:      "gagal",
			Message:     strings.Join(msgs, " "),
		})
		return
	}

	for d := dari; !d.After(sampai); d = d.AddDate(0, 0, 1) {
		date := d.Format("2006-01-02")

		// Sabtu, Minggu dan hari libur tidak dihitung cuti dan tidak dibuatkan
		// record. Sumber hari kerja sama dengan pengajuan normal (roster →
		// pola kerja → kalender), bukan hardcode hari Minggu.
		var plan dayPlan
		if employeeID != nil {
			plan = p.resolver.WorkingDay(*employeeID, date)
		}
		if !plan.IsWorking || plan.Portion <= 0 {
			ds := date
			p.record(importRow{
				Row: rowNo, Nip: nip, Nama: nama, EmployeeID: employeeID, Tanggal: &ds,
				StatusKode: statusRaw, LeaveTypeID: idOf(typ), LeaveType: nameOf(typ),
				Keterangan: keterangan, Status: "dilewati",
				Message: "Hari libur (Minggu/libur nasional) — tidak dihitung cuti.",
			})
			continue
		}

		period := p.periodFor(date)
		if period == nil {
			ds := date
			p.record(importRow{
				Row: rowNo, Nip: nip, Nama: nama, EmployeeID: employeeID, Tanggal: &ds,
				StatusKode: statusRaw, LeaveTypeID: idOf(typ), LeaveType: nameOf(typ),
				Keterangan: keterangan, Status: "gagal",
				Message: fmt.Sprintf("Tidak ada periode cuti yang mencakup tanggal %s.", date),
			})
			continue
		}

		status := "siap"
		message := ""
		if employeeID != nil {
			// Two rows in the same file can target the same employee+date. The
			// database only allows one leave day per employee per date, so keep
			// the first row and mark the rest as skipped instead of failing at
			// commit time.
			key := fmt.Sprintf("%d-%s", *employeeID, date)
			if p.sudahDitempati(*employeeID, date) || p.claimedDays[key] {
				status = "dilewati"
				message = "Tanggal sudah dipakai pengajuan lain."
			} else {
				p.claimedDays[key] = true
			}
		}
		ds := date
		pid := period.ID
		pname := period.Name
		p.record(importRow{
			Row: rowNo, Nip: nip, Nama: nama, EmployeeID: employeeID, Tanggal: &ds,
			StatusKode: statusRaw, LeaveTypeID: idOf(typ), LeaveType: nameOf(typ),
			LeavePeriodID: &pid, LeavePeriod: &pname,
			Keterangan: keterangan, Status: status, Message: message,
			Portion: plan.Portion, IsWorking: plan.IsWorking,
		})
	}
}

func (p *importParser) record(row importRow) {
	p.rows = append(p.rows, row)
	p.summary.Total++
	switch row.Status {
	case "siap":
		p.summary.Siap++
	case "dilewati":
		p.summary.Dilewati++
	case "gagal":
		p.summary.Gagal++
	}
}

func idOf(t *LeaveType) *int64 {
	if t == nil {
		return nil
	}
	return &t.ID
}

func nameOf(t *LeaveType) *string {
	if t == nil {
		return nil
	}
	return &t.Name
}

func (p *importParser) findEmployee(nip, nama string) *int64 {
	if nip != "" {
		var row struct {
			ID int64 `gorm:"column:id"`
		}
		if err := p.db.Table("employees").Select("id").
			Where("(nip = ? OR employee_code = ?) AND deleted_at IS NULL", nip, nip).Take(&row).Error; err == nil {
			return &row.ID
		}
		return nil
	}

	if !p.empLoaded {
		p.empByName = map[string][]employeeRef{}
		var rows []employeeRef
		p.db.Table("employees").Select("id, name").Where("deleted_at IS NULL").Scan(&rows)
		for _, r := range rows {
			key := normalizeName(r.Name)
			p.empByName[key] = append(p.empByName[key], r)
		}
		p.empLoaded = true
	}
	candidates := p.empByName[normalizeName(nama)]
	if len(candidates) == 1 {
		return &candidates[0].ID
	}
	return nil
}

func normalizeName(s string) string {
	return strings.ToUpper(strings.Join(strings.Fields(s), " "))
}

func (p *importParser) findType(raw string) *LeaveType {
	if raw == "" {
		return nil
	}
	if typ, ok := p.typeCache[raw]; ok {
		return typ
	}
	aliases := map[string]string{"CUTI": "CT", "IZIN": "ITM", "IZN": "ITM", "SAKIT": "SKT"}
	code := raw
	if alias, ok := aliases[raw]; ok {
		code = alias
	}
	var typ LeaveType
	err := p.db.Table("leave_types").
		Where("(code = ? OR UPPER(name) = ?) AND deleted_at IS NULL", code, raw).
		Order("id").Limit(1).Take(&typ).Error
	if err != nil {
		p.typeCache[raw] = nil
		return nil
	}
	p.typeCache[raw] = &typ
	return &typ
}

func (p *importParser) periodFor(date string) *LeavePeriod {
	if !p.periodReady {
		var rows []LeavePeriod
		p.db.Table("leave_periods").Where("deleted_at IS NULL AND status <> ?", "closed").Order("start_date").Scan(&rows)
		p.periodCache = rows
		p.periodReady = true
	}
	for i := range p.periodCache {
		if p.periodCache[i].covers(date) {
			return &p.periodCache[i]
		}
	}
	return nil
}

func (p *importParser) sudahDitempati(employeeID int64, date string) bool {
	var count int64
	p.db.Table("leave_request_days").Where("employee_id = ? AND date = ?", employeeID, date).Count(&count)
	return count > 0
}

func normalisasiNip(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Excel may render an integral number as "4560.0" / "4560".
	if f, err := parseFloat(s); err == nil {
		if f == float64(int64(f)) {
			return fmt.Sprintf("%d", int64(f))
		}
	}
	return s
}

func parseFloat(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' && r != '-' {
			return false
		}
	}
	return true
}

func parseImportDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}

	// Excel serial number (days since 1899-12-30).
	if isNumeric(raw) {
		if f, err := parseFloat(raw); err == nil && f > 0 && f < 100000 {
			days := int(f)
			return time.Date(1899, 12, 30, 0, 0, 0, 0, time.Local).AddDate(0, 0, days), true
		}
	}

	// Numeric day-first: dd-mm-yyyy / dd/mm/yyyy / dd.mm.yyyy.
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '/' || r == '-' || r == '.' })
	if len(parts) == 3 && noEmpty(parts) {
		if p1, e1 := parseFloat(parts[0]); e1 == nil {
			if p2, e2 := parseFloat(parts[1]); e2 == nil {
				if p3, e3 := parseFloat(parts[2]); e3 == nil {
					a, b, c := int(p1), int(p2), int(p3)
					year := c
					if c < 100 {
						year = 2000 + c
					}
					day, month := a, b
					if b > 12 {
						day, month = b, a
					}
					if validYMD(year, month, day) {
						return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local), true
					}
				}
			}
		}
	}

	for _, layout := range []string{
		"2006-01-02", "2006/01/02", "02-01-2006", "02/01/2006", "02.01.2006",
		"2-1-2006", "2/1/2006", "02 Jan 2006", "2 Jan 2006", "02-Jan-2006", "2-Jan-2006",
		"2006-01-02 15:04:05", time.RFC3339,
	} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func noEmpty(parts []string) bool {
	for _, p := range parts {
		if p == "" {
			return false
		}
	}
	return true
}

func validYMD(y, m, d int) bool {
	if y < 1900 || y > 2200 || m < 1 || m > 12 || d < 1 || d > 31 {
		return false
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.Local)
	return t.Year() == y && int(t.Month()) == m && t.Day() == d
}

// ── Preview cache ────────────────────────────────────────────────────────

type importRecord struct {
	UserID  int64
	Path    string
	Name    string
	SHA1    string
	Expires time.Time
}

var (
	importCacheMu sync.Mutex
	importCache   = map[string]importRecord{}
)

func sha1File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (p *importParser) commit(svc *Service, userID int64) (int, int, []map[string]any) {
	saved, skipped := 0, 0
	failed := []map[string]any{}
	for _, row := range p.rows {
		if row.Status == "gagal" {
			failed = append(failed, map[string]any{
				"row": row.Row, "nama": row.Nama, "tanggal": row.Tanggal, "errors": []string{row.Message},
			})
			continue
		}
		if row.Status == "dilewati" {
			skipped++
			continue
		}
		if row.EmployeeID == nil || row.LeaveTypeID == nil || row.LeavePeriodID == nil || row.Tanggal == nil {
			failed = append(failed, map[string]any{
				"row": row.Row, "nama": row.Nama, "tanggal": row.Tanggal, "errors": []string{"Data baris tidak lengkap."},
			})
			continue
		}
		reason := row.Keterangan
		if err := svc.ImportApproved(*row.EmployeeID, *row.LeaveTypeID, *row.LeavePeriodID, *row.Tanggal, reason, row.Portion, row.IsWorking, row.Row, userID); err != nil {
			failed = append(failed, map[string]any{
				"row": row.Row, "nama": row.Nama, "tanggal": row.Tanggal, "errors": []string{err.Error()},
			})
			continue
		}
		saved++
	}
	return saved, skipped, failed
}

func (p *importParser) summaryMap() importSummary { return p.summary }

func tempImportDir() string {
	return filepath.Join(os.TempDir(), "hris-leave-imports")
}
