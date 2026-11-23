package misc

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	fmMaxDepth      = 20
	fmMaxNameLength = 180
)

var fmReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// fmGuard confines every user supplied path to the file-manager root.
type fmGuard struct {
	root string
}

func newFMGuard(root string) (*fmGuard, error) {
	if err := os.MkdirAll(root, 0o775); err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		real = root
	}
	return &fmGuard{root: filepath.Clean(real)}, nil
}

func (g *fmGuard) normalize(path string) (string, *httpError) {
	if strings.ContainsRune(path, '\x00') {
		return "", fail(http.StatusUnprocessableEntity, "Path tidak valid.")
	}
	path = strings.ReplaceAll(path, `\`, "/")
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	if strings.HasPrefix(path, "/") || (len(path) >= 2 && path[1] == ':' && isASCIILetter(path[0])) {
		return "", fail(http.StatusUnprocessableEntity, "Path tidak valid.")
	}
	segments := make([]string, 0, 8)
	for _, seg := range strings.Split(path, "/") {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", fail(http.StatusUnprocessableEntity, "Path tidak valid.")
		}
		segments = append(segments, seg)
	}
	if len(segments) > fmMaxDepth {
		return "", fail(http.StatusUnprocessableEntity, "Struktur folder terlalu dalam.")
	}
	return strings.Join(segments, "/"), nil
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func (g *fmGuard) assertName(name string) (string, *httpError) {
	name = strings.TrimSpace(strings.ToValidUTF8(name, ""))
	if name == "" || name == "." || name == ".." {
		return "", fail(http.StatusUnprocessableEntity, "Nama tidak boleh kosong.")
	}
	if utf8.RuneCountInString(name) > fmMaxNameLength {
		return "", fail(http.StatusUnprocessableEntity, "Nama terlalu panjang (maksimal 180 karakter).")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", fail(http.StatusUnprocessableEntity, "Nama mengandung karakter kontrol.")
		}
	}
	if strings.ContainsAny(name, `<>:"|?*/\`) {
		return "", fail(http.StatusUnprocessableEntity, `Nama tidak boleh mengandung karakter < > : " | ? * / \`)
	}
	if strings.HasPrefix(name, ".") {
		return "", fail(http.StatusUnprocessableEntity, "Nama tidak boleh diawali titik.")
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return "", fail(http.StatusUnprocessableEntity, "Nama tidak boleh diakhiri spasi atau titik.")
	}
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if fmReservedNames[strings.ToUpper(base)] {
		return "", fail(http.StatusUnprocessableEntity, "Nama tersebut dicadangkan oleh sistem.")
	}
	return name, nil
}

// abs resolves a relative path. mustExist controls whether the leaf has to
// exist; in both cases containment inside the root is enforced.
func (g *fmGuard) abs(rel string, mustExist bool) (string, *httpError) {
	rel, herr := g.normalize(rel)
	if herr != nil {
		return "", herr
	}
	if herr := g.assertNoSymlink(rel); herr != nil {
		return "", herr
	}
	abs := g.root
	if rel != "" {
		abs = filepath.Join(g.root, filepath.FromSlash(rel))
	}
	canonicalTarget := abs
	if !mustExist && rel != "" {
		canonicalTarget = filepath.Dir(abs)
	}
	canon, err := filepath.EvalSymlinks(canonicalTarget)
	if err != nil {
		if mustExist {
			return "", fail(http.StatusNotFound, "Berkas atau folder tidak ditemukan.")
		}
		return "", fail(http.StatusNotFound, "Berkas atau folder tidak ditemukan.")
	}
	canon = filepath.Clean(canon)
	if !g.insideAbs(canon) {
		return "", fail(http.StatusUnprocessableEntity, "Path tidak valid.")
	}
	if info, err := os.Lstat(abs); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fail(http.StatusUnprocessableEntity, "Path tidak valid.")
	}
	return abs, nil
}

func (g *fmGuard) insideAbs(abs string) bool {
	root := strings.ToLower(filepath.Clean(g.root))
	target := strings.ToLower(filepath.Clean(abs))
	sep := string(filepath.Separator)
	return target == root || strings.HasPrefix(target+sep, root+sep)
}

func (g *fmGuard) assertNoSymlink(rel string) *httpError {
	if rel == "" {
		return nil
	}
	current := g.root
	for _, seg := range strings.Split(rel, "/") {
		current = filepath.Join(current, seg)
		info, err := os.Lstat(current)
		if err != nil {
			break
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fail(http.StatusUnprocessableEntity, "Path tidak valid.")
		}
	}
	return nil
}

// isInside reports whether child is inside (or equals) parent, comparing the
// normalized relative paths used by the API.
func (g *fmGuard) isInside(child, parent string) bool {
	child = strings.Trim(g.normalizeNoErr(child), "/")
	parent = strings.Trim(g.normalizeNoErr(parent), "/")
	if parent == "" {
		return child != ""
	}
	return child == parent || strings.HasPrefix(child, parent+"/")
}

func (g *fmGuard) normalizeNoErr(path string) string {
	out, err := g.normalize(path)
	if err != nil {
		return ""
	}
	return out
}

func (g *fmGuard) relative(abs string) string {
	rel, err := filepath.Rel(g.root, abs)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (g *fmGuard) join(base, name string) string {
	if base == "" {
		return name
	}
	return base + "/" + name
}

func (g *fmGuard) parent(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[:i]
	}
	return ""
}

func toValidUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return strings.ToValidUTF8(s, "")
}
