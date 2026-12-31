// Package readservice is the cross-module read contract for Payroll.
//
// It must stay free of imports from business modules (payroll, pph, bpjs,
// attendance, leave, kasbon, employees, reports, dashboard) so every module
// can consume it without import cycles.
package readservice

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"
)

var (
	ErrPayrollGroupMissing = errors.New("tab payroll belum diatur di Group Karyawan")
	ErrUnsupportedTemplate = errors.New("template komponen gaji belum didukung")
)

type Period struct {
	ID          int64  `gorm:"column:id"`
	UUID        string `gorm:"column:uuid"`
	Name        string `gorm:"column:name"`
	Year        int    `gorm:"column:period_year"`
	Month       int    `gorm:"column:period_month"`
	StartDate   string `gorm:"column:start_date"`
	EndDate     string `gorm:"column:end_date"`
	TanggalGaji string `gorm:"column:tanggal_penggajian"`
	IsSplit     bool   `gorm:"column:is_split"`
	Status      string `gorm:"column:status"`
	CreatedBy   int64  `gorm:"column:created_by"`
	UpdatedBy   int64  `gorm:"column:updated_by"`
	CreatedAt   string `gorm:"column:created_at"`
	UpdatedAt   string `gorm:"column:updated_at"`
}

// PeriodData is kept as an alias for callers migrated from the payroll package.
type PeriodData = Period

type WorkBase struct {
	ID        int64  `gorm:"column:id"`
	Code      string `gorm:"column:code"`
	Name      string `gorm:"column:name"`
	IsActive  bool   `gorm:"column:is_active"`
	IsPrimary bool   `gorm:"column:is_primary"`
}

type WorkBaseData = WorkBase

type Record struct {
	ID           int64      `gorm:"column:id"`
	EmployeeID   int64      `gorm:"column:employee_id"`
	PayPeriodID  int64      `gorm:"column:pay_period_id"`
	Segment      string     `gorm:"column:segment"`
	GajiPokok    float64    `gorm:"column:gaji_pokok"`
	Premi        float64    `gorm:"column:premi"`
	Insentif     float64    `gorm:"column:insentif"`
	TJMasaKerja  float64    `gorm:"column:tj_masa_kerja"`
	Tunjangan    float64    `gorm:"column:tunjangan"`
	HariKerja    int        `gorm:"column:hari_kerja"`
	Lm           int        `gorm:"column:lm"`
	LmCount      int        `gorm:"column:lm_count"`
	LemburCount  int        `gorm:"column:lembur_count"`
	Gaji         float64    `gorm:"column:gaji"`
	UpahLembur   float64    `gorm:"column:upah_lembur"`
	PremiHadir   float64    `gorm:"column:premi_hadir"`
	Revisi       float64    `gorm:"column:revisi"`
	GajiKotor    float64    `gorm:"column:gaji_kotor"`
	BpjsTK       float64    `gorm:"column:bpjs_tk"`
	BpjsKs       float64    `gorm:"column:bpjs_ks"`
	BpjsPen      float64    `gorm:"column:bpjs_pen"`
	PPh          float64    `gorm:"column:pph"`
	Cashbon      float64    `gorm:"column:cashbon"`
	PotKehadiran float64    `gorm:"column:pot_kehadiran"`
	PotonganLain float64    `gorm:"column:potongan_lain"`
	Pblt         float64    `gorm:"column:pblt"`
	GajiBersih   float64    `gorm:"column:gaji_bersih"`
	Status       string     `gorm:"column:status"`
	LockedAt     *time.Time `gorm:"column:locked_at"`
	Notes        string     `gorm:"column:notes"`
}

type LockStatus struct {
	Draft     int
	Generated int
	Locked    int
}

func (l LockStatus) AnyLocked() bool { return l.Locked > 0 }

type Summary struct {
	Employees int
	Gross     float64
	Net       float64
	PPh       float64
	BPJS      float64
	Kasbon    float64
	Potongan  float64
}

type Config struct {
	ConfigType string          `gorm:"column:config_type"`
	Raw        json.RawMessage `gorm:"column:config"`
	Version    int             `gorm:"column:version"`
	UpdatedBy  sql.NullInt64   `gorm:"column:updated_by"`
	UpdatedAt  string          `gorm:"column:updated_at"`
}

type ReadService struct{ db *gorm.DB }

func NewReadService(db *gorm.DB) *ReadService { return &ReadService{db: db} }

