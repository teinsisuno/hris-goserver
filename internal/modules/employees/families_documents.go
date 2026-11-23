package employees

import (
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

var familyRelations = []string{"spouse", "child", "parent", "sibling", "other"}

type familyRow struct {
	ID                 int64          `gorm:"column:id"`
	Name               string         `gorm:"column:name"`
	Relation           string         `gorm:"column:relation"`
	Gender             string         `gorm:"column:gender"`
	Nik                sql.NullString `gorm:"column:nik"`
	DateOfBirth        sql.NullString `gorm:"column:date_of_birth"`
	Education          sql.NullString `gorm:"column:education"`
	Occupation         sql.NullString `gorm:"column:occupation"`
	IsDependent        bool           `gorm:"column:is_dependent"`
	IsEmergencyContact bool           `gorm:"column:is_emergency_contact"`
	EmergencyPhone     sql.NullString `gorm:"column:emergency_phone"`
}

func familyLabel(relation string) string {
	switch relation {
	case "spouse":
		return "Pasangan"
	case "child":
		return "Anak"
	case "parent":
		return "Orang Tua"
	case "sibling":
		return "Saudara"
	case "other":
		return "Lainnya"
	}
	return relation
}

func (h *handler) familyResource(row familyRow) httpx.H {
	return httpx.H{
		"id":                   row.ID,
		"name":                 row.Name,
		"relation":             row.Relation,
		"relation_label":       familyLabel(row.Relation),
		"gender":               row.Gender,
		"gender_label":         genderLabel(row.Gender),
		"nik":                  nullString(row.Nik),
		"date_of_birth":        nullString(row.DateOfBirth),
		"education":            nullString(row.Education),
		"occupation":           nullString(row.Occupation),
		"is_dependent":         row.IsDependent,
		"is_emergency_contact": row.IsEmergencyContact,
		"emergency_phone":      nullString(row.EmergencyPhone),
	}
}

const familyColumns = `id, name, relation, gender, nik,
	DATE_FORMAT(date_of_birth,'%Y-%m-%d') AS date_of_birth,
	education, occupation, is_dependent, is_emergency_contact, emergency_phone`

func (h *handler) familiesIndex(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	var rows []familyRow
	h.deps.DB.Raw("SELECT "+familyColumns+` FROM employee_families
		WHERE employee_id = ? AND deleted_at IS NULL ORDER BY date_of_birth ASC, id ASC`, employee.ID).Scan(&rows)

	data := make([]httpx.H, 0, len(rows))
	stats := map[string]int{"total": 0, "dependents": 0, "emergency_contacts": 0, "children": 0}
	for _, row := range rows {
		data = append(data, h.familyResource(row))
		stats["total"]++
		if row.IsDependent {
			stats["dependents"]++
		}
		if row.IsEmergencyContact {
			stats["emergency_contacts"]++
		}
		if row.Relation == "child" {
			stats["children"]++
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data, "meta": httpx.H{"stats": stats}})
}

func validateFamily(p *payload) (fieldErrors, map[string]any) {
	errs := fieldErrors{}
	name := p.str("name")
	relation := p.str("relation")
	gender := p.str("gender")
	if name == "" {
		errs.add("name", "The name field is required.")
	} else if len(name) > 200 {
		errs.add("name", "The name may not be greater than 200 characters.")
	}
	if !inList(relation, familyRelations) {
		errs.add("relation", "The selected relation is invalid.")
	}
	if gender != "L" && gender != "P" {
		errs.add("gender", "The selected gender is invalid.")
	}
	dob, _ := parseDate(p.str("date_of_birth"))
	if p.str("date_of_birth") != "" && dob == "" {
		errs.add("date_of_birth", "The date of birth is not a valid date.")
	}

	return errs, map[string]any{
		"name": name, "relation": relation, "gender": gender,
		"nik": nilIfEmpty(p.str("nik")), "date_of_birth": nilIfEmpty(dob),
		"education": nilIfEmpty(p.str("education")), "occupation": nilIfEmpty(p.str("occupation")),
		"is_dependent":         p.boolean("is_dependent"),
		"is_emergency_contact": p.boolean("is_emergency_contact"),
		"emergency_phone":      nilIfEmpty(p.str("emergency_phone")),
	}
}

func (h *handler) familyStore(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	errs, data := validateFamily(p)
	if errs.any() {
		respondErrors(w, errs)
		return
	}
	res := h.deps.DB.Exec(`INSERT INTO employee_families
		(uuid, employee_id, relation, name, gender, nik, date_of_birth, education, occupation,
		 is_dependent, is_emergency_contact, emergency_phone, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())`,
		uuid4(), employee.ID, data["relation"], data["name"], data["gender"], data["nik"],
		data["date_of_birth"], data["education"], data["occupation"], data["is_dependent"],
		data["is_emergency_contact"], data["emergency_phone"], h.currentUserID(r), h.currentUserID(r))
	if res.Error != nil {
		httpx.Err(w, http.StatusInternalServerError, "Anggota keluarga gagal disimpan.")
		return
	}
	var id int64
	h.deps.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"data":    h.familyOne(employee.ID, id),
		"message": "Anggota keluarga ditambahkan.",
	})
}

