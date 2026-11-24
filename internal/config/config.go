package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// FileManagerDir is the single source of truth for the File Manager root.
//
// The File Manager itself and every feature that reads its files (e.g. "Update
// dari file" on the salary period board) must resolve the folder through this
// function. Deriving it independently from StorageDir pointed the period import
// at a different folder, so uploads and deletes in File Manager had no effect
// there while stale copies elsewhere kept being read.
func FileManagerDir() string {
	if v := os.Getenv("FILE_MANAGER_DIR"); v != "" {
		return filepath.Clean(v)
	}
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	return filepath.Join(wd, "storage", "file-manager")
}

type Config struct {
	Port       string
	DSN        string
	WebDir     string
	StorageDir string
	Env        string
	Timezone   string
}

func Load() Config {
	loadDotEnv(".env")
	return Config{
		Port:       env("APP_PORT", "8090"),
		DSN:        env("DATABASE_DSN", "root:@tcp(127.0.0.1:3306)/hris_go?charset=utf8mb4&parseTime=True&loc=Local"),
		WebDir:     env("WEB_DIR", "./web/dist"),
		StorageDir: env("STORAGE_DIR", ""),
		Env:        env("APP_ENV", "local"),
		Timezone:   env("APP_TIMEZONE", "Asia/Jakarta"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}
