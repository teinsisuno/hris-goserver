package schedule

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

const importExpiredMessage = "Pratinjau sudah kedaluwarsa atau bukan milik Anda. Unggah ulang berkasnya."

type wpMasterInput struct {
	Code          string
	Name          string
	Description   *string
	EmployeeType  *string
	CutOffDate    *int64
	SunOvertime   bool
	WorkDay       int64
	SatType       string
	IsHalfDayAll  bool
	WorkDayHours  int64
	HalfDayHours  int64
	WdRestHours   int64
	HdRestHours   int64
	IsActive      bool
}

type wpDetailInput struct {
	Name      *string
	CycleDay  int64
	DayNumber int64
	DayType   string
	ShiftID   *int64
	DateLabel *string
}

type wpPatternPlan struct {
	Input          wpMasterInput
	ExistingID     int64
	ReplaceDetails bool
	Details        []wpDetailInput
}

type workPatternImportRow struct {
	Row        int      `json:"row"`
	Kode       string   `json:"kode"`
	Nama       string   `json:"nama"`
	Tipe       string   `json:"tipe"`
	WorkDay    int64    `json:"work_day"`
	SatType    string   `json:"sat_type"`
	CutOffDate *int64   `json:"cut_off_date"`
	Status     string   `json:"status"`
	Action     string   `json:"action"`
	Messages   []string `json:"messages"`
}

type workPatternImportDetailRow struct {
	Row        int      `json:"row"`
	KodePola   string   `json:"kode_pola"`
	NamaSiklus string   `json:"nama_siklus"`
	HariKe     int64    `json:"hari_ke"`
	NamaHari   string   `json:"nama_hari"`
	TipeHari   string   `json:"tipe_hari"`
	KodeShift  string   `json:"kode_shift"`
	Status     string   `json:"status"`
	Messages   []string `json:"messages"`
}

type wpLookup interface {
	PatternIDByCode(code string) (int64, bool)
	ShiftIDByCode(code string) (int64, bool)
	WorkPatternTypeKnown(code string) bool
}

type wpIDHit struct {
	id int64
	ok bool
}

type dbWPLookup struct {
	db           *gorm.DB
	patternCache map[string]wpIDHit
	shiftCache   map[string]wpIDHit
	typeCache    map[string]bool
	typeCount    int64
	typeLoaded   bool
}

func newDBWPLookup(db *gorm.DB) *dbWPLookup {
	return &dbWPLookup{
		db:           db,
		patternCache: map[string]wpIDHit{},
		shiftCache:   map[string]wpIDHit{},
		typeCache:    map[string]bool{},
	}
}

func (l *dbWPLookup) PatternIDByCode(code string) (int64, bool) {
	key := strings.TrimSpace(code)
	if key == "" {
		return 0, false
	}
	if hit, ok := l.patternCache[key]; ok {
		return hit.id, hit.ok
	}
	var ids []int64
	l.db.Raw(`SELECT id FROM sch_work_patterns
		WHERE code = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, key).Scan(&ids)
	hit := wpIDHit{}
	if len(ids) > 0 {
		hit = wpIDHit{id: ids[0], ok: true}
	}
	l.patternCache[key] = hit
	return hit.id, hit.ok
}

func (l *dbWPLookup) ShiftIDByCode(code string) (int64, bool) {
	key := strings.TrimSpace(code)
	if key == "" {
		return 0, false
	}
	if hit, ok := l.shiftCache[key]; ok {
		return hit.id, hit.ok
	}
	var ids []int64
	l.db.Raw(`SELECT id FROM sch_shifts
		WHERE code = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, key).Scan(&ids)
	hit := wpIDHit{}
	if len(ids) > 0 {
		hit = wpIDHit{id: ids[0], ok: true}
	}
	l.shiftCache[key] = hit
	return hit.id, hit.ok
}

