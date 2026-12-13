package leave

import (
	"os"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_LEAVE_GENERATE_IT=1 go test ./internal/modules/leave -run TestGeneratePreviewOnlyActiveEmployeesIntegration -v
func TestGeneratePreviewOnlyActiveEmployeesIntegration(t *testing.T) {
	if os.Getenv("HRIS_LEAVE_GENERATE_IT") != "1" {
		t.Skip("set HRIS_LEAVE_GENERATE_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	settings := NewLeaveSettings(gdb)
	ledger := NewLedger(gdb)
	rules := NewRuleService(gdb, settings, ledger)
	periods := NewPeriodService(gdb, settings, ledger)
	acc := NewAccrualService(gdb, settings, ledger, rules)
	period := periods.Active()
	if period == nil {
		t.Skip("no active period")
	}
	var policy LeavePolicy
	if err := gdb.Table("leave_policies").
		Where("leave_type_id = (SELECT id FROM leave_types WHERE code = 'CT' AND deleted_at IS NULL) AND deleted_at IS NULL").
		Order("id").Take(&policy).Error; err != nil {
		t.Skip("no CT policy")
	}
	preview := acc.Preview(period, &policy, nil)
	rows, _ := preview["rows"].([]map[string]any)
	if len(rows) == 0 {
		t.Skip("no preview rows")
	}
	active := map[string]bool{"permanent": true, "contract": true, "utusan": true, "magang": true, "freelance": true}
	today := time.Now().Format("2006-01-02")
	for _, row := range rows {
		empID, _ := row["employee_id"].(int64)
		var wh struct {
			Status    string  `gorm:"column:employment_status"`
			ActualEnd *string `gorm:"column:actual_end"`
			EndDate   *string `gorm:"column:end_date"`
		}
		if err := gdb.Table("employee_work_histories").
			Select("employment_status, DATE_FORMAT(actual_end,'%Y-%m-%d') AS actual_end, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date").
			Where("employee_id = ? AND deleted_at IS NULL AND periode_aktif = 1", empID).
			Order("start_date DESC").Take(&wh).Error; err != nil {
			t.Fatalf("work history employee %d: %v", empID, err)
		}
		if !active[wh.Status] {
			t.Fatalf("preview memuat karyawan non-aktif: employee=%d status=%q", empID, wh.Status)
		}
		if wh.ActualEnd != nil && *wh.ActualEnd < today {
			t.Fatalf("preview memuat karyawan yang sudah berakhir: employee=%d actual_end=%s", empID, *wh.ActualEnd)
		}
		if wh.EndDate != nil && *wh.EndDate < today {
			t.Fatalf("preview memuat karyawan yang kontraknya berakhir: employee=%d end_date=%s", empID, *wh.EndDate)
		}
	}
}
