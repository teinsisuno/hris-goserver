package employeedata

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"hris/internal/auth"
	"hris/internal/httpx"
)

const payrollPatternLabel = "POLA KERJA"

type groupMasterRow struct {
	ID            int64          `gorm:"column:id"`
	UUID          string         `gorm:"column:uuid"`
	WorkBaseID    sql.NullInt64  `gorm:"column:work_base_id"`
	GroupLabel    string         `gorm:"column:group_label"`
	Name          string         `gorm:"column:name"`
	Code          string         `gorm:"column:code"`
	Description   sql.NullString `gorm:"column:description"`
	WorkPatternID sql.NullInt64  `gorm:"column:work_pattern_id"`
	IsActive      bool           `gorm:"column:is_active"`
	CreatedBy     sql.NullInt64  `gorm:"column:created_by"`
	UpdatedBy     sql.NullInt64  `gorm:"column:updated_by"`
	SyncedAt      sql.NullTime   `gorm:"column:synced_at"`
	CreatedAt     sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt     sql.NullTime   `gorm:"column:updated_at"`
}

type tabSettingRow struct {
	ID            int64          `gorm:"column:id"`
	UUID          string         `gorm:"column:uuid"`
	ScopeType     string         `gorm:"column:scope_type"`
	ScopeID       sql.NullInt64  `gorm:"column:scope_id"`
	EffectiveDate sql.NullString `gorm:"column:effective_date"`
	EndDate       sql.NullString `gorm:"column:end_date"`
	Version       int            `gorm:"column:version"`
	TabID         string         `gorm:"column:tab_id"`
	TabName       string         `gorm:"column:tab_name"`
	GroupLabel    sql.NullString `gorm:"column:group_label"`
	Icon          string         `gorm:"column:icon"`
	Filters       []byte         `gorm:"column:filters"`
	SortOrder     int            `gorm:"column:sort_order"`
	IsActive      bool           `gorm:"column:is_active"`
	CreatedAt     sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt     sql.NullTime   `gorm:"column:updated_at"`
}

func ts(v sql.NullTime) any {
	if !v.Valid {
		return nil
	}
	return v.Time.Format(time.RFC3339)
}

func (g groupMasterRow) payload() httpx.H {
	return httpx.H{
		"id":              g.ID,
		"uuid":            g.UUID,
		"work_base_id":    nullableNI(g.WorkBaseID),
		"group_label":     g.GroupLabel,
		"name":            g.Name,
		"code":            g.Code,
		"description":     nullableNS(g.Description),
		"work_pattern_id": nullableNI(g.WorkPatternID),
		"is_active":       g.IsActive,
		"created_by":      nullableNI(g.CreatedBy),
		"updated_by":      nullableNI(g.UpdatedBy),
		"synced_at":       ts(g.SyncedAt),
		"created_at":      ts(g.CreatedAt),
		"updated_at":      ts(g.UpdatedAt),
	}
}

func (t tabSettingRow) payload() httpx.H {
	var filters any
	if len(t.Filters) > 0 {
		var decoded any
		if err := json.Unmarshal(t.Filters, &decoded); err == nil {
			filters = decoded
		}
	}
	return httpx.H{
		"id":             t.ID,
		"uuid":           t.UUID,
		"scope_type":     t.ScopeType,
		"scope_id":       nullableNI(t.ScopeID),
		"effective_date": nullableNS(t.EffectiveDate),
		"end_date":       nullableNS(t.EndDate),
		"version":        t.Version,
		"tab_id":         t.TabID,
		"tab_name":       t.TabName,
		"group_label":    nullableNS(t.GroupLabel),
		"icon":           t.Icon,
		"filters":        filters,
		"sort_order":     t.SortOrder,
		"is_active":      t.IsActive,
		"created_at":     ts(t.CreatedAt),
		"updated_at":     ts(t.UpdatedAt),
	}
}

