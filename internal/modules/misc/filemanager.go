package misc

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
)

const (
	fmDefaultPerPage = 25
	fmMaxUploadFiles = 50
	fmMaxUploadKB    = 20480
	fmMaxPreviewSize = 10 * 1024 * 1024
	fmMaxExcelSize   = 10 * 1024 * 1024
	fmExcelMaxRows   = 200
	fmExcelMaxCols   = 30
	fmExcelMaxSheets = 15
	fmScanLimit      = 5000
	fmTreeNodeLimit  = 2000
)

// --- browse ---------------------------------------------------------------

func (h *handler) fmBrowse(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	typ := fmNormalizeType(r.URL.Query().Get("type"))
	page := httpx.QueryInt(r, "page", 1)
	perPage := httpx.QueryInt(r, "per_page", fmDefaultPerPage)
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = fmDefaultPerPage
	}
	if perPage > 200 {
		perPage = 200
	}

	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	rel, herr := g.normalize(path)
	if herr != nil {
		herr.write(w)
		return
	}
	abs, herr := g.abs(rel, false)
	if herr != nil {
		herr.write(w)
		return
	}
	info, statErr := os.Stat(abs)
	if statErr != nil || !info.IsDir() {
		httpx.Err(w, http.StatusUnprocessableEntity, "Bukan sebuah folder.")
		return
	}

	var folderPaths, filePaths []string
	truncated := false
	if search != "" {
		folderPaths, filePaths, truncated = fmSearch(abs, g, search, typ)
	} else {
		entries, readErr := os.ReadDir(abs)
		if readErr != nil {
			httpx.Err(w, http.StatusUnprocessableEntity, "Bukan sebuah folder.")
			return
		}
		for _, e := range entries {
			if e.Type()&os.ModeSymlink != 0 {
				continue
			}
			if e.IsDir() {
				folderPaths = append(folderPaths, filepath.ToSlash(filepath.Join(relPath(rel), e.Name())))
			} else if e.Type().IsRegular() {
				filePaths = append(filePaths, filepath.ToSlash(filepath.Join(relPath(rel), e.Name())))
			}
		}
	}

	folders := make([]httpx.H, 0, len(folderPaths))
	for _, relative := range folderPaths {
		absolute := g.absFromRelative(relative)
		fi, e := os.Lstat(absolute)
		if e != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
			continue
		}
		folders = append(folders, fmDescribeFolder(g, relative, absolute))
	}
	files := make([]httpx.H, 0, len(filePaths))
	for _, relative := range filePaths {
		absolute := g.absFromRelative(relative)
		fi, e := os.Lstat(absolute)
		if e != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			continue
		}
		files = append(files, fmDescribeFile(relative, absolute, fi))
	}
	sort.SliceStable(folders, func(i, j int) bool {
		return naturalLess(folders[i]["name"].(string), folders[j]["name"].(string))
	})
	sort.SliceStable(files, func(i, j int) bool {
		return naturalLess(files[i]["name"].(string), files[j]["name"].(string))
	})

	total := len(files)
	lastPage := 1
	if total > 0 {
		lastPage = (total + perPage - 1) / perPage
	}
	if page > lastPage {
		page = lastPage
	}
	start := (page - 1) * perPage
	end := start + perPage
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	pageFiles := files[start:end]

	httpx.JSON(w, http.StatusOK, httpx.H{
		"data":        pageFiles,
		"folders":     folders,
		"breadcrumbs": fmBreadcrumbs(g, rel),
		"meta": httpx.H{
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
		},
		"truncated": truncated,
	})
}

func relPath(rel string) string {
	if rel == "" {
		return ""
	}
	return filepath.FromSlash(rel)
}

func (g *fmGuard) absFromRelative(relative string) string {
	if relative == "" {
		return g.root
	}
	return filepath.Join(g.root, filepath.FromSlash(relative))
}

func fmSearch(base string, g *fmGuard, search, typ string) ([]string, []string, bool) {
	var folders, files []string
	visited := 0
	truncated := false
	needle := strings.ToLower(search)
	_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == base {
			return nil
		}
		visited++
		if visited > fmScanLimit {
			truncated = true
			return fs.SkipAll
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		relative := g.relative(path)
		if relative == "" {
			return nil
		}
		name := d.Name()
		matches := strings.Contains(strings.ToLower(toValidUTF8(name)), needle)
		if d.IsDir() {
			if typ == "" && matches {
				folders = append(folders, relative)
			}
			return nil
		}
		if !d.Type().IsRegular() || !matches {
			return nil
		}
		if typ != "" && fmCategory(name) != typ {
			return nil
		}
		files = append(files, relative)
		return nil
	})
	return folders, files, truncated
}