func (l *dbWPLookup) WorkPatternTypeKnown(code string) bool {
	if !l.typeLoaded {
		l.db.Raw(`SELECT COUNT(*) FROM sch_work_pattern_types WHERE deleted_at IS NULL`).Scan(&l.typeCount)
		l.typeLoaded = true
	}
	if l.typeCount == 0 {
		return true
	}
	key := strings.ToUpper(strings.TrimSpace(code))
	if known, ok := l.typeCache[key]; ok {
		return known
	}
	var n int64
	l.db.Raw(`SELECT COUNT(*) FROM sch_work_pattern_types
		WHERE code = ? AND deleted_at IS NULL`, strings.TrimSpace(code)).Scan(&n)
	known := n > 0
	l.typeCache[key] = known
	return known
}

type workPatternImportAnalysis struct {
	HeaderError string
	Rows        []workPatternImportRow
	DetailRows  []workPatternImportDetailRow
	Plans       []wpPatternPlan
	Summary     httpx.H
}

type wpMasterEntry struct {
	rowNumber int
	input     wpMasterInput
	status    string
	action    string
	existing  int64
	codeKey   string
	messages  []string
}

type wpDetailEntry struct {
	rowNumber    int
	masterIdx    int
	groupKey     string
	kodePola     string
	namaSiklus   string
	hariKe       int64
	namaHari     string
	tipeHari     string
	kodeShift    string
	day          wpDetailInput
	status       string
	messages     []string
}

func colIdx(cols map[string]int, heading string) int {
	if idx, ok := cols[normHeading(heading)]; ok {
		return idx
	}
	return -1
}

func cellByHeading(row []string, cols map[string]int, heading string) string {
	return cellAt(row, colIdx(cols, heading))
}

func wpHeaderError(sheetName string, headers []string, missing []string) string {
	list := missing
	if len(list) == 0 {
		list = headers
	}
	return fmt.Sprintf("Sheet %s tidak memiliki baris header lengkap. Kolom wajib: %s.",
		sheetName, strings.Join(list, ", "))
}

func wpIntField(raw, label string, minVal, maxVal, def int64, msgs *[]string) int64 {
	if strings.TrimSpace(raw) == "" {
		return def
	}
	v, ok := parseImportInt(raw)
	if !ok || v == nil || *v < minVal || *v > maxVal {
		*msgs = append(*msgs, fmt.Sprintf("%s harus angka %d–%d.", label, minVal, maxVal))
		return def
	}
	return *v
}

func wpBoolField(raw, label string, def bool, msgs *[]string) bool {
	v, ok := parseImportBool(raw, def)
	if !ok {
		*msgs = append(*msgs, fmt.Sprintf("%s harus Ya atau Tidak.", label))
		return def
	}
	return v
}

