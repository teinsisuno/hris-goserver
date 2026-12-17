package schedule

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type shiftInput struct {
	Code                   string
	Name                   string
	Color                  string
	PatternID              *int64
	ExternalCode           *string
	WorkHourStart          *string
	WorkHourEnd            *string
	ShiftCheckinOptions    *string
	CheckInStart           *string
	CheckInEnd             *string
	CheckOutStart          *string
	CheckOutEnd            *string
	IsOvernight            bool
	CheckOutOvernightStart *string
	CheckOutOvernightEnd   *string
	ToleranceMinutes       int64
	MinWorkHours           *int64
	HasOvertime            bool
	HasModifier            bool
	IsWeekend              bool
	IsDayoff               bool
	IsActive               bool
	Metadata               *string
}

type shiftPlan struct {
	Input      shiftInput
	ExistingID int64
}

type shiftImportRow struct {
	Row          int      `json:"row"`
	Kode         string   `json:"kode"`
	Nama         string   `json:"nama"`
	KodePola     string   `json:"kode_pola"`
	ExternalCode string   `json:"external_code"`
	JamMulai     string   `json:"jam_mulai"`
	JamSelesai   string   `json:"jam_selesai"`
	Status       string   `json:"status"`
	Action       string   `json:"action"`
	Messages     []string `json:"messages"`
}

type shiftLookup interface {
	ShiftByCode(code string) (id int64, metadata map[string]any, ok bool)
	PatternIDByCode(code string) (int64, bool)
}

type shiftLookupHit struct {
	id       int64
	metadata map[string]any
	ok       bool
}

type dbShiftLookup struct {
	db           *gorm.DB
	shiftCache   map[string]shiftLookupHit
	patternCache map[string]wpIDHit
}

func newDBShiftLookup(db *gorm.DB) *dbShiftLookup {
	return &dbShiftLookup{
		db:           db,
		shiftCache:   map[string]shiftLookupHit{},
		patternCache: map[string]wpIDHit{},
	}
}

func decodeMetadataObject(raw sql.NullString) map[string]any {
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw.String), &m); err != nil {
		return nil
	}
	return m
}

