package attendance

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

// Consecutive day import accepts the same layout the export produces:
//
//	No | NIP | Nama Karyawan | Tipe | Dari | Sampai | Hari | Catatan
//
// The header row is detected (the template puts it on row 4, below the title
// and period lines), so plain sheets without a title block work as well.
// Column names are matched instead of fixed letters, but the template order is
// used as fallback when a header is missing.

type consecutiveImportRow struct {
	Row   int
	NIP   string
	Name  string
	Type  string // worked | absent
	Start string
	End   string
	Days  int
	Notes string
}

type consecutiveImportColumns struct {
	No, NIP, Name, Type, Start, End, Days, Notes int
}

func defaultConsecutiveImportColumns() consecutiveImportColumns {
	return consecutiveImportColumns{No: 0, NIP: 1, Name: 2, Type: 3, Start: 4, End: 5, Days: 6, Notes: 7}
}

func normalizeHeaderCell(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.ReplaceAll(v, "\u00a0", " ")
	return strings.Join(strings.Fields(v), " ")
}

// ─── Header matching ─────────────────────────────────────────────────

// isNIPHeader matches the NIP / PIN header. NIK is deliberately not accepted:
// the import only matches employees by their NIP.
func isNIPHeader(h string) bool { return h == "nip" || h == "pin" }

func isNameHeader(h string) bool {
	return strings.Contains(h, "nama") || h == "name" || h == "karyawan"
}

func isTypeHeader(h string) bool {
	return strings.Contains(h, "tipe") || strings.Contains(h, "type")
}

func isStartHeader(h string) bool {
	return h == "dari" || strings.Contains(h, "dari") || strings.Contains(h, "mulai") ||
		strings.Contains(h, "start") || strings.Contains(h, "awal")
}

func isEndHeader(h string) bool {
	return h == "sampai" || strings.Contains(h, "sampai") || strings.Contains(h, "selesai") ||
		strings.Contains(h, "end") || strings.Contains(h, "akhir")
}

func isDaysHeader(h string) bool {
	return h == "hari" || h == "days" || strings.Contains(h, "total hari") || strings.Contains(h, "jumlah hari")
}

func isNotesHeader(h string) bool {
	return strings.Contains(h, "catatan") || strings.Contains(h, "keterangan") || strings.Contains(h, "note")
}

func isNoHeader(h string) bool { return h == "no" || h == "no." || h == "nomor" }

// isConsecutiveHeaderRow reports whether the row looks like the template
// header (NIP + Dari + Sampai, or NIP + Tipe).
func isConsecutiveHeaderRow(row []string) bool {
	hasNIP, hasStart, hasEnd, hasType := false, false, false, false
	for _, raw := range row {
		h := normalizeHeaderCell(raw)
		switch {
		case isNIPHeader(h):
			hasNIP = true
		case isStartHeader(h):
			hasStart = true
		case isEndHeader(h):
			hasEnd = true
		case isTypeHeader(h):
			hasType = true
		}
	}
	return hasNIP && ((hasStart && hasEnd) || hasType)
}

func detectConsecutiveHeader(rows [][]string) (int, consecutiveImportColumns) {
	cols := defaultConsecutiveImportColumns()
	limit := len(rows)
	if limit > 20 {
		limit = 20
	}
	for i := 0; i < limit; i++ {
		if isConsecutiveHeaderRow(rows[i]) {
			cols = consecutiveColumnsFromHeader(rows[i], cols)
			return i, cols
		}
	}
	return -1, cols
}

func consecutiveColumnsFromHeader(header []string, defaults consecutiveImportColumns) consecutiveImportColumns {
	cols := defaults
	found := map[string]bool{}
	for idx, raw := range header {
		h := normalizeHeaderCell(raw)
		if h == "" {
			continue
		}
		switch {
		case !found["nip"] && isNIPHeader(h):
			cols.NIP, found["nip"] = idx, true
		case !found["name"] && isNameHeader(h):
			cols.Name, found["name"] = idx, true
		case !found["type"] && isTypeHeader(h):
			cols.Type, found["type"] = idx, true
		case !found["start"] && isStartHeader(h):
			cols.Start, found["start"] = idx, true
		case !found["end"] && isEndHeader(h):
			cols.End, found["end"] = idx, true
		case !found["days"] && isDaysHeader(h):
			cols.Days, found["days"] = idx, true
		case !found["notes"] && isNotesHeader(h):
			cols.Notes, found["notes"] = idx, true
		case !found["no"] && isNoHeader(h):
			cols.No, found["no"] = idx, true
		}
	}
	return cols
}

// normalizeConsecutiveType maps the Indonesian labels used by the template to
// the stored type values.
func normalizeConsecutiveType(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "hadir", "h", "masuk", "worked", "work", "wfo", "kerja":
		return "worked", true
	case "absen", "a", "absent", "tidak hadir", "alpa", "alpha":
		return "absent", true
	}
	return "", false
}

