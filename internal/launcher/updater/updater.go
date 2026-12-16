// Package updater checks, downloads, verifies, and installs launcher updates
// from the Wails update-manifest protocol with portable and NSIS flows.
package updater

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	launcherNet "github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/notify"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// Version is the launcher version compared against update manifests.
var Version = "0.7.0"

// EmbeddedPublicKey may be set via -ldflags to an ed25519 public key (raw
// base64 or PEM). ASTRBOT_UPDATER_PUBLIC_KEY and <data>/updater.pub override it.
var EmbeddedPublicKey = ""

const (
	latestManifestURL     = "https://github.com/mantoujun12/AstrBot-Go/releases/latest/download/latest.json"
	installersManifestURL = "https://github.com/mantoujun12/AstrBot-Go/releases/latest/download/windows-installers.json"
	progressEventName     = "launcher-update-progress"
)

type Info struct {
	Supported      bool    `json:"supported"`
	Available      bool    `json:"available"`
	CurrentVersion string  `json:"current_version"`
	LatestVersion  string  `json:"latest_version"`
	Notes          *string `json:"notes"`
	PublishedAt    *string `json:"published_at"`
}

type Progress struct {
	Downloaded uint64   `json:"downloaded"`
	Total      *uint64  `json:"total"`
	Progress   *float64 `json:"progress"`
	Speed      *float64 `json:"speed"`
}

type artifact struct {
	URL           string `json:"url"`
	Filename      string `json:"filename"`
	Filetype      string `json:"filetype"`
	Size          int64  `json:"size"`
	Platform      string `json:"platform"`
	Arch          string `json:"arch"`
	DigestAlgo    string `json:"digestAlgo"`
	Digest        string `json:"digest"`
	SignatureAlgo string `json:"signatureAlgo"`
	Signature     string `json:"signature"`
}

type manifest struct {
	SchemaVersion int        `json:"schemaVersion"`
	Version       string     `json:"version"`
	Channel       string     `json:"channel"`
	Name          string     `json:"name"`
	Notes         string     `json:"notes"`
	PublishedAt   string     `json:"publishedAt"`
	Artifacts     []artifact `json:"artifacts"`
}

type pendingUpdate struct {
	info      Info
	artifact  artifact
	filePath  string
	installed bool
}

// Service owns update operations and one pending downloaded update.
type Service struct {
	mu        sync.Mutex
	operating bool
	pending   *pendingUpdate
}

func NewService() *Service { return &Service{} }

func notAvailable(supported bool) Info {
	return Info{Supported: supported, Available: false, CurrentVersion: Version, LatestVersion: Version}
}

func (s *Service) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.operating {
		return false
	}
	s.operating = true
	return true
}

func (s *Service) finish() {
	s.mu.Lock()
	s.operating = false
	s.mu.Unlock()
}

// Check checks the appropriate manifest (portable latest vs installed NSIS).
func (s *Service) Check(ctx context.Context) (Info, error) {
	if runtime.GOOS != "windows" {
		return notAvailable(false), nil
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return Info{}, err
	}
	installed := isInstalledBuild()
	m, art, err := fetchManifestArtifact(ctx, &cfg, installed)
	if err != nil {
		return Info{}, err
	}
	if m == nil {
		return notAvailable(true), nil
	}
	latest := strings.TrimPrefix(strings.TrimSpace(m.Version), "v")
	if semver.Compare("v"+strings.TrimPrefix(Version, "v"), "v"+latest) >= 0 {
		return notAvailable(true), nil
	}
	info := Info{
		Supported:      true,
		Available:      true,
		CurrentVersion: Version,
		LatestVersion:  latest,
	}
	if m.Notes != "" {
		notes := m.Notes
		info.Notes = &notes
	}
	if m.PublishedAt != "" {
		published := m.PublishedAt
		info.PublishedAt = &published
	}
	notify.NotifyUpdateAvailable(latest)
	s.mu.Lock()
	s.pending = &pendingUpdate{info: info, artifact: art, installed: installed}
	s.mu.Unlock()
	return info, nil
}