func (h *handler) groupMasters(workBaseID *int64) []groupMasterRow {
	var rows []groupMasterRow
	q := h.db().Table("employee_group_masters").
		Select("id, uuid, work_base_id, group_label, name, code, description, work_pattern_id, is_active, created_by, updated_by, synced_at, created_at, updated_at").
		Where("work_pattern_id IS NULL AND deleted_at IS NULL")
	if workBaseID != nil && *workBaseID > 0 {
		q = q.Where("(work_base_id IS NULL OR work_base_id = ?)", *workBaseID)
	}
	q.Order("group_label, name").Scan(&rows)
	if rows == nil {
		rows = []groupMasterRow{}
	}
	return rows
}

func (h *handler) tabSettings() []tabSettingRow {
	var rows []tabSettingRow
	h.db().Table("employee_group_settings").
		Select("id, uuid, scope_type, scope_id, DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, version, tab_id, tab_name, group_label, icon, filters, sort_order, is_active, created_at, updated_at").
		Where("deleted_at IS NULL").Order("sort_order, id").Scan(&rows)
	if rows == nil {
		rows = []tabSettingRow{}
	}
	return rows
}

func (h *handler) groupingIndex(w http.ResponseWriter, r *http.Request) {
	var wbID *int64
	if v, ok := inputInt64(r.URL.Query().Get("work_base_id")); ok && v > 0 {
		wbID = &v
	}

	p := h.resolvePeriod(httpx.Query(r, "period"))

	tabs := h.tabSettings()
	groups := h.groupMasters(wbID)

	tabByLabel := map[string]string{}
	for _, t := range tabs {
		if t.GroupLabel.Valid && t.GroupLabel.String != "" {
			tabByLabel[t.GroupLabel.String] = t.TabID
		}
	}

	// Everyone whose latest placement is in the selected work base, with no
	// activity filter: resigned/inactive employees stay on the board so their
	// group membership can still be read and written. The page shows them by
	// default; its "tampilkan resign/non-aktif" checkbox only hides them in the
	// browser. Without a work base the board keeps the whole roster.
	q := h.db().Table("employees e").
		Select("e.id, e.employee_code, e.nip, e.nik, e.name, e.photo, e.is_active, e.no_urut").
		Where("e.deleted_at IS NULL")
	if wbID != nil && *wbID > 0 {
		q = q.Where(`EXISTS (SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL AND wh.work_base_id = ?
			  AND NOT EXISTS (SELECT 1 FROM employee_work_histories newer
				WHERE newer.employee_id = wh.employee_id AND newer.deleted_at IS NULL
				  AND (newer.start_date > wh.start_date
				       OR (newer.start_date = wh.start_date AND newer.id > wh.id))))`, *wbID)
	}
	// Sumber karyawan dibatasi periode terpilih: start_date paling awal dari
	// riwayat kerja karyawan (pada work base terpilih, bila ada) harus sudah
	// masuk pada atau sebelum periode berakhir. Karyawan yang baru mulai bekerja
	// setelah periode selesai tidak tampil di papan periode itu.
	if p != nil {
		if wbID != nil && *wbID > 0 {
			q = q.Where(`(SELECT MIN(wh.start_date) FROM employee_work_histories wh
				WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL AND wh.work_base_id = ?) <= ?`, *wbID, p.EndDate)
		} else {
			q = q.Where(`(SELECT MIN(wh.start_date) FROM employee_work_histories wh
				WHERE wh.employee_id = e.id AND wh.deleted_at IS NULL) <= ?`, p.EndDate)
		}
	}
	var employees []employeeLite
	q.Order("e.no_urut, e.name").Scan(&employees)
	if employees == nil {
		employees = []employeeLite{}
	}

	ids := make([]int64, 0, len(employees))
	for _, e := range employees {
		ids = append(ids, e.ID)
	}
	histories := h.historiesFor(ids)

	type memberRow struct {
		ID         int64          `gorm:"column:id"`
		EmployeeID int64          `gorm:"column:employee_id"`
		MasterID   int64          `gorm:"column:employee_group_master_id"`
		GroupLabel sql.NullString `gorm:"column:group_label"`
		StartDate  sql.NullString `gorm:"column:start_date"`
	}
	members := map[int64][]memberRow{}
	if len(ids) > 0 {
		var rows []memberRow
		mq := h.db().Table("employee_group_members gm").
			Select("gm.id, gm.employee_id, gm.employee_group_master_id, g.group_label, DATE_FORMAT(gm.start_date,'%Y-%m-%d') AS start_date").
			Joins("JOIN employee_group_masters g ON g.id = gm.employee_group_master_id AND g.deleted_at IS NULL").
			Where("gm.employee_id IN ? AND gm.deleted_at IS NULL", ids)
		if p != nil {
			// Baris lama dengan start_date NULL dianggap berlaku sejak awal
			// (kalah oleh baris bertanggal pada label yang sama).
			mq = mq.Where("(gm.start_date IS NULL OR gm.start_date <= ?)", p.StartDate)
		}
		mq.Scan(&rows)

		// Per karyawan + label ambil satu record yang paling dekat dengan
		// pay_periods.start_date periode terpilih — yaitu start_date terbesar
		// yang masih <= start_date periode (tie-break id terbesar).
		type memberKey struct {
			EmployeeID int64
			Label      string
		}
		best := map[memberKey]memberRow{}
		for _, row := range rows {
			if !row.GroupLabel.Valid {
				continue
			}
			key := memberKey{EmployeeID: row.EmployeeID, Label: row.GroupLabel.String}
			cur, exists := best[key]
			if !exists || row.StartDate.String > cur.StartDate.String ||
				(row.StartDate.String == cur.StartDate.String && row.ID > cur.ID) {
				best[key] = row
			}
		}
		for _, row := range best {
			members[row.EmployeeID] = append(members[row.EmployeeID], row)
		}
	}

	consts := h.loadConstants("employment_status")
	cards := make([]httpx.H, 0, len(employees))
	for _, e := range employees {
		dynamic := map[string]any{}
		for _, t := range tabs {
			dynamic[t.TabID] = nil
		}
		for _, m := range members[e.ID] {
			if m.GroupLabel.Valid {
				if tabID, ok := tabByLabel[m.GroupLabel.String]; ok {
					dynamic[tabID] = m.MasterID
				}
			}
		}
		cards = append(cards, groupingCard(e, histories[e.ID], consts, dynamic))
	}

	groupPayloads := make([]httpx.H, 0, len(groups))
	for _, g := range groups {
		groupPayloads = append(groupPayloads, g.payload())
	}
	tabPayloads := make([]httpx.H, 0, len(tabs))
	for _, t := range tabs {
		tabPayloads = append(tabPayloads, t.payload())
	}

	periods := h.allPeriods()
	periodPayloads := make([]httpx.H, 0, len(periods))
	for i := range periods {
		pp := &periods[i]
		periodPayloads = append(periodPayloads, httpx.H{
			"code":         pp.code(),
			"name":         pp.Name,
			"period_year":  pp.PeriodYear,
			"period_month": pp.PeriodMonth,
			"start_date":   pp.StartDate,
			"end_date":     pp.EndDate,
		})
	}

	httpx.Data(w, httpx.H{
		"period":        periodPayload(p),
		"periods":       periodPayloads,
		"employees":     cards,
		"groups_master": groupPayloads,
		"tab_settings":  tabPayloads,
	})
}