func cleanConsecutiveNotes(v string) string {
	v = strings.TrimSpace(v)
	switch v {
	case "", "-", "—", "--":
		return ""
	}
	return v
}

// looksLikeHeaderRow is used when no proper header was found: a first row that
// carries column titles (e.g. NIK/Nama/Tipe) must be skipped and reported, never
// parsed as data.
func looksLikeHeaderRow(row []string) bool {
	matches := 0
	for _, raw := range row {
		h := normalizeHeaderCell(raw)
		if h == "" {
			continue
		}
		if isNIPHeader(h) || isNameHeader(h) || isTypeHeader(h) || isStartHeader(h) ||
			isEndHeader(h) || isDaysHeader(h) || isNotesHeader(h) || isNoHeader(h) || h == "nik" {
			matches++
		}
	}
	return matches >= 2
}

// parseConsecutiveImportRows validates every data row. It is pure (no DB) so it
// can be unit tested.
func parseConsecutiveImportRows(rows [][]string) (records []consecutiveImportRow, errs []string, warnings []string) {
	if len(rows) == 0 {
		return nil, []string{"File tidak memiliki data"}, nil
	}
	headerIdx, cols := detectConsecutiveHeader(rows)
	start := 0
	if headerIdx >= 0 {
		start = headerIdx + 1
	} else {
		limit := len(rows)
		if limit > 5 {
			limit = 5
		}
		for i := 0; i < limit; i++ {
			if looksLikeHeaderRow(rows[i]) {
				return nil, []string{fmt.Sprintf(
					"Baris %d: header berkas tidak dikenali. Kolom identitas harus berjudul \"NIP\" (bukan NIK/kode karyawan) dan kolom tanggal \"Dari\"/\"Sampai\"",
					i+1)}, nil
			}
		}
	}

	seen := map[string]int{}
	for i := start; i < len(rows); i++ {
		row := rows[i]
		nip := cell(row, cols.NIP)
		name := cell(row, cols.Name)
		startRaw := cell(row, cols.Start)
		endRaw := cell(row, cols.End)
		typeRaw := cell(row, cols.Type)
		if nip == "" && name == "" && startRaw == "" && endRaw == "" {
			continue
		}
		line := i + 1
		if nip == "" {
			errs = append(errs, fmt.Sprintf("Baris %d: NIP kosong", line))
			continue
		}
		typ, ok := normalizeConsecutiveType(typeRaw)
		if !ok {
			if typeRaw == "" {
				errs = append(errs, fmt.Sprintf("Baris %d: Tipe kosong", line))
			} else {
				errs = append(errs, fmt.Sprintf("Baris %d: Tipe '%s' tidak dikenal (pakai Hadir/Absen)", line, typeRaw))
			}
			continue
		}
		if startRaw == "" {
			errs = append(errs, fmt.Sprintf("Baris %d: Tanggal 'Dari' kosong", line))
			continue
		}
		startDate, ok := parseFlexibleDate(startRaw)
		if !ok {
			errs = append(errs, fmt.Sprintf("Baris %d: Tanggal 'Dari' tidak valid '%s'", line, startRaw))
			continue
		}
		endDate := startDate
		if endRaw != "" {
			parsed, ok := parseFlexibleDate(endRaw)
			if !ok {
				errs = append(errs, fmt.Sprintf("Baris %d: Tanggal 'Sampai' tidak valid '%s'", line, endRaw))
				continue
			}
			endDate = parsed
		}
		if endDate.Before(startDate) {
			errs = append(errs, fmt.Sprintf("Baris %d: 'Sampai' lebih awal dari 'Dari'", line))
			continue
		}
		rec := consecutiveImportRow{
			Row: line, NIP: nip, Name: name, Type: typ,
			Start: startDate.Format(dateLayout), End: endDate.Format(dateLayout),
			Notes: cleanConsecutiveNotes(cell(row, cols.Notes)),
		}
		rec.Days = daysInclusive(rec.Start, rec.End)
		if declared := toInt(cell(row, cols.Days)); declared > 0 && declared != rec.Days {
			warnings = append(warnings, fmt.Sprintf("Baris %d: Kolom Hari (%d) beda dengan hitungan tanggal (%d), dipakai %d",
				line, declared, rec.Days, rec.Days))
		}
		key := fmt.Sprintf("%s|%s|%s|%s", nip, rec.Start, rec.End, rec.Type)
		if prev, dup := seen[key]; dup {
			warnings = append(warnings, fmt.Sprintf("Baris %d: Duplikat dengan baris %d, dilewati", line, prev))
			continue
		}
		seen[key] = line
		records = append(records, rec)
	}
	return records, errs, warnings
}