func fmDescribeFile(relative, absolute string, fi os.FileInfo) httpx.H {
	size := fi.Size()
	modified := any(nil)
	if !fi.ModTime().IsZero() {
		modified = fi.ModTime().Format(time.RFC3339)
	}
	return httpx.H{
		"type":         "file",
		"name":         toValidUTF8(filepath.Base(relative)),
		"path":         relative,
		"size":         size,
		"size_human":   humanSize(size),
		"ext":          fmExt(filepath.Base(relative)),
		"category":     fmCategory(filepath.Base(relative)),
		"icon":         fmIcon(filepath.Base(relative)),
		"preview_kind": fmPreviewKind(filepath.Base(relative)),
		"modified_at":  modified,
	}
}

func fmDescribeFolder(g *fmGuard, relative, absolute string) httpx.H {
	modified := any(nil)
	count := 0
	if entries, err := os.ReadDir(absolute); err == nil {
		count = len(entries)
	}
	if fi, err := os.Stat(absolute); err == nil && !fi.ModTime().IsZero() {
		modified = fi.ModTime().Format(time.RFC3339)
	}
	return httpx.H{
		"type":        "folder",
		"name":        toValidUTF8(filepath.Base(filepath.FromSlash(relative))),
		"path":        relative,
		"item_count":  count,
		"modified_at": modified,
	}
}

func fmBreadcrumbs(g *fmGuard, path string) []httpx.H {
	crumbs := []httpx.H{{"name": "Beranda", "path": ""}}
	if path == "" {
		return crumbs
	}
	acc := ""
	for _, seg := range strings.Split(path, "/") {
		acc = g.join(acc, seg)
		crumbs = append(crumbs, httpx.H{"name": toValidUTF8(seg), "path": acc})
	}
	return crumbs
}

func humanSize(bytes int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	size := float64(bytes)
	unit := 0
	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit++
	}
	if unit == 0 {
		return strconv.FormatInt(bytes, 10) + " B"
	}
	formatted := strconv.FormatFloat(size, 'f', 1, 64)
	if dot := strings.IndexByte(formatted, '.'); dot >= 0 {
		formatted = formatted[:dot] + "," + formatted[dot+1:]
	}
	return formatted + " " + units[unit]
}

// naturalLess compares names with embedded numbers the way strnatcasecmp does.
func naturalLess(a, b string) bool {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	i, j := 0, 0
	for i < len(la) && j < len(lb) {
		ca, cb := la[i], lb[j]
		da, db := ca >= '0' && ca <= '9', cb >= '0' && cb <= '9'
		if da && db {
			si, sj := i, j
			for i < len(la) && la[i] >= '0' && la[i] <= '9' {
				i++
			}
			for j < len(lb) && lb[j] >= '0' && lb[j] <= '9' {
				j++
			}
			na, _ := strconv.ParseUint(strings.TrimLeft(la[si:i], "0"), 10, 64)
			nb, _ := strconv.ParseUint(strings.TrimLeft(lb[sj:j], "0"), 10, 64)
			if na != nb {
				return na < nb
			}
			continue
		}
		if ca != cb {
			return ca < cb
		}
		i++
		j++
	}
	if len(la) != len(lb) {
		return len(la) < len(lb)
	}
	return a < b
}

// --- tree -----------------------------------------------------------------

func (h *handler) fmTree(w http.ResponseWriter, r *http.Request) {
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	exclude := r.URL.Query().Get("exclude")
	excludeRel := ""
	if exclude != "" {
		norm, herr := g.normalize(exclude)
		if herr != nil {
			herr.write(w)
			return
		}
		excludeRel = norm
	}
	nodes := []httpx.H{{"name": "Beranda", "path": "", "depth": 0, "disabled": false}}
	fmWalkTree(g, g.root, "", 0, excludeRel, &nodes)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": nodes})
}