func analyseWorkPatternImport(sheets []ioSheet, lookups wpLookup) *workPatternImportAnalysis {
	a := &workPatternImportAnalysis{
		Rows:       []workPatternImportRow{},
		DetailRows: []workPatternImportDetailRow{},
		Plans:      []wpPatternPlan{},
	}
	emptySummary := func() httpx.H {
		return httpx.H{
			"total": 0, "siap": 0, "gagal": 0, "baru": 0, "diperbarui": 0,
			"detail_total": 0, "detail_siap": 0, "detail_gagal": 0,
		}
	}

	masterSheet := findSheet(sheets, "Pola Kerja")
	if masterSheet == nil {
		a.HeaderError = "Sheet Pola Kerja tidak ditemukan."
		a.Summary = emptySummary()
		return a
	}
	detailSheet := findSheet(sheets, "Detail Siklus")
	if detailSheet == nil {
		a.HeaderError = "Sheet Detail Siklus tidak ditemukan."
		a.Summary = emptySummary()
		return a
	}
	mHeaderIdx, mCols, mMissing := findHeaderRow(masterSheet.Rows, wpMasterHeaders)
	if mHeaderIdx < 0 {
		a.HeaderError = wpHeaderError("Pola Kerja", wpMasterHeaders, mMissing)
		a.Summary = emptySummary()
		return a
	}
	dHeaderIdx, dCols, dMissing := findHeaderRow(detailSheet.Rows, wpDetailHeaders)
	if dHeaderIdx < 0 {
		a.HeaderError = wpHeaderError("Detail Siklus", wpDetailHeaders, dMissing)
		a.Summary = emptySummary()
		return a
	}

	// ── master ───────────────────────────────────────────────────────
	type rawLine struct {
		rowNumber int
		row       []string
	}
	masterLines := []rawLine{}
	codeCounts := map[string]int{}
	for i := mHeaderIdx + 1; i < len(masterSheet.Rows); i++ {
		row := masterSheet.Rows[i]
		if isBlankRow(row) {
			continue
		}
		masterLines = append(masterLines, rawLine{rowNumber: i + 1, row: row})
		code := cellByHeading(row, mCols, "KODE POLA")
		if code != "" {
			codeCounts[normCodeKey(code)]++
		}
	}

	masters := make([]*wpMasterEntry, 0, len(masterLines))
	masterByKey := map[string]int{}
	for _, line := range masterLines {
		row := line.row
		msgs := []string{}
		blocking := 0
		addErr := func(msg string) {
			msgs = append(msgs, msg)
			blocking++
		}
		code := cellByHeading(row, mCols, "KODE POLA")
		name := cellByHeading(row, mCols, "NAMA POLA")
		input := wpMasterInput{
			Code: code, Name: name,
			WorkDay: 5, SatType: "off", WorkDayHours: 8, HalfDayHours: 4,
			WdRestHours: 1, HdRestHours: 0, IsActive: true,
		}
		if code == "" {
			addErr("KODE POLA wajib diisi.")
		} else {
			key := normCodeKey(code)
			if codeCounts[key] > 1 {
				addErr(fmt.Sprintf("KODE POLA %s duplikat di dalam berkas.", code))
			}
		}
		if name == "" {
			addErr("NAMA POLA wajib diisi.")
		}
		tipeRaw := cellByHeading(row, mCols, "TIPE KARYAWAN")
		if tipeRaw != "" {
			v := tipeRaw
			input.EmployeeType = &v
			if !lookups.WorkPatternTypeKnown(v) {
				msgs = append(msgs, fmt.Sprintf("Tipe karyawan %s belum terdaftar.", v))
			}
		}
		if desc := cellByHeading(row, mCols, "DESKRIPSI"); desc != "" {
			v := desc
			input.Description = &v
		}
		if raw := cellByHeading(row, mCols, "HARI KERJA/MINGGU"); raw != "" {
			v, ok := parseImportInt(raw)
			if !ok || v == nil || *v < 1 || *v > 7 {
				addErr("HARI KERJA/MINGGU harus angka 1–7.")
			} else {
				input.WorkDay = *v
			}
		}
		if raw := cellByHeading(row, mCols, "TIPE SABTU"); raw != "" {
			st, ok := parseImportSatType(raw)
			if !ok || st == "" {
				addErr("TIPE SABTU tidak valid.")
			} else {
				input.SatType = st
			}
		}
		if raw := cellByHeading(row, mCols, "TANGGAL CUT-OFF"); raw != "" {
			v, ok := parseImportInt(raw)
			if !ok || v == nil || *v < 1 || *v > 31 {
				addErr("TANGGAL CUT-OFF harus angka 1–31.")
			} else {
				input.CutOffDate = v
			}
		}
		before := len(msgs)
		input.WorkDayHours = wpIntField(cellByHeading(row, mCols, "JAM KERJA/HARI"), "JAM KERJA/HARI", 1, 24, 8, &msgs)
		input.HalfDayHours = wpIntField(cellByHeading(row, mCols, "JAM 1/2 HARI"), "JAM 1/2 HARI", 0, 24, 4, &msgs)
		input.WdRestHours = wpIntField(cellByHeading(row, mCols, "ISTIRAHAT KERJA"), "ISTIRAHAT KERJA", 0, 12, 1, &msgs)
		input.HdRestHours = wpIntField(cellByHeading(row, mCols, "ISTIRAHAT 1/2 HARI"), "ISTIRAHAT 1/2 HARI", 0, 12, 0, &msgs)
		input.SunOvertime = wpBoolField(cellByHeading(row, mCols, "LEMBUR MINGGU"), "LEMBUR MINGGU", false, &msgs)
		input.IsHalfDayAll = wpBoolField(cellByHeading(row, mCols, "SETENGAH HARI SEMUA"), "SETENGAH HARI SEMUA", false, &msgs)
		input.IsActive = wpBoolField(cellByHeading(row, mCols, "STATUS"), "STATUS", true, &msgs)
		if len(msgs) > before {
			blocking += len(msgs) - before
		}

		existingID, exists := int64(0), false
		if code != "" {
			existingID, exists = lookups.PatternIDByCode(code)
		}
		action := "buat"
		if exists {
			action = "perbarui"
		}
		status := "siap"
		if blocking > 0 {
			status = "gagal"
		}
		entry := &wpMasterEntry{
			rowNumber: line.rowNumber, input: input, status: status, action: action,
			existing: existingID, codeKey: normCodeKey(code), messages: msgs,
		}
		idx := len(masters)
		masters = append(masters, entry)
		if code != "" && entry.codeKey != "" {
			if _, seen := masterByKey[entry.codeKey]; !seen {
				masterByKey[entry.codeKey] = idx
			}
		}
	}

	// ── detail ───────────────────────────────────────────────────────
	details := []*wpDetailEntry{}
	dayGroups := map[string][]int{}
	for i := dHeaderIdx + 1; i < len(detailSheet.Rows); i++ {
		row := detailSheet.Rows[i]
		if isBlankRow(row) {
			continue
		}
		msgs := []string{}
		kodePola := cellByHeading(row, dCols, "KODE POLA")
		masterIdx := -1
		if kodePola == "" {
			msgs = append(msgs, "KODE POLA wajib diisi.")
		} else {
			key := normCodeKey(kodePola)
			if idx, ok := masterByKey[key]; ok {
				masterIdx = idx
			} else {
				msgs = append(msgs, fmt.Sprintf("Kode pola %s tidak ada di sheet Pola Kerja.", kodePola))
			}
		}

		namaSiklus := cellByHeading(row, dCols, "NAMA SIKLUS")
		var namePtr *string
		if namaSiklus != "" {
			v := namaSiklus
			namePtr = &v
		}

		hariKe, hariOK := int64(0), false
		if raw := cellByHeading(row, dCols, "HARI KE"); raw == "" {
			msgs = append(msgs, "HARI KE wajib bilangan bulat positif.")
		} else {
			v, ok := parseImportInt(raw)
			if !ok || v == nil || *v <= 0 {
				msgs = append(msgs, "HARI KE wajib bilangan bulat positif.")
			} else {
				hariKe, hariOK = *v, true
			}
		}

		dayType := "work_day"
		if raw := cellByHeading(row, dCols, "TIPE HARI"); raw != "" {
			dt, ok := parseImportDayType(raw)
			if !ok || dt == "" {
				msgs = append(msgs, "TIPE HARI tidak valid.")
			} else {
				dayType = dt
			}
		}

		var shiftID *int64
		kodeShift := cellByHeading(row, dCols, "KODE SHIFT")
		if kodeShift != "" {
			if id, ok := lookups.ShiftIDByCode(kodeShift); ok {
				v := id
				shiftID = &v
			} else {
				msgs = append(msgs, fmt.Sprintf("Kode shift %s tidak ditemukan. Import data shift terlebih dahulu.", kodeShift))
			}
		}
		if kodeShift == "" && (dayType == "work_day" || dayType == "half_day") {
			msgs = append(msgs, "Kode shift wajib diisi untuk tipe hari kerja.")
		}

		namaHari := cellByHeading(row, dCols, "NAMA HARI")
		var datePtr *string
		if namaHari != "" {
			v := namaHari
			datePtr = &v
		}

		status := "siap"
		if len(msgs) > 0 {
			status = "gagal"
		}
		de := &wpDetailEntry{
			rowNumber: i + 1, masterIdx: masterIdx, groupKey: namaSiklus,
			kodePola: kodePola, namaSiklus: namaSiklus, hariKe: hariKe,
			namaHari: namaHari, tipeHari: dayType, kodeShift: kodeShift,
			day: wpDetailInput{
				Name: namePtr, DayNumber: hariKe, DayType: dayType,
				ShiftID: shiftID, DateLabel: datePtr,
			},
			status: status, messages: msgs,
		}
		idx := len(details)
		details = append(details, de)
		if hariOK {
			key := normCodeKey(kodePola) + "\x00" + namaSiklus + "\x00" + strconv.FormatInt(hariKe, 10)
			dayGroups[key] = append(dayGroups[key], idx)
		}
	}
	for _, indices := range dayGroups {
		if len(indices) < 2 {
			continue
		}
		for _, idx := range indices {
			de := details[idx]
			de.messages = append(de.messages, "HARI KE duplikat dalam grup siklus.")
			de.status = "gagal"
		}
	}

	// ── propagasi status induk ↔ detail ──────────────────────────────
	for mIdx, m := range masters {
		attached := []*wpDetailEntry{}
		for _, d := range details {
			if d.masterIdx == mIdx {
				attached = append(attached, d)
			}
		}
		if m.status == "gagal" {
			for _, d := range attached {
				d.messages = append(d.messages, "Pola kerja induk gagal sehingga detail tidak disimpan.")
				d.status = "gagal"
			}
			continue
		}
		failedDetails := 0
		for _, d := range attached {
			if d.status == "gagal" {
				failedDetails++
			}
		}
		if failedDetails > 0 {
			m.status = "gagal"
			m.messages = append(m.messages,
				fmt.Sprintf("%d detail siklus gagal sehingga pola tidak disimpan.", failedDetails))
			for _, d := range attached {
				if d.status != "gagal" {
					d.messages = append(d.messages, "Pola kerja induk gagal sehingga detail tidak disimpan.")
					d.status = "gagal"
				}
			}
		}
	}

	// ── susun output & plan ──────────────────────────────────────────
	for _, m := range masters {
		a.Rows = append(a.Rows, workPatternImportRow{
			Row: m.rowNumber, Kode: m.input.Code, Nama: m.input.Name,
			Tipe: stringOrEmpty(m.input.EmployeeType), WorkDay: m.input.WorkDay,
			SatType: m.input.SatType, CutOffDate: m.input.CutOffDate,
			Status: m.status, Action: m.action, Messages: m.messages,
		})
	}
	for _, d := range details {
		a.DetailRows = append(a.DetailRows, workPatternImportDetailRow{
			Row: d.rowNumber, KodePola: d.kodePola, NamaSiklus: d.namaSiklus,
			HariKe: d.hariKe, NamaHari: d.namaHari, TipeHari: d.tipeHari,
			KodeShift: d.kodeShift, Status: d.status, Messages: d.messages,
		})
	}
	total, siap, gagal, baru, diperbarui := len(masters), 0, 0, 0, 0
	for mIdx, m := range masters {
		if m.status == "siap" {
			siap++
			if m.action == "perbarui" {
				diperbarui++
			} else {
				baru++
			}

			groupOrder := []string{}
			groupRows := map[string][]wpDetailInput{}
			for _, d := range details {
				if d.masterIdx != mIdx || d.status != "siap" {
					continue
				}
				if _, seen := groupRows[d.groupKey]; !seen {
					groupOrder = append(groupOrder, d.groupKey)
				}
				groupRows[d.groupKey] = append(groupRows[d.groupKey], d.day)
			}
			planDetails := []wpDetailInput{}
			for _, gKey := range groupOrder {
				rows := groupRows[gKey]
				sort.SliceStable(rows, func(i, j int) bool {
					return rows[i].DayNumber < rows[j].DayNumber
				})
				cycleDay := int64(len(rows))
				for _, row := range rows {
					row.CycleDay = cycleDay
					planDetails = append(planDetails, row)
				}
			}
			a.Plans = append(a.Plans, wpPatternPlan{
				Input: m.input, ExistingID: m.existing,
				ReplaceDetails: len(planDetails) > 0, Details: planDetails,
			})
		} else {
			gagal++
		}
	}
	detailTotal, detailSiap, detailGagal := len(details), 0, 0
	for _, d := range details {
		if d.status == "siap" {
			detailSiap++
		} else {
			detailGagal++
		}
	}
	a.Summary = httpx.H{
		"total": total, "siap": siap, "gagal": gagal, "baru": baru, "diperbarui": diperbarui,
		"detail_total": detailTotal, "detail_siap": detailSiap, "detail_gagal": detailGagal,
	}
	return a
}

