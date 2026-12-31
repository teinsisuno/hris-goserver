package supervisor

import "fmt"

type attDailyRow struct {
	ID               int64  `gorm:"column:id" json:"id"`
	WorkBaseID       int64  `gorm:"column:work_base_id" json:"work_base_id"`
	PayPeriodID      int64  `gorm:"column:pay_period_id" json:"pay_period_id"`
	EmployeeID       int64  `gorm:"column:employee_id" json:"employee_id"`
	EmployeeCode     string `gorm:"column:employee_code" json:"employee_code"`
	Name             string `gorm:"column:name" json:"name"`
	Date             string `gorm:"column:date" json:"date"`
	Status           string `gorm:"column:status" json:"status"`
	CheckIn          string `gorm:"column:check_in" json:"check_in"`
	CheckOut         string `gorm:"column:check_out" json:"check_out"`
	ActualIn         string `gorm:"column:actual_in" json:"actual_in"`
	ActualOut        string `gorm:"column:actual_out" json:"actual_out"`
	LateDuration     int    `gorm:"column:late_duration" json:"late_duration"`
	EarlyLeave       int    `gorm:"column:early_leave_duration" json:"early_leave_duration"`
	Lembur           int    `gorm:"column:lembur" json:"lembur"`
	LM            int    `gorm:"column:lm" json:"lm"`
	IzinDuration     int    `gorm:"column:izin_duration" json:"izin_duration"`
	SakitDuration    int    `gorm:"column:sakit_duration" json:"sakit_duration"`
	DeductDay        float64 `gorm:"column:deduct_day" json:"deduct_day"`
	IsHRModified     bool   `gorm:"column:is_hr_modified" json:"is_hr_modified"`
	DataSource       string `gorm:"column:data_source" json:"data_source"`
	Notes            string `gorm:"column:notes" json:"notes"`
}

type attSummary struct {
	EmployeeID   int64  `json:"employee_id"`
	EmployeeCode string `json:"employee_code"`
	Name         string `json:"name"`
	Hadir        int    `json:"hadir"`
	Cuti         int    `json:"cuti"`
	Izin         int    `json:"izin"`
	Sakit        int    `json:"sakit"`
	Absen        int    `json:"absen"`
	Libur        int    `json:"libur"`
	Off          int    `json:"off"`
	Lembur       int    `json:"lembur"`
	LM           int    `json:"lm"`
	LateMinutes  int    `json:"late_minutes"`
}

func summarizeAttendance(rows []attDailyRow) []attSummary {
	order := []int64{}
	acc := map[int64]*attSummary{}
	for _, r := range rows {
		s, ok := acc[r.EmployeeID]
		if !ok {
			s = &attSummary{EmployeeID: r.EmployeeID, EmployeeCode: r.EmployeeCode, Name: r.Name}
			acc[r.EmployeeID] = s
			order = append(order, r.EmployeeID)
		}
		switch r.Status {
		case "present":
			s.Hadir++
		case "leave":
			s.Cuti++
		case "absent":
			s.Absen++
		case "holiday":
			s.Libur++
		case "off":
			s.Off++
		}
		if r.Status == "izin" || r.IzinDuration > 0 {
			s.Izin++
		}
		if r.Status == "sakit" || r.SakitDuration > 0 {
			s.Sakit++
		}
		s.Lembur += r.Lembur
		s.LM += r.LM
		s.LateMinutes += r.LateDuration
	}
	out := make([]attSummary, 0, len(order))
	for _, id := range order {
		out = append(out, *acc[id])
	}
	return out
}

func validateAdjustmentScope(rowWorkBaseID, scopeWorkBaseID int64) error {
	if rowWorkBaseID != scopeWorkBaseID {
		return fmt.Errorf("baris attendance bukan milik work base %d", scopeWorkBaseID)
	}
	return nil
}
