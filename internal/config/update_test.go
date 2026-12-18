package config

import "testing"

func resetUpdateEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"UPDATE_ENABLED", "UPDATE_SERVER_URL", "UPDATE_APP_SLUG", "UPDATE_API_KEY",
		"UPDATE_PLATFORM", "UPDATE_CHECK_INTERVAL_HOURS", "UPDATE_STAGING_DIR",
	} {
		t.Setenv(key, "")
	}
}

func TestUpdateConfigDefaults(t *testing.T) {
	resetUpdateEnv(t)
	cfg := Load()
	if cfg.UpdateEnabled {
		t.Fatal("update should be disabled when UPDATE_SERVER_URL is empty")
	}
	if cfg.UpdateAppSlug != "hris" || cfg.UpdatePlatform != "windows" {
		t.Fatalf("slug/platform = %q/%q", cfg.UpdateAppSlug, cfg.UpdatePlatform)
	}
	if cfg.UpdateCheckIntervalHours != 6 {
		t.Fatalf("interval = %d, want 6", cfg.UpdateCheckIntervalHours)
	}
	if cfg.UpdateStagingDir != "./update-staging" {
		t.Fatalf("staging = %q", cfg.UpdateStagingDir)
	}
}

func TestUpdateConfigEnabledByURL(t *testing.T) {
	resetUpdateEnv(t)
	t.Setenv("UPDATE_SERVER_URL", "https://update.example.com")
	t.Setenv("UPDATE_API_KEY", "upd_secret")
	t.Setenv("UPDATE_CHECK_INTERVAL_HOURS", "12")
	t.Setenv("UPDATE_STAGING_DIR", "D:/staging")
	cfg := Load()
	if !cfg.UpdateEnabled {
		t.Fatal("update should be enabled when UPDATE_SERVER_URL is set")
	}
	if cfg.UpdateServerURL != "https://update.example.com" || cfg.UpdateAPIKey != "upd_secret" {
		t.Fatalf("url/key = %q/%q", cfg.UpdateServerURL, cfg.UpdateAPIKey)
	}
	if cfg.UpdateCheckIntervalHours != 12 || cfg.UpdateStagingDir != "D:/staging" {
		t.Fatalf("interval/staging = %d/%q", cfg.UpdateCheckIntervalHours, cfg.UpdateStagingDir)
	}
}

func TestUpdateConfigExplicitDisable(t *testing.T) {
	resetUpdateEnv(t)
	t.Setenv("UPDATE_SERVER_URL", "https://update.example.com")
	t.Setenv("UPDATE_ENABLED", "0")
	if Load().UpdateEnabled {
		t.Fatal("UPDATE_ENABLED=0 must disable update even when URL is set")
	}
}
