// Command migrate-leave-conformance menyelaraskan master data cuti dengan
// data-sample/modul_cuti.md dan merapikan ledger lama.
//
// Jalankan dari root repo:
//
//	go run ./cmd/migrate-leave-conformance -dry-run -report
//	go run ./cmd/migrate-leave-conformance -apply
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/db"
	"hris/internal/modules/leave"
)

type typeChange struct {
	Field string
	From  string
	To    string
}

type plan struct {
	types         []leave.LeaveType
	changes       map[string][]typeChange
	ctmPolicies   int64
	sktNegRows    int64
	sktNegAmount  float64
	sktMissing    int64
	sktReversals  int64
	nonManaged    int64
	nonManagedAmt float64
	zeroDayIDs    []int64
}

func main() {
	dryRun := flag.Bool("dry-run", false, "hanya tampilkan laporan, tidak menulis")
	apply := flag.Bool("apply", false, "tulis hasil migrasi")
	report := flag.Bool("report", false, "tampilkan detail perubahan")
	calibrate := flag.Bool("calibrate", false, "setelah apply, kalibrasi saldo CT periode aktif")
	flag.Parse()

	if *apply && *dryRun {
		log.Fatal("pilih salah satu: -dry-run atau -apply")
	}
	if !*apply {
		*dryRun = true
	}

	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		log.Fatalf("database: %v", err)
	}

	p, err := buildPlan(gdb)
	if err != nil {
		log.Fatalf("audit: %v", err)
	}
	printPlan(p, *report)

	if *dryRun {
		fmt.Println("\nDRY RUN — tidak ada perubahan ditulis.")
		return
	}
	if err := applyPlan(gdb, p); err != nil {
		log.Fatalf("apply: %v", err)
	}
	fmt.Println("\nAPPLY selesai.")
	if *calibrate {
		runCalibrate(gdb)
	} else {
		fmt.Println("Jalankan Kalibrasi Cuti (CT) setelah ini, atau ulangi dengan -calibrate.")
	}
}

func runCalibrate(gdb *gorm.DB) {
	settings := leave.NewLeaveSettings(gdb)
	ledger := leave.NewLedger(gdb)
	resolver := leave.NewDayResolver(gdb, settings)
	rules := leave.NewRuleService(gdb, settings, ledger)
	periods := leave.NewPeriodService(gdb, settings, ledger)
	svc := leave.NewService(gdb, settings, ledger, resolver, rules, periods)
	active := periods.Active()
	if active == nil {
		fmt.Println("Kalibrasi: tidak ada periode aktif.")
		return
	}
	result, err := svc.CalibrateBalances(&active.ID)
	if err != nil {
		log.Fatalf("kalibrasi: %v", err)
	}
	fmt.Printf("Kalibrasi CT periode %s: %v\n", active.Name, result)
}