func fmWalkTree(g *fmGuard, dir, relative string, depth int, exclude string, nodes *[]httpx.H) {
	if depth >= fmMaxDepth || len(*nodes) >= fmTreeNodeLimit {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	dirs := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		dirs = append(dirs, e.Name())
	}
	sort.SliceStable(dirs, func(i, j int) bool { return naturalLess(dirs[i], dirs[j]) })
	for _, entry := range dirs {
		childRel := g.join(relative, entry)
		disabled := exclude != "" && g.isInside(childRel, exclude)
		*nodes = append(*nodes, httpx.H{
			"name": toValidUTF8(entry), "path": childRel, "depth": depth + 1, "disabled": disabled,
		})
		if !disabled {
			fmWalkTree(g, filepath.Join(dir, entry), childRel, depth+1, exclude, nodes)
		}
	}
}

// --- mutations ------------------------------------------------------------

func (h *handler) fmCreateFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	parent, herr := g.normalize(req.Path)
	if herr != nil {
		herr.write(w)
		return
	}
	name, herr := g.assertName(req.Name)
	if herr != nil {
		herr.write(w)
		return
	}
	parentAbs, herr := g.abs(parent, false)
	if herr != nil {
		herr.write(w)
		return
	}
	if fi, err := os.Stat(parentAbs); err != nil || !fi.IsDir() {
		httpx.Err(w, http.StatusUnprocessableEntity, "Folder tujuan tidak ditemukan.")
		return
	}
	target := filepath.Join(parentAbs, name)
	if _, err := os.Lstat(target); err == nil {
		httpx.Err(w, http.StatusUnprocessableEntity, fmt.Sprintf(`Sudah ada berkas atau folder bernama "%s" di sini.`, name))
		return
	}
	if err := os.Mkdir(target, 0o775); err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat folder.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Folder berhasil dibuat.",
		"data":    fmDescribeFolder(g, g.join(parent, name), target),
	})
}

func (h *handler) fmRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	path, herr := g.normalize(req.Path)
	if herr != nil {
		herr.write(w)
		return
	}
	if path == "" {
		httpx.Err(w, http.StatusUnprocessableEntity, "Path tidak valid.")
		return
	}
	abs, herr := g.abs(path, true)
	if herr != nil {
		herr.write(w)
		return
	}
	fi, err := os.Lstat(abs)
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Berkas atau folder tidak ditemukan.")
		return
	}
	if fi.IsDir() {
		h.fmRenameFolder(w, g, path, abs, req.Name)
		return
	}
	h.fmRenameFile(w, g, path, abs, req.Name)
}

func (h *handler) fmRenameFolder(w http.ResponseWriter, g *fmGuard, path, abs, newName string) {
	if path == "" {
		httpx.Err(w, http.StatusUnprocessableEntity, "Folder utama tidak bisa diganti nama.")
		return
	}
	name, herr := g.assertName(newName)
	if herr != nil {
		herr.write(w)
		return
	}
	parentRel := g.parent(path)
	parentAbs, herr := g.abs(parentRel, false)
	if herr != nil {
		herr.write(w)
		return
	}
	target := filepath.Join(parentAbs, name)
	if herr := fmMoveOnDisk(abs, target, name); herr != nil {
		herr.write(w)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Nama berhasil diubah.",
		"data":    fmDescribeFolder(g, g.join(parentRel, name), target),
	})
}

func (h *handler) fmRenameFile(w http.ResponseWriter, g *fmGuard, path, abs, newName string) {
	name, herr := g.assertName(newName)
	if herr != nil {
		herr.write(w)
		return
	}
	if fmBlocked(name) {
		httpx.Err(w, http.StatusUnprocessableEntity, "Jenis berkas ini tidak diizinkan.")
		return
	}
	parentRel := g.parent(path)
	parentAbs, herr := g.abs(parentRel, false)
	if herr != nil {
		herr.write(w)
		return
	}
	target := filepath.Join(parentAbs, name)
	if herr := fmMoveOnDisk(abs, target, name); herr != nil {
		herr.write(w)
		return
	}
	fi, err := os.Lstat(target)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal mengganti nama.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Nama berhasil diubah.",
		"data":    fmDescribeFile(g.join(parentRel, name), target, fi),
	})
}