// groupingCard assembles one board card. `current` is the open placement (nil
// when the employee has no open work history — resigned, contract ended, or not
// yet placed); `hist` is the placement whose employment_status is shown: the
// open one when it exists, otherwise the latest closed placement, so a resigned
// employee still reads their last status (e.g. "Resign").
//
// NIP stays in the payload because the card shows it as PIN. `is_inactive` only
// drives the page's "tampilkan resign/non-aktif" checkbox; the status shown on
// the card is always employee_work_histories.employment_status.
func groupingCard(e employeeLite, rows historyRows, consts *constantSet, dynamic map[string]any) httpx.H {
	current := rows.current()
	hist := current
	if hist == nil {
		hist = rows.latest()
	}

	card := e.basePayload()
	if hist != nil {
		card["employment_status"] = nullableNS(hist.EmploymentStatus)
		card["employment_status_label"] = consts.label("employment_status", hist.EmploymentStatus.String)
		card["employment_status_warna"] = consts.color("employment_status", hist.EmploymentStatus.String)
		card["work_base_id"] = nullableNI(hist.WorkBaseID)
	} else {
		card["employment_status"] = nil
		card["employment_status_label"] = nil
		card["employment_status_warna"] = nil
		card["work_base_id"] = nil
	}
	card["is_inactive"] = !e.IsActive || current == nil
	card["dynamic_groups"] = dynamic
	return card
}