const periodColumns = `id, uuid, name, period_year, period_month,
	COALESCE(DATE_FORMAT(start_date,'%Y-%m-%d'),'') AS start_date,
	COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date,
	COALESCE(DATE_FORMAT(tanggal_penggajian,'%Y-%m-%d'),'') AS tanggal_penggajian,
	is_split, status, COALESCE(created_by,0) AS created_by, COALESCE(updated_by,0) AS updated_by,
	COALESCE(DATE_FORMAT(created_at,'%Y-%m-%d %H:%i:%s'),'') AS created_at,
	COALESCE(DATE_FORMAT(updated_at,'%Y-%m-%d %H:%i:%s'),'') AS updated_at`

func (s *ReadService) Period(id int64) (*Period, error) {
	var row Period
	err := s.db.Table("pay_periods").Select(periodColumns).
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *ReadService) Periods() ([]Period, error) {
	rows := []Period{}
	err := s.db.Table("pay_periods").Select(periodColumns).
		Where("deleted_at IS NULL").Order("start_date DESC, id DESC").Scan(&rows).Error
	return rows, err
}

func (s *ReadService) PeriodByMonth(year, month int) (*Period, error) {
	var id int64
	err := s.db.Table("pay_periods").Select("id").
		Where("period_year = ? AND period_month = ? AND deleted_at IS NULL", year, month).
		Limit(1).Scan(&id).Error
	if err != nil || id == 0 {
		return nil, err
	}
	return s.Period(id)
}

func (s *ReadService) PeriodByDate(date string) (*Period, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return nil, nil
	}
	var id int64
	err := s.db.Table("pay_periods").Select("id").
		Where("DATE(start_date) <= ? AND DATE(end_date) >= ? AND deleted_at IS NULL", date, date).
		Order("start_date DESC").Limit(1).Scan(&id).Error
	if err != nil {
		return nil, err
	}
	if id == 0 {
		err = s.db.Table("pay_periods").Select("id").
			Where("DATE(start_date) <= ? AND deleted_at IS NULL", date).
			Order("start_date DESC").Limit(1).Scan(&id).Error
		if err != nil || id == 0 {
			return nil, err
		}
	}
	return s.Period(id)
}

func (s *ReadService) WorkBase(id int64) (*WorkBase, error) {
	var row WorkBase
	err := s.db.Table("work_bases").
		Select("id, code, name, is_active, is_primary").
		Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *ReadService) ActiveWorkBase(id int64) (*WorkBase, error) {
	wb, err := s.WorkBase(id)
	if err != nil || wb == nil {
		return wb, err
	}
	if !wb.IsActive {
		return nil, nil
	}
	return wb, nil
}

func (s *ReadService) Config(configType string) (*Config, error) {
	var row Config
	err := s.db.Table("payroll_configs").
		Select(`config_type, config, version, updated_by,
			COALESCE(DATE_FORMAT(updated_at,'%Y-%m-%d %H:%i:%s'),'') AS updated_at`).
		Where("config_type = ?", configType).Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

const recordColumns = `pr.id, pr.employee_id, pr.pay_period_id, COALESCE(pr.segment,'') AS segment,
	pr.gaji_pokok, pr.premi, pr.insentif, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja, pr.lm, pr.lm_count,
	pr.lembur_count, pr.gaji, pr.upah_lembur, pr.premi_hadir, pr.revisi, pr.gaji_kotor,
	pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen, pr.pph, pr.cashbon, pr.pot_kehadiran,
	pr.potongan_lain, pr.pblt, pr.gaji_bersih, pr.status, pr.locked_at,
	COALESCE(pr.notes,'') AS notes`

func (s *ReadService) Records(periodID, workBaseID int64, employeeIDs []int64) (map[int64]Record, error) {
	out := map[int64]Record{}
	if periodID <= 0 || len(employeeIDs) == 0 {
		return out, nil
	}
	q := s.db.Table("pay_records pr").Select(recordColumns).
		Joins(`JOIN employee_period_members m ON m.employee_id = pr.employee_id
			AND m.pay_period_id = pr.pay_period_id`).
		Where("pr.pay_period_id = ? AND pr.deleted_at IS NULL AND pr.employee_id IN ?", periodID, employeeIDs)
	if workBaseID > 0 {
		q = q.Where("m.work_base_id = ?", workBaseID)
	}
	var rows []Record
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID] = row
	}
	return out, nil
}