func (h *handler) familyOne(employeeID, id int64) httpx.H {
	var row familyRow
	h.deps.DB.Raw("SELECT "+familyColumns+` FROM employee_families
		WHERE id = ? AND employee_id = ? AND deleted_at IS NULL`, id, employeeID).Scan(&row)
	return h.familyResource(row)
}

func (h *handler) familyUpdate(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	familyID := parseInt(chi.URLParam(r, "family"))
	if !h.ownsChild("employee_families", familyID, employee.ID) {
		httpx.Err(w, http.StatusNotFound, "Anggota keluarga tidak ditemukan.")
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	errs, data := validateFamily(p)
	if errs.any() {
		respondErrors(w, errs)
		return
	}
	h.deps.DB.Exec(`UPDATE employee_families SET relation = ?, name = ?, gender = ?, nik = ?,
		date_of_birth = ?, education = ?, occupation = ?, is_dependent = ?,
		is_emergency_contact = ?, emergency_phone = ?, updated_by = ?, updated_at = NOW()
		WHERE id = ?`, data["relation"], data["name"], data["gender"], data["nik"],
		data["date_of_birth"], data["education"], data["occupation"], data["is_dependent"],
		data["is_emergency_contact"], data["emergency_phone"], h.currentUserID(r), familyID)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.familyOne(employee.ID, familyID),
		"message": "Data keluarga diperbarui.",
	})
}

func (h *handler) familyDestroy(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	familyID := parseInt(chi.URLParam(r, "family"))
	if !h.ownsChild("employee_families", familyID, employee.ID) {
		httpx.Err(w, http.StatusNotFound, "Anggota keluarga tidak ditemukan.")
		return
	}
	h.deps.DB.Exec(`UPDATE employee_families SET deleted_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?`,
		h.currentUserID(r), familyID)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Anggota keluarga dihapus."})
}

func (h *handler) ownsChild(table string, id, employeeID int64) bool {
	var count int64
	h.deps.DB.Table(table).Where("id = ? AND employee_id = ? AND deleted_at IS NULL", id, employeeID).Count(&count)
	return count > 0
}

// ---------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------

var documentTypes = []string{"ktp", "kk", "npwp", "bpjs", "ijazah", "transkrip", "sertifikat", "kontrak", "sk", "other"}

type documentRow struct {
	ID                 int64          `gorm:"column:id"`
	Title              string         `gorm:"column:title"`
	DocumentType       string         `gorm:"column:document_type"`
	DocumentNumber     sql.NullString `gorm:"column:document_number"`
	Description        sql.NullString `gorm:"column:description"`
	FilePath           string         `gorm:"column:file_path"`
	FileName           string         `gorm:"column:file_name"`
	IssueDate          sql.NullString `gorm:"column:issue_date"`
	ExpiryDate         sql.NullString `gorm:"column:expiry_date"`
	VerificationStatus string         `gorm:"column:verification_status"`
	CreatedAt          sql.NullTime   `gorm:"column:created_at"`
}