func (h *handler) groupingBulkUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tab        string `json:"tab"`
		WorkBaseID any    `json:"work_base_id"`
		Period     string `json:"period"`
		Changes    []struct {
			EmployeeID any `json:"employee_id"`
			GroupID    any `json:"group_id"`
		} `json:"changes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "changes", "Data perubahan tidak terbaca.")
		return
	}
	tab := strings.TrimSpace(body.Tab)
	if tab == "" {
		validationErr(w, "tab", "The tab field is required.")
		return
	}
	if len(body.Changes) == 0 || len(body.Changes) > 500 {
		validationErr(w, "changes", "The changes field is required.")
		return
	}
	var p *payPeriod
	if code := strings.TrimSpace(body.Period); code != "" {
		p = h.periodByCode(code)
		if p == nil {
			validationErr(w, "period", "Periode "+code+" tidak ada di daftar periode gaji.")
			return
		}
	} else {
		p = h.resolvePeriod("")
		if p == nil {
			validationErr(w, "period", "Belum ada periode gaji yang bisa dipakai.")
			return
		}
	}
	startDate := p.StartDate
	var wbID *int64
	if v, ok := inputInt64(body.WorkBaseID); ok && v > 0 {
		wbID = &v
	}
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}

	// Last occurrence per employee wins.
	ordered := []int64{}
	byID := map[int64]struct {
		employeeID int64
		groupID    *int64
	}{}
	for _, c := range body.Changes {
		id, ok := inputInt64(c.EmployeeID)
		if !ok || id <= 0 {
			validationErr(w, "changes.0.employee_id", "The selected employee id is invalid.")
			return
		}
		var groupID *int64
		if gid, ok := inputInt64(c.GroupID); ok && gid > 0 {
			groupID = &gid
		}
		if _, seen := byID[id]; !seen {
			ordered = append(ordered, id)
		}
		byID[id] = struct {
			employeeID int64
			groupID    *int64
		}{employeeID: id, groupID: groupID}
	}

	var setting *tabSettingRow
	for _, t := range h.tabSettings() {
		if t.TabID == tab {
			setting = &t
			break
		}
	}

	// Without a connected label there is no dimension to write; fail every row
	// with the same actionable message.
	if setting == nil || !setting.GroupLabel.Valid || setting.GroupLabel.String == "" {
		results := make([]httpx.H, 0, len(ordered))
		for _, id := range ordered {
			results = append(results, httpx.H{
				"employee_id": id, "status": "failed",
				"message": "Tab grouping belum terhubung ke label master group.",
			})
		}
		httpx.JSON(w, http.StatusOK, httpx.H{"message": "Grouping disimpan.", "data": summarizeResults(results)})
		return
	}

	masters := map[int64]bool{}
	var masterRows []groupMasterRow
	h.db().Table("employee_group_masters").Select("id").
		Where("group_label = ? AND deleted_at IS NULL", setting.GroupLabel.String).Scan(&masterRows)
	for _, m := range masterRows {
		masters[m.ID] = true
	}
	masterIDs := make([]int64, 0, len(masters))
	for id := range masters {
		masterIDs = append(masterIDs, id)
	}

	results := make([]httpx.H, 0, len(ordered))
	for _, id := range ordered {
		results = append(results, h.applyGroupMember(id, byID[id].groupID, masterIDs, masters, actorID, wbID, startDate))
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Grouping disimpan.", "data": summarizeResults(results)})
}

// applyGroupMember menyimpan perpindahan grup berbasis start_date:
//   - kalau sudah ada record karyawan di label ini dengan start_date =
//     start_date periode terpilih, record itu diupdate employee_group_master_id.
//   - kalau belum, dibuat record baru dengan start_date = start_date periode.
//   - melepas ke "Belum Ada Grup" menghapus semua record karyawan di label ini.
func (h *handler) applyGroupMember(employeeID int64, groupID *int64, masterIDs []int64, masters map[int64]bool, actorID any, wbID *int64, startDate string) httpx.H {
	emp := h.employeeByID(employeeID)
	if emp == nil {
		return httpx.H{"employee_id": employeeID, "status": "failed", "message": "Karyawan tidak ditemukan."}
	}
	if groupID != nil && !masters[*groupID] {
		return httpx.H{"employee_id": employeeID, "status": "failed", "message": "Grup tujuan bukan bagian dari tab ini."}
	}

	type labelRow struct {
		ID        int64          `gorm:"column:id"`
		Master    int64          `gorm:"column:employee_group_master_id"`
		StartDate sql.NullString `gorm:"column:start_date"`
	}
	var existing []labelRow
	if len(masterIDs) > 0 {
		h.db().Table("employee_group_members").
			Select("id, employee_group_master_id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date").
			Where("employee_id = ? AND employee_group_master_id IN ? AND deleted_at IS NULL", employeeID, masterIDs).
			Scan(&existing)
	}

	// Melepas ke "Belum Ada Grup": reset seluruh record karyawan di label ini.
	if groupID == nil {
		if len(existing) == 0 {
			return httpx.H{"employee_id": employeeID, "status": "unchanged"}
		}
		if err := h.db().Exec(`DELETE FROM employee_group_members
			WHERE employee_id = ? AND employee_group_master_id IN ?`, employeeID, masterIDs).Error; err != nil {
			return httpx.H{"employee_id": employeeID, "status": "failed", "message": "Gagal menghapus keanggotaan group."}
		}
		return httpx.H{"employee_id": employeeID, "status": "removed"}
	}

	var samePeriod *labelRow
	var latest *labelRow
	for i := range existing {
		row := &existing[i]
		sd := row.StartDate.String
		if sd == "" {
			continue
		}
		if sd == startDate && (samePeriod == nil || row.ID > samePeriod.ID) {
			samePeriod = row
		}
		if sd <= startDate &&
			(latest == nil || sd > latest.StartDate.String ||
				(sd == latest.StartDate.String && row.ID > latest.ID)) {
			latest = row
		}
	}

	// Perpindahan masih di start_date periode yang sama: update record itu.
	if samePeriod != nil {
		if samePeriod.Master == *groupID {
			return httpx.H{"employee_id": employeeID, "status": "unchanged", "group_id": *groupID}
		}
		updates := map[string]any{
			"employee_group_master_id": *groupID,
			"updated_by":               actorID,
			"updated_at":               nowTS(),
		}
		if wbID != nil {
			updates["work_base_id"] = *wbID
		}
		if err := h.db().Table("employee_group_members").Where("id = ?", samePeriod.ID).Updates(updates).Error; err != nil {
			return httpx.H{"employee_id": employeeID, "status": "failed", "message": "Gagal memindahkan keanggotaan group."}
		}
		return httpx.H{"employee_id": employeeID, "status": "updated", "group_id": *groupID}
	}

	// Sudah berada di grup tujuan sejak periode sebelumnya.
	if latest != nil && latest.Master == *groupID {
		return httpx.H{"employee_id": employeeID, "status": "unchanged", "group_id": *groupID}
	}

	// Buat record event baru yang mulai berlaku di awal periode terpilih.
	var wb any
	if wbID != nil {
		wb = *wbID
	}
	if err := h.db().Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, start_date, end_date, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, NULL, ?, ?, ?, ?)`,
		uuid4(), employeeID, *groupID, wb, startDate, actorID, actorID, nowTS(), nowTS()).Error; err != nil {
		return httpx.H{"employee_id": employeeID, "status": "failed", "message": "Gagal menyimpan keanggotaan group baru."}
	}
	return httpx.H{"employee_id": employeeID, "status": "updated", "group_id": *groupID}
}