func fmMoveOnDisk(source, target, newName string) *httpError {
	sameName := strings.EqualFold(filepath.Base(source), newName)
	if _, err := os.Lstat(target); err == nil && !sameName {
		return fail(http.StatusUnprocessableEntity, fmt.Sprintf(`Sudah ada berkas atau folder bernama "%s" di sini.`, newName))
	}
	if filepath.Base(source) == newName {
		return nil
	}
	if sameName {
		if _, err := os.Lstat(target); err == nil {
			tmp := source + ".fm-rename-" + randomUpper(8)
			if err := os.Rename(source, tmp); err != nil {
				return fail(http.StatusInternalServerError, "Gagal mengganti nama.")
			}
			if err := os.Rename(tmp, target); err != nil {
				_ = os.Rename(tmp, source)
				return fail(http.StatusInternalServerError, "Gagal mengganti nama.")
			}
			return nil
		}
	}
	if err := os.Rename(source, target); err != nil {
		return fail(http.StatusInternalServerError, "Gagal mengganti nama.")
	}
	return nil
}

func (h *handler) fmMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths  []string `json:"paths"`
		Target string   `json:"target"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	if len(req.Paths) == 0 || len(req.Paths) > 100 {
		httpx.Validation(w, map[string][]string{"paths": {"The paths field is required."}})
		return
	}
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	targetRel, herr := g.normalize(req.Target)
	if herr != nil {
		herr.write(w)
		return
	}
	targetAbs, herr := g.abs(targetRel, false)
	if herr != nil {
		herr.write(w)
		return
	}
	if fi, err := os.Stat(targetAbs); err != nil || !fi.IsDir() {
		httpx.Err(w, http.StatusUnprocessableEntity, "Folder tujuan tidak ditemukan.")
		return
	}
	moved := []httpx.H{}
	for _, raw := range req.Paths {
		source, herr := g.normalize(raw)
		if herr != nil {
			herr.write(w)
			return
		}
		if source == "" {
			httpx.Err(w, http.StatusUnprocessableEntity, "Folder utama tidak bisa dipindahkan.")
			return
		}
		if g.isInside(targetRel, source) {
			httpx.Err(w, http.StatusUnprocessableEntity, "Folder tidak bisa dipindahkan ke dalam dirinya sendiri.")
			return
		}
		sourceAbs, herr := g.abs(source, true)
		if herr != nil {
			herr.write(w)
			return
		}
		if fmSameDir(filepath.Dir(sourceAbs), targetAbs) {
			continue
		}
		name := filepath.Base(sourceAbs)
		fi, err := os.Stat(sourceAbs)
		if err != nil {
			httpx.Err(w, http.StatusNotFound, "Berkas atau folder tidak ditemukan.")
			return
		}
		if fi.IsDir() {
			dest := filepath.Join(targetAbs, name)
			if _, err := os.Lstat(dest); err == nil {
				httpx.Err(w, http.StatusUnprocessableEntity, fmt.Sprintf(`Sudah ada folder bernama "%s" di folder tujuan.`, name))
				return
			}
			if err := os.Rename(sourceAbs, dest); err != nil {
				httpx.Err(w, http.StatusInternalServerError, "Gagal memindahkan folder.")
				return
			}
			moved = append(moved, fmDescribeFolder(g, g.join(targetRel, name), dest))
			continue
		}
		unique, herr := fmUniqueName(targetAbs, name)
		if herr != nil {
			herr.write(w)
			return
		}
		dest := filepath.Join(targetAbs, unique)
		if err := os.Rename(sourceAbs, dest); err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal memindahkan berkas.")
			return
		}
		if dfi, err := os.Lstat(dest); err == nil {
			moved = append(moved, fmDescribeFile(g.join(targetRel, unique), dest, dfi))
		}
	}
	message := "Tidak ada yang perlu dipindahkan."
	if len(moved) > 0 {
		message = fmt.Sprintf("%d item berhasil dipindahkan.", len(moved))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"message": message, "data": moved})
}

func fmSameDir(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	if err1 != nil || err2 != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(ra), filepath.Clean(rb))
}

func (h *handler) fmDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	if len(req.Paths) == 0 || len(req.Paths) > 100 {
		httpx.Validation(w, map[string][]string{"paths": {"The paths field is required."}})
		return
	}
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	deleted := []httpx.H{}
	for _, raw := range req.Paths {
		path, herr := g.normalize(raw)
		if herr != nil {
			herr.write(w)
			return
		}
		if path == "" {
			httpx.Err(w, http.StatusUnprocessableEntity, "Folder utama tidak bisa dihapus.")
			return
		}
		abs, herr := g.abs(path, true)
		if herr != nil {
			herr.write(w)
			return
		}
		fi, err := os.Lstat(abs)
		if err != nil {
			httpx.Err(w, http.StatusNotFound, "Berkas atau folder tidak ditemukan.")
			return
		}
		if fi.IsDir() {
			if err := fmRemoveDir(abs); err != nil {
				httpx.Err(w, http.StatusInternalServerError, "Sebagian isi folder gagal dihapus.")
				return
			}
		} else if err := os.Remove(abs); err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menghapus berkas.")
			return
		}
		deleted = append(deleted, httpx.H{"path": path, "name": toValidUTF8(filepath.Base(abs))})
	}
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": fmt.Sprintf("%d item berhasil dihapus.", len(deleted)),
		"data":    deleted,
	})
}

func fmRemoveDir(abs string) error {
	var paths []string
	err := filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == abs {
			return nil
		}
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		return err
	}
	// Children first: remove files and symlinks, then directories.
	for i := len(paths) - 1; i >= 0; i-- {
		p := paths[i]
		info, err := os.Lstat(p)
		if err != nil {
			continue
		}
		if info.IsDir() {
			_ = os.Remove(p)
		} else {
			_ = os.Remove(p)
		}
	}
	if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func fmUniqueName(dir, name string) (string, *httpError) {
	if _, err := os.Lstat(filepath.Join(dir, name)); os.IsNotExist(err) {
		return name, nil
	}
	ext := filepath.Ext(name)
	base := name
	if ext != "" {
		base = name[:len(name)-len(ext)]
	}
	for i := 1; i <= 999; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Lstat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return candidate, nil
		}
	}
	return "", fail(http.StatusUnprocessableEntity, "Terlalu banyak berkas dengan nama yang sama di folder ini.")
}

// --- upload ---------------------------------------------------------------

func (h *handler) fmUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas gagal diunggah.")
		return
	}
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	dir, herr := g.normalize(r.FormValue("path"))
	if herr != nil {
		herr.write(w)
		return
	}
	dirAbs, herr := g.abs(dir, false)
	if herr != nil {
		herr.write(w)
		return
	}
	if fi, err := os.Stat(dirAbs); err != nil || !fi.IsDir() {
		httpx.Err(w, http.StatusUnprocessableEntity, "Folder tujuan tidak ditemukan.")
		return
	}
	files := r.MultipartForm.File["files[]"]
	if len(files) == 0 {
		files = r.MultipartForm.File["files"]
	}
	if len(files) == 0 || len(files) > fmMaxUploadFiles {
		httpx.Validation(w, map[string][]string{"files": {"The files field is required."}})
		return
	}
	for _, fh := range files {
		if fh.Size > fmMaxUploadKB*1024 {
			httpx.Validation(w, map[string][]string{"files": {"Ukuran berkas melebihi batas 20 MB."}})
			return
		}
	}

	stored := []httpx.H{}
	errorsList := []httpx.H{}
	for _, fh := range files {
		original := filepath.Base(strings.ReplaceAll(toValidUTF8(fh.Filename), `\`, "/"))
		name, herr := g.assertName(original)
		if herr != nil {
			errorsList = append(errorsList, httpx.H{"name": original, "error": herr.message})
			continue
		}
		if fmBlocked(name) {
			errorsList = append(errorsList, httpx.H{"name": original, "error": "Jenis berkas ini tidak diizinkan."})
			continue
		}
		unique, herr := fmUniqueName(dirAbs, name)
		if herr != nil {
			errorsList = append(errorsList, httpx.H{"name": original, "error": herr.message})
			continue
		}
		src, err := fh.Open()
		if err != nil {
			errorsList = append(errorsList, httpx.H{"name": original, "error": "Berkas gagal diunggah."})
			continue
		}
		dest := filepath.Join(dirAbs, unique)
		out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o664)
		if err != nil {
			src.Close()
			errorsList = append(errorsList, httpx.H{"name": original, "error": "Gagal menyimpan berkas."})
			continue
		}
		_, copyErr := io.Copy(out, src)
		closeErr := out.Close()
		src.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(dest)
			errorsList = append(errorsList, httpx.H{"name": original, "error": "Gagal menyimpan berkas."})
			continue
		}
		if fi, err := os.Lstat(dest); err == nil {
			stored = append(stored, fmDescribeFile(g.join(dir, unique), dest, fi))
		}
	}

	if len(stored) == 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, httpx.H{
			"success": false,
			"message": "Tidak ada berkas yang berhasil diunggah.",
			"errors":  errorsList,
		})
		return
	}
	message := fmt.Sprintf("%d berkas berhasil diunggah.", len(stored))
	if len(errorsList) > 0 {
		message = fmt.Sprintf("%d berkas berhasil diunggah, %d gagal.", len(stored), len(errorsList))
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"success": len(errorsList) == 0,
		"message": message,
		"data":    httpx.H{"stored": stored, "errors": errorsList},
	})
}

// --- download / preview / excel ------------------------------------------

func (h *handler) fmDownload(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	rel, herr := g.normalize(path)
	if herr != nil {
		herr.write(w)
		return
	}
	if rel == "" {
		httpx.Err(w, http.StatusUnprocessableEntity, "Path tidak valid.")
		return
	}
	abs, herr := g.abs(rel, true)
	if herr != nil {
		herr.write(w)
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Berkas tidak ditemukan.")
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		httpx.Err(w, http.StatusNotFound, "Berkas tidak ditemukan.")
		return
	}
	name := filepath.Base(abs)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmDisposition("attachment", name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, fi.ModTime(), f)
}

func (h *handler) fmPreview(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	rel, herr := g.normalize(path)
	if herr != nil {
		herr.write(w)
		return
	}
	if rel == "" {
		httpx.Err(w, http.StatusUnprocessableEntity, "Path tidak valid.")
		return
	}
	abs, herr := g.abs(rel, true)
	if herr != nil {
		herr.write(w)
		return
	}
	fi, err := os.Stat(abs)
	if err != nil || fi.IsDir() {
		httpx.Err(w, http.StatusNotFound, "Berkas tidak ditemukan.")
		return
	}
	if fi.Size() > fmMaxPreviewSize {
		httpx.Err(w, http.StatusRequestEntityTooLarge, "Berkas terlalu besar untuk dipratinjau. Silakan unduh berkasnya.")
		return
	}
	mime, ok := fmInlineMime(abs)
	if !ok {
		httpx.Err(w, http.StatusUnsupportedMediaType, "Pratinjau tidak tersedia untuk jenis berkas ini. Silakan unduh berkasnya.")
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Berkas tidak ditemukan.")
		return
	}
	defer f.Close()
	name := filepath.Base(abs)
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmDisposition("inline", name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	http.ServeContent(w, r, name, fi.ModTime(), f)
}

// fmDisposition builds an attachment/inline header with an ASCII fallback and
// an RFC 5987 UTF-8 filename for names containing non-ASCII characters.
func fmDisposition(kind, name string) string {
	ascii := make([]rune, 0, len(name))
	for _, r := range name {
		if r >= 0x20 && r <= 0x7e && r != '"' && r != '\\' {
			ascii = append(ascii, r)
		}
	}
	fallback := strings.TrimSpace(string(ascii))
	if fallback == "" {
		fallback = "berkas"
	}
	simple := true
	for _, r := range name {
		if r > 0x7e {
			simple = false
			break
		}
	}
	if simple && !strings.ContainsAny(name, `"\`) {
		return fmt.Sprintf(`%s; filename="%s"`, kind, name)
	}
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, kind, fallback, urlPathEscape(name))
}

