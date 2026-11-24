package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileManagerDirHonoursOverride(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fm")
	t.Setenv("FILE_MANAGER_DIR", dir)

	if got := FileManagerDir(); got != filepath.Clean(dir) {
		t.Fatalf("FileManagerDir() = %q, want %q", got, filepath.Clean(dir))
	}
}

// The File Manager root belongs to the File Manager, not to STORAGE_DIR (which
// points at uploaded documents). Features reading File Manager files must see
// the same folder regardless of STORAGE_DIR.
func TestFileManagerDirIgnoresStorageDir(t *testing.T) {
	t.Setenv("FILE_MANAGER_DIR", "")
	t.Setenv("STORAGE_DIR", filepath.Join(t.TempDir(), "app", "public"))

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wd, "storage", "file-manager")
	if got := FileManagerDir(); got != want {
		t.Fatalf("FileManagerDir() = %q, want %q", got, want)
	}
}
