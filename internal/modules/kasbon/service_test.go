package kasbon

import (
	"database/sql"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAmountsForPeriodReturnsScanError(t *testing.T) {
	sqlDB, err := sql.Open("mysql", "root@tcp(127.0.0.1:1)/tidak_ada")
	if err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(
		mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewService(gdb).AmountsForPeriod(1); err == nil {
		t.Fatal("koneksi tertutup harus menghasilkan error, bukan peta kosong")
	}
}

func TestAmountMapKeepsAllRowsAndLastDuplicate(t *testing.T) {
	got := amountMap([]kasbonAmount{
		{EmployeeID: 1, Amount: 100},
		{EmployeeID: 2, Amount: 0},
		{EmployeeID: 1, Amount: 250},
	})
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[1] != 250 {
		t.Fatalf("employee 1 = %v, want 250 (baris terakhir)", got[1])
	}
	if amount, ok := got[2]; !ok || amount != 0 {
		t.Fatalf("employee 2 = %v (ok=%v), want 0", amount, ok)
	}
}
