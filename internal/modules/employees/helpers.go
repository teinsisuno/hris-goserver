package employees

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
)

// ---------------------------------------------------------------------------
// Request payloads
// ---------------------------------------------------------------------------

// payload is the normalised request body: JSON objects and multipart forms both
// end up as a flat map. Nested multipart keys (`families[0][name]`) are lifted
// into `families` as a list of maps.
type payload struct {
	values   map[string]any
	families []map[string]any
	form     *multipartForm
	isForm   bool
}

type multipartForm struct {
	// files stores uploaded files under their field name (photo, file).
	files map[string][]*uploadedFile
}

type uploadedFile struct {
	Name     string
	Size     int64
	MimeType string
	TempPath string
	Open     func() (io.ReadCloser, error)
}

func readPayload(r *http.Request) (*payload, error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		return readMultipart(r)
	}

	p := &payload{values: map[string]any{}, families: []map[string]any{}}
	if r.Body == nil {
		return p, nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return p, nil
	}
	if err := json.Unmarshal(raw, &p.values); err != nil {
		return nil, err
	}
	if fam, ok := p.values["families"]; ok {
		p.families = jsonFamilies(fam)
	}
	return p, nil
}

func jsonFamilies(v any) []map[string]any {
	list, ok := v.([]any)
	if !ok {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

var bracketKey = regexp.MustCompile(`^([^\[]+)\[(\d+)\]\[([^\]]+)\]$`)

func readMultipart(r *http.Request) (*payload, error) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return nil, err
	}
	p := &payload{values: map[string]any{}, families: []map[string]any{}, isForm: true}
	p.form = &multipartForm{files: map[string][]*uploadedFile{}}

	familyIndex := map[int]map[string]any{}
	maxIndex := -1

	for key, values := range r.MultipartForm.Value {
		value := ""
		if len(values) > 0 {
			value = values[0]
		}
		if m := bracketKey.FindStringSubmatch(key); m != nil {
			idx, _ := strconv.Atoi(m[2])
			if idx > maxIndex {
				maxIndex = idx
			}
			if familyIndex[idx] == nil {
				familyIndex[idx] = map[string]any{}
			}
			familyIndex[idx][m[3]] = value
			continue
		}
		if strings.HasSuffix(key, "[]") {
			list := make([]any, 0, len(values))
			for _, v := range values {
				list = append(list, v)
			}
			p.values[strings.TrimSuffix(key, "[]")] = list
			continue
		}
		p.values[key] = value
	}

	for i := 0; i <= maxIndex; i++ {
		if row, ok := familyIndex[i]; ok {
			p.families = append(p.families, row)
		}
	}

	for field, headers := range r.MultipartForm.File {
		for _, fh := range headers {
			path := ""
			open := func() (io.ReadCloser, error) {
				return fh.Open()
			}
			if fh.Size <= 32<<20 {
				// Copy once so the handler can inspect the file more than once
				// (size + hash + write).
				tmp, err := os.CreateTemp("", "hris-upload-*")
				if err == nil {
					src, errOpen := fh.Open()
					if errOpen == nil {
						_, _ = io.Copy(tmp, src)
						_ = src.Close()
						path = tmp.Name()
					}
					_ = tmp.Close()
				}
			}
			p.form.files[field] = append(p.form.files[field], &uploadedFile{
				Name:     fh.Filename,
				Size:     fh.Size,
				MimeType: fh.Header.Get("Content-Type"),
				TempPath: path,
				Open:     open,
			})
		}
	}

	return p, nil
}

func (p *payload) str(key string) string {
	v, ok := p.values[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "1"
		}
		return "0"
	case json.Number:
		return t.String()
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func (p *payload) has(key string) bool {
	_, ok := p.values[key]
	return ok
}

func (p *payload) boolean(key string) bool {
	v, ok := p.values[key]
	if !ok || v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "1" || s == "true" || s == "on" || s == "yes"
	case float64:
		return t != 0
	default:
		return false
	}
}

// intOrZero parses an integer payload value; 0 means absent.
func (p *payload) intOrZero(key string) int64 {
	v, ok := p.values[key]
	if !ok || v == nil {
		return 0
	}
	switch t := v.(type) {
	case float64:
		return int64(t)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n
	case json.Number:
		n, _ := t.Int64()
		return n
	}
	return 0
}

func (p *payload) file(field string) *uploadedFile {
	if p.form == nil {
		return nil
	}
	list := p.form.files[field]
	if len(list) == 0 {
		return nil
	}
	return list[len(list)-1]
}

// ---------------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------------

type fieldErrors map[string][]string

func (e fieldErrors) add(field, message string) {
	e[field] = append(e[field], message)
}

func (e fieldErrors) any() bool { return len(e) > 0 }

func respondErrors(w http.ResponseWriter, errs fieldErrors) {
	if len(errs) == 0 {
		return
	}
	httpx.Validation(w, map[string][]string(errs))
}

var dateLayouts = []string{
	"2006-01-02",
	"02-01-2006",
	"02/01/2006",
	"2006/01/02",
	"02.01.2006",
	"2 January 2006",
	"02 Jan 2006",
}

func parseDate(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	for _, layout := range dateLayouts {
		if t, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func validDate(value string) bool {
	_, ok := parseDate(value)
	return ok
}

func validEmail(value string) bool {
	_, err := mail.ParseAddress(value)
	return err == nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (h *handler) exists(table string, id int64) bool {
	var count int64
	h.deps.DB.Table(table).Where("id = ?", id).Count(&count)
	return count > 0
}

// ---------------------------------------------------------------------------
// Misc helpers
// ---------------------------------------------------------------------------

func uuid4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]))
}