// ReportRecord is a flat pay_records row with employee ordering fields used by
// the payroll reports. Split periods keep one row per employee/segment.
type ReportRecord struct {
	ID           int64   `gorm:"column:id"`
	EmployeeID   int64   `gorm:"column:employee_id"`
	Segment      string  `gorm:"column:segment"`
	GajiPokok    float64 `gorm:"column:gaji_pokok"`
	Premi        float64 `gorm:"column:premi"`
	Insentif     float64 `gorm:"column:insentif"`
	TJMasaKerja  float64 `gorm:"column:tj_masa_kerja"`
	Tunjangan    float64 `gorm:"column:tunjangan"`
	HariKerja    int     `gorm:"column:hari_kerja"`
	Lm           float64 `gorm:"column:lm"`
	LmCount      float64 `gorm:"column:lm_count"`
	LemburCount  float64 `gorm:"column:lembur_count"`
	Gaji         float64 `gorm:"column:gaji"`
	UpahLembur   float64 `gorm:"column:upah_lembur"`
	Revisi       float64 `gorm:"column:revisi"`
	PremiHadir   float64 `gorm:"column:premi_hadir"`
	GajiKotor    float64 `gorm:"column:gaji_kotor"`
	BpjsTk       float64 `gorm:"column:bpjs_tk"`
	BpjsKs       float64 `gorm:"column:bpjs_ks"`
	BpjsPen      float64 `gorm:"column:bpjs_pen"`
	Pph          float64 `gorm:"column:pph"`
	Cashbon      float64 `gorm:"column:cashbon"`
	PotonganLain float64 `gorm:"column:potongan_lain"`
	Pblt         float64 `gorm:"column:pblt"`
	GajiBersih   float64 `gorm:"column:gaji_bersih"`
	Notes        string  `gorm:"column:notes"`
	NoUrut       *int    `gorm:"column:no_urut"`
	NIP          string  `gorm:"column:nip"`
	EmployeeCode string  `gorm:"column:employee_code"`
}