// ─── Employee resolution ─────────────────────────────────────────────

// consecutiveEmployeeIndex maps employee NIP to employee. Only the NIP column
// is used for matching: employee_code and name are NOT accepted, because the
// template's NIP column must carry the real NIP.
type consecutiveEmployeeIndex struct {
	byID  map[int64]employeeRow
	byNIP map[string]int64
}

func (h *handler) consecutiveEmployeeIndex() consecutiveEmployeeIndex {
	idx := consecutiveEmployeeIndex{
		byID:  map[int64]employeeRow{},
		byNIP: map[string]int64{},
	}
	var rows []employeeRow
	h.deps.DB.Raw(`SELECT id, name, nip, employee_code, no_urut FROM employees WHERE deleted_at IS NULL`).Scan(&rows)
	for _, r := range rows {
		idx.byID[r.ID] = r
		if !r.NIP.Valid {
			continue
		}
		if v := strings.TrimSpace(r.NIP.String); v != "" {
			idx.byNIP[v] = r.ID
		}
	}
	return idx
}

// lookup resolves an employee by NIP only. When the NIP is unknown the row is
// reported as an error so the file can be corrected instead of guessing.
func (idx consecutiveEmployeeIndex) lookup(nip string) int64 {
	return idx.byNIP[strings.TrimSpace(nip)]
}

// ─── Handlers ────────────────────────────────────────────────────────

func (h *handler) consecutiveImportStore(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(25 << 20); err != nil {
		httpx.Validation(w, map[string][]string{"file": {"The file field is required."}})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.Validation(w, map[string][]string{"file": {"The file field is required."}})
		return
	}
	defer file.Close()
	if header.Size > 20*1024*1024 {
		httpx.Validation(w, map[string][]string{"file": {"The file may not be greater than 20480 kilobytes."}})
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".xlsx" && ext != ".xls" && ext != ".csv" {
		httpx.Validation(w, map[string][]string{"file": {"The file must be a file of type: xlsx, xls, csv."}})
		return
	}
	mode := strings.ToLower(strings.TrimSpace(r.FormValue("mode")))
	if mode != "replace" {
		mode = "create"
	}

	path, err := saveUpload(file, "consecutive_", header.Filename)
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{"success": false, "message": "Gagal memulai import: " + err.Error()})
		return
	}
	batch := "consec_" + randomHex(8)
	setImportResult(batch, map[string]any{
		"status": "processing", "message": "Import sedang diproses...", "batch": batch,
	})
	go h.processConsecutiveImport(path, header.Filename, batch, mode, currentUserID(r))

	modeText := "Create (tambah baru, data kembar dilewati)"
	if mode == "replace" {
		modeText = "Replace (perbarui data kembar)"
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"success": true,
		"message": "Import mode " + modeText + " sedang diproses di background.",
		"batch":   batch,
		"mode":    mode,
	})
}

func (h *handler) consecutiveImportStatus(w http.ResponseWriter, r *http.Request) {
	batch := chiParam(r, "batch")
	result := getImportResult(batch)
	if result == nil {
		httpx.JSON(w, http.StatusOK, httpx.H{
			"status": "processing", "message": "Import sedang diproses...", "batch": batch,
		})
		return
	}
	httpx.JSON(w, http.StatusOK, result)
}

func (h *handler) readSpreadsheetRows(path string) ([][]string, error) {
	if strings.EqualFold(filepath.Ext(path), ".csv") {
		cf, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer cf.Close()
		reader := csv.NewReader(cf)
		reader.FieldsPerRecord = -1
		return reader.ReadAll()
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("file Excel tidak memiliki sheet")
	}
	return f.GetRows(sheets[0])
}

const consecutiveImportMaxListed = 200

