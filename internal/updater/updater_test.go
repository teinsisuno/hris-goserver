package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeBundleZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func shaHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

type fakeFeed struct {
	version string
	notes   string
	zip     []byte
	sha     string
}

func newFeedServer(t *testing.T, feed fakeFeed, wantKey string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/apps/hris/windows/latest", func(w http.ResponseWriter, r *http.Request) {
		if wantKey != "" && r.Header.Get("X-API-Key") != wantKey {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("current") != "1.0.0" {
			t.Errorf("current = %q, want 1.0.0", r.URL.Query().Get("current"))
		}
		sum := feed.sha
		if sum == "" {
			sum = shaHex(feed.zip)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"app": "hris", "platform": "windows", "current": "1.0.0",
			"latest": feed.version, "has_update": true,
			"release": map[string]any{
				"version": feed.version, "notes": feed.notes, "published_at": "2026-12-18T07:00:00Z",
				"file": map[string]any{
					"name": "hris-windows-" + feed.version + ".zip", "size": len(feed.zip),
					"sha256": sum, "download_url": "/api/v1/apps/hris/windows/download/" + feed.version,
				},
			},
		})
	})
	mux.HandleFunc("/api/v1/apps/hris/windows/download/"+feed.version, func(w http.ResponseWriter, r *http.Request) {
		if wantKey != "" && r.Header.Get("X-API-Key") != wantKey {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Write(feed.zip)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newTestService(t *testing.T, serverURL string) (*Service, string) {
	t.Helper()
	appDir := t.TempDir()
	opts := Options{
		Enabled:        true,
		ServerURL:      serverURL,
		AppSlug:        "hris",
		Platform:       "windows",
		CurrentVersion: "1.0.0",
		StagingDir:     filepath.Join(appDir, "update-staging"),
		ExecutablePath: filepath.Join(appDir, "hris.exe"),
		WebDir:         filepath.Join(appDir, "web", "dist"),
	}
	return New(opts), appDir
}

func waitPhase(t *testing.T, s *Service, want string) Status {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := s.Status()
		if st.Phase == want {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for phase %q; last status: %+v", want, s.Status())
	return Status{}
}

func validZip(t *testing.T) []byte {
	return makeBundleZip(t, map[string]string{
		"hris.exe":             "new-exe-binary",
		"web/dist/index.html":  "<h1>baru</h1>",
		"web/dist/assets/a.js": "console.log(1)",
	})
}

func TestStatusDisabled(t *testing.T) {
	s := New(Options{Enabled: false, CurrentVersion: "1.0.0"})
	st := s.Status()
	if st.Enabled || st.CurrentVersion != "1.0.0" || st.Phase != PhaseIdle {
		t.Fatalf("unexpected status: %+v", st)
	}
	if err := s.ApplyAndRestart(); !errors.Is(err, ErrDisabled) {
		t.Fatalf("ApplyAndRestart err = %v, want ErrDisabled", err)
	}
}

func TestCheckAndDownloadReady(t *testing.T) {
	zipBytes := validZip(t)
	srv := newFeedServer(t, fakeFeed{
		version: "1.2.0",
		notes:   "Perbaikan absensi.\nMigrasi: scripts/2026-12-18-foo.sql",
		zip:     zipBytes,
	}, "upd_secret")
	s, appDir := newTestService(t, srv.URL)
	s.opts.APIKey = "upd_secret"

	st := s.CheckNow(context.Background())
	if !st.HasUpdate || st.LatestVersion != "1.2.0" {
		t.Fatalf("after CheckNow: %+v", st)
	}
	ready := waitPhase(t, s, PhaseReady)
	if ready.ReadyVersion != "1.2.0" || ready.ProgressBytes != int64(len(zipBytes)) || ready.TotalBytes != int64(len(zipBytes)) {
		t.Fatalf("ready status: %+v", ready)
	}
	if len(ready.SQLFiles) != 1 || ready.SQLFiles[0] != "scripts/2026-12-18-foo.sql" {
		t.Fatalf("sql files = %v", ready.SQLFiles)
	}
	stagedExe := filepath.Join(appDir, "update-staging", "staged", "hris.exe")
	if b, err := os.ReadFile(stagedExe); err != nil || string(b) != "new-exe-binary" {
		t.Fatalf("staged exe: %q, %v", b, err)
	}
	index := filepath.Join(appDir, "update-staging", "staged", "web", "dist", "index.html")
	if b, err := os.ReadFile(index); err != nil || !strings.Contains(string(b), "baru") {
		t.Fatalf("staged web index: %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(appDir, "update-staging", "package.zip.tmp")); !os.IsNotExist(err) {
		t.Fatal("tmp download left behind")
	}
}

func TestCheckNoUpdate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/apps/hris/windows/latest", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"app": "hris", "platform": "windows", "current": "1.0.0",
			"latest": "", "has_update": false, "release": nil,
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s, _ := newTestService(t, srv.URL)
	st := s.CheckNow(context.Background())
	if st.HasUpdate || st.Phase != PhaseIdle || st.ReadyVersion != "" {
		t.Fatalf("unexpected status: %+v", st)
	}
	if st.CheckedAt == nil {
		t.Fatal("checked_at should be set")
	}
}

func TestChecksumMismatch(t *testing.T) {
	zipBytes := validZip(t)
	srv := newFeedServer(t, fakeFeed{version: "1.2.0", zip: zipBytes, sha: shaHex([]byte("salah"))}, "")
	s, appDir := newTestService(t, srv.URL)
	s.CheckNow(context.Background())
	st := waitPhase(t, s, PhaseError)
	if st.Error == "" {
		t.Fatal("expected error message")
	}
	if _, err := os.Stat(filepath.Join(appDir, "update-staging", "staged", "hris.exe")); !os.IsNotExist(err) {
		t.Fatal("staged exe should not exist after checksum failure")
	}
}

func TestZipSlipRejected(t *testing.T) {
	zipBytes := makeBundleZip(t, map[string]string{
		"hris.exe":            "new-exe",
		"web/dist/index.html": "ok",
		"../evil.txt":         "evil",
	})
	srv := newFeedServer(t, fakeFeed{version: "1.2.0", zip: zipBytes}, "")
	s, appDir := newTestService(t, srv.URL)
	s.CheckNow(context.Background())
	st := waitPhase(t, s, PhaseError)
	if st.Error == "" {
		t.Fatal("expected error message")
	}
	if _, err := os.Stat(filepath.Join(appDir, "update-staging", "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("zip slip wrote outside staged dir")
	}
	if _, err := os.Stat(filepath.Join(appDir, "update-staging", "staged", "hris.exe")); !os.IsNotExist(err) {
		t.Fatal("staged dir should be cleaned on zip slip rejection")
	}
}

func TestMissingBundleContents(t *testing.T) {
	zipBytes := makeBundleZip(t, map[string]string{"readme.txt": "bukan paket update"})
	srv := newFeedServer(t, fakeFeed{version: "1.2.0", zip: zipBytes}, "")
	s, _ := newTestService(t, srv.URL)
	s.CheckNow(context.Background())
	st := waitPhase(t, s, PhaseError)
	if !strings.Contains(st.Error, "hris.exe") && !strings.Contains(st.Error, "web/dist") {
		t.Fatalf("error = %q, want bundle content error", st.Error)
	}
}

func TestApplyAndRestart(t *testing.T) {
	zipBytes := validZip(t)
	srv := newFeedServer(t, fakeFeed{version: "1.2.0", zip: zipBytes}, "")
	s, appDir := newTestService(t, srv.URL)

	if err := s.ApplyAndRestart(); !errors.Is(err, ErrNotReady) {
		t.Fatalf("before ready err = %v, want ErrNotReady", err)
	}

	var launchedPath, launchedContent string
	s.opts.LaunchScript = func(path string) error {
		launchedPath = path
		b, _ := os.ReadFile(path)
		launchedContent = string(b)
		return nil
	}
	restarted := make(chan struct{}, 1)
	s.opts.Restart = func() { restarted <- struct{}{} }
	s.restartDelay = 10 * time.Millisecond

	s.CheckNow(context.Background())
	waitPhase(t, s, PhaseReady)
	if err := s.ApplyAndRestart(); err != nil {
		t.Fatalf("ApplyAndRestart: %v", err)
	}
	if s.Status().Phase != PhaseApplying {
		t.Fatalf("phase = %q, want applying", s.Status().Phase)
	}
	select {
	case <-restarted:
	case <-time.After(2 * time.Second):
		t.Fatal("Restart callback not called")
	}
	if launchedPath == "" {
		t.Fatal("launch script not called")
	}
	os.Remove(launchedPath)
	for _, want := range []string{
		"Get-Process -Id ",
		strings.ReplaceAll(filepath.Join(appDir, "update-staging"), "'", "''"),
		"hris.exe",
		filepath.Join(appDir, "web", "dist"),
		"Start-Process",
	} {
		if !strings.Contains(launchedContent, want) {
			t.Errorf("script missing %q:\n%s", want, launchedContent)
		}
	}
}

func TestBuildApplyScriptQuotesAndArgs(t *testing.T) {
	script := buildApplyScript(4321, `C:\My App\hris.exe`, `C:\Web Dir`, `C:\App's\staging`, 25*time.Second)
	for _, want := range []string{
		"$targetPid = 4321",
		"Get-Process -Id $targetPid",
		`'C:\My App\hris.exe'`,
		`'C:\App''s\staging'`,
		"Copy-Item",
		"Start-Process",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q:\n%s", want, script)
		}
	}
}

func TestCheckErrorKeepsExistingReady(t *testing.T) {
	zipBytes := validZip(t)
	srv := newFeedServer(t, fakeFeed{version: "1.2.0", zip: zipBytes}, "")
	s, _ := newTestService(t, srv.URL)
	s.CheckNow(context.Background())
	waitPhase(t, s, PhaseReady)

	// Server mati: check berikutnya tidak boleh menghapus status ready.
	srv.Close()
	s.CheckNow(context.Background())
	st := s.Status()
	if st.Phase != PhaseReady || st.ReadyVersion != "1.2.0" {
		t.Fatalf("ready state lost after failed check: %+v", st)
	}
}