// ReportRecords returns pay records for the given employees, optionally
// filtered to one split segment, ordered like the payroll page.
func (s *ReadService) ReportRecords(periodID int64, employeeIDs []int64, segment string) ([]ReportRecord, error) {
	out := []ReportRecord{}
	if periodID <= 0 || len(employeeIDs) == 0 {
		return out, nil
	}
	q := s.db.Table("pay_records pr").
		Select(`pr.id, pr.employee_id, COALESCE(pr.segment,'') AS segment,
			pr.gaji_pokok, pr.premi, pr.insentif, pr.tj_masa_kerja, pr.tunjangan, pr.hari_kerja,
			pr.lm, pr.lm_count, pr.lembur_count, pr.gaji, pr.upah_lembur, pr.revisi,
			pr.premi_hadir, pr.gaji_kotor, pr.bpjs_tk, pr.bpjs_ks, pr.bpjs_pen,
			pr.pph, pr.cashbon, pr.potongan_lain, pr.pblt, pr.gaji_bersih, COALESCE(pr.notes,'') AS notes,
			e.no_urut, COALESCE(e.nip,'') AS nip, e.employee_code`).
		Joins("JOIN employees e ON e.id = pr.employee_id").
		Where("pr.deleted_at IS NULL AND pr.pay_period_id = ? AND pr.employee_id IN ?", periodID, employeeIDs)
	if segment != "" {
		q = q.Where("pr.segment = ?", segment)
	}
	q = q.Order("(e.no_urut IS NULL) ASC, e.no_urut ASC, e.nip ASC, pr.id ASC")
	if err := q.Scan(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// PeriodTotals aggregates pay_records for one period (dashboard/statistik).
type PeriodTotals struct {
	Count   int
	Kotor   float64
	Bersih  float64
	Lembur  float64
	PPh     float64
	Bpjs    float64
	Cashbon float64
}

func (s *ReadService) TotalsByPeriods(periodIDs []int64) (map[int64]PeriodTotals, error) {
	out := map[int64]PeriodTotals{}
	if len(periodIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		PayPeriodID  int64   `gorm:"column:pay_period_id"`
		Jml          int     `gorm:"column:jml"`
		TotalKotor   float64 `gorm:"column:total_kotor"`
		TotalBersih  float64 `gorm:"column:total_bersih"`
		TotalLembur  float64 `gorm:"column:total_lembur"`
		TotalPph     float64 `gorm:"column:total_pph"`
		TotalBpjs    float64 `gorm:"column:total_bpjs"`
		TotalCashbon float64 `gorm:"column:total_cashbon"`
	}
	err := s.db.Raw(`SELECT pay_period_id, COUNT(*) AS jml,
			COALESCE(SUM(gaji_kotor),0) AS total_kotor,
			COALESCE(SUM(gaji_bersih),0) AS total_bersih,
			COALESCE(SUM(upah_lembur),0) AS total_lembur,
			COALESCE(SUM(pph),0) AS total_pph,
			COALESCE(SUM(bpjs_tk+bpjs_ks+bpjs_pen),0) AS total_bpjs,
			COALESCE(SUM(cashbon),0) AS total_cashbon
		FROM pay_records WHERE deleted_at IS NULL AND pay_period_id IN ?
		GROUP BY pay_period_id`, periodIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.PayPeriodID] = PeriodTotals{
			Count: r.Jml, Kotor: r.TotalKotor, Bersih: r.TotalBersih,
			Lembur: r.TotalLembur, PPh: r.TotalPph, Bpjs: r.TotalBpjs, Cashbon: r.TotalCashbon,
		}
	}
	return out, nil
}

type EmployeeTotal struct {
	EmployeeID int64
	Kotor      float64
}

// EmployeeTotals sums gaji_kotor per employee across the given periods.
func (s *ReadService) EmployeeTotals(periodIDs []int64) ([]EmployeeTotal, error) {
	out := []EmployeeTotal{}
	if len(periodIDs) == 0 {
		return out, nil
	}
	var rows []EmployeeTotal
	err := s.db.Raw(`SELECT employee_id, COALESCE(SUM(gaji_kotor),0) AS kotor
		FROM pay_records WHERE deleted_at IS NULL AND pay_period_id IN ?
		GROUP BY employee_id`, periodIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type RecordMonth struct {
	Year  int
	Month int
	Count int
}

// RecordMonths lists year/month pairs that have pay records.
func (s *ReadService) RecordMonths() ([]RecordMonth, error) {
	var rows []RecordMonth
	err := s.db.Raw(`SELECT pp.period_year AS year, pp.period_month AS month, COUNT(*) AS count
		FROM pay_records pr
		JOIN pay_periods pp ON pp.id = pr.pay_period_id
		WHERE pr.deleted_at IS NULL AND pp.deleted_at IS NULL
		  AND pp.period_year IS NOT NULL AND pp.period_month IS NOT NULL
		GROUP BY pp.period_year, pp.period_month
		ORDER BY pp.period_year DESC, pp.period_month DESC`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *ReadService) Summary(periodID, workBaseID int64) (Summary, error) {
	var row struct {
		Employees int     `gorm:"column:employees"`
		Gross     float64 `gorm:"column:gross"`
		Net       float64 `gorm:"column:net"`
		PPh       float64 `gorm:"column:pph"`
		BPJS      float64 `gorm:"column:bpjs"`
		Kasbon    float64 `gorm:"column:kasbon"`
		Potongan  float64 `gorm:"column:potongan"`
	}
	q := s.db.Table("pay_records pr").
		Select(`COUNT(DISTINCT pr.employee_id) AS employees,
			COALESCE(SUM(pr.gaji_kotor),0) AS gross,
			COALESCE(SUM(pr.gaji_bersih),0) AS net,
			COALESCE(SUM(pr.pph),0) AS pph,
			COALESCE(SUM(pr.bpjs_tk + pr.bpjs_ks + pr.bpjs_pen),0) AS bpjs,
			COALESCE(SUM(pr.cashbon),0) AS kasbon,
			COALESCE(SUM(pr.potongan_lain),0) AS potongan`).
		Joins(`JOIN employee_period_members m ON m.employee_id = pr.employee_id
			AND m.pay_period_id = pr.pay_period_id`).
		Where("pr.pay_period_id = ? AND pr.deleted_at IS NULL", periodID)
	if workBaseID > 0 {
		q = q.Where("m.work_base_id = ?", workBaseID)
	}
	if err := q.Scan(&row).Error; err != nil {
		return Summary{}, err
	}
	return Summary{
		Employees: row.Employees, Gross: row.Gross, Net: row.Net, PPh: row.PPh,
		BPJS: row.BPJS, Kasbon: row.Kasbon, Potongan: row.Potongan,
	}, nil
}

func (s *ReadService) LockStatus(periodID, workBaseID int64, employeeIDs []int64) (LockStatus, error) {
	out := LockStatus{}
	if periodID <= 0 {
		return out, nil
	}
	q := s.db.Table("pay_records pr").Select("pr.status, COUNT(*) AS n").
		Joins(`JOIN employee_period_members m ON m.employee_id = pr.employee_id
			AND m.pay_period_id = pr.pay_period_id`).
		Where("pr.pay_period_id = ? AND pr.deleted_at IS NULL", periodID)
	if workBaseID > 0 {
		q = q.Where("m.work_base_id = ?", workBaseID)
	}
	if len(employeeIDs) > 0 {
		q = q.Where("pr.employee_id IN ?", employeeIDs)
	}
	var rows []struct {
		Status string `gorm:"column:status"`
		N      int    `gorm:"column:n"`
	}
	if err := q.Group("pr.status").Scan(&rows).Error; err != nil {
		return out, err
	}
	for _, row := range rows {
		switch row.Status {
		case "draft":
			out.Draft = row.N
		case "generated":
			out.Generated = row.N
		case "locked":
			out.Locked = row.N
		}
	}
	return out, nil
}

// PayrollGroupLabel resolves the group label used by the payroll tab in
// employee_group_settings. It never falls back to the legacy MANAJEMEN GAJI.
func (s *ReadService) PayrollGroupLabel() (string, error) {
	return payrollGroupLabel(s.db)
}

func (s *ReadService) GroupCodes(employeeIDs []int64) (map[int64]string, error) {
	return groupCodes(s.db, employeeIDs)
}

type componentDef struct {
	ID          int64           `gorm:"column:component_id"`
	EmployeeID  int64           `gorm:"column:employee_id"`
	Code        string          `gorm:"column:code"`
	Template    string          `gorm:"column:template"`
	Type        string          `gorm:"column:type"`
	Konfigurasi json.RawMessage `gorm:"column:konfigurasi"`
}

func (s *ReadService) ComponentMeta(employeeIDs []int64, periodID int64) (map[int64]map[string]ComponentMeta, error) {
	out := map[int64]map[string]ComponentMeta{}
	for _, id := range employeeIDs {
		out[id] = map[string]ComponentMeta{}
	}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
		Type       string `gorm:"column:type"`
		IsTaxable  bool   `gorm:"column:is_taxable"`
	}
	err := s.db.Table("employee_salary_components esc").
		Select("esc.employee_id, sc.code, sc.type, sc.is_taxable").
		Joins("JOIN salary_components sc ON sc.id = esc.salary_component_id AND sc.deleted_at IS NULL").
		Where("esc.employee_id IN ? AND esc.pay_period_id = ? AND sc.is_active = 1", employeeIDs, periodID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID][strings.ToUpper(strings.TrimSpace(row.Code))] = ComponentMeta{
			Type: row.Type, IsTaxable: row.IsTaxable,
		}
	}
	return out, nil
}

func (s *ReadService) SalaryValues(employeeID, periodID int64) (map[string]float64, error) {
	batch, err := s.SalaryValuesBatch([]int64{employeeID}, periodID)
	if err != nil {
		return map[string]float64{}, err
	}
	return batch[employeeID], nil
}

func (s *ReadService) SalaryValuesBatch(employeeIDs []int64, periodID int64) (map[int64]map[string]float64, error) {
	out := map[int64]map[string]float64{}
	for _, id := range employeeIDs {
		out[id] = map[string]float64{}
	}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	period, err := s.Period(periodID)
	if err != nil || period == nil {
		return out, err
	}

	var comps []componentDef
	if err := s.db.Table("employee_salary_components esc").
		Select(`esc.employee_id, sc.id AS component_id, sc.code, sc.template, sc.type,
			COALESCE(sc.konfigurasi,'{}') AS konfigurasi`).
		Joins("JOIN salary_components sc ON sc.id = esc.salary_component_id AND sc.deleted_at IS NULL").
		Where("esc.employee_id IN ? AND esc.pay_period_id = ? AND sc.is_active = 1", employeeIDs, periodID).
		Order("esc.employee_id, sc.urutan, sc.id").Scan(&comps).Error; err != nil {
		return nil, err
	}
	if len(comps) == 0 {
		return out, nil
	}

	records, err := salaryRecords(s.db, employeeIDs, salaryCutoff(period))
	if err != nil {
		return nil, err
	}
	manualInsentif, err := manualInsentifByPeriod(s.db, periodID, employeeIDs)
	if err != nil {
		return nil, err
	}
	applyManualInsentif(records, manualInsentif)
	tenures, err := tenureYears(s.db, employeeIDs, period.EndDate)
	if err != nil {
		return nil, err
	}

	byEmployee := map[int64][]componentDef{}
	for _, c := range comps {
		byEmployee[c.EmployeeID] = append(byEmployee[c.EmployeeID], c)
	}
	for empID, defs := range byEmployee {
		years, has := tenures[empID]
		values, err := resolveComponentValues(defs, records[empID], years, has)
		if err != nil {
			return nil, fmt.Errorf("employee %d: %w", empID, err)
		}
		out[empID] = values
	}
	return out, nil
}

func (s *ReadService) SalaryRecordID(employeeID, periodID int64) (int64, error) {
	period, err := s.Period(periodID)
	cutoff := salaryCutoff(period)
	if err != nil || cutoff == "" {
		return 0, err
	}
	var id int64
	err = s.db.Table("employee_salaries").Select("id").
		Where("employee_id = ? AND deleted_at IS NULL AND DATE(effective_date) <= ?", employeeID, cutoff).
		Order("effective_date DESC, id DESC").Limit(1).Scan(&id).Error
	return id, err
}

func (s *ReadService) FixedWorkingDay() (int, bool, error) {
	return fixedWorkingDay(s.db)
}

func (s *ReadService) SplitDays() (map[string]int, error) {
	return splitDays(s.db)
}

// ─── Compatibility helpers ────────────────────────────────────────────────

func LoadPeriod(db *gorm.DB, id int64) (*Period, bool) {
	p, err := NewReadService(db).Period(id)
	if err != nil {
		return nil, false
	}
	return p, p != nil
}

func PeriodByMonth(db *gorm.DB, year, month int) *Period {
	p, _ := NewReadService(db).PeriodByMonth(year, month)
	return p
}

func PeriodByDate(db *gorm.DB, date string) *Period {
	p, _ := NewReadService(db).PeriodByDate(date)
	return p
}

func LoadWorkBase(db *gorm.DB, id int64) (*WorkBase, bool) {
	wb, err := NewReadService(db).WorkBase(id)
	if err != nil {
		return nil, false
	}
	return wb, wb != nil
}

func SalaryValues(db *gorm.DB, employeeID, periodID int64) (map[string]float64, error) {
	return NewReadService(db).SalaryValues(employeeID, periodID)
}

func SalaryValuesBatch(db *gorm.DB, employeeIDs []int64, periodID int64) (map[int64]map[string]float64, error) {
	return NewReadService(db).SalaryValuesBatch(employeeIDs, periodID)
}

func SalaryRecordID(db *gorm.DB, employeeID, periodID int64) (int64, error) {
	return NewReadService(db).SalaryRecordID(employeeID, periodID)
}

func FixedWorkingDay(db *gorm.DB) int {
	v, ok, _ := fixedWorkingDay(db)
	if !ok {
		return 25
	}
	return v
}

func SplitDays(db *gorm.DB) map[string]int {
	out, _ := splitDays(db)
	return out
}

func payrollGroupLabel(db *gorm.DB) (string, error) {
	for _, q := range []*gorm.DB{
		db.Table("employee_group_settings").Select("group_label").
			Where("deleted_at IS NULL AND is_active = 1 AND tab_id = ?", "payroll_gaji").
			Order("sort_order, id").Limit(1),
		db.Table("employee_group_settings").Select("group_label").
			Where("deleted_at IS NULL AND is_active = 1 AND UPPER(tab_name) LIKE ?", "%PAYROLL%").
			Order("sort_order, id").Limit(1),
		db.Table("employee_group_settings").Select("group_label").
			Where("deleted_at IS NULL AND is_active = 1 AND group_label = ?", "base_group_karyawan").
			Order("sort_order, id").Limit(1),
	} {
		var label sql.NullString
		if err := q.Scan(&label).Error; err != nil {
			return "", err
		}
		if label.Valid && strings.TrimSpace(label.String) != "" {
			return strings.TrimSpace(label.String), nil
		}
	}
	return "", ErrPayrollGroupMissing
}

func groupCodes(db *gorm.DB, employeeIDs []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	label, err := payrollGroupLabel(db)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Code       string `gorm:"column:code"`
	}
	err = db.Table("employee_group_members m").
		Select("m.employee_id, gm.code").
		Joins("JOIN employee_group_masters gm ON gm.id = m.employee_group_master_id").
		Where(`m.employee_id IN ? AND m.deleted_at IS NULL AND gm.deleted_at IS NULL
			AND gm.is_active = 1 AND gm.group_label = ?`, employeeIDs, label).
		Order("m.id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID] = row.Code
	}
	return out, nil
}

func fixedWorkingDay(db *gorm.DB) (int, bool, error) {
	var v sql.NullInt64
	err := db.Table("system_settings").Select("fixed_working_day").
		Where("`key` = ? AND deleted_at IS NULL", "payroll_config").Limit(1).Scan(&v).Error
	if err != nil {
		return 0, false, err
	}
	if !v.Valid || v.Int64 <= 0 {
		return 0, false, nil
	}
	return int(v.Int64), true, nil
}

func splitDays(db *gorm.DB) (map[string]int, error) {
	out := map[string]int{}
	var raw sql.NullString
	err := db.Table("system_settings").Select("value").
		Where("`key` = ? AND deleted_at IS NULL", "payroll_config").Limit(1).Scan(&raw).Error
	if err != nil || !raw.Valid || raw.String == "" {
		return out, err
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw.String), &m); err != nil {
		return out, nil
	}
	for k, v := range m {
		switch n := v.(type) {
		case float64:
			out[k] = int(n)
		case int:
			out[k] = n
		}
	}
	return out, nil
}

