package config

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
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

	// Fitur update otomatis (opsional). Lihat docs/sistem-update.md.
	UpdateEnabled            bool
	UpdateServerURL          string
	UpdateAppSlug            string
	UpdateAPIKey             string
	UpdatePlatform           string
	UpdateCheckIntervalHours int
	UpdateStagingDir         string
}

func Load() Config {
	loadDotEnv(".env")
	serverURL := strings.TrimRight(strings.TrimSpace(env("UPDATE_SERVER_URL", "")), "/")
	enabled := serverURL != ""
	if raw := strings.TrimSpace(env("UPDATE_ENABLED", "")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			enabled = b && serverURL != ""
		}
	}
	intervalHours := 6
	if raw := strings.TrimSpace(env("UPDATE_CHECK_INTERVAL_HOURS", "")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			intervalHours = n
		}
	}
	return Config{
		Port:                     env("APP_PORT", "8090"),
		DSN:                      env("DATABASE_DSN", buildDSN()),
		WebDir:                   env("WEB_DIR", "./web/dist"),
		StorageDir:               env("STORAGE_DIR", ""),
		Env:                      env("APP_ENV", "local"),
		Timezone:                 env("APP_TIMEZONE", "Asia/Jakarta"),
		UpdateEnabled:            enabled,
		UpdateServerURL:          serverURL,
		UpdateAppSlug:            env("UPDATE_APP_SLUG", "hris"),
		UpdateAPIKey:             env("UPDATE_API_KEY", ""),
		UpdatePlatform:           env("UPDATE_PLATFORM", "windows"),
		UpdateCheckIntervalHours: intervalHours,
		UpdateStagingDir:         env("UPDATE_STAGING_DIR", "./update-staging"),
	}
}

// buildDSN menyusun DSN MySQL dari variabel DB_* di .env. DATABASE_DSN tetap
// didukung sebagai override penuh di Load().
func buildDSN() string {
	cfg := mysql.NewConfig()
	cfg.User = env("DB_USER", "root")
	cfg.Passwd = env("DB_PASSWORD", "")
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(env("DB_HOST", "127.0.0.1"), env("DB_PORT", "3306"))
	cfg.DBName = env("DB_NAME", "hris_go")
	cfg.ParseTime = true
	cfg.Params = map[string]string{
		"charset": "utf8mb4",
		"loc":     "Local",
	}
	return cfg.FormatDSN()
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