func (l *dbShiftLookup) ShiftByCode(code string) (int64, map[string]any, bool) {
	key := strings.TrimSpace(code)
	if key == "" {
		return 0, nil, false
	}
	if hit, ok := l.shiftCache[key]; ok {
		return hit.id, hit.metadata, hit.ok
	}
	var rows []struct {
		ID       int64          `gorm:"column:id"`
		Metadata sql.NullString `gorm:"column:metadata"`
	}
	l.db.Raw(`SELECT id, metadata FROM sch_shifts
		WHERE code = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, key).Scan(&rows)
	hit := shiftLookupHit{}
	if len(rows) > 0 {
		hit = shiftLookupHit{
			id: rows[0].ID, metadata: decodeMetadataObject(rows[0].Metadata), ok: true,
		}
	}
	l.shiftCache[key] = hit
	return hit.id, hit.metadata, hit.ok
}

func (l *dbShiftLookup) PatternIDByCode(code string) (int64, bool) {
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

var shiftManagedMetadataKeys = map[string]bool{
	"color": true, "work_hour_start": true, "work_hour_end": true,
	"is_special": true, "special_hour_start": true, "special_hour_end": true,
}

func buildShiftMetadata(existing map[string]any, in shiftInput, isSpecial bool, specialStart, specialEnd string) *string {
	out := map[string]any{}
	for k, v := range existing {
		if shiftManagedMetadataKeys[k] {
			continue
		}
		out[k] = v
	}
	if in.Color != "" {
		out["color"] = in.Color
	}
	if in.HasModifier {
		workStart, workEnd := "", ""
		if in.WorkHourStart != nil {
			workStart = *in.WorkHourStart
		}
		if in.WorkHourEnd != nil {
			workEnd = *in.WorkHourEnd
		}
		out["work_hour_start"] = workStart
		out["work_hour_end"] = workEnd
		out["is_special"] = isSpecial
		out["special_hour_start"] = specialStart
		out["special_hour_end"] = specialEnd
	} else if isSpecial || specialStart != "" || specialEnd != "" {
		out["is_special"] = isSpecial
		out["special_hour_start"] = specialStart
		out["special_hour_end"] = specialEnd
	}
	if len(out) == 0 {
		return nil
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	s := string(raw)
	return &s
}

type shiftImportAnalysis struct {
	HeaderError string
	Rows        []shiftImportRow
	Plans       []shiftPlan
	Summary     httpx.H
}

func analyseShiftImport(sheets []ioSheet, lookups shiftLookup) *shiftImportAnalysis {
	a := &shiftImportAnalysis{Rows: []shiftImportRow{}, Plans: []shiftPlan{}}
	emptySummary := func() httpx.H {
		return httpx.H{"total": 0, "siap": 0, "gagal": 0, "baru": 0, "diperbarui": 0}
	}
	sheet := findSheet(sheets, "Shift")
	if sheet == nil {
		a.HeaderError = "Sheet Shift tidak ditemukan."
		a.Summary = emptySummary()
		return a
	}
	headerIdx, cols, missing := findHeaderRow(sheet.Rows, shiftHeaders)
	if headerIdx < 0 {
		a.HeaderError = wpHeaderError("Shift", shiftHeaders, missing)
		a.Summary = emptySummary()
		return a
	}

	type rawLine struct {
		rowNumber int
		row       []string
	}
	lines := []rawLine{}
	codeCounts := map[string]int{}
	for i := headerIdx + 1; i < len(sheet.Rows); i++ {
		row := sheet.Rows[i]
		if isBlankRow(row) {
			continue
		}
		lines = append(lines, rawLine{rowNumber: i + 1, row: row})
		if code := cellByHeading(row, cols, "KODE SHIFT"); code != "" {
			codeCounts[normCodeKey(code)]++
		}
	}

	siap, gagal, baru, diperbarui := 0, 0, 0, 0
	for _, line := range lines {
		row := line.row
		msgs := []string{}
		addErr := func(msg string) { msgs = append(msgs, msg) }

		code := cellByHeading(row, cols, "KODE SHIFT")
		name := cellByHeading(row, cols, "NAMA SHIFT")
		if code == "" {
			addErr("KODE SHIFT wajib diisi.")
		} else if codeCounts[normCodeKey(code)] > 1 {
			addErr(fmt.Sprintf("KODE SHIFT %s duplikat di dalam berkas.", code))
		}
		if name == "" {
			addErr("NAMA SHIFT wajib diisi.")
		}
		kodePola := cellByHeading(row, cols, "KODE POLA")
		var patternID *int64
		if kodePola != "" {
			if id, ok := lookups.PatternIDByCode(kodePola); ok {
				v := id
				patternID = &v
			} else {
				addErr(fmt.Sprintf("Kode pola %s tidak ditemukan. Import pola kerja terlebih dahulu.", kodePola))
			}
		}
		optStr := func(heading string) *string {
			raw := cellByHeading(row, cols, heading)
			if raw == "" {
				return nil
			}
			v := raw
			return &v
		}
		parseTimeCell := func(heading, label string) *string {
			raw := cellByHeading(row, cols, heading)
			if raw == "" {
				return nil
			}
			v, ok := parseImportTime(raw)
			if !ok || v == nil {
				addErr("Format " + label + " tidak valid.")
				return nil
			}
			return v
		}
		boolField := func(heading, label string, def bool) bool {
			v, ok := parseImportBool(cellByHeading(row, cols, heading), def)
			if !ok {
				addErr(label + " harus Ya atau Tidak.")
				return def
			}
			return v
		}

		externalCode := optStr("KODE EKSTERNAL")
		workStart := parseTimeCell("JAM MULAI", "JAM MULAI")
		workEnd := parseTimeCell("JAM SELESAI", "JAM SELESAI")
		checkinOptions := optStr("OPSI CHECK-IN")
		checkInStart := parseTimeCell("CHECK-IN MULAI", "CHECK-IN MULAI")
		checkInEnd := parseTimeCell("CHECK-IN SELESAI", "CHECK-IN SELESAI")
		checkOutStart := parseTimeCell("CHECK-OUT MULAI", "CHECK-OUT MULAI")
		checkOutEnd := parseTimeCell("CHECK-OUT SELESAI", "CHECK-OUT SELESAI")
		overnightStart := parseTimeCell("CHECK-OUT OVERNIGHT MULAI", "CHECK-OUT OVERNIGHT MULAI")
		overnightEnd := parseTimeCell("CHECK-OUT OVERNIGHT SELESAI", "CHECK-OUT OVERNIGHT SELESAI")
		specialStartPtr := parseTimeCell("JAM SPESIAL MULAI", "JAM SPESIAL MULAI")
		specialEndPtr := parseTimeCell("JAM SPESIAL SELESAI", "JAM SPESIAL SELESAI")

		tolerance := int64(0)
		if raw := cellByHeading(row, cols, "TOLERANSI (MENIT)"); raw != "" {
			v, ok := parseImportInt(raw)
			if !ok || v == nil || *v < 0 {
				addErr("TOLERANSI (MENIT) harus bilangan bulat ≥ 0.")
			} else {
				tolerance = *v
			}
		}
		var minWork *int64
		if raw := cellByHeading(row, cols, "MIN JAM KERJA"); raw != "" {
			v, ok := parseImportInt(raw)
			if !ok || v == nil || *v < 0 {
				addErr("MIN JAM KERJA harus bilangan bulat ≥ 0.")
			} else {
				minWork = v
			}
		}

		isOvernight := boolField("LEWAT TENGAH MALAM", "LEWAT TENGAH MALAM", false)
		hasOvertime := boolField("BISA LEMBUR", "BISA LEMBUR", false)
		hasModifier := boolField("PUNYA MODIFIER", "PUNYA MODIFIER", false)
		isWeekend := boolField("SHIFT SABTU", "SHIFT SABTU", false)
		isDayoff := boolField("SHIFT LIBUR", "SHIFT LIBUR", false)
		isActive := boolField("STATUS", "STATUS", true)
		slotSpesial := boolField("SLOT SPESIAL", "SLOT SPESIAL", false)
		color := cellByHeading(row, cols, "WARNA")

		existingID, oldMetadata, exists := int64(0), map[string]any(nil), false
		if code != "" {
			existingID, oldMetadata, exists = lookups.ShiftByCode(code)
		}
		action := "buat"
		if exists {
			action = "perbarui"
		}

		in := shiftInput{
			Code: code, Name: name, Color: color, PatternID: patternID,
			ExternalCode: externalCode, WorkHourStart: workStart, WorkHourEnd: workEnd,
			ShiftCheckinOptions: checkinOptions,
			CheckInStart: checkInStart, CheckInEnd: checkInEnd,
			CheckOutStart: checkOutStart, CheckOutEnd: checkOutEnd,
			IsOvernight: isOvernight,
			CheckOutOvernightStart: overnightStart, CheckOutOvernightEnd: overnightEnd,
			ToleranceMinutes: tolerance, MinWorkHours: minWork,
			HasOvertime: hasOvertime, HasModifier: hasModifier,
			IsWeekend: isWeekend, IsDayoff: isDayoff, IsActive: isActive,
		}
		status := "siap"
		if len(msgs) > 0 {
			status = "gagal"
			gagal++
		} else {
			existingMeta := map[string]any(nil)
			if exists {
				existingMeta = oldMetadata
			}
			specialStart, specialEnd := "", ""
			if specialStartPtr != nil {
				specialStart = *specialStartPtr
			}
			if specialEndPtr != nil {
				specialEnd = *specialEndPtr
			}
			in.Metadata = buildShiftMetadata(existingMeta, in, slotSpesial, specialStart, specialEnd)
			siap++
			if exists {
				diperbarui++
			} else {
				baru++
			}
			a.Plans = append(a.Plans, shiftPlan{Input: in, ExistingID: existingID})
		}

		jamMulai, jamSelesai, external := "", "", ""
		if workStart != nil {
			jamMulai = *workStart
		}
		if workEnd != nil {
			jamSelesai = *workEnd
		}
		if externalCode != nil {
			external = *externalCode
		}
		a.Rows = append(a.Rows, shiftImportRow{
			Row: line.rowNumber, Kode: code, Nama: name, KodePola: kodePola,
			ExternalCode: external, JamMulai: jamMulai, JamSelesai: jamSelesai,
			Status: status, Action: action, Messages: msgs,
		})
	}

	a.Summary = httpx.H{
		"total": len(lines), "siap": siap, "gagal": gagal,
		"baru": baru, "diperbarui": diperbarui,
	}
	return a
}

func strVal(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func i64Val(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func shiftFieldVals(in shiftInput) map[string]any {
	return map[string]any{
		"work_pattern_id":           i64Val(in.PatternID),
		"name":                      in.Name,
		"external_code":             strVal(in.ExternalCode),
		"work_hour_start":           strVal(in.WorkHourStart),
		"work_hour_end":             strVal(in.WorkHourEnd),
		"shift_checkin_options":     strVal(in.ShiftCheckinOptions),
		"check_in_start":            strVal(in.CheckInStart),
		"check_in_end":              strVal(in.CheckInEnd),
		"check_out_start":           strVal(in.CheckOutStart),
		"check_out_end":             strVal(in.CheckOutEnd),
		"is_overnight":              in.IsOvernight,
		"check_out_overnight_start": strVal(in.CheckOutOvernightStart),
		"check_out_overnight_end":   strVal(in.CheckOutOvernightEnd),
		"tolerance_minutes":         in.ToleranceMinutes,
		"min_work_hours":            i64Val(in.MinWorkHours),
		"has_overtime":              in.HasOvertime,
		"has_modifier":              in.HasModifier,
		"is_weekend":                in.IsWeekend,
		"is_dayoff":                 in.IsDayoff,
		"is_active":                 in.IsActive,
		"metadata":                  strVal(in.Metadata),
	}
}

func applyShiftPlans(db *gorm.DB, plans []shiftPlan, actorID int64) (int, int, error) {
	created, updated := 0, 0
	var actor any
	if actorID > 0 {
		actor = actorID
	}
	for _, plan := range plans {
		vals := shiftFieldVals(plan.Input)
		if plan.ExistingID == 0 {
			vals["uuid"] = uuidV4()
			vals["code"] = plan.Input.Code
			vals["created_by"] = actor
			vals["updated_by"] = actor
			vals["created_at"] = gorm.Expr("NOW()")
			vals["updated_at"] = gorm.Expr("NOW()")
			if err := db.Table("sch_shifts").Create(vals).Error; err != nil {
				return created, updated, err
			}
			created++
		} else {
			if actorID > 0 {
				vals["updated_by"] = actorID
			}
			vals["updated_at"] = gorm.Expr("NOW()")
			if err := db.Table("sch_shifts").Where("id = ?", plan.ExistingID).Updates(vals).Error; err != nil {
				return created, updated, err
			}
			updated++
		}
	}
	return created, updated, nil
}

func (h *handler) shiftImportPreview(w http.ResponseWriter, r *http.Request) {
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
	analysis := analyseShiftImport(sheets, newDBShiftLookup(h.deps.DB))
	if analysis.HeaderError != "" {
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}
	token, _, err := savePreviewFile(user.ID, "sh", filename, data)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}
	httpx.Data(w, httpx.H{
		"token":   token,
		"file":    httpx.H{"name": filename, "size": len(data)},
		"summary": analysis.Summary,
		"rows":    analysis.Rows,
	})
}

func (h *handler) shiftImportStore(w http.ResponseWriter, r *http.Request) {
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
	analysis := analyseShiftImport(sheets, newDBShiftLookup(h.deps.DB))
	if analysis.HeaderError != "" {
		dropPreviewRecord(token)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	var created, updated int
	err = h.deps.DB.Transaction(func(tx *gorm.DB) error {
		var txErr error
		created, updated, txErr = applyShiftPlans(tx, analysis.Plans, user.ID)
		return txErr
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan import shift.")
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
	message := fmt.Sprintf("%d shift diimpor.", saved)
	if created > 0 {
		message += fmt.Sprintf(" %d shift baru dibuat.", created)
	}
	if updated > 0 {
		message += fmt.Sprintf(" %d shift diperbarui.", updated)
	}
	if len(failed) > 0 {
		message += fmt.Sprintf(" %d baris gagal.", len(failed))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data": httpx.H{
			"saved": saved, "created": created, "updated": updated, "failed": failed,
		},
	})
}
