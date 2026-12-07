package bpjs

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// Run against the development database:
//
//	HRIS_BPJS_IT=1 go test ./internal/modules/bpjs -run TestReadServiceParity -v
func TestReadServiceParity(t *testing.T) {
	if os.Getenv("HRIS_BPJS_IT") != "1" {
		t.Skip("set HRIS_BPJS_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	var row struct {
		EmployeeID        int64   `gorm:"column:employee_id"`
		PeriodID          int64   `gorm:"column:pay_period_id"`
		BaseSalary        float64 `gorm:"column:bpjs_base_salary"`
		EmployerJKK       float64 `gorm:"column:employer_jkk"`
		EmployerJKM       float64 `gorm:"column:employer_jkm"`
		EmployerKesehatan float64 `gorm:"column:employer_kesehatan"`
		EmployeeJHT       float64 `gorm:"column:employee_jht"`
		EmployeeJP        float64 `gorm:"column:employee_jp"`
		EmployeeKesehatan float64 `gorm:"column:employee_kesehatan"`
	}
	err = gdb.Table("employee_bpjs").
		Select(`employee_id, pay_period_id, bpjs_base_salary, employer_jkk,
			employer_jkm, employer_kesehatan, employee_jht, employee_jp, employee_kesehatan`).
		Where("deleted_at IS NULL AND bpjs_base_salary > 0").
		Order("id").Take(&row).Error
	if err != nil {
		t.Skipf("tidak ada baris employee_bpjs untuk diuji: %v", err)
	}

	service := NewReadService(gdb)
	got, err := service.ForPeriod(row.PeriodID, []int64{row.EmployeeID})
	if err != nil {
		t.Fatalf("ForPeriod: %v", err)
	}
	contribution, ok := got[row.EmployeeID]
	if !ok || !contribution.Found {
		t.Fatalf("ForPeriod tidak mengembalikan baris untuk %d", row.EmployeeID)
	}
	if contribution.BaseSalary != row.BaseSalary ||
		contribution.EmployerJKK != row.EmployerJKK ||
		contribution.EmployerJKM != row.EmployerJKM ||
		contribution.EmployerKesehatan != row.EmployerKesehatan ||
		contribution.EmployeeJHT != row.EmployeeJHT ||
		contribution.EmployeeJP != row.EmployeeJP ||
		contribution.EmployeeKesehatan != row.EmployeeKesehatan {
		t.Fatalf("ForPeriod = %#v, want values from employee_bpjs row", contribution)
	}

	membership, err := service.MembershipForPeriod(row.PeriodID, []int64{row.EmployeeID})
	if err != nil {
		t.Fatalf("MembershipForPeriod: %v", err)
	}
	if m, ok := membership[row.EmployeeID]; !ok || !m.Found {
		t.Fatalf("MembershipForPeriod tidak mengembalikan baris untuk %d", row.EmployeeID)
	}

	config, err := service.ConfigForDate("2024-06-30")
	if err != nil {
		t.Fatalf("ConfigForDate: %v", err)
	}
	if config == nil || config.ID == 0 {
		t.Fatal("ConfigForDate tidak menemukan konfigurasi yang berlaku")
	}
}