func nullString(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func nullInt(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}

func nullDate(v sql.NullTime) any {
	if v.Valid {
		return v.Time.Format("2006-01-02")
	}
	return nil
}

func strPtr(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func today() string { return time.Now().Format("2006-01-02") }

func (h *handler) currentUserID(r *http.Request) int64 {
	if u := userFrom(r); u != nil {
		return u.ID
	}
	return 0
}

// isSuperadmin reports whether the request comes from a user with the
// `superadmin` role. A few destructive repairs (e.g. terminating an employee
// whose period/termination rows were left inconsistent by an import) are only
// open to that role; the permission checks on the routes stay in force.
func isSuperadmin(r *http.Request) bool {
	u := userFrom(r)
	if u == nil {
		return false
	}
	for _, role := range u.Roles {
		if role == "superadmin" {
			return true
		}
	}
	return false
}

func addDays(date string, days int) string {
	t, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

func endOfMonth(date string) string {
	t, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return date
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.Local).Format("2006-01-02")
}

func humanDate(date string) string {
	t, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return date
	}
	months := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%d %s %d", t.Day(), months[int(t.Month())], t.Year())
}

// saveUploaded stores an uploaded file under StorageDir and returns its relative
// path. The physical file is written atomically enough for this app (temp file
// already exists; rename across the same volume).
func (h *handler) saveUploaded(f *uploadedFile, relativeDir, ext string) (string, error) {
	if f == nil {
		return "", fmt.Errorf("file kosong")
	}
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	if ext == "" {
		ext = strings.TrimPrefix(strings.ToLower(filepath.Ext(f.Name)), ".")
	}
	if ext == "" {
		ext = "bin"
	}
	name := uuid4() + "." + ext
	rel := filepath.ToSlash(filepath.Join(relativeDir, name))
	root := h.deps.Cfg.StorageDir
	if root == "" {
		root = filepath.Join(os.TempDir(), "hris-storage")
	}
	dir := filepath.Join(root, filepath.FromSlash(relativeDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name)

	var src io.ReadCloser
	var err error
	if f.TempPath != "" {
		var in *os.File
		in, err = os.Open(f.TempPath)
		if err == nil {
			src = in
		}
	} else {
		src, err = f.Open()
	}
	if err != nil {
		return "", err
	}
	defer src.Close()

	out, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	defer out.Close()
	if _, err := io.Copy(out, src); err != nil {
		return "", err
	}
	if f.TempPath != "" {
		_ = os.Remove(f.TempPath)
	}
	return rel, nil
}

func (h *handler) deleteStored(rel string) {
	if strings.TrimSpace(rel) == "" {
		return
	}
	root := h.deps.Cfg.StorageDir
	if root == "" {
		return
	}
	_ = os.Remove(filepath.Join(root, filepath.FromSlash(rel)))
}

func uploadExt(f *uploadedFile) string {
	if f == nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(f.Name)), ".")
}

func detectMime(name, declared string) string {
	if declared != "" {
		return declared
	}
	if m := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); m != "" {
		return m
	}
	return "application/octet-stream"
}

func photoURL(photo string) any {
	if strings.TrimSpace(photo) == "" {
		return nil
	}
	return "/storage/" + strings.TrimLeft(photo, "/")
}

func storageURL(path string) any {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return "/storage/" + strings.TrimLeft(path, "/")
}

// paginator builds the Laravel ResourceCollection envelope with a custom meta.
func paginator(r *http.Request, data any, total, perPage, page int, extraMeta httpx.H) httpx.H {
	lastPage := 1
	if perPage > 0 && total > 0 {
		lastPage = (total + perPage - 1) / perPage
	}
	from := any(nil)
	to := any(nil)
	if total > 0 {
		from = (page-1)*perPage + 1
		end := page * perPage
		if end > total {
			end = total
		}
		to = end
	}
	meta := httpx.H{
		"current_page": page,
		"from":         from,
		"last_page":    lastPage,
		"links":        []any{},
		"path":         r.URL.Path,
		"per_page":     perPage,
		"to":           to,
		"total":        total,
	}
	for k, v := range extraMeta {
		meta[k] = v
	}
	return httpx.H{
		"data": data,
		"links": httpx.H{
			"first": pageURL(r, 1, perPage),
			"last":  pageURL(r, lastPage, perPage),
			"prev":  prevNextURL(r, page-1, perPage, lastPage),
			"next":  prevNextURL(r, page+1, perPage, lastPage),
		},
		"meta": meta,
	}
}

func pageURL(r *http.Request, page, perPage int) any {
	if page < 1 {
		return nil
	}
	q := r.URL.Query()
	q.Set("page", strconv.Itoa(page))
	q.Set("per_page", strconv.Itoa(perPage))
	return r.URL.Path + "?" + q.Encode()
}

func prevNextURL(r *http.Request, page, perPage, lastPage int) any {
	if page < 1 || page > lastPage {
		return nil
	}
	return pageURL(r, page, perPage)
}

// parsePageParams defaults to 15 and clamps at 100 like the Laravel rules.
func parsePageParams(r *http.Request, fallback int) (page, perPage int) {
	page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	perPage, _ = strconv.Atoi(r.URL.Query().Get("per_page"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = fallback
	}
	if perPage > 100 {
		perPage = 100
	}
	return
}

func trimCol(s string) string { return strings.TrimSpace(s) }

// scanStrings is a tiny helper for `Pluck`-like queries without GORM magic.
func (h *handler) pluckStrings(query string, args ...any) []string {
	var rows []struct {
		Value sql.NullString `gorm:"column:value"`
	}
	h.deps.DB.Raw(query, args...).Scan(&rows)
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Value.Valid {
			out = append(out, r.Value.String)
		}
	}
	return out
}

func inPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