func applyWorkPatternPlans(db *gorm.DB, plans []wpPatternPlan, actorID int64) (int, int, int, error) {
	createdPatterns, updatedPatterns, detailRows := 0, 0, 0
	var actor any
	if actorID > 0 {
		actor = actorID
	}

	for _, plan := range plans {
		in := plan.Input
		var patternID int64
		if plan.ExistingID == 0 {
			uid := uuidV4()
			vals := map[string]any{
				"uuid": uid, "code": in.Code, "name": in.Name, "description": in.Description,
				"employee_type": in.EmployeeType, "cut_off_date": in.CutOffDate,
				"sun_overtime": in.SunOvertime, "work_day": in.WorkDay, "sat_type": in.SatType,
				"is_half_day_all": in.IsHalfDayAll, "work_day_hours": in.WorkDayHours,
				"half_day_hours": in.HalfDayHours, "wd_rest_hours": in.WdRestHours,
				"hd_rest_hours": in.HdRestHours, "is_active": in.IsActive,
				"created_by": actor, "updated_by": actor,
				"created_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()"),
			}
			if err := db.Table("sch_work_patterns").Create(vals).Error; err != nil {
				return createdPatterns, updatedPatterns, detailRows, err
			}
			if err := db.Table("sch_work_patterns").Select("id").
				Where("uuid = ?", uid).Scan(&patternID).Error; err != nil {
				return createdPatterns, updatedPatterns, detailRows, err
			}
			createdPatterns++
		} else {
			vals := map[string]any{
				"name": in.Name, "description": in.Description, "employee_type": in.EmployeeType,
				"cut_off_date": in.CutOffDate, "sun_overtime": in.SunOvertime,
				"work_day": in.WorkDay, "sat_type": in.SatType,
				"is_half_day_all": in.IsHalfDayAll, "work_day_hours": in.WorkDayHours,
				"half_day_hours": in.HalfDayHours, "wd_rest_hours": in.WdRestHours,
				"hd_rest_hours": in.HdRestHours, "is_active": in.IsActive,
				"updated_at": gorm.Expr("NOW()"),
			}
			if actorID > 0 {
				vals["updated_by"] = actorID
			}
			if err := db.Table("sch_work_patterns").
				Where("id = ?", plan.ExistingID).Updates(vals).Error; err != nil {
				return createdPatterns, updatedPatterns, detailRows, err
			}
			patternID = plan.ExistingID
			updatedPatterns++
		}

		if !plan.ReplaceDetails {
			continue
		}
		if err := db.Exec(`DELETE FROM sch_work_pattern_details WHERE work_pattern_id = ?`, patternID).Error; err != nil {
			return createdPatterns, updatedPatterns, detailRows, err
		}
		for _, d := range plan.Details {
			vals := map[string]any{
				"uuid": uuidV4(), "work_pattern_id": patternID, "name": d.Name,
				"cycle_day": d.CycleDay, "day_number": d.DayNumber, "day_type": d.DayType,
				"shift_id": d.ShiftID,
				"is_workday": d.DayType == "work_day", "is_half_day": d.DayType == "half_day",
				"date_label": d.DateLabel,
				"created_at": gorm.Expr("NOW()"), "updated_at": gorm.Expr("NOW()"),
			}
			if err := db.Table("sch_work_pattern_details").Create(vals).Error; err != nil {
				return createdPatterns, updatedPatterns, detailRows, err
			}
			detailRows++
		}
	}
	return createdPatterns, updatedPatterns, detailRows, nil
}

