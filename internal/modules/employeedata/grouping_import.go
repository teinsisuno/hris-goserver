package employeedata

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type groupingImportRow struct {
	Row        int      `json:"row"`
	Nip        string   `json:"nip"`
	Nama       string   `json:"nama"`
	LabelGroup string   `json:"label_group"`
	GroupName  string   `json:"group_name"`
	GroupCode  string   `json:"group_code"`
	StartDate  string   `json:"start_date"`
	EndDate    string   `json:"end_date"`
	Status     string   `json:"status"`
	GroupAction string  `json:"group_action"`
	Messages   []string `json:"messages"`
}

type groupingImportAnalysis struct {
	HeaderError string
	Rows        []groupingImportRow
	Summary     httpx.H
}

var groupingImportTokens = struct {
	sync.Mutex
	m map[string]importTokenRecord
}{m: map[string]importTokenRecord{}}

type groupingMasterInfo struct {
	ID         int64  `gorm:"column:id"`
	GroupLabel string `gorm:"column:group_label"`
	Name       string `gorm:"column:name"`
	Code       string `gorm:"column:code"`
}

// resolveGroupingMaster finds the master by label+code. A matching name means
// the existing master is reused; a code collision under a different label/name
// is rejected so group filtering by code stays unambiguous.
func resolveGroupingMaster(db *gorm.DB, wbID int64, label, name, code string) (*groupingMasterInfo, string, string) {
	var existing groupingMasterInfo
	db.Raw(`SELECT id, group_label, name, code FROM employee_group_masters
		WHERE deleted_at IS NULL AND group_label = ? AND code = ?
		  AND (work_base_id IS NULL OR work_base_id = ?)
		ORDER BY (name = ?) DESC, id LIMIT 1`, label, code, wbID, name).Scan(&existing)
	if existing.ID > 0 {
		if !strings.EqualFold(strings.TrimSpace(existing.Name), strings.TrimSpace(name)) {
			return nil, "", fmt.Sprintf("GROUP CODE %s di label %s sudah ada dengan GROUP NAME %s.",
				code, label, existing.Name)
		}
		return &existing, "pakai", ""
	}

	var collision groupingMasterInfo
	db.Raw(`SELECT id, group_label, name, code FROM employee_group_masters
		WHERE deleted_at IS NULL AND code = ?
		  AND (work_base_id IS NULL OR work_base_id = ?)
		ORDER BY id LIMIT 1`, code, wbID).Scan(&collision)
	if collision.ID > 0 {
		return nil, "", fmt.Sprintf("GROUP CODE %s sudah dipakai di label %s.",
			code, collision.GroupLabel)
	}
	return nil, "buat", ""
}