// Download downloads and verifies the pending update with progress events.
func (s *Service) Download(ctx context.Context) (Info, error) {
	if runtime.GOOS != "windows" {
		return notAvailable(false), nil
	}
	if !s.begin() {
		return Info{}, apperr.LauncherUpdate()
	}
	defer s.finish()
	cfg, err := config.LoadConfig()
	if err != nil {
		return Info{}, err
	}
	installed := isInstalledBuild()
	m, art, err := fetchManifestArtifact(ctx, &cfg, installed)
	if err != nil {
		return Info{}, err
	}
	if m == nil {
		return notAvailable(true), nil
	}
	latest := strings.TrimPrefix(strings.TrimSpace(m.Version), "v")
	if semver.Compare("v"+strings.TrimPrefix(Version, "v"), "v"+latest) >= 0 {
		return notAvailable(true), nil
	}
	info := Info{Supported: true, Available: true, CurrentVersion: Version, LatestVersion: latest}
	if m.Notes != "" {
		n := m.Notes
		info.Notes = &n
	}
	if m.PublishedAt != "" {
		p := m.PublishedAt
		info.PublishedAt = &p
	}
	dataDir, err := paths.DataDir()
	if err != nil {
		return Info{}, err
	}
	updatesDir := filepath.Join(dataDir, "updates")
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		return Info{}, apperr.Io(err.Error())
	}
	fileName := art.Filename
	if fileName == "" {
		fileName = filepath.Base(strings.Split(art.URL, "?")[0])
	}
	filePath := filepath.Join(updatesDir, fileName)
	if err := downloadAndVerify(ctx, &cfg, art, filePath); err != nil {
		_ = os.Remove(filePath)
		slog.Warn("Launcher update download failed: " + redact.Text(err.Error()))
		return Info{}, apperr.LauncherUpdate()
	}
	s.mu.Lock()
	s.pending = &pendingUpdate{info: info, artifact: art, filePath: filePath, installed: installed}
	s.mu.Unlock()
	return info, nil
}

// Install launches the downloaded installer or swaps the portable executable.
func (s *Service) Install() error {
	if runtime.GOOS != "windows" {
		return apperr.LauncherUpdate()
	}
	s.mu.Lock()
	pending := s.pending
	if pending == nil {
		s.mu.Unlock()
		return apperr.LauncherUpdate()
	}
	s.pending = nil
	s.mu.Unlock()
	if pending.installed {
		return launchInstaller(pending.filePath)
	}
	return launchPortableSwap(pending.filePath)
}

func launchInstaller(path string) error {
	if _, err := os.Stat(path); err != nil {
		return apperr.LauncherUpdate()
	}
	cmd := exec.Command("cmd.exe", "/C", "start", "", `"`+path+`"`, "/S")
	platform.HideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return apperr.LauncherUpdate()
	}
	if app := applicationQuit(); app != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			app()
		}()
	}
	return nil
}

func applicationQuit() func() {
	app := application.Get()
	if app == nil {
		return nil
	}
	return app.Quit
}

func launchPortableSwap(newExe string) error {
	current, err := os.Executable()
	if err != nil {
		return apperr.LauncherUpdate()
	}
	if resolved, err := filepath.EvalSymlinks(current); err == nil {
		current = resolved
	}
	if _, err := os.Stat(newExe); err != nil {
		return apperr.LauncherUpdate()
	}
	script := fmt.Sprintf(`ping 127.0.0.1 -n 3 >nul & move /Y "%s" "%s" >nul & start "" "%s"`, newExe, current, current)
	cmd := exec.Command("cmd.exe", "/C", script)
	platform.HideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return apperr.LauncherUpdate()
	}
	if quit := applicationQuit(); quit != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			quit()
		}()
	}
	return nil
}