const documentColumns = `id, title, document_type, document_number, description,
	file_path, file_name, DATE_FORMAT(issue_date,'%Y-%m-%d') AS issue_date,
	DATE_FORMAT(expiry_date,'%Y-%m-%d') AS expiry_date, verification_status, created_at`

func documentTypeLabel(t string) string {
	labels := map[string]string{
		"ktp": "KTP", "kk": "Kartu Keluarga", "npwp": "NPWP", "bpjs": "BPJS",
		"ijazah": "Ijazah", "transkrip": "Transkrip", "sertifikat": "Sertifikat",
		"kontrak": "Kontrak", "sk": "Surat Keputusan", "other": "Lainnya",
	}
	if v, ok := labels[t]; ok {
		return v
	}
	return t
}

func verificationLabel(s string) string {
	switch s {
	case "pending":
		return "Menunggu"
	case "verified":
		return "Terverifikasi"
	case "rejected":
		return "Ditolak"
	}
	return s
}

func (h *handler) documentResource(row documentRow) httpx.H {
	var createdAt any
	if row.CreatedAt.Valid {
		createdAt = row.CreatedAt.Time.Format("2006-01-02")
	}
	return httpx.H{
		"id":                        row.ID,
		"title":                     row.Title,
		"document_type":             row.DocumentType,
		"document_type_label":       documentTypeLabel(row.DocumentType),
		"document_number":           nullString(row.DocumentNumber),
		"description":               nullString(row.Description),
		"file_url":                  storageURL(row.FilePath),
		"file_name":                 row.FileName,
		"issue_date":                nullString(row.IssueDate),
		"expiry_date":               nullString(row.ExpiryDate),
		"verification_status":       row.VerificationStatus,
		"verification_status_label": verificationLabel(row.VerificationStatus),
		"created_at":                createdAt,
	}
}

func (h *handler) documentsIndex(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	where := []string{"employee_id = ?", "deleted_at IS NULL"}
	args := []any{employee.ID}
	if v := strings.TrimSpace(r.URL.Query().Get("document_type")); v != "" {
		where = append(where, "document_type = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(r.URL.Query().Get("verification_status")); v != "" {
		where = append(where, "verification_status = ?")
		args = append(args, v)
	}

	var rows []documentRow
	h.deps.DB.Raw("SELECT "+documentColumns+" FROM employee_documents WHERE "+
		strings.Join(where, " AND ")+" ORDER BY created_at DESC, id DESC", args...).Scan(&rows)

	data := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		data = append(data, h.documentResource(row))
	}

	stats := map[string]int{"total": 0, "pending": 0, "verified": 0, "expired": 0, "expiring_soon": 0}
	var all []documentRow
	h.deps.DB.Raw("SELECT "+documentColumns+` FROM employee_documents
		WHERE employee_id = ? AND deleted_at IS NULL`, employee.ID).Scan(&all)
	todayS := today()
	soon := addDays(todayS, 30)
	for _, row := range all {
		stats["total"]++
		switch row.VerificationStatus {
		case "pending":
			stats["pending"]++
		case "verified":
			stats["verified"]++
		}
		if row.ExpiryDate.Valid && row.ExpiryDate.String != "" {
			if row.ExpiryDate.String < todayS {
				stats["expired"]++
			} else if row.ExpiryDate.String <= soon {
				stats["expiring_soon"]++
			}
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data, "meta": httpx.H{"stats": stats}})
}

func validDocFile(f *uploadedFile, required bool) []string {
	if f == nil {
		if required {
			return []string{"The file field is required."}
		}
		return nil
	}
	switch uploadExt(f) {
	case "pdf", "jpg", "jpeg", "png":
	default:
		return []string{"The file must be a file of type: pdf, jpg, jpeg, png."}
	}
	if f.Size > 5120*1024 {
		return []string{"The file may not be greater than 5120 kilobytes."}
	}
	return nil
}