func (h *handler) analyseGroupingImport(path string, wbID int64) *groupingImportAnalysis {
	a := &groupingImportAnalysis{Rows: []groupingImportRow{}}
	raw, err := readSpreadsheet(path)
	if err != nil {
		a.HeaderError = "Berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak."
		return a
	}
	if len(raw) == 0 {
		a.HeaderError = "Berkas kosong."
		return a
	}

	headings := map[string]int{}
	for i, cell := range raw[0] {
		headings[normalizeHeading(cell)] = i
	}
	col := func(keys ...string) int {
		for _, key := range keys {
			if idx, ok := headings[key]; ok {
				return idx
			}
		}
		return -1
	}
	nipCol := col("nip")
	namaCol := col("nama")
	labelCol := col("labelgroup")
	nameCol := col("groupname")
	codeCol := col("groupcode")
	startCol := col("startdate")
	endCol := col("enddate")

	if nipCol < 0 || labelCol < 0 || nameCol < 0 || codeCol < 0 {
		a.HeaderError = "Header tidak dikenali. Kolom wajib: NIP, NAMA, LABEL GROUP, GROUP NAME, GROUP CODE, START DATE, END DATE — pakai template terbaru yang disediakan."
		return a
	}

	cellAt := func(row []string, idx int) string {
		if idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	total, siap, gagal := 0, 0, 0
	newGroups := map[string]bool{}
	for i := 1; i < len(raw); i++ {
		row := raw[i]
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		total++

		nip := cellAt(row, nipCol)
		nama := cellAt(row, namaCol)
		label := cellAt(row, labelCol)
		groupName := cellAt(row, nameCol)
		groupCode := cellAt(row, codeCol)
		startRaw := cellAt(row, startCol)
		endRaw := cellAt(row, endCol)

		messages := []string{}
		groupAction := ""

		if nip == "" {
			messages = append(messages, "NIP wajib diisi.")
		} else if h.employeeByNip(nip) == nil {
			messages = append(messages, fmt.Sprintf("Karyawan dengan NIP %s tidak ditemukan.", nip))
		}
		if label == "" {
			messages = append(messages, "LABEL GROUP wajib diisi.")
		}
		if groupName == "" {
			messages = append(messages, "GROUP NAME wajib diisi.")
		}
		if groupCode == "" {
			messages = append(messages, "GROUP CODE wajib diisi.")
		}

		var startPtr, endPtr *string
		if startRaw != "" {
			startPtr = parseDateValue(startRaw)
			if startPtr == nil {
				messages = append(messages, "Format START DATE tidak valid.")
			}
		}
		if endRaw != "" {
			endPtr = parseDateValue(endRaw)
			if endPtr == nil {
				messages = append(messages, "Format END DATE tidak valid.")
			}
		}
		if startPtr != nil && endPtr != nil && *endPtr < *startPtr {
			messages = append(messages, "END DATE tidak boleh sebelum START DATE.")
		}

		newGroupKey := ""
		if label != "" && groupName != "" && groupCode != "" {
			existing, action, conflict := resolveGroupingMaster(h.db(), wbID, label, groupName, groupCode)
			if conflict != "" {
				messages = append(messages, conflict)
			} else {
				groupAction = action
				if existing == nil {
					newGroupKey = label + "\x00" + groupName + "\x00" + groupCode
				}
			}
		}

		status := "siap"
		if len(messages) > 0 {
			status = "gagal"
			gagal++
		} else {
			siap++
			if newGroupKey != "" {
				newGroups[newGroupKey] = true
			}
		}
		startOut, endOut := "", ""
		if startPtr != nil {
			startOut = *startPtr
		}
		if endPtr != nil {
			endOut = *endPtr
		}
		a.Rows = append(a.Rows, groupingImportRow{
			Row: i + 1, Nip: nip, Nama: nama,
			LabelGroup: label, GroupName: groupName, GroupCode: groupCode,
			StartDate: startOut, EndDate: endOut,
			Status: status, GroupAction: groupAction, Messages: messages,
		})
	}

	a.Summary = httpx.H{
		"total": total, "siap": siap, "gagal": gagal, "grup_baru": len(newGroups),
	}
	return a
}

func (h *handler) groupingImportTemplate(w http.ResponseWriter, _ *http.Request) {
	if err := writeXLSX(w, "template-import-group-karyawan.xlsx", "Group Karyawan",
		groupingExportHeaders, nil); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun template.")
	}
}

func (h *handler) groupingImportPreview(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca.")
		return
	}
	wbID, ok := inputInt64(r.FormValue("work_base_id"))
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	if !h.workBaseExists(wbID) {
		validationErr(w, "work_base_id", "The selected work base id is invalid.")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		validationErr(w, "file", "The file field is required.")
		return
	}
	defer file.Close()
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(header.Filename)), ".")
	if ext == "" {
		ext = "xlsx"
	}
	if header.Size > 10*1024*1024 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas terlalu besar (maksimal 10 MB).")
		return
	}
	dir := filepath.Join(os.TempDir(), "hris-grouping-imports")
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, fmt.Sprintf("user-%d.%s", user.ID, ext))
	_ = os.Remove(path)
	data, err := ioReadAll(file)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca.")
		return
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}
	analysis := h.analyseGroupingImport(path, wbID)
	if analysis.HeaderError != "" {
		_ = os.Remove(path)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}
	token := randomToken()
	groupingImportTokens.Lock()
	groupingImportTokens.m[token] = importTokenRecord{
		UserID: user.ID, Path: path, Name: header.Filename,
		SHA1: fileSHA1(path), Expires: time.Now().Add(60 * time.Minute),
	}
	groupingImportTokens.Unlock()

	httpx.Data(w, httpx.H{
		"token":   token,
		"file":    httpx.H{"name": header.Filename, "size": header.Size},
		"summary": analysis.Summary,
		"rows":    analysis.Rows,
	})
}

