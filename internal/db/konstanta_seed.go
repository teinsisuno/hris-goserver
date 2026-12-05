package db

import "gorm.io/gorm"

// konstantaSeed is one reference row seeded on startup. Values mirror the
// production database; shift_external_code is deliberately excluded.
type konstantaSeed struct {
	Grup   string
	Kode   string
	Label  string
	Urutan int
	Warna  string
}

var konstantaSeeds = []konstantaSeed{
	{"employment_status", "permanent", "Tetap", 10, "success"},
	{"employment_status", "contract", "Kontrak", 20, "warning"},
	{"employment_status", "utusan", "Utusan", 30, "info"},
	{"employment_status", "magang", "Magang", 40, "neutral"},

	{"termination_type", "resign", "Resign", 10, "neutral"},
	{"termination_type", "retirement", "Pensiun", 20, "info"},
	{"termination_type", "fired", "PHK", 30, "danger"},
	{"termination_type", "contract_end", "Habis Kontrak", 40, "warning"},
	{"termination_type", "death", "Meninggal", 50, "neutral"},
	{"termination_type", "other", "Lainnya", 60, "neutral"},

	{"payroll_cycle", "monthly", "Bulanan", 10, "primary"},
	{"payroll_cycle", "weekly", "Mingguan", 20, "info"},
	{"payroll_cycle", "daily", "Harian", 30, "warning"},

	{"contract_type", "pkwt", "PKWT", 10, "warning"},
	{"contract_type", "pkwtt", "PKWTT", 20, "success"},
	{"contract_type", "harian_lepas", "Harian Lepas", 30, "info"},
	{"contract_type", "freelance", "Freelance", 40, "neutral"},
	{"contract_type", "alih_daya", "Alih Daya", 50, "neutral"},

	{"contract_status", "draft", "Draft", 10, "neutral"},
	{"contract_status", "active", "Aktif", 20, "success"},
	{"contract_status", "expiring_soon", "Segera Berakhir", 30, "warning"},
	{"contract_status", "expired", "Berakhir", 40, "danger"},
	{"contract_status", "terminated", "Dihentikan", 50, "neutral"},

	{"change_reason", "historical", "Periode Historis", 5, "neutral"},
	{"change_reason", "initial", "Penempatan Awal", 10, "primary"},
	{"change_reason", "transfer", "Mutasi", 20, "info"},
	{"change_reason", "appointment", "Pengangkatan", 25, "success"},
	{"change_reason", "promotion", "Promosi", 30, "success"},
	{"change_reason", "demotion", "Demosi", 40, "warning"},
	{"change_reason", "rotation", "Rotasi", 50, "info"},
	{"change_reason", "restructuring", "Restrukturisasi", 60, "warning"},
	{"change_reason", "suspended", "Skorsing", 70, "warning"},
	{"change_reason", "unpaid_leave", "Cuti Tanpa Gaji", 80, "info"},
	{"change_reason", "idle", "Idle", 90, "neutral"},
	{"change_reason", "rehire", "Rekrut Ulang", 100, "primary"},
	{"change_reason", "no_status", "Tanpa Status", 110, "neutral"},
	{"change_reason", "resign", "Resign", 120, "neutral"},
	{"change_reason", "fired", "PHK", 130, "danger"},
	{"change_reason", "contract_end", "Kontrak Berakhir", 140, "warning"},
	{"change_reason", "retirement", "Pensiun", 150, "info"},
	{"change_reason", "death", "Meninggal", 160, "neutral"},
	{"change_reason", "other", "Lainnya", 170, "neutral"},

	{"salary_change_type", "initial", "Gaji Awal", 10, "primary"},
	{"salary_change_type", "adjustment", "Penyesuaian", 20, "info"},
	{"salary_change_type", "increase", "Kenaikan Gaji", 30, "success"},
	{"salary_change_type", "decrease", "Penurunan Gaji", 40, "warning"},
}

// SeedKonstanta inserts missing reference rows. It never updates existing
// rows, so labels/order/colors edited by HR survive every deploy. INSERT
// IGNORE relies on the unique (grup, kode) index, which also makes concurrent
// starts safe.
func SeedKonstanta(gdb *gorm.DB) (int64, error) {
	var inserted int64
	err := gdb.Transaction(func(tx *gorm.DB) error {
		for _, s := range konstantaSeeds {
			res := tx.Exec(`INSERT IGNORE INTO konstanta
				(uuid, grup, kode, parent_kode, label, urutan, warna, is_active, created_at, updated_at)
				VALUES (UUID(), ?, ?, NULL, ?, ?, ?, 1, NOW(), NOW())`,
				s.Grup, s.Kode, s.Label, s.Urutan, s.Warna)
			if res.Error != nil {
				return res.Error
			}
			inserted += res.RowsAffected
		}
		return nil
	})
	return inserted, err
}