func buildPlan(gdb *gorm.DB) (*plan, error) {
	specs := leave.TargetLeaveTypeSpecs()
	specByCode := map[string]leave.LeaveTypeSpec{}
	for _, spec := range specs {
		specByCode[spec.Code] = spec
	}

	var types []leave.LeaveType
	if err := gdb.Table("leave_types").Where("deleted_at IS NULL").Order("code").Scan(&types).Error; err != nil {
		return nil, err
	}
	p := &plan{types: types, changes: map[string][]typeChange{}}
	found := map[string]bool{}
	for _, t := range types {
		spec, ok := specByCode[t.Code]
		if !ok {
			continue
		}
		found[t.Code] = true
		if changes := diffType(t, spec); len(changes) > 0 {
			p.changes[t.Code] = changes
		}
	}
	for _, spec := range specs {
		if !found[spec.Code] {
			return nil, fmt.Errorf("jenis cuti %s tidak ditemukan (non-deleted)", spec.Code)
		}
	}

	if err := gdb.Table("leave_policies p").
		Joins("JOIN leave_types lt ON lt.id = p.leave_type_id").
		Where("lt.code = ? AND p.deleted_at IS NULL", "CTM").
		Count(&p.ctmPolicies).Error; err != nil {
		return nil, err
	}

	if err := gdb.Table("employee_leaves el").
		Joins("JOIN leave_types lt ON lt.id = el.leave_type_id").
		Select("COUNT(*), COALESCE(SUM(el.amount),0)").
		Where("lt.code = ? AND el.transaction_type = 'usage' AND el.deleted_at IS NULL AND el.amount < 0", "SKT").
		Row().Scan(&p.sktNegRows, &p.sktNegAmount); err != nil {
		return nil, err
	}

	noneCodes := make([]string, 0)
	for _, spec := range specs {
		if spec.BalanceType == "none" {
			noneCodes = append(noneCodes, spec.Code)
		}
	}
	if err := gdb.Table("employee_leaves el").
		Joins("JOIN leave_types lt ON lt.id = el.leave_type_id").
		Select("COUNT(*), COALESCE(SUM(el.amount),0)").
		Where("lt.code IN ? AND el.transaction_type IN ? AND el.deleted_at IS NULL", noneCodes, []string{"usage", "adjustment"}).
		Row().Scan(&p.nonManaged, &p.nonManagedAmt); err != nil {
		return nil, err
	}

	if err := gdb.Raw(`SELECT COUNT(*) FROM leave_requests r
		JOIN leave_types lt ON lt.id = r.leave_type_id
		WHERE lt.code = 'SKT' AND r.status = 'approved' AND r.deleted_at IS NULL
		  AND r.days_requested > 0 AND r.leave_period_id IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM employee_leaves el
			WHERE el.idempotency_key = CONCAT('usage:leave_request:', r.id)
			  AND el.deleted_at IS NULL)`).Scan(&p.sktMissing).Error; err != nil {
		return nil, err
	}
	if err := gdb.Table("employee_leaves el").
		Joins("JOIN leave_types lt ON lt.id = el.leave_type_id").
		Where("lt.code = 'SKT' AND el.transaction_type = 'adjustment' AND el.idempotency_key LIKE 'usage-reversal:%' AND el.deleted_at IS NULL").
		Count(&p.sktReversals).Error; err != nil {
		return nil, err
	}

	if err := gdb.Table("leave_requests").
		Where("deleted_at IS NULL AND days_requested <= 0").
		Order("id").Pluck("id", &p.zeroDayIDs).Error; err != nil {
		return nil, err
	}
	return p, nil
}