func (h *handler) documentPayload(p *payload, isStore bool) (fieldErrors, map[string]any) {
	errs := fieldErrors{}
	data := map[string]any{}
	title := p.str("title")
	docType := p.str("document_type")
	if title == "" {
		errs.add("title", "The title field is required.")
	}
	if !inList(docType, documentTypes) {
		errs.add("document_type", "The selected document type is invalid.")
	}
	issue, _ := parseDate(p.str("issue_date"))
	if p.str("issue_date") != "" && issue == "" {
		errs.add("issue_date", "The issue date is not a valid date.")
	}
	expiry, _ := parseDate(p.str("expiry_date"))
	if p.str("expiry_date") != "" && expiry == "" {
		errs.add("expiry_date", "The expiry date is not a valid date.")
	}
	if issue != "" && expiry != "" && expiry < issue {
		errs.add("expiry_date", "The expiry date must be a date after or equal to issue date.")
	}
	for _, msg := range validDocFile(p.file("file"), isStore) {
		errs.add("file", msg)
	}
	verification := p.str("verification_status")
	if verification != "" && !inList(verification, []string{"pending", "verified", "rejected"}) {
		errs.add("verification_status", "The selected verification status is invalid.")
	}
	data = map[string]any{
		"title": title, "document_type": docType,
		"document_number": nilIfEmpty(p.str("document_number")),
		"description":     nilIfEmpty(p.str("description")),
		"issue_date":      nilIfEmpty(issue), "expiry_date": nilIfEmpty(expiry),
		"issued_by":           nilIfEmpty(p.str("issued_by")),
		"verification_status": verification,
	}
	return errs, data
}

func (h *handler) documentStore(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	errs, data := h.documentPayload(p, true)
	if errs.any() {
		respondErrors(w, errs)
		return
	}
	f := p.file("file")
	rel, err := h.saveUploaded(f, fmt.Sprintf("employees/%d/documents", employee.ID), uploadExt(f))
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Berkas dokumen gagal disimpan.")
		return
	}
	res := h.deps.DB.Exec(`INSERT INTO employee_documents
		(uuid, employee_id, document_type, document_number, title, description,
		 file_path, file_name, file_size, mime_type, issue_date, expiry_date, issued_by,
		 verification_status, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?, NOW(), NOW())`,
		uuid4(), employee.ID, data["document_type"], data["document_number"], data["title"],
		data["description"], rel, f.Name, fmt.Sprint(f.Size), detectMime(f.Name, f.MimeType),
		data["issue_date"], data["expiry_date"], data["issued_by"],
		h.currentUserID(r), h.currentUserID(r))
	if res.Error != nil {
		httpx.Err(w, http.StatusInternalServerError, "Dokumen gagal disimpan.")
		return
	}
	var id int64
	h.deps.DB.Raw("SELECT LAST_INSERT_ID()").Scan(&id)
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"data":    h.documentOne(employee.ID, id),
		"message": "Dokumen diunggah.",
	})
}

func (h *handler) documentOne(employeeID, id int64) httpx.H {
	var row documentRow
	h.deps.DB.Raw("SELECT "+documentColumns+` FROM employee_documents
		WHERE id = ? AND employee_id = ? AND deleted_at IS NULL`, id, employeeID).Scan(&row)
	return h.documentResource(row)
}

func (h *handler) documentUpdate(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	documentID := parseInt(chi.URLParam(r, "document"))
	if !h.ownsChild("employee_documents", documentID, employee.ID) {
		httpx.Err(w, http.StatusNotFound, "Dokumen tidak ditemukan.")
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	errs, data := h.documentPayload(p, false)
	if errs.any() {
		respondErrors(w, errs)
		return
	}

	sets := []string{"document_type = ?", "document_number = ?", "title = ?", "description = ?",
		"issue_date = ?", "expiry_date = ?", "issued_by = ?", "updated_by = ?", "updated_at = NOW()"}
	args := []any{data["document_type"], data["document_number"], data["title"], data["description"],
		data["issue_date"], data["expiry_date"], data["issued_by"], h.currentUserID(r)}

	if f := p.file("file"); f != nil {
		rel, err := h.saveUploaded(f, fmt.Sprintf("employees/%d/documents", employee.ID), uploadExt(f))
		if err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Berkas dokumen gagal disimpan.")
			return
		}
		sets = append(sets, "file_path = ?", "file_name = ?", "file_size = ?", "mime_type = ?")
		args = append(args, rel, f.Name, fmt.Sprint(f.Size), detectMime(f.Name, f.MimeType))
	}

	if status := data["verification_status"].(string); status != "" {
		sets = append(sets, "verification_status = ?")
		args = append(args, status)
		if status == "verified" {
			sets = append(sets, "verified_by = ?", "verified_at = NOW()")
			args = append(args, h.currentUserID(r))
		} else {
			sets = append(sets, "verified_by = NULL", "verified_at = NULL")
		}
	}
	args = append(args, documentID)
	if err := h.deps.DB.Exec("UPDATE employee_documents SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...).Error; err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Dokumen gagal diperbarui.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.documentOne(employee.ID, documentID),
		"message": "Dokumen diperbarui.",
	})
}