func isInstalledBuild() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	lower := strings.ToLower(filepath.Clean(exe))
	for _, marker := range []string{`\program files\`, `\program files (x86)\`, `\appdata\local\programs\`} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func fetchManifestArtifact(ctx context.Context, cfg *config.AppConfig, installed bool) (*manifest, artifact, error) {
	url := latestManifestURL
	if installed {
		url = installersManifestURL
	}
	if strings.TrimSpace(cfg.GitHubProxy) != "" {
		url = wrapProxy(cfg.GitHubProxy, url)
	}
	client := network.APIClient()
	resp, err := launcherNet.SendGet(ctx, client, url, false)
	if err != nil {
		return nil, artifact{}, apperr.LauncherUpdate()
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == 404 {
		return nil, artifact{}, nil
	}
	if err := launcherNet.EnsureSuccessStatus(resp, func(detail string) error { return apperr.LauncherUpdate() }); err != nil {
		return nil, artifact{}, err
	}
	var m manifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&m); err != nil {
		return nil, artifact{}, apperr.LauncherUpdate()
	}
	art, ok := pickArtifact(m.Artifacts, runtime.GOOS, runtime.GOARCH)
	if !ok {
		return nil, artifact{}, apperr.LauncherUpdate()
	}
	if strings.TrimSpace(art.URL) == "" {
		if strings.TrimSpace(art.Filename) == "" {
			return nil, artifact{}, apperr.LauncherUpdate()
		}
		base := url
		if idx := strings.LastIndex(base, "/"); idx >= 0 {
			base = base[:idx+1]
		}
		art.URL = base + art.Filename
	}
	if strings.TrimSpace(cfg.GitHubProxy) != "" {
		art.URL = wrapProxy(cfg.GitHubProxy, art.URL)
	}
	return &m, art, nil
}

func pickArtifact(arts []artifact, platformName, arch string) (artifact, bool) {
	p := strings.ToLower(platformName)
	a := strings.ToLower(arch)
	for _, item := range arts {
		if item.Platform != "" && !strings.EqualFold(item.Platform, p) {
			continue
		}
		if item.Arch != "" && !strings.EqualFold(item.Arch, a) {
			continue
		}
		return item, true
	}
	return artifact{}, false
}

func wrapProxy(githubProxy, rawURL string) string {
	trimmed := strings.TrimSpace(githubProxy)
	if trimmed == "" {
		return rawURL
	}
	if !strings.HasSuffix(trimmed, "/") {
		trimmed += "/"
	}
	return trimmed + rawURL
}

func downloadAndVerify(ctx context.Context, cfg *config.AppConfig, art artifact, dest string) error {
	client, err := network.BuildDownloadClientFromConfig(cfg)
	if err != nil {
		return err
	}
	req, err := launcherNet.SendGet(ctx, client, art.URL, false)
	if err != nil {
		return err
	}
	defer func() { _ = req.Body.Close() }()
	if err := launcherNet.EnsureSuccessStatus(req, func(string) error { return apperr.LauncherUpdate() }); err != nil {
		return err
	}
	tempPath, file, err := createSiblingFile(dest)
	if err != nil {
		return err
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(tempPath)
	}()
	sha256Hash := sha256.New()
	sha512Hash := sha512.New()
	total := req.ContentLength
	var totalPtr *uint64
	if total > 0 {
		t := uint64(total)
		totalPtr = &t
	}
	var downloaded uint64
	start := time.Now()
	lastEmit := time.Time{}
	buffer := make([]byte, 32*1024)
	failed := false
	for {
		n, readErr := req.Body.Read(buffer)
		if n > 0 {
			if _, err := file.Write(buffer[:n]); err != nil {
				failed = true
				return apperr.Io(err.Error())
			}
			_, _ = sha256Hash.Write(buffer[:n])
			_, _ = sha512Hash.Write(buffer[:n])
			downloaded += uint64(n)
			now := time.Now()
			if now.Sub(lastEmit) >= 100*time.Millisecond {
				lastEmit = now
				emitProgress(downloaded, totalPtr, false, start)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			failed = true
			return apperr.LauncherUpdate()
		}
	}
	if failed {
		return apperr.LauncherUpdate()
	}
	emitProgress(downloaded, totalPtr, true, start)
	if err := file.Sync(); err != nil {
		return apperr.Io(err.Error())
	}
	if err := file.Close(); err != nil {
		return apperr.Io(err.Error())
	}
	if art.Size > 0 && int64(downloaded) != art.Size {
		return apperr.LauncherUpdate()
	}
	pub, err := loadPublicKey()
	if err != nil || len(pub) == 0 {
		if art.Signature != "" {
			return apperr.LauncherUpdate()
		}
	} else if art.Signature == "" {
		return apperr.LauncherUpdate()
	}
	if art.Digest != "" {
		expected, err := decodeB64(art.Digest)
		if err != nil {
			return apperr.LauncherUpdate()
		}
		algo := strings.ToLower(art.DigestAlgo)
		actual := sha256Hash.Sum(nil)
		if algo == "sha512" {
			actual = sha512Hash.Sum(nil)
		} else if algo != "" && algo != "sha256" {
			return apperr.LauncherUpdate()
		}
		if subtle.ConstantTimeCompare(actual, expected) != 1 {
			return apperr.LauncherUpdate()
		}
	}
	if art.Signature != "" {
		sig, err := decodeB64(art.Signature)
		if err != nil || len(pub) == 0 {
			return apperr.LauncherUpdate()
		}
		switch strings.ToLower(art.SignatureAlgo) {
		case "ed25519ph":
			digest := sha512Hash.Sum(nil)
			if err := ed25519.VerifyWithOptions(pub, digest, sig, &ed25519.Options{Hash: crypto.SHA512}); err != nil {
				return apperr.LauncherUpdate()
			}
		case "ed25519":
			if !ed25519.Verify(pub, sha256Hash.Sum(nil), sig) {
				return apperr.LauncherUpdate()
			}
		default:
			return apperr.LauncherUpdate()
		}
	}
	_ = os.Remove(dest)
	if err := os.Rename(tempPath, dest); err != nil {
		return apperr.Io(err.Error())
	}
	_ = os.Remove(tempPath)
	return nil
}

func createSiblingFile(dest string) (string, *os.File, error) {
	for i := 0; i < 8; i++ {
		candidate := dest + ".part-" + strconv.FormatInt(time.Now().UnixNano()+int64(i), 10)
		file, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			return candidate, file, nil
		}
		if !os.IsExist(err) {
			return "", nil, apperr.Io(err.Error())
		}
	}
	return "", nil, apperr.Io("failed to create update temp file")
}

func emitProgress(downloaded uint64, total *uint64, complete bool, start time.Time) {
	var progress *float64
	if complete {
		v := 100.0
		progress = &v
	} else if total != nil && *total > 0 {
		value := float64(downloaded) / float64(*total) * 100
		if value > 100 {
			value = 100
		}
		progress = &value
	}
	elapsed := time.Since(start).Seconds()
	speed := 0.0
	if elapsed > 0 {
		speed = float64(downloaded) / elapsed
	}
	events.Emit(progressEventName, Progress{Downloaded: downloaded, Total: total, Progress: progress, Speed: &speed})
}

func loadPublicKey() (ed25519.PublicKey, error) {
	raw := strings.TrimSpace(os.Getenv("ASTRBOT_UPDATER_PUBLIC_KEY"))
	if raw == "" {
		raw = strings.TrimSpace(EmbeddedPublicKey)
	}
	if raw == "" {
		if dir, err := paths.DataDir(); err == nil {
			if content, err := os.ReadFile(filepath.Join(dir, "updater.pub")); err == nil {
				raw = strings.TrimSpace(string(content))
			}
		}
	}
	if raw == "" {
		return nil, nil
	}
	decoded, err := decodeB64(raw)
	if err != nil {
		decoded = []byte(raw)
	}
	if len(decoded) == ed25519.PublicKeySize {
		return ed25519.PublicKey(decoded), nil
	}
	if block, _ := pem.Decode(decoded); block != nil {
		decoded = block.Bytes
	}
	pubAny, err := x509.ParsePKIXPublicKey(decoded)
	if err != nil {
		pubAny, err = x509.ParsePKIXPublicKey([]byte(raw))
		if err != nil {
			return nil, err
		}
	}
	pub, ok := pubAny.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("updater public key has wrong type")
	}
	return pub, nil
}

func decodeB64(value string) ([]byte, error) {
	if b, err := base64.RawStdEncoding.DecodeString(value); err == nil {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(value); err == nil {
		return b, nil
	}
	if b, err := hex.DecodeString(value); err == nil {
		return b, nil
	}
	return nil, errors.New("invalid encoding")
}