func (h *handler) processConsecutiveImport(path, fileName, batch, mode string, uid int64) {
	defer os.Remove(path)
	fail := func(message string) {
		setImportResult(batch, map[string]any{
			"status": "failed", "success": false, "message": message,
			"batch": batch, "mode": mode, "file": fileName,
		})
	}
	defer func() {
		if rec := recover(); rec != nil {
			fail(fmt.Sprintf("Import gagal: %v", rec))
		}
	}()

	rows, err := h.readSpreadsheetRows(path)
	if err != nil {
		fail("Gagal membaca berkas: " + err.Error())
		return
	}
	records, errors, warnings := parseConsecutiveImportRows(rows)
	if len(records) == 0 && len(errors) == 0 {
		fail("Tidak ada baris data yang bisa diimport")
		return
	}

	idx := h.consecutiveEmployeeIndex()

	// Duplicates are keyed on the resolved employee (not on the raw NIP text), so
	// two rows for the same person are caught even when one writes the NIP and the
	// other writes the employee code. Tipe is not part of the key: the same person
	// and date range can only hold one consecutive record.
	seen := map[string]int{}

	inserted, replaced, skipped := 0, 0, 0
	for _, rec := range records {
		empID := idx.lookup(rec.NIP)
		if empID == 0 {
			errors = append(errors, fmt.Sprintf("Baris %d: NIP %s (%s) tidak ditemukan", rec.Row, rec.NIP, rec.Name))
			continue
		}
		if emp, ok := idx.byID[empID]; ok && rec.Name != "" && !sameEmployeeName(emp.Name, rec.Name) {
			warnings = append(warnings, fmt.Sprintf("Baris %d: Nama di berkas '%s' beda dengan data karyawan '%s' (NIP %s)",
				rec.Row, rec.Name, emp.Name, rec.NIP))
		}

		rowKey := fmt.Sprintf("%d|%s|%s", empID, rec.Start, rec.End)
		if prev, dup := seen[rowKey]; dup {
			skipped++
			warnings = append(warnings, fmt.Sprintf("Baris %d: Duplikat karyawan+tanggal dengan baris %d, dilewati", rec.Row, prev))
			continue
		}
		seen[rowKey] = rec.Row

		var existing []consecutiveRow
		h.deps.DB.Raw(`SELECT id, employee_id, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
			DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, total_days, type, status, notes
			FROM att_consecutive_days
			WHERE employee_id = ? AND start_date = ? AND end_date = ? AND deleted_at IS NULL
			LIMIT 1`, empID, rec.Start, rec.End).Scan(&existing)

		if len(existing) > 0 {
			if mode != "replace" {
				skipped++
				warnings = append(warnings, fmt.Sprintf("Baris %d: Sudah ada (karyawan %d, %s s/d %s), dilewati",
					rec.Row, empID, rec.Start, rec.End))
				continue
			}
			notes := nullableText(rec.Notes)
			res := h.deps.DB.Exec(`UPDATE att_consecutive_days SET total_days = ?, notes = ?, type = ?,
				status = 'calculated', updated_by = ?, updated_at = NOW() WHERE id = ?`,
				rec.Days, notes, rec.Type, nullableID(uid), existing[0].ID)
			if res.Error != nil {
				errors = append(errors, fmt.Sprintf("Baris %d: Gagal memperbarui data: %v", rec.Row, res.Error))
				continue
			}
			h.revertConsecutivePrepares(empID, rec.Start, rec.End)
			h.syncConsecutivePrepares(empID, rec.Start, rec.End, rec.Type, true)
			replaced++
			continue
		}

		res := h.deps.DB.Exec(`INSERT INTO att_consecutive_days
			(uuid, employee_id, start_date, end_date, total_days, type, status, notes, created_by, updated_by, created_at, updated_at)
			VALUES (?,?,?,?,?,?, 'calculated', ?,?,?,NOW(),NOW())`,
			randomUUID(), empID, rec.Start, rec.End, rec.Days, rec.Type, nullableText(rec.Notes), nullableID(uid), nullableID(uid))
		if res.Error != nil {
			errors = append(errors, fmt.Sprintf("Baris %d: Gagal menyimpan: %v", rec.Row, res.Error))
			continue
		}
		h.syncConsecutivePrepares(empID, rec.Start, rec.End, rec.Type, true)
		inserted++
	}

	result := map[string]any{
		"status": "completed", "success": true, "batch": batch, "mode": mode, "file": fileName,
		"inserted": inserted, "replaced": replaced, "skipped": skipped,
		"total_rows": len(rows), "total_records": len(records),
		"total_errors": len(errors), "total_warnings": len(warnings),
		"errors":   truncateList(errors, consecutiveImportMaxListed),
		"warnings": truncateList(warnings, consecutiveImportMaxListed),
		"message":  fmt.Sprintf("Import selesai: %d ditambahkan, %d diperbarui, %d dilewati.", inserted, replaced, skipped),
	}
	if len(errors) > consecutiveImportMaxListed || len(warnings) > consecutiveImportMaxListed {
		result["message"] = result["message"].(string) + fmt.Sprintf(" Daftar pesan dipotong pada %d baris.", consecutiveImportMaxListed)
	}
	setImportResult(batch, result)
}

// sameEmployeeName compares names ignoring case and repeated spaces, so the
// template's "NOR INAYAH" still matches "Nor  Inayah".
func sameEmployeeName(a, b string) bool {
	norm := func(v string) string {
		return strings.Join(strings.Fields(strings.ToUpper(strings.TrimSpace(v))), " ")
	}
	return norm(a) == norm(b)
}

func truncateList(in []string, max int) []string {
	if in == nil {
		return []string{}
	}
	if len(in) > max {
		return in[:max]
	}
	return in
}