func (h *handler) documentDestroy(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	documentID := parseInt(chi.URLParam(r, "document"))
	if !h.ownsChild("employee_documents", documentID, employee.ID) {
		httpx.Err(w, http.StatusNotFound, "Dokumen tidak ditemukan.")
		return
	}
	// Soft delete only; the physical file is intentionally left behind.
	h.deps.DB.Exec(`UPDATE employee_documents SET deleted_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?`,
		h.currentUserID(r), documentID)
	httpx.JSON(w, http.StatusOK, httpx.H{"message": "Dokumen dihapus."})
}

func (h *handler) documentVerify(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	documentID := parseInt(chi.URLParam(r, "document"))
	if !h.ownsChild("employee_documents", documentID, employee.ID) {
		httpx.Err(w, http.StatusNotFound, "Dokumen tidak ditemukan.")
		return
	}
	p, err := readPayload(r)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas permintaan tidak bisa dibaca.")
		return
	}
	status := p.str("status")
	if !inList(status, []string{"verified", "rejected"}) {
		respondErrors(w, fieldErrors{"status": {"The selected status is invalid."}})
		return
	}
	if status == "verified" {
		h.deps.DB.Exec(`UPDATE employee_documents SET verification_status = ?, verified_by = ?,
			verified_at = NOW(), updated_by = ?, updated_at = NOW() WHERE id = ?`,
			status, h.currentUserID(r), h.currentUserID(r), documentID)
	} else {
		h.deps.DB.Exec(`UPDATE employee_documents SET verification_status = ?, verified_by = NULL,
			verified_at = NULL, updated_by = ?, updated_at = NOW() WHERE id = ?`,
			status, h.currentUserID(r), documentID)
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":    h.documentOne(employee.ID, documentID),
		"message": "Status verifikasi dokumen diperbarui.",
	})
}

func (h *handler) documentDownload(w http.ResponseWriter, r *http.Request) {
	employee, ok := h.employeeOr404(w, r)
	if !ok {
		return
	}
	documentID := parseInt(chi.URLParam(r, "document"))
	var row struct {
		FilePath string         `gorm:"column:file_path"`
		FileName string         `gorm:"column:file_name"`
		MimeType sql.NullString `gorm:"column:mime_type"`
	}
	h.deps.DB.Raw(`SELECT file_path, file_name, mime_type FROM employee_documents
		WHERE id = ? AND employee_id = ? AND deleted_at IS NULL`, documentID, employee.ID).Scan(&row)
	if row.FilePath == "" {
		httpx.Err(w, http.StatusNotFound, "Dokumen tidak ditemukan.")
		return
	}
	root := h.deps.Cfg.StorageDir
	if root == "" {
		root = filepath.Join(os.TempDir(), "hris-storage")
	}
	full := filepath.Join(root, filepath.FromSlash(row.FilePath))
	if info, err := os.Stat(full); err != nil || info.IsDir() {
		httpx.Err(w, http.StatusNotFound, "Berkas dokumen tidak ditemukan.")
		return
	}
	name := row.FileName
	if name == "" {
		name = filepath.Base(row.FilePath)
	}
	w.Header().Set("Content-Type", detectMime(name, row.MimeType.String))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeFile(w, r, full)
}