// applyManualInsentif overrides the insentif source of the salary records with
// the period member's manual_insentif. A zero/empty manual_insentif leaves the
// salary record's insentif intact so the hak komponen (non-manual) value wins.
func applyManualInsentif(records map[int64]map[string]float64, manual map[int64]float64) {
	for empID, value := range manual {
		if value <= 0 {
			continue
		}
		if rec := records[empID]; rec != nil {
			rec["insentif"] = value
		}
	}
}

// manualInsentifByPeriod returns manual_insentif for employees that have a
// period member row in the given period. A zero value means the employee falls
// back to the salary record's insentif.
func manualInsentifByPeriod(db *gorm.DB, periodID int64, employeeIDs []int64) (map[int64]float64, error) {
	out := map[int64]float64{}
	if periodID <= 0 || len(employeeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID int64   `gorm:"column:employee_id"`
		Insentif   float64 `gorm:"column:manual_insentif"`
	}
	if err := db.Table("employee_period_members").
		Select("employee_id, manual_insentif").
		Where("pay_period_id = ? AND employee_id IN ?", periodID, employeeIDs).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.EmployeeID] = row.Insentif
	}
	return out, nil
}

// salaryCutoff returns the date used to pick the employee_salaries record for a
// pay period: the period end date, falling back to start date when end is empty.
func salaryCutoff(period *Period) string {
	if period == nil {
		return ""
	}
	if period.EndDate != "" {
		return period.EndDate
	}
	return period.StartDate
}