// ── groups CRUD ────────────────────────────────────────────────────────────

func (h *handler) groupingGroupsList(w http.ResponseWriter, r *http.Request) {
	var wbID *int64
	if v, ok := inputInt64(r.URL.Query().Get("work_base_id")); ok && v > 0 {
		wbID = &v
	}
	groups := h.groupMasters(wbID)
	out := make([]httpx.H, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.payload())
	}
	httpx.Data(w, out)
}

func (h *handler) groupingTabList(w http.ResponseWriter, _ *http.Request) {
	tabs := h.tabSettings()
	out := make([]httpx.H, 0, len(tabs))
	for _, t := range tabs {
		out = append(out, t.payload())
	}
	httpx.Data(w, out)
}

type groupBody struct {
	WorkBaseID  any    `json:"work_base_id"`
	GroupLabel  string `json:"group_label"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description any    `json:"description"`
	IsActive    any    `json:"is_active"`
}

func (h *handler) findGroup(id int64) *groupMasterRow {
	var g groupMasterRow
	err := h.db().Table("employee_group_masters").
		Select("id, uuid, work_base_id, group_label, name, code, description, work_pattern_id, is_active, created_by, updated_by, synced_at, created_at, updated_at").
		Where("id = ? AND deleted_at IS NULL", id).Take(&g).Error
	if err != nil {
		return nil
	}
	return &g
}

func validateGroupBody(h *handler, body *groupBody, ignoreID int64, workBaseID *int64) (map[string][]string, bool) {
	errs := map[string][]string{}
	label := strings.TrimSpace(body.GroupLabel)
	name := strings.TrimSpace(body.Name)
	code := strings.TrimSpace(body.Code)
	if label == "" {
		errs["group_label"] = []string{"The group label field is required."}
	} else if strings.EqualFold(label, payrollPatternLabel) {
		errs["group_label"] = []string{"The selected group label is invalid."}
	}
	if name == "" {
		errs["name"] = []string{"The name field is required."}
	}
	if code == "" {
		errs["code"] = []string{"The code field is required."}
	} else {
		q := h.db().Table("employee_group_masters").
			Where("code = ? AND deleted_at IS NULL", code)
		if workBaseID != nil && *workBaseID > 0 {
			q = q.Where("work_base_id = ?", *workBaseID)
		} else {
			q = q.Where("work_base_id IS NULL")
		}
		if ignoreID > 0 {
			q = q.Where("id <> ?", ignoreID)
		}
		var n int64
		q.Count(&n)
		if n > 0 {
			errs["code"] = []string{"The code has already been taken."}
		}
	}
	return errs, len(errs) == 0
}

func (h *handler) groupingStoreGroup(w http.ResponseWriter, r *http.Request) {
	var body groupBody
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "name", "Data tidak terbaca.")
		return
	}
	var wbID *int64
	if v, ok := inputInt64(body.WorkBaseID); ok && v > 0 {
		wbID = &v
	}
	if errs, ok := validateGroupBody(h, &body, 0, wbID); !ok {
		httpx.Validation(w, errs)
		return
	}
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	isActive := true
	if body.IsActive != nil {
		isActive = inputBool(body.IsActive)
	}
	var wb any
	if wbID != nil {
		wb = *wbID
	}
	newUUID := uuid4()
	h.db().Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, description, is_active, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newUUID, wb, strings.TrimSpace(body.GroupLabel), strings.TrimSpace(body.Name),
		strings.TrimSpace(body.Code), nullableInputString(body.Description), isActive,
		actorID, actorID, nowTS(), nowTS())
	var id int64
	h.db().Table("employee_group_masters").Select("id").Where("uuid = ?", newUUID).Scan(&id)
	g := h.findGroup(id)
	if g == nil {
		httpx.Err(w, http.StatusInternalServerError, "Master group gagal dibaca kembali.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Master group ditambahkan.", "data": g.payload()})
}

func nullableInputString(v any) any {
	s := inputStr(v)
	if s == "" {
		return nil
	}
	return s
}

func (h *handler) groupingUpdateGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	g := h.findGroup(id)
	if g == nil {
		notFound(w)
		return
	}
	if g.WorkPatternID.Valid {
		validationErr(w, "group", "Grup ini milik Group Pola Kerja (modul Jadwal) — ubah dari halaman Group Pola Kerja.")
		return
	}
	var body groupBody
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "name", "Data tidak terbaca.")
		return
	}
	var wb *int64
	if g.WorkBaseID.Valid {
		v := g.WorkBaseID.Int64
		wb = &v
	}
	if errs, ok := validateGroupBody(h, &body, id, wb); !ok {
		httpx.Validation(w, errs)
		return
	}
	actor := auth.UserFrom(r.Context())
	var actorID any
	if actor != nil {
		actorID = actor.ID
	}
	isActive := g.IsActive
	if body.IsActive != nil {
		isActive = inputBool(body.IsActive)
	}
	h.db().Table("employee_group_masters").Where("id = ?", id).Updates(map[string]any{
		"group_label": strings.TrimSpace(body.GroupLabel),
		"name":        strings.TrimSpace(body.Name),
		"code":        strings.TrimSpace(body.Code),
		"description": nullableInputString(body.Description),
		"is_active":   isActive,
		"updated_by":  actorID,
		"updated_at":  nowTS(),
	})
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Master group diperbarui.", "data": h.findGroup(id).payload()})
}

func (h *handler) groupingDestroyGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	g := h.findGroup(id)
	if g == nil {
		notFound(w)
		return
	}
	if g.WorkPatternID.Valid {
		validationErr(w, "group", "Grup ini milik Group Pola Kerja (modul Jadwal) — ubah dari halaman Group Pola Kerja.")
		return
	}
	var members int64
	h.db().Table("employee_group_members").
		Where("employee_group_master_id = ? AND deleted_at IS NULL", id).Count(&members)
	if members > 0 {
		validationErr(w, "group", "Grup masih dipakai "+itoa(members)+" karyawan. Pindahkan mereka lebih dulu.")
		return
	}
	h.db().Table("employee_group_masters").Where("id = ?", id).
		Updates(map[string]any{"deleted_at": nowTS(), "updated_at": nowTS()})
	httpx.OK(w, "Master group dihapus.")
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// ── tab settings CRUD ──────────────────────────────────────────────────────

type tabBody struct {
	TabID      string `json:"tab_id"`
	TabName    string `json:"tab_name"`
	GroupLabel any    `json:"group_label"`
	Icon       any    `json:"icon"`
	Filters    any    `json:"filters"`
	SortOrder  any    `json:"sort_order"`
	IsActive   any    `json:"is_active"`
}

func validateTabBody(h *handler, body *tabBody, ignoreID int64) (map[string][]string, bool) {
	errs := map[string][]string{}
	tabID := strings.TrimSpace(body.TabID)
	if tabID == "" {
		errs["tab_id"] = []string{"The tab id field is required."}
	} else {
		q := h.db().Table("employee_group_settings").Where("tab_id = ? AND deleted_at IS NULL", tabID)
		if ignoreID > 0 {
			q = q.Where("id <> ?", ignoreID)
		}
		var n int64
		q.Count(&n)
		if n > 0 {
			errs["tab_id"] = []string{"The tab id has already been taken."}
		}
	}
	if strings.TrimSpace(body.TabName) == "" {
		errs["tab_name"] = []string{"The tab name field is required."}
	}
	if label := strings.TrimSpace(inputStr(body.GroupLabel)); strings.EqualFold(label, payrollPatternLabel) {
		errs["group_label"] = []string{"The selected group label is invalid."}
	}
	return errs, len(errs) == 0
}

func filtersJSON(v any) any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	if string(b) == "null" || string(b) == "\"\"" {
		return nil
	}
	return string(b)
}

func (h *handler) groupingStoreTab(w http.ResponseWriter, r *http.Request) {
	var body tabBody
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "tab_id", "Data tidak terbaca.")
		return
	}
	if errs, ok := validateTabBody(h, &body, 0); !ok {
		httpx.Validation(w, errs)
		return
	}
	isActive := true
	if body.IsActive != nil {
		isActive = inputBool(body.IsActive)
	}
	sortOrder := int64(0)
	if n, ok := inputInt64(body.SortOrder); ok {
		sortOrder = n
	}
	tabID := strings.TrimSpace(body.TabID)
	newUUID := uuid4()
	h.db().Exec(`INSERT INTO employee_group_settings
		(uuid, scope_type, tab_id, tab_name, group_label, icon, filters, sort_order, is_active, version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newUUID, "instance", tabID, strings.TrimSpace(body.TabName),
		nullableInputString(body.GroupLabel), strings.TrimSpace(inputStr(body.Icon)),
		filtersJSON(body.Filters), sortOrder, isActive, 1, nowTS(), nowTS())
	var row tabSettingRow
	h.db().Table("employee_group_settings").Select("id, uuid, scope_type, scope_id, DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, version, tab_id, tab_name, group_label, icon, filters, sort_order, is_active, created_at, updated_at").
		Where("uuid = ?", newUUID).Take(&row)
	httpx.JSON(w, http.StatusCreated, httpx.H{"message": "Tab grouping ditambahkan.", "data": row.payload()})
}

