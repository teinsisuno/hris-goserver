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

// Bank data import for the compensation tab: upload an Excel file with columns
// NIP | NAMA BANK | NOMOR REKENING | NAMA DI REKENING, preview the rows, then
// write the bank fields to employee_profiles. Rows that fail validation are
// skipped so a bad row never blanks an existing bank account.

type bankImportCols struct {
	nip   int
	bank  int
	norek int
	nama  int
}

type bankImportRow struct {
	Row               int      `json:"row"`
	Nip               string   `json:"nip"`
	EmployeeName      string   `json:"employee_name"`
	BankName          string   `json:"bank_name"`
	BankAccountNumber string   `json:"bank_account_number"`
	BankAccountName   string   `json:"bank_account_name"`
	Status            string   `json:"status"`
	Messages          []string `json:"messages"`
}

type bankImportAnalysis struct {
	HeaderError string
	Rows        []bankImportRow
	Summary     httpx.H
}

var bankImportTokens = struct {
	sync.Mutex
	m map[string]importTokenRecord
}{m: map[string]importTokenRecord{}}

func bankImportColumns(raw [][]string) (bankImportCols, string) {
	cols := bankImportCols{nip: -1, bank: -1, norek: -1, nama: -1}
	if len(raw) == 0 {
		return cols, "Berkas kosong."
	}
	headings := map[string]int{}
	for i, cell := range raw[0] {
		headings[normalizeHeading(cell)] = i
	}
	pick := func(keys ...string) int {
		for _, key := range keys {
			if idx, ok := headings[key]; ok {
				return idx
			}
		}
		return -1
	}
	cols.nip = pick("nip")
	cols.bank = pick("namabank", "bank")
	cols.norek = pick("nomorrekening", "norekening", "norek", "rekening")
	cols.nama = pick("namadirekening", "namarekening", "pemilikrekening", "namapemilikrekening")
	if cols.nip < 0 || cols.bank < 0 || cols.norek < 0 || cols.nama < 0 {
		return cols, "Header tidak dikenali. Kolom wajib: NIP, NAMA BANK, NOMOR REKENING, NAMA DI REKENING — pakai template terbaru yang disediakan."
	}
	return cols, ""
}

func (h *handler) analyseBankImport(path string) *bankImportAnalysis {
	a := &bankImportAnalysis{Rows: []bankImportRow{}}
	raw, err := readSpreadsheet(path)
	if err != nil {
		a.HeaderError = "Berkas tidak bisa dibaca. Pastikan berkas Excel tidak rusak."
		return a
	}
	cols, headerErr := bankImportColumns(raw)
	if headerErr != "" {
		a.HeaderError = headerErr
		return a
	}

	cellAt := func(row []string, idx int) string {
		if idx < 0 || idx >= len(row) {
			return ""
		}
		return normalizeCell(row[idx])
	}

	seenNip := map[string]int{}
	total, siap, gagal := 0, 0, 0
	for i := 1; i < len(raw); i++ {
		row := raw[i]
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		total++

		nip := cellAt(row, cols.nip)
		bankName := cellAt(row, cols.bank)
		norek := cellAt(row, cols.norek)
		accountName := cellAt(row, cols.nama)

		messages := []string{}
		employeeName := ""
		if nip == "" {
			messages = append(messages, "NIP wajib diisi.")
		} else {
			if first, dup := seenNip[nip]; dup {
				messages = append(messages, fmt.Sprintf("NIP %s muncul lebih dari sekali di berkas (pertama di baris %d).", nip, first))
			} else {
				seenNip[nip] = i + 1
			}
			if emp := h.employeeByNip(nip); emp == nil {
				messages = append(messages, fmt.Sprintf("Karyawan dengan NIP %s tidak ditemukan.", nip))
			} else {
				employeeName = emp.Name
			}
		}
		if bankName == "" {
			messages = append(messages, "NAMA BANK wajib diisi.")
		} else if len(bankName) > 100 {
			messages = append(messages, "NAMA BANK maksimal 100 karakter.")
		}
		if norek == "" {
			messages = append(messages, "NOMOR REKENING wajib diisi.")
		} else if len(norek) > 50 {
			messages = append(messages, "NOMOR REKENING maksimal 50 karakter.")
		} else if len(norek) < 3 {
			messages = append(messages, "NOMOR REKENING tidak valid.")
		}
		if accountName == "" {
			messages = append(messages, "NAMA DI REKENING wajib diisi.")
		} else if len(accountName) > 200 {
			messages = append(messages, "NAMA DI REKENING maksimal 200 karakter.")
		}

		status := "siap"
		if len(messages) > 0 {
			status = "gagal"
			gagal++
		} else {
			siap++
		}
		a.Rows = append(a.Rows, bankImportRow{
			Row: i + 1, Nip: nip, EmployeeName: employeeName,
			BankName: bankName, BankAccountNumber: norek, BankAccountName: accountName,
			Status: status, Messages: messages,
		})
	}

	a.Summary = httpx.H{"total": total, "siap": siap, "gagal": gagal}
	return a
}