func salaryRecords(db *gorm.DB, employeeIDs []int64, effectiveOn string) (map[int64]map[string]float64, error) {
	out := map[int64]map[string]float64{}
	for _, id := range employeeIDs {
		out[id] = map[string]float64{}
	}
	if effectiveOn == "" {
		return out, nil
	}
	var rows []struct {
		EmployeeID         int64   `gorm:"column:employee_id"`
		GajiPokok          float64 `gorm:"column:gaji_pokok"`
		Tunjangan          float64 `gorm:"column:tunjangan"`
		TunjanganMasaKerja float64 `gorm:"column:tunjangan_masa_kerja"`
		TunjanganLain      float64 `gorm:"column:tunjangan_lain"`
		Premi              float64 `gorm:"column:premi"`
		Insentif           float64 `gorm:"column:insentif"`
		Extra1             float64 `gorm:"column:extra_1"`
		Extra2             float64 `gorm:"column:extra_2"`
	}
	err := db.Table("employee_salaries").
		Select(`employee_id, gaji_pokok, tunjangan, tunjangan_masa_kerja, tunjangan_lain,
			premi, insentif, extra_1, extra_2`).
		Where("deleted_at IS NULL AND employee_id IN ? AND DATE(effective_date) <= ?", employeeIDs, effectiveOn).
		Order("employee_id, effective_date DESC, id DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		// out sudah diisi map kosong untuk setiap karyawan di awal. Baris pertama
		// (effective_date terbaru) harus MENIMPA map kosong itu; kalau tidak,
		// semua nilai salary (gaji pokok/premi/tunjangan) selalu terbaca 0.
		if m, seen := out[r.EmployeeID]; seen && len(m) > 0 {
			continue
		}
		out[r.EmployeeID] = map[string]float64{
			"gaji_pokok": r.GajiPokok, "tunjangan": r.Tunjangan,
			"tunjangan_masa_kerja": r.TunjanganMasaKerja, "tunjangan_lain": r.TunjanganLain,
			"premi": r.Premi, "insentif": r.Insentif, "extra_1": r.Extra1, "extra_2": r.Extra2,
		}
	}
	return out, nil
}

