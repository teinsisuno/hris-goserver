// Package updater memeriksa, mengunduh, memverifikasi, dan memasang paket
// update hris.exe + web/dist dari server update (format API update-server).
// Lihat docs/sistem-update.md.
package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	PhaseIdle        = "idle"
	PhaseChecking    = "checking"
	PhaseDownloading = "downloading"
	PhaseReady       = "ready"
	PhaseApplying    = "applying"
	PhaseError       = "error"
)

var (
	ErrDisabled = errors.New("fitur update tidak aktif")
	ErrNotReady = errors.New("update belum siap dipasang")
)

type FileInfo struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"download_url"`
}

type ReleaseInfo struct {
	Version     string    `json:"version"`
	Notes       string    `json:"notes"`
	PublishedAt time.Time `json:"published_at"`
	File        FileInfo  `json:"file"`
}

type latestResponse struct {
	App       string       `json:"app"`
	Platform  string       `json:"platform"`
	Current   string       `json:"current"`
	Latest    string       `json:"latest"`
	HasUpdate bool         `json:"has_update"`
	Release   *ReleaseInfo `json:"release"`
}

// Status adalah keadaan updater yang dikirim ke frontend.
type Status struct {
	Enabled        bool       `json:"enabled"`
	CurrentVersion string     `json:"current_version"`
	LatestVersion  string     `json:"latest_version,omitempty"`
	HasUpdate      bool       `json:"has_update"`
	ReleaseNotes   string     `json:"release_notes,omitempty"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`
	Phase          string     `json:"phase"`
	ProgressBytes  int64      `json:"progress_bytes"`
	TotalBytes     int64      `json:"total_bytes"`
	ReadyVersion   string     `json:"ready_version,omitempty"`
	Error          string     `json:"error,omitempty"`
	SQLFiles       []string   `json:"sql_files"`
	CheckedAt      *time.Time `json:"checked_at,omitempty"`
}

type Options struct {
	Enabled        bool
	ServerURL      string
	AppSlug        string
	Platform       string
	APIKey         string
	CurrentVersion string
	Interval       time.Duration
	StagingDir     string
	ExecutablePath string
	WebDir         string
	Restart        func()
	HTTPClient     *http.Client

	// LaunchScript menjalankan skrip PowerShell yang sudah ditulis ke disk.
	// Kosong = default PowerShell (Windows).
	LaunchScript func(scriptPath string) error
}

type Service struct {
	opts Options

	mu            sync.Mutex
	status        Status
	executableAbs string
	webDirAbs     string
	stagingAbs    string
	downloading   bool
	restartDelay  time.Duration
	httpClient    *http.Client
}

func New(opts Options) *Service {
	if opts.AppSlug == "" {
		opts.AppSlug = "hris"
	}
	if opts.Platform == "" {
		opts.Platform = "windows"
	}
	if opts.CurrentVersion == "" {
		opts.CurrentVersion = "0.0.0"
	}
	if opts.StagingDir == "" {
		opts.StagingDir = "./update-staging"
	}
	opts.ServerURL = strings.TrimRight(opts.ServerURL, "/")

	exe := opts.ExecutablePath
	if exe == "" {
		if p, err := os.Executable(); err == nil {
			exe = p
		}
	}
	if abs, err := filepath.Abs(exe); err == nil {
		exe = abs
	}
	webDir := opts.WebDir
	if webDir == "" {
		webDir = filepath.Join(filepath.Dir(exe), "web", "dist")
	} else if !filepath.IsAbs(webDir) {
		if cwd, err := os.Getwd(); err == nil {
			webDir = filepath.Join(cwd, webDir)
		}
	}
	if abs, err := filepath.Abs(webDir); err == nil {
		webDir = abs
	}
	staging, err := filepath.Abs(opts.StagingDir)
	if err != nil {
		staging = opts.StagingDir
	}

	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Minute}
	}

	return &Service{
		opts:          opts,
		executableAbs: exe,
		webDirAbs:     webDir,
		stagingAbs:    staging,
		restartDelay:  700 * time.Millisecond,
		httpClient:    hc,
		status: Status{
			Enabled:        opts.Enabled,
			CurrentVersion: opts.CurrentVersion,
			Phase:          PhaseIdle,
			SQLFiles:       []string{},
		},
	}
}

func (s *Service) copyStatusLocked() Status {
	st := s.status
	st.SQLFiles = append([]string{}, s.status.SQLFiles...)
	if s.status.PublishedAt != nil {
		t := *s.status.PublishedAt
		st.PublishedAt = &t
	}
	if s.status.CheckedAt != nil {
		t := *s.status.CheckedAt
		st.CheckedAt = &t
	}
	return st
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.copyStatusLocked()
}

// Start menjalankan pengecekan berkala di latar belakang sampai ctx selesai.
func (s *Service) Start(ctx context.Context) {
	if !s.opts.Enabled {
		return
	}
	interval := s.opts.Interval
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		s.runCheck(ctx)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runCheck(ctx)
			}
		}
	}()
}

func (s *Service) runCheck(ctx context.Context) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s.CheckNow(cctx)
}

func (s *Service) fetchLatest(ctx context.Context) (*latestResponse, error) {
	u := fmt.Sprintf("%s/api/v1/apps/%s/%s/latest?current=%s",
		s.opts.ServerURL, url.PathEscape(s.opts.AppSlug), url.PathEscape(s.opts.Platform), url.QueryEscape(s.opts.CurrentVersion))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if s.opts.APIKey != "" {
		req.Header.Set("X-API-Key", s.opts.APIKey)
	}
	client := *s.httpClient
	client.Timeout = 30 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server update membalas HTTP %d", resp.StatusCode)
	}
	var out latestResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("respons server update tidak valid: %w", err)
	}
	return &out, nil
}

// CheckNow memeriksa versi terbaru. Bila ada update, unduhan dimulai di latar
// belakang dan Status akan berpindah ke downloading/ready/error.
func (s *Service) CheckNow(ctx context.Context) Status {
	if !s.opts.Enabled {
		return s.Status()
	}

	s.mu.Lock()
	if s.status.Phase == PhaseApplying || s.status.ReadyVersion != "" || s.downloading {
		st := s.copyStatusLocked()
		s.mu.Unlock()
		return st
	}
	s.status.Phase = PhaseChecking
	s.status.Error = ""
	s.mu.Unlock()

	res, err := s.fetchLatest(ctx)
	now := time.Now().UTC()

	s.mu.Lock()
	s.status.CheckedAt = &now
	if err != nil {
		if s.status.ReadyVersion == "" {
			s.status.Phase = PhaseError
			s.status.Error = err.Error()
		}
		st := s.copyStatusLocked()
		s.mu.Unlock()
		return st
	}
	if !res.HasUpdate || res.Release == nil {
		s.status.HasUpdate = false
		s.status.LatestVersion = ""
		s.status.ReleaseNotes = ""
		s.status.PublishedAt = nil
		s.status.SQLFiles = []string{}
		s.status.Phase = PhaseIdle
		s.status.Error = ""
		st := s.copyStatusLocked()
		s.mu.Unlock()
		return st
	}
	rel := *res.Release
	if rel.Version == "" {
		rel.Version = res.Latest
	}
	latest := res.Latest
	if latest == "" {
		latest = rel.Version
	}
	s.status.HasUpdate = true
	s.status.LatestVersion = latest
	s.status.ReleaseNotes = rel.Notes
	if !rel.PublishedAt.IsZero() {
		t := rel.PublishedAt
		s.status.PublishedAt = &t
	} else {
		s.status.PublishedAt = nil
	}
	s.status.SQLFiles = extractSQLFiles(rel.Notes)
	s.status.Phase = PhaseDownloading
	s.status.ProgressBytes = 0
	s.status.TotalBytes = rel.File.Size
	s.status.ReadyVersion = ""
	s.status.Error = ""
	s.downloading = true
	st := s.copyStatusLocked()
	s.mu.Unlock()

	go s.download(rel)
	return st
}

func (s *Service) download(rel ReleaseInfo) {
	err := s.doDownload(rel)
	s.mu.Lock()
	s.downloading = false
	if err != nil {
		s.status.Phase = PhaseError
		s.status.Error = err.Error()
		s.status.ReadyVersion = ""
	} else {
		s.status.Phase = PhaseReady
		s.status.ReadyVersion = rel.Version
		s.status.Error = ""
		if rel.File.Size > 0 {
			s.status.ProgressBytes = rel.File.Size
			s.status.TotalBytes = rel.File.Size
		}
	}
	s.mu.Unlock()
}

func (s *Service) setProgress(done, total int64) {
	s.mu.Lock()
	s.status.ProgressBytes = done
	if total > 0 {
		s.status.TotalBytes = total
	}
	s.mu.Unlock()
}

func (s *Service) doDownload(rel ReleaseInfo) error {
	file := rel.File
	if file.DownloadURL == "" {
		return errors.New("rilis tidak punya download_url")
	}
	if file.SHA256 == "" {
		return errors.New("rilis tidak punya sha256")
	}
	dl := file.DownloadURL
	if !strings.HasPrefix(dl, "http://") && !strings.HasPrefix(dl, "https://") {
		dl = s.opts.ServerURL + "/" + strings.TrimLeft(dl, "/")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dl, nil)
	if err != nil {
		return err
	}
	if s.opts.APIKey != "" {
		req.Header.Set("X-API-Key", s.opts.APIKey)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unduh update membalas HTTP %d", resp.StatusCode)
	}

	if err := os.RemoveAll(s.stagingAbs); err != nil {
		return err
	}
	if err := os.MkdirAll(s.stagingAbs, 0o755); err != nil {
		return err
	}
	tmpPath := filepath.Join(s.stagingAbs, "package.zip.tmp")
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			s.cleanupStaging()
		}
	}()

	body := io.Reader(resp.Body)
	if file.Size > 0 {
		body = io.LimitReader(resp.Body, file.Size+1)
	}
	hasher := sha256.New()
	buf := make([]byte, 64*1024)
	var done int64
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			hasher.Write(buf[:n])
			done += int64(n)
			s.setProgress(done, file.Size)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if file.Size > 0 && done != file.Size {
		return fmt.Errorf("ukuran paket update tidak cocok: dapat %d, mau %d", done, file.Size)
	}
	gotSum := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(gotSum, file.SHA256) {
		return fmt.Errorf("sha256 paket update tidak cocok")
	}

	zipPath := filepath.Join(s.stagingAbs, "package.zip")
	if err := os.Rename(tmpPath, zipPath); err != nil {
		return err
	}
	stagedDir := filepath.Join(s.stagingAbs, "staged")
	if err := os.RemoveAll(stagedDir); err != nil {
		return err
	}
	if err := extractZip(zipPath, stagedDir); err != nil {
		return err
	}
	exeName := filepath.Base(s.executableAbs)
	exePath := filepath.Join(stagedDir, exeName)
	if info, err := os.Stat(exePath); err != nil || info.IsDir() {
		return fmt.Errorf("paket update tidak berisi %s", exeName)
	}
	indexPath := filepath.Join(stagedDir, "web", "dist", "index.html")
	if info, err := os.Stat(indexPath); err != nil || info.IsDir() {
		return errors.New("paket update tidak berisi web/dist/index.html")
	}
	cleanup = false
	return nil
}

func (s *Service) cleanupStaging() {
	os.RemoveAll(s.stagingAbs)
}

var errZipSlip = errors.New("paket update berisi path yang tidak aman")

func extractZip(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("paket update bukan zip valid: %w", err)
	}
	defer zr.Close()
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	for _, f := range zr.File {
		name := f.Name
		if name == "" || strings.ContainsAny(name, "\\:") || strings.HasPrefix(name, "/") {
			return errZipSlip
		}
		cleaned := path.Clean(name)
		if cleaned == "." {
			continue
		}
		if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
			return errZipSlip
		}
		target := filepath.Join(destDir, filepath.FromSlash(cleaned))
		if target != destDir && !strings.HasPrefix(target, destDir+string(filepath.Separator)) {
			return errZipSlip
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return fmt.Errorf("baca zip: %w", err)
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		in.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

// ApplyAndRestart memasang paket yang sudah siap (staged) dengan menjalankan
// skrip PowerShell yang menunggu proses ini keluar, menimpa hris.exe + web/dist,
// lalu menjalankan ulang hris.exe. Setelah skrip dijalankan, Restart dipanggil
// untuk mematikan server.
func (s *Service) ApplyAndRestart() error {
	if !s.opts.Enabled {
		return ErrDisabled
	}
	s.mu.Lock()
	if s.status.Phase != PhaseReady || s.status.ReadyVersion == "" {
		s.mu.Unlock()
		return ErrNotReady
	}
	script := buildApplyScript(os.Getpid(), s.executableAbs, s.webDirAbs, s.stagingAbs, 60*time.Second)
	f, err := os.CreateTemp("", "hris-update-*.ps1")
	if err != nil {
		s.mu.Unlock()
		return err
	}
	scriptPath := f.Name()
	if _, err := f.WriteString(script); err != nil {
		f.Close()
		os.Remove(scriptPath)
		s.mu.Unlock()
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(scriptPath)
		s.mu.Unlock()
		return err
	}
	launch := s.opts.LaunchScript
	if launch == nil {
		launch = defaultLaunchScript
	}
	if err := launch(scriptPath); err != nil {
		os.Remove(scriptPath)
		s.mu.Unlock()
		return fmt.Errorf("jalankan skrip update: %w", err)
	}
	s.status.Phase = PhaseApplying
	delay := s.restartDelay
	restart := s.opts.Restart
	s.mu.Unlock()

	go func() {
		time.Sleep(delay)
		if restart != nil {
			restart()
		}
	}()
	return nil
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func buildApplyScript(pid int, exePath, webDir, stagingDir string, waitTimeout time.Duration) string {
	exeName := filepath.Base(exePath)
	appDir := filepath.Dir(exePath)
	secs := int(waitTimeout.Seconds())
	if secs <= 0 {
		secs = 60
	}
	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Stop'\r\n")
	fmt.Fprintf(&b, "$targetPid = %d\r\n", pid)
	fmt.Fprintf(&b, "$deadline = (Get-Date).AddSeconds(%d)\r\n", secs)
	b.WriteString("while (Get-Process -Id $targetPid -ErrorAction SilentlyContinue) {\r\n")
	b.WriteString("    if ((Get-Date) -gt $deadline) { exit 1 }\r\n")
	b.WriteString("    Start-Sleep -Milliseconds 500\r\n")
	b.WriteString("}\r\n")
	fmt.Fprintf(&b, "$staging = %s\r\n", psQuote(stagingDir))
	fmt.Fprintf(&b, "$staged = Join-Path $staging 'staged'\r\n")
	fmt.Fprintf(&b, "$exePath = %s\r\n", psQuote(exePath))
	fmt.Fprintf(&b, "$webDir = %s\r\n", psQuote(webDir))
	fmt.Fprintf(&b, "$appDir = %s\r\n", psQuote(appDir))
	fmt.Fprintf(&b, "$exeName = %s\r\n", psQuote(exeName))
	b.WriteString("Copy-Item -LiteralPath (Join-Path $staged $exeName) -Destination $exePath -Force\r\n")
	b.WriteString("if (Test-Path -LiteralPath $webDir) { Remove-Item -LiteralPath $webDir -Recurse -Force }\r\n")
	b.WriteString("New-Item -ItemType Directory -Force -Path (Split-Path -Parent $webDir) | Out-Null\r\n")
	b.WriteString("Copy-Item -LiteralPath (Join-Path $staged 'web\\dist') -Destination $webDir -Recurse -Force\r\n")
	b.WriteString("Remove-Item -LiteralPath $staging -Recurse -Force -ErrorAction SilentlyContinue\r\n")
	b.WriteString("Start-Process -FilePath $exePath -WorkingDirectory $appDir\r\n")
	b.WriteString("Remove-Item -LiteralPath $MyInvocation.MyCommand.Path -Force -ErrorAction SilentlyContinue\r\n")
	return b.String()
}

var sqlFileRe = regexp.MustCompile(`[A-Za-z0-9_./\\-]+\.sql\b`)

func extractSQLFiles(notes string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, m := range sqlFileRe.FindAllString(notes, -1) {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}
