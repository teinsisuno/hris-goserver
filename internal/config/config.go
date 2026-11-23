package config

import (
	"bufio"
	"os"
	"strings"
)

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