func urlPathEscape(s string) string {
	const hexChars = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexChars[c>>4])
			b.WriteByte(hexChars[c&0x0f])
		}
	}
	return b.String()
}

func (h *handler) fmExcel(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	sheet := r.URL.Query().Get("sheet")
	g, err := h.fm()
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Folder File Manager tidak dapat dibuka.")
		return
	}
	rel, herr := g.normalize(path)
	if herr != nil {
		herr.write(w)
		return
	}
	if rel == "" {
		httpx.Err(w, http.StatusUnprocessableEntity, "Path tidak valid.")
		return
	}
	abs, herr := g.abs(rel, true)
	if herr != nil {
		herr.write(w)
		return
	}
	fi, err := os.Stat(abs)
	if err != nil || fi.IsDir() {
		httpx.Err(w, http.StatusNotFound, "Berkas tidak ditemukan.")
		return
	}
	name := filepath.Base(abs)
	if !fmIsSpreadsheet(name) {
		httpx.Err(w, http.StatusUnprocessableEntity, "Pratinjau isi hanya tersedia untuk berkas Excel (.xlsx/.xls).")
		return
	}
	if fi.Size() > fmMaxExcelSize {
		httpx.Err(w, http.StatusUnprocessableEntity, "Berkas terlalu besar untuk dibaca isinya.")
		return
	}
	data, xerr := fmReadExcel(abs, sheet)
	if xerr != nil {
		httpx.Err(w, http.StatusUnprocessableEntity, xerr.message)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": data})
}