func (h *handler) bankImportTemplate(w http.ResponseWriter, _ *http.Request) {
	if err := writeXLSX(w, "template-data-bank.xlsx", "Data Karyawan",
		[]string{"NIP", "NAMA BANK", "NOMOR REKENING", "NAMA DI REKENING"}, nil); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyusun template.")
	}
}

func (h *handler) bankImportPreview(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		validationErr(w, "file", "The file field is required.")
		return
	}
	defer file.Close()
	if header.Size > 10*1024*1024 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas terlalu besar (maksimal 10 MB).")
		return
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(header.Filename)), ".")
	if ext == "" {
		ext = "xlsx"
	}
	if ext != "xlsx" && ext != "xls" && ext != "csv" {
		httpx.Err(w, http.StatusUnprocessableEntity, "Format berkas harus .xlsx, .xls, atau .csv.")
		return
	}
	data, err := ioReadAll(file)
	if err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas tidak bisa dibaca.")
		return
	}
	dir := filepath.Join(os.TempDir(), "hris-bank-imports")
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, fmt.Sprintf("user-%d.%s", user.ID, ext))
	_ = os.Remove(path)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan berkas sementara.")
		return
	}
	analysis := h.analyseBankImport(path)
	if analysis.HeaderError != "" {
		_ = os.Remove(path)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}
	token := randomToken()
	bankImportTokens.Lock()
	bankImportTokens.m[token] = importTokenRecord{
		UserID: user.ID, Path: path, Name: header.Filename,
		SHA1: fileSHA1(path), Expires: time.Now().Add(60 * time.Minute),
	}
	bankImportTokens.Unlock()

	httpx.Data(w, httpx.H{
		"token":   token,
		"file":    httpx.H{"name": header.Filename, "size": header.Size},
		"summary": analysis.Summary,
		"rows":    analysis.Rows,
	})
}

func (h *handler) bankImportStore(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		httpx.Err(w, http.StatusUnauthorized, "Unauthenticated.")
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Token == "" {
		validationErr(w, "token", "The token field is required.")
		return
	}

	bankImportTokens.Lock()
	record, found := bankImportTokens.m[body.Token]
	bankImportTokens.Unlock()
	if !found || record.UserID != user.ID || time.Now().After(record.Expires) {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	if _, err := os.Stat(record.Path); err != nil || fileSHA1(record.Path) != record.SHA1 {
		httpx.Err(w, http.StatusGone, importExpiredMessage)
		return
	}
	analysis := h.analyseBankImport(record.Path)
	if analysis.HeaderError != "" {
		_ = os.Remove(record.Path)
		httpx.Err(w, http.StatusUnprocessableEntity, analysis.HeaderError)
		return
	}

	actorID := any(user.ID)
	updated, saved := 0, 0
	failed := []httpx.H{}

	err := h.db().Transaction(func(tx *gorm.DB) error {
		for _, row := range analysis.Rows {
			if row.Status != "siap" {
				failed = append(failed, httpx.H{
					"row": row.Row, "nip": row.Nip, "errors": row.Messages,
				})
				continue
			}
			emp := h.employeeByNip(row.Nip)
			if emp == nil {
				failed = append(failed, httpx.H{
					"row": row.Row, "nip": row.Nip,
					"errors": []string{fmt.Sprintf("Karyawan dengan NIP %s tidak ditemukan.", row.Nip)},
				})
				continue
			}

			var profileID int64
			if err := tx.Raw(`SELECT id FROM employee_profiles
				WHERE employee_id = ? ORDER BY (deleted_at IS NULL) DESC, id DESC LIMIT 1`,
				emp.ID).Scan(&profileID).Error; err != nil {
				return err
			}
			if profileID > 0 {
				if err := tx.Exec(`UPDATE employee_profiles
					SET bank_name = ?, bank_account_number = ?, bank_account_name = ?,
						deleted_at = NULL, updated_by = ?, updated_at = ?
					WHERE id = ?`,
					row.BankName, row.BankAccountNumber, row.BankAccountName,
					actorID, nowTS(), profileID).Error; err != nil {
					return err
				}
				updated++
			} else {
				if err := tx.Exec(`INSERT INTO employee_profiles
					(uuid, employee_id, bank_name, bank_account_number, bank_account_name,
					 created_by, updated_by, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					uuid4(), emp.ID, row.BankName, row.BankAccountNumber, row.BankAccountName,
					actorID, actorID, nowTS(), nowTS()).Error; err != nil {
					return err
				}
			}
			saved++
		}
		return nil
	})
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan data bank.")
		return
	}

	_ = os.Remove(record.Path)
	bankImportTokens.Lock()
	delete(bankImportTokens.m, body.Token)
	bankImportTokens.Unlock()

	message := fmt.Sprintf("%d data bank karyawan diimpor.", saved)
	if len(failed) > 0 {
		message += fmt.Sprintf(" %d baris gagal.", len(failed))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": message,
		"data": httpx.H{
			"saved": saved, "updated_profiles": updated, "failed": failed,
		},
	})
}
