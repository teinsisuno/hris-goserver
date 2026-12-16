package attendance

import (
	"fmt"
	"testing"
)

// Baris group tanpa work_base_id berasal dari papan penempatan dan tetap ikut
// di peta group; work base karyawan ditentukan penempatan + keanggotaan periode,
// bukan dari baris group.
func TestPrepareListGroupIgnoresGroupWorkBase(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedPushPrepareFixture(t, gdb)

	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, f.groupCode).Scan(&masterID)
	addMember := func(id int64, workBaseID any) {
		gdb.Exec(`INSERT INTO employee_group_members
			(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, id, masterID, workBaseID)
	}
	addMember(f.other, f.workBaseID)
	addMember(f.selected, nil) // anggota periode, tetapi baris group tanpa work base
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ? AND employee_id IN ?`,
			masterID, []int64{f.other, f.selected})
	})

	base := fmt.Sprintf("start_date=2099-04-01&end_date=2099-04-30&work_base_id=%d&period_id=%d&group_codes[]=%s",
		f.workBaseID, f.periodID, f.groupCode)

	list := prepareListFor(t, h, base)
	if list.Total != 2 {
		t.Errorf("list group x period x work base = total %d ids %v; want total 2", list.Total, list.IDs)
	}
	hasID := func(id int64) bool {
		for _, v := range list.IDs {
			if v == id {
				return true
			}
		}
		return false
	}
	if !hasID(f.selected) {
		t.Errorf("list tidak memuat karyawan dengan group global (work_base NULL): %d", f.selected)
	}
	if !hasID(f.other) {
		t.Errorf("list tidak memuat karyawan dengan group di work base aktif: %d", f.other)
	}
}
