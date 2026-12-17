package employeedata

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

var groupingExportHeaders = []string{
	"NIP", "NAMA", "LABEL GROUP", "GROUP NAME", "GROUP CODE", "START DATE", "END DATE",
}

type groupingExportRow struct {
	NIP        sql.NullString `gorm:"column:nip"`
	Name       string         `gorm:"column:name"`
	LabelGroup sql.NullString `gorm:"column:label_group"`
	GroupName  sql.NullString `gorm:"column:group_name"`
	GroupCode  sql.NullString `gorm:"column:group_code"`
	StartDate  sql.NullString `gorm:"column:start_date"`
	EndDate    sql.NullString `gorm:"column:end_date"`
}

// groupingExport exports all employees whose latest placement is in the
// selected work base — including inactive/resigned employees — with their
// group memberships (one row per active membership). Employees without any
// membership still get one row with blank group columns.
func (h *handler) groupingExport(w http.ResponseWriter, r *http.Request) {
	wbID, ok := inputInt64(r.URL.Query().Get("work_base_id"))
	if !ok || wbID <= 0 {
		httpx.Validation(w, map[string][]string{
			"work_base_id": {"The work base id field is required."},
		})
		return
	}
	if !h.workBaseExists(wbID) {
		httpx.Validation(w, map[string][]string{
			"work_base_id": {"The selected work base id is invalid."},
		})
		return
	}

	var workBase struct {
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	h.db().Table("work_bases").Select("code, name").
		Where("id = ? AND deleted_at IS NULL", wbID).Take(&workBase)

	var rows []groupingExportRow
	err := h.db().Raw(`SELECT e.nip, e.name,
		g.group_label AS label_group, g.group_name, g.group_code,
		DATE_FORMAT(g.start_date, '%Y-%m-%d') AS start_date,
		DATE_FORMAT(g.end_date, '%Y-%m-%d') AS end_date
		FROM employees e
		LEFT JOIN (
			SELECT gm.employee_id, gm.id AS member_id, gm.start_date, gm.end_date,
				m.group_label, m.name AS group_name, m.code AS group_code
			FROM employee_group_members gm
			JOIN employee_group_masters m ON m.id = gm.employee_group_master_id
				AND m.deleted_at IS NULL
				AND (m.work_base_id IS NULL OR m.work_base_id = ?)
			WHERE gm.deleted_at IS NULL
		) g ON g.employee_id = e.id
		WHERE e.deleted_at IS NULL AND EXISTS (
			SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL AND wh.work_base_id = ?
			  AND NOT EXISTS (
				SELECT 1 FROM employee_work_histories newer
				WHERE newer.employee_id = wh.employee_id AND newer.deleted_at IS NULL
				  AND (newer.start_date > wh.start_date
					OR (newer.start_date = wh.start_date AND newer.id > wh.id))
			  )
		)
		ORDER BY e.no_urut, e.name, e.id, g.group_label, g.group_name, g.member_id`,
		wbID, wbID).Scan(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun ekspor.")
		return
	}

	file := excelize.NewFile()
	sheet := "Group Karyawan"
	file.SetSheetName(file.GetSheetName(0), sheet)

	headerStyle, _ := file.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	_ = file.SetSheetRow(sheet, "A1", &groupingExportHeaders)
	_ = file.SetCellStyle(sheet, "A1", "G1", headerStyle)

	for index, row := range rows {
		values := []any{
			row.NIP.String,
			row.Name,
			row.LabelGroup.String,
			row.GroupName.String,
			row.GroupCode.String,
			row.StartDate.String,
			row.EndDate.String,
		}
		cell, _ := excelize.CoordinatesToCellName(1, index+2)
		_ = file.SetSheetRow(sheet, cell, &values)
	}

	_ = file.SetColWidth(sheet, "A", "A", 18)
	_ = file.SetColWidth(sheet, "B", "B", 32)
	_ = file.SetColWidth(sheet, "C", "C", 22)
	_ = file.SetColWidth(sheet, "D", "D", 28)
	_ = file.SetColWidth(sheet, "E", "E", 18)
	_ = file.SetColWidth(sheet, "F", "G", 14)
	_ = file.SetPanes(sheet, &excelize.Panes{
		Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
	})
	_ = file.AutoFilter(sheet, fmt.Sprintf("A1:G%d", len(rows)+1), nil)

	name := fmt.Sprintf("group-karyawan-%s-%s.xlsx",
		workBase.Code, time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", name))
	_ = file.Write(w)
}
