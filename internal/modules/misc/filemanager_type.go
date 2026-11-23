package misc

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var fmCategories = []string{"image", "pdf", "spreadsheet", "document", "text", "archive", "other"}

var fmCategoryMap = map[string][]string{
	"image":       {"jpg", "jpeg", "png", "gif", "webp", "bmp", "svg", "tif", "tiff", "ico", "heic", "heif"},
	"pdf":         {"pdf"},
	"spreadsheet": {"xlsx", "xls", "xlsm", "xlsb", "csv", "ods"},
	"document":    {"doc", "docx", "rtf", "odt", "ppt", "pptx", "odp", "pages", "numbers"},
	"text":        {"txt", "log", "md", "json", "xml", "yml", "yaml", "ini", "sql", "conf"},
	"archive":     {"zip", "rar", "7z", "tar", "gz", "bz2", "xz"},
}

var fmBlockedExt = map[string]bool{
	"php": true, "php3": true, "php4": true, "php5": true, "php7": true, "php8": true,
	"phps": true, "phtml": true, "phar": true, "htaccess": true, "htpasswd": true, "ini": true,
	"exe": true, "com": true, "bat": true, "cmd": true, "msi": true, "scr": true, "dll": true,
	"so": true, "jar": true, "vbs": true, "ps1": true, "sh": true, "bash": true, "py": true,
	"rb": true, "pl": true, "cgi": true, "jsp": true, "jspx": true, "asp": true, "aspx": true,
	"ashx": true, "asmx": true,
}

var fmExcelExt = map[string]bool{"xlsx": true, "xls": true, "xlsm": true, "xlsb": true, "ods": true}

var fmInlineRaster = map[string]bool{
	"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true, "image/bmp": true,
}

func fmExt(name string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
}

func fmCategory(name string) string {
	ext := fmExt(name)
	if ext == "" {
		return "other"
	}
	for _, cat := range fmCategories {
		for _, e := range fmCategoryMap[cat] {
			if e == ext {
				return cat
			}
		}
	}
	return "other"
}

func fmNormalizeType(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" || raw == "all" {
		return ""
	}
	for _, cat := range fmCategories {
		if cat == raw {
			return raw
		}
	}
	return ""
}

func fmBlocked(name string) bool { return fmBlockedExt[fmExt(name)] }

func fmIsSpreadsheet(name string) bool { return fmExcelExt[fmExt(name)] }

func fmIcon(name string) string {
	switch fmCategory(name) {
	case "image":
		return "bx bx-image"
	case "pdf":
		return "bx bxs-file-pdf"
	case "spreadsheet":
		return "bx bxs-spreadsheet"
	case "document":
		return "bx bxs-file-doc"
	case "text":
		return "bx bx-file-blank"
	case "archive":
		return "bx bx-archive"
	default:
		return "bx bx-file"
	}
}

func fmPreviewKind(name string) any {
	ext := fmExt(name)
	if ext == "" {
		return nil
	}
	switch {
	case ext == "jpg" || ext == "jpeg" || ext == "png" || ext == "gif" || ext == "webp" || ext == "bmp":
		return "image"
	case ext == "pdf":
		return "pdf"
	case ext == "csv":
		return "text"
	case fmExcelExt[ext]:
		return "excel"
	}
	for _, e := range fmCategoryMap["text"] {
		if e == ext {
			return "text"
		}
	}
	return nil
}

// fmInlineMime sniffs the content. Only raster images, PDF and plain text are
// served inline; everything text-like is forced to text/plain so HTML/SVG can
// never execute in the application origin.
func fmInlineMime(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", false
	}
	mime := http.DetectContentType(buf[:n])
	if fmInlineRaster[mime] {
		return mime, true
	}
	if mime == "application/pdf" {
		return mime, true
	}
	if strings.HasPrefix(mime, "text/") ||
		mime == "application/json" || mime == "application/xml" ||
		mime == "application/x-empty" || mime == "inode/x-empty" {
		return "text/plain; charset=utf-8", true
	}
	return "", false
}
