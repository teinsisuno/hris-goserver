package leave

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// Run with HRIS_LEAVE_IT=1 against a reachable development database.
func TestReadServiceApprovedDaysMatchesQuery(t *testing.T) {
	if os.Getenv("HRIS_LEAVE_IT") != "1" {
		t.Skip("set HRIS_LEAVE_IT=1 to run against the development database")
	}
	gdb, err := db.Open(config.Load().DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	var f struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Date       string `gorm:"column:date"`
		Code       string `gorm:"column:code"`
	}
	err = gdb.Raw(`SELECT d.employee_id, DATE_FORMAT(d.date,'%Y-%m-%d') AS date, LOWER(lt.code) AS code
		FROM leave_request_days d
		JOIN leave_requests r ON r.id = d.leave_request_id AND r.deleted_at IS NULL
		JOIN leave_types lt ON lt.id = r.leave_type_id
		WHERE r.status = 'approved' ORDER BY d.id DESC LIMIT 1`).Scan(&f).Error
	if err != nil || f.EmployeeID == 0 {
		t.Skip("no approved leave day fixture")
	}

	svc := NewReadService(gdb)
	days, err := svc.ApprovedDaysInRange([]int64{f.EmployeeID}, f.Date, f.Date)
	if err != nil {
		t.Fatalf("approved days: %v", err)
	}
	found := false
	for _, d := range days {
		if d.EmployeeID == f.EmployeeID && d.Date == f.Date && d.Code == f.Code {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected %s on %s for employee %d, got %#v", f.Code, f.Date, f.EmployeeID, days)
	}
}

func TestReadServiceBalanceUsesDecrementOnly(t *testing.T) {
	if os.Getenv("HRIS_LEAVE_IT") != "1" {
		t.Skip("set HRIS_LEAVE_IT=1 to run against the development database")
	}
	gdb, err := db.Open(config.Load().DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	var f struct {
		EmployeeID  int64   `gorm:"column:employee_id"`
		LeaveTypeID int64   `gorm:"column:leave_type_id"`
		PeriodID    int64   `gorm:"column:leave_period_id"`
		Total       float64 `gorm:"column:total"`
	}
	err = gdb.Raw(`SELECT el.employee_id, el.leave_type_id, el.leave_period_id, SUM(el.amount) AS total
		FROM employee_leaves el
		JOIN leave_types lt ON lt.id = el.leave_type_id AND lt.balance_type = 'decrement' AND lt.deleted_at IS NULL
		WHERE el.deleted_at IS NULL
		GROUP BY el.employee_id, el.leave_type_id, el.leave_period_id
		ORDER BY MAX(el.id) DESC LIMIT 1`).Scan(&f).Error
	if err != nil || f.EmployeeID == 0 {
		t.Skip("no decrement ledger fixture")
	}
	got, err := NewReadService(gdb).Balance(f.EmployeeID, f.LeaveTypeID, f.PeriodID)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if round2(got) != round2(f.Total) {
		t.Fatalf("balance = %v, want %v", got, f.Total)
	}
}