func (h *handler) groupingImportStore(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	var body struct {
		Token      string `json:"token"`
		WorkBaseID any    `json:"work_base_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Token == "" {
		validationErr(w, "token", "The token field is required.")
		return
	}
	wbID, ok := inputInt64(body.WorkBaseID)
	if !ok || wbID <= 0 {
		validationErr(w, "work_base_id", "The work base id field is required.")
		return
	}
	if !h.workBaseExists(wbID) {
		validationErr(w, "work_base_id", "The selected work base id is invalid.")
		return
	}

	groupingImportTokens.Lock()
	record, found := groupingImportTokens.m[body.Token]
	groupingImportTokens.Unlock()
	if !found || record.UserID != user.ID || time.Now().After(record.Expires) {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	if _, err := os.Stat(record.Path); err != nil || fileSHA1(record.Path) != record.SHA1 {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	analysis := h.analyseGroupingImport(record.Path, wbID)
	if analysis.HeaderError != "" {
		_ = os.Remove(record.Path)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	createdGroups, createdMembers, updatedMembers, saved := 0, 0, 0, 0
	failed := []httpx.H{}
	masterCache := map[string]int64{}

	err := h.db().Transaction(func(tx *gorm.DB) error {
		for _, row := range analysis.Rows {
			if row.Status != "siap" {
				failed = append(failed, httpx.H{
					"row": row.Row, "nip": row.Nip, "errors": row.Messages,
				})
				continue
			}

			key := row.LabelGroup + "\x00" + row.GroupName + "\x00" + row.GroupCode
			masterID, cached := masterCache[key]
			if !cached {
				existing, action, conflict := resolveGroupingMaster(tx, wbID, row.LabelGroup, row.GroupName, row.GroupCode)
				if conflict != "" {
					failed = append(failed, httpx.H{"row": row.Row, "nip": row.Nip, "errors": []string{conflict}})
					continue
				}
				if existing != nil {
					masterID = existing.ID
				} else {
					newUUID := uuid4()
					if err := tx.Exec(`INSERT INTO employee_group_masters
						(uuid, work_base_id, group_label, name, code, description, is_active,
						 created_by, updated_by, created_at, updated_at)
						VALUES (?, NULL, ?, ?, ?, NULL, 1, ?, ?, ?, ?)`,
						newUUID, row.LabelGroup, row.GroupName, row.GroupCode,
						actorID, actorID, nowTS(), nowTS()).Error; err != nil {
						return err
					}
					if err := tx.Table("employee_group_masters").Select("id").
						Where("uuid = ?", newUUID).Scan(&masterID).Error; err != nil {
						return err
					}
					createdGroups++
				}
				_ = action
				masterCache[key] = masterID
			}

			emp := h.employeeByNip(row.Nip)
			if emp == nil {
				failed = append(failed, httpx.H{
					"row": row.Row, "nip": row.Nip,
					"errors": []string{fmt.Sprintf("Karyawan dengan NIP %s tidak ditemukan.", row.Nip)},
				})
				continue
			}

			var memberID int64
			if err := tx.Raw(`SELECT id FROM employee_group_members
				WHERE employee_id = ? AND employee_group_master_id = ?
				ORDER BY (deleted_at IS NULL) DESC, id DESC LIMIT 1`,
				emp.ID, masterID).Scan(&memberID).Error; err != nil {
				return err
			}
			var startVal, endVal any
			if row.StartDate != "" {
				startVal = row.StartDate
			}
			if row.EndDate != "" {
				endVal = row.EndDate
			}
			if memberID > 0 {
				if err := tx.Exec(`UPDATE employee_group_members
					SET deleted_at = NULL, work_base_id = ?, start_date = ?, end_date = ?,
						updated_by = ?, updated_at = ?
					WHERE id = ?`,
					wbID, startVal, endVal, actorID, nowTS(), memberID).Error; err != nil {
					return err
				}
				updatedMembers++
			} else {
				if err := tx.Exec(`INSERT INTO employee_group_members
					(uuid, employee_id, employee_group_master_id, work_base_id,
					 start_date, end_date, created_by, updated_by, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					uuid4(), emp.ID, masterID, wbID,
					startVal, endVal, actorID, actorID, nowTS(), nowTS()).Error; err != nil {
					return err
				}
				createdMembers++
			}
			saved++
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan import group karyawan.")
		return
	}

	_ = os.Remove(record.Path)
	groupingImportTokens.Lock()
	delete(groupingImportTokens.m, body.Token)
	groupingImportTokens.Unlock()

	message := fmt.Sprintf("%d baris diimpor.", saved)
	if createdGroups > 0 {
		message += fmt.Sprintf(" %d group master baru dibuat.", createdGroups)
	}
	if len(failed) > 0 {
		message += fmt.Sprintf(" %d baris gagal.", len(failed))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data": httpx.H{
			"saved": saved, "created_groups": createdGroups,
			"created_members": createdMembers, "updated_members": updatedMembers,
			"failed": failed,
		},
	})
}