func tenureYears(db *gorm.DB, employeeIDs []int64, until string) (map[int64]int, error) {
	out := map[int64]int{}
	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		StartDate  string `gorm:"column:start_date"`
		IsCurrent  int    `gorm:"column:is_current"`
	}
	err := db.Table("employee_work_histories").
		Select(`employee_id, DATE_FORMAT(COALESCE(tenure_start_date, start_date),'%Y-%m-%d') AS start_date,
			CASE WHEN end_date IS NULL THEN 1 ELSE 0 END AS is_current`).
		Where("deleted_at IS NULL AND employee_id IN ?", employeeIDs).
		Order("employee_id, is_current DESC, start_date DESC, id DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if until == "" {
		until = time.Now().Format("2006-01-02")
	}
	for _, r := range rows {
		if _, seen := out[r.EmployeeID]; seen {
			continue
		}
		if years, ok := yearsBetween(r.StartDate, until); ok {
			out[r.EmployeeID] = years
		} else {
			out[r.EmployeeID] = -1
		}
	}
	return out, nil
}

var konektorColumns = map[string]bool{
	"gaji_pokok": true, "tunjangan": true, "tunjangan_masa_kerja": true,
	"tunjangan_lain": true, "premi": true, "insentif": true,
	"extra_1": true, "extra_2": true,
}