func summaryInt(h httpx.H, key string) int {
	switch v := h[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	}
	return 0
}

func (h *handler) workPatternImportPreview(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	data, filename, errMsg := readUploadedXLSX(r)
	if errMsg != "" {
		httpx.Validation(w, map[string][]string{"file": {errMsg}})
		return
	}
	sheets, err := readXLSXSheets(data)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak.")
		return
	}
	analysis := analyseWorkPatternImport(sheets, newDBWPLookup(h.deps.DB))
	if analysis.HeaderError != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}
	token, _, err := savePreviewFile(user.ID, "wp", filename, data)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}
	httpx.Data(w, httpx.H{
		"token": token,
		"file":  httpx.H{"name": filename, "size": len(data)},
		"summary": analysis.Summary,
		"rows":    analysis.Rows,
		"detail_rows": analysis.DetailRows,
	})
}

func (h *handler) workPatternImportStore(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	m, err := readJSON(r)
	if err != nil {
		httpx.Validation(w, map[string][]string{"token": {"The token field is required."}})
		return
	}
	token, _ := asString(m["token"])
	token = strings.TrimSpace(token)
	if token == "" {
		httpx.Validation(w, map[string][]string{"token": {"The token field is required."}})
		return
	}
	rec, ok := loadPreviewRecord(token, user.ID)
	if !ok {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	data, ok := readPreviewFile(rec)
	if !ok {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	sheets, err := readXLSXSheets(data)
	if err != nil {
		dropPreviewRecord(token)
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak.")
		return
	}
	analysis := analyseWorkPatternImport(sheets, newDBWPLookup(h.deps.DB))
	if analysis.HeaderError != "" {
		dropPreviewRecord(token)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	var createdPatterns, updatedPatterns, updatedDetails int
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		var txErr error
		createdPatterns, updatedPatterns, updatedDetails, txErr =
			applyWorkPatternPlans(tx, analysis.Plans, user.ID)
		return txErr
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan import pola kerja.")
		return
	}
	dropPreviewRecord(token)

	failed := []httpx.H{}
	for _, row := range analysis.Rows {
		if row.Status == "gagal" {
			failed = append(failed, httpx.H{"row": row.Row, "kode": row.Kode, "errors": row.Messages})
		}
	}
	saved := summaryInt(analysis.Summary, "siap")
	message := fmt.Sprintf("%d pola diimpor.", saved)
	if createdPatterns > 0 {
		message += fmt.Sprintf(" %d pola baru dibuat.", createdPatterns)
	}
	if updatedPatterns > 0 {
		message += fmt.Sprintf(" %d pola diperbarui.", updatedPatterns)
	}
	if updatedDetails > 0 {
		message += fmt.Sprintf(" %d detail siklus ditulis.", updatedDetails)
	}
	if len(failed) > 0 {
		message += fmt.Sprintf(" %d baris gagal.", len(failed))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data": httpx.H{
			"saved": saved, "created_patterns": createdPatterns,
			"updated_patterns": updatedPatterns, "updated_details": updatedDetails,
			"failed": failed,
		},
	})
}