func (h *handler) groupingUpdateTab(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	var body tabBody
	if err := decodeJSON(r, &body); err != nil {
		validationErr(w, "tab_id", "Data tidak terbaca.")
		return
	}
	var existing struct {
		IsActive  bool `gorm:"column:is_active"`
		SortOrder int  `gorm:"column:sort_order"`
	}
	if err := h.db().Table("employee_group_settings").Select("is_active, sort_order").
		Where("id = ? AND deleted_at IS NULL", id).Take(&existing).Error; err != nil {
		notFound(w)
		return
	}
	if errs, ok := validateTabBody(h, &body, id); !ok {
		httpx.Validation(w, errs)
		return
	}
	isActive := existing.IsActive
	if body.IsActive != nil {
		isActive = inputBool(body.IsActive)
	}
	sortOrder := int64(existing.SortOrder)
	if n, ok := inputInt64(body.SortOrder); ok {
		sortOrder = n
	}
	h.db().Table("employee_group_settings").Where("id = ?", id).Updates(map[string]any{
		"tab_id":      strings.TrimSpace(body.TabID),
		"tab_name":    strings.TrimSpace(body.TabName),
		"group_label": nullableInputString(body.GroupLabel),
		"icon":        strings.TrimSpace(inputStr(body.Icon)),
		"filters":     filtersJSON(body.Filters),
		"sort_order":  sortOrder,
		"is_active":   isActive,
		"updated_at":  nowTS(),
	})
	var row tabSettingRow
	h.db().Table("employee_group_settings").Select("id, uuid, scope_type, scope_id, DATE_FORMAT(effective_date,'%Y-%m-%d') AS effective_date, DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, version, tab_id, tab_name, group_label, icon, filters, sort_order, is_active, created_at, updated_at").
		Where("id = ?", id).Take(&row)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Tab grouping diperbarui.", "data": row.payload()})
}

func (h *handler) groupingDestroyTab(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	var exists int64
	h.db().Table("employee_group_settings").Where("id = ? AND deleted_at IS NULL", id).Count(&exists)
	if exists == 0 {
		notFound(w)
		return
	}
	h.db().Table("employee_group_settings").Where("id = ?", id).
		Updates(map[string]any{"deleted_at": nowTS(), "updated_at": nowTS()})
	httpx.OK(w, "Tab grouping dihapus.")
}