func resolveComponentValues(defs []componentDef, record map[string]float64, tenure int, hasTenure bool) (map[string]float64, error) {
	out := map[string]float64{}
	byID := map[int64]componentDef{}
	for _, def := range defs {
		byID[def.ID] = def
	}
	for _, def := range defs {
		code := strings.ToUpper(strings.TrimSpace(def.Code))
		if code == "" {
			continue
		}
		switch def.Template {
		case "konektor":
			var konf map[string]any
			_ = json.Unmarshal(def.Konfigurasi, &konf)
			col, _ := konf["kolom"].(string)
			if !konektorColumns[col] {
				return nil, fmt.Errorf("%w: konektor %s", ErrUnsupportedTemplate, code)
			}
			out[code] = record[col]
		case "nominal":
			var konf map[string]any
			_ = json.Unmarshal(def.Konfigurasi, &konf)
			out[code] = number(konf["nominal"])
		case "hitungan":
			var konf map[string]any
			_ = json.Unmarshal(def.Konfigurasi, &konf)
			child, _ := konf["child"].(string)
			if child != "masa_kerja_bertingkat" {
				return nil, fmt.Errorf("%w: hitungan %s", ErrUnsupportedTemplate, code)
			}
			best, bestMin := 0.0, -1
			if hasTenure && tenure >= 0 {
				for _, item := range list(konf["tingkat"]) {
					m := asMap(item)
					minYears, okMin := asInt(m["min_tahun"])
					nominal, okNom := asFloat(m["nominal"])
					if !okMin || !okNom || minYears > tenure || minYears <= bestMin {
						continue
					}
					bestMin, best = minYears, nominal
				}
			}
			out[code] = best
		case "persentase":
			// Resolved after the base components.
		default:
			return nil, fmt.Errorf("%w: %s", ErrUnsupportedTemplate, code)
		}
	}
	// Percentage second pass: bases are already-resolved components.
	for _, def := range defs {
		if def.Template != "persentase" {
			continue
		}
		code := strings.ToUpper(strings.TrimSpace(def.Code))
		var konf map[string]any
		_ = json.Unmarshal(def.Konfigurasi, &konf)
		base := 0.0
		for _, rawID := range list(konf["dasar"]) {
			id, ok := asInt(rawID)
			if !ok {
				return nil, fmt.Errorf("%w: dasar persentase %s", ErrUnsupportedTemplate, code)
			}
			baseDef, found := byID[int64(id)]
			if !found {
				return nil, fmt.Errorf("%w: dasar persentase %s", ErrUnsupportedTemplate, code)
			}
			baseCode := strings.ToUpper(strings.TrimSpace(baseDef.Code))
			value, resolved := out[baseCode]
			if !resolved {
				return nil, fmt.Errorf("%w: dasar persentase %s belum dihitung", ErrUnsupportedTemplate, code)
			}
			base += value
		}
		out[code] = math.Round(base*number(konf["persen"])/100*100) / 100
	}
	return out, nil
}

// PayrollAmounts maps resolved component values to the fixed pay_records
// columns. ComponentTypes supplies salary_components.type (allowance/deduction).
// PREMI and INSENTIF are kept in separate columns: insentif is not part of premi.
func PayrollAmounts(values map[string]float64, componentTypes map[string]ComponentMeta) PayrollAmountsResult {
	out := PayrollAmountsResult{}
	for rawCode, value := range values {
		code := strings.ToUpper(strings.TrimSpace(rawCode))
		switch code {
		case "GAJI_POKOK":
			out.GajiPokok += value
		case "PREMI":
			out.Premi += value
		case "INSENTIF":
			out.Insentif += value
		case "TUNJANGAN_MASA_KERJA":
			out.TJMasaKerja += value
		case "TUNJANGAN", "TUNJANGAN_LAIN", "EXTRA_1", "EXTRA_2":
			out.Tunjangan += value
		default:
			if componentTypes[code].Type == "deduction" {
				out.PotonganLain += value
			} else {
				out.Tunjangan += value
			}
		}
	}
	return out
}

type ComponentMeta struct {
	Type      string
	IsTaxable bool
}

type PayrollAmountsResult struct {
	GajiPokok    float64
	Premi        float64
	Insentif     float64
	TJMasaKerja  float64
	Tunjangan    float64
	PotonganLain float64
}

func yearsBetween(start, end string) (int, bool) {
	s, ok1 := parseDate(start)
	e, ok2 := parseDate(end)
	if !ok1 || !ok2 || s.After(e) {
		return 0, false
	}
	years := e.Year() - s.Year()
	if e.Month() < s.Month() || (e.Month() == s.Month() && e.Day() < s.Day()) {
		years--
	}
	if years < 0 {
		years = 0
	}
	return years, true
}

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	return t, err == nil
}

func number(v any) float64 {
	f, _ := asFloat(v)
	return f
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func asInt(v any) (int, bool) {
	f, ok := asFloat(v)
	return int(f), ok
}