func printPlan(p *plan, detail bool) {
	fmt.Println("=== Rencana Migrasi Leave ===")
	codes := make([]string, 0, len(p.changes))
	for code := range p.changes {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	fmt.Printf("Jenis cuti dengan perubahan: %d\n", len(codes))
	for _, code := range codes {
		fmt.Printf("  %s:\n", code)
		for _, c := range p.changes[code] {
			fmt.Printf("    %-20s %q -> %q\n", c.Field, c.From, c.To)
		}
	}
	fmt.Printf("Kebijakan CTM akan dinonaktifkan: %d baris\n", p.ctmPolicies)
	fmt.Printf("Ledger SKT negatif dinormalisasi: %d baris (amount %.2f)\n", p.sktNegRows, p.sktNegAmount)
	fmt.Printf("Ledger SKT reversal lama: %d baris\n", p.sktReversals)
	fmt.Printf("Pengajuan SKT approved tanpa usage (akan dibuat): %d\n", p.sktMissing)
	fmt.Printf("Ledger jenis none akan di-soft-delete: %d baris (amount %.2f)\n", p.nonManaged, p.nonManagedAmt)
	fmt.Printf("Pengajuan 0 hari (tidak diubah): %d\n", len(p.zeroDayIDs))
	if detail && len(p.zeroDayIDs) > 0 {
		fmt.Printf("  ID: %v\n", p.zeroDayIDs)
	}
}

func applyPlan(gdb *gorm.DB, _ *plan) error {
	// Snapshot the three tables this migration writes before touching them.
	// DDL commits implicitly, so backups run outside the transaction.
	suffix := time.Now().Format("20060102_150405")
	tables := []string{"leave_types", "leave_policies", "employee_leaves"}
	fmt.Println("Backup tables:")
	for _, table := range tables {
		backup := table + "_bak_" + suffix
		if err := gdb.Exec("CREATE TABLE `" + backup + "` AS SELECT * FROM `" + table + "`").Error; err != nil {
			return fmt.Errorf("backup %s: %w", table, err)
		}
		fmt.Printf("  %s -> %s\n", table, backup)
	}

	specByCode := map[string]leave.LeaveTypeSpec{}
	for _, spec := range leave.TargetLeaveTypeSpecs() {
		specByCode[spec.Code] = spec
	}

	return gdb.Transaction(func(tx *gorm.DB) error {
		for code, spec := range specByCode {
			values := map[string]any{
				"name":                spec.Name,
				"category":            spec.Category,
				"balance_type":        spec.BalanceType,
				"is_paid":             spec.IsPaid,
				"applicable_gender":   spec.ApplicableGender,
				"day_count_basis":     spec.DayCountBasis,
				"max_days":            spec.MaxDays,
				"sort_order":          spec.SortOrder,
				"requires_attachment": spec.RequiresAttachment,
				"attachment_hint":     spec.AttachmentHint,
				"updated_at":          gorm.Expr("NOW()"),
			}
			if err := tx.Table("leave_types").Where("code = ? AND deleted_at IS NULL", code).Updates(values).Error; err != nil {
				return fmt.Errorf("update type %s: %w", code, err)
			}
		}

		if err := tx.Exec(`UPDATE leave_policies p
			JOIN leave_types lt ON lt.id = p.leave_type_id
			SET p.is_active = 0, p.deleted_at = NOW(), p.updated_at = NOW()
			WHERE lt.code = 'CTM' AND p.deleted_at IS NULL`).Error; err != nil {
			return fmt.Errorf("retire CTM policy: %w", err)
		}

		if err := tx.Exec(`UPDATE employee_leaves el
			JOIN leave_types lt ON lt.id = el.leave_type_id
			SET el.amount = -el.amount, el.updated_at = NOW()
			WHERE lt.code = 'SKT' AND el.transaction_type = 'usage'
			  AND el.deleted_at IS NULL AND el.amount < 0`).Error; err != nil {
			return fmt.Errorf("normalize SKT ledger: %w", err)
		}

		// Historical cancellations wrote a positive adjustment; under increment
		// semantics the reversal must subtract from the accumulation.
		if err := tx.Exec(`UPDATE employee_leaves el
			JOIN leave_types lt ON lt.id = el.leave_type_id
			SET el.amount = -el.amount, el.updated_at = NOW()
			WHERE lt.code = 'SKT' AND el.transaction_type = 'adjustment'
			  AND el.idempotency_key LIKE 'usage-reversal:%'
			  AND el.deleted_at IS NULL AND el.amount > 0`).Error; err != nil {
			return fmt.Errorf("normalize SKT reversal: %w", err)
		}

		if err := tx.Exec(`INSERT INTO employee_leaves
			(uuid, employee_id, leave_type_id, leave_period_id, transaction_type, amount,
			 idempotency_key, reference_type, reference_id, effective_date, description,
			 created_by, updated_by, created_at, updated_at)
			SELECT UUID(), r.employee_id, r.leave_type_id, r.leave_period_id, 'usage', r.days_requested,
			 CONCAT('usage:leave_request:', r.id), 'leave_request', r.id, r.start_date,
			 CONCAT('Akumulasi pemakaian cuti #', r.id), r.created_by, r.updated_by, NOW(), NOW()
			FROM leave_requests r
			JOIN leave_types lt ON lt.id = r.leave_type_id
			WHERE lt.code = 'SKT' AND r.status = 'approved' AND r.deleted_at IS NULL
			  AND r.days_requested > 0 AND r.leave_period_id IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM employee_leaves el
				WHERE el.idempotency_key = CONCAT('usage:leave_request:', r.id)
				  AND el.deleted_at IS NULL)`).Error; err != nil {
			return fmt.Errorf("backfill SKT usage: %w", err)
		}

		if err := tx.Exec(`UPDATE employee_leaves el
			JOIN leave_types lt ON lt.id = el.leave_type_id
			SET el.deleted_at = NOW(), el.updated_at = NOW()
			WHERE lt.balance_type = 'none' AND el.transaction_type IN ('usage','adjustment')
			  AND el.deleted_at IS NULL`).Error; err != nil {
			return fmt.Errorf("soft-delete non-managed ledger: %w", err)
		}

		if err := recomputeSKTAmountAfter(tx); err != nil {
			return err
		}
		return nil
	})
}

type sktGroup struct {
	EmployeeID    int64 `gorm:"column:employee_id"`
	LeaveTypeID   int64 `gorm:"column:leave_type_id"`
	LeavePeriodID int64 `gorm:"column:leave_period_id"`
}

func recomputeSKTAmountAfter(tx *gorm.DB) error {
	var groups []sktGroup
	if err := tx.Table("employee_leaves el").
		Select("DISTINCT el.employee_id, el.leave_type_id, el.leave_period_id").
		Joins("JOIN leave_types lt ON lt.id = el.leave_type_id").
		Where("lt.code = ? AND el.deleted_at IS NULL", "SKT").
		Scan(&groups).Error; err != nil {
		return fmt.Errorf("group SKT ledger: %w", err)
	}

	for _, g := range groups {
		var rows []struct {
			ID     int64   `gorm:"column:id"`
			Amount float64 `gorm:"column:amount"`
		}
		if err := tx.Table("employee_leaves").
			Select("id, amount").
			Where("employee_id = ? AND leave_type_id = ? AND leave_period_id = ? AND deleted_at IS NULL",
				g.EmployeeID, g.LeaveTypeID, g.LeavePeriodID).
			Order("effective_date, id").Scan(&rows).Error; err != nil {
			return fmt.Errorf("load SKT ledger: %w", err)
		}
		after := 0.0
		for _, row := range rows {
			after = math.Round((after+row.Amount)*100) / 100
			if err := tx.Table("employee_leaves").Where("id = ?", row.ID).
				Update("amount_after", after).Error; err != nil {
				return fmt.Errorf("update amount_after %d: %w", row.ID, err)
			}
		}
	}
	return nil
}

func diffType(cur leave.LeaveType, spec leave.LeaveTypeSpec) []typeChange {
	var out []typeChange
	add := func(field, from, to string) {
		if from != to {
			out = append(out, typeChange{Field: field, From: from, To: to})
		}
	}
	add("name", cur.Name, spec.Name)
	add("category", cur.Category, spec.Category)
	add("balance_type", cur.BalanceType, spec.BalanceType)
	add("is_paid", boolString(cur.IsPaid), boolString(spec.IsPaid))
	add("applicable_gender", cur.ApplicableGender, spec.ApplicableGender)
	add("day_count_basis", cur.DayCountBasis, spec.DayCountBasis)
	add("max_days", maxDaysString(cur.MaxDays), maxDaysString(spec.MaxDays))
	add("sort_order", fmt.Sprintf("%d", cur.SortOrder), fmt.Sprintf("%d", spec.SortOrder))
	add("requires_attachment", boolString(cur.RequiresAttachment), boolString(spec.RequiresAttachment))
	add("attachment_hint", ptrString(cur.AttachmentHint), ptrString(spec.AttachmentHint))
	return out
}

func negateUsage(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func boolString(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func maxDaysString(v *float64) string {
	if v == nil {
		return "NULL"
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", *v), "0"), ".")
}

func ptrString(v *string) string {
	if v == nil {
		return "NULL"
	}
	return *v
}
