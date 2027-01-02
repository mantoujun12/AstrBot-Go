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
	"net/url"
	"os"
	"os/exec"
	"path"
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
var Version = "1.0.1"

// EmbeddedPublicKey may be set via -ldflags to an ed25519 public key (raw
// base64 or PEM). ASTRBOT_UPDATER_PUBLIC_KEY and <data>/updater.pub override it.
var EmbeddedPublicKey = ""

const (
	latestManifestURL           = "https://github.com/mantoujun12/AstrBot-Go/releases/latest/download/latest.json"
	installersManifestURL       = "https://github.com/mantoujun12/AstrBot-Go/releases/latest/download/windows-installers.json"
	progressEventName           = "launcher-update-progress"
	maxArtifactSize       int64 = 1 << 30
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
	wailsOnce sync.Once
	wailsErr  error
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
		return s.checkWails(ctx)
	}
	_, enabled, err := updateSigningKey()
	if err != nil {
		return Info{}, apperr.LauncherUpdate()
	}
	if !enabled {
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
	s.rememberChecked(info, art, installed)
	return info, nil
}

// rememberChecked records a freshly checked update. When the pending entry
// already holds a verified download for the same artifact, keep its file path
// so a repeated Check does not discard the downloaded update.
func (s *Service) rememberChecked(info Info, art artifact, installed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.pending; p != nil && p.filePath != "" && sameArtifact(p.artifact, art) {
		p.info = info
		p.artifact = art
		p.installed = installed
		return
	}
	s.pending = &pendingUpdate{info: info, artifact: art, installed: installed}
}

func sameArtifact(a, b artifact) bool {
	return strings.EqualFold(strings.TrimSpace(a.DigestAlgo), strings.TrimSpace(b.DigestAlgo)) &&
		strings.TrimSpace(a.Digest) == strings.TrimSpace(b.Digest) &&
		a.Size == b.Size
}

// Download downloads and verifies the pending update with progress events.
func (s *Service) Download(ctx context.Context) (Info, error) {
	if runtime.GOOS != "windows" {
		return s.downloadWails(ctx)
	}
	_, enabled, err := updateSigningKey()
	if err != nil {
		return Info{}, apperr.LauncherUpdate()
	}
	if !enabled {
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
	filePath, err := resolveUpdateDestination(updatesDir, art)
	if err != nil {
		return Info{}, apperr.LauncherUpdate()
	}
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
		return s.installWails()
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

func installerCommand(path string) (*exec.Cmd, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, apperr.LauncherUpdate()
	}
	cmd := exec.Command(path, "/S")
	platform.HideWindow(cmd)
	return cmd, nil
}

func launchInstaller(path string) error {
	cmd, err := installerCommand(path)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return apperr.LauncherUpdate()
	}
	quitAfterStart()
	return nil
}

func quitAfterStart() {
	if quit := applicationQuit(); quit != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			quit()
		}()
	}
}

func applicationQuit() func() {
	app := application.Get()
	if app == nil {
		return nil
	}
	return app.Quit
}

func psSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func portableSwapScript(newExe, currentExe, scriptPath string, pid int) string {
	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
try { Wait-Process -Id %d -Timeout 30 -ErrorAction SilentlyContinue } catch {}
Start-Sleep -Milliseconds 300
$moved = $false
for ($i = 0; $i -lt 40; $i++) {
  try {
    Move-Item -LiteralPath %s -Destination %s -Force
    $moved = $true
    break
  } catch {
    Start-Sleep -Milliseconds 250
  }
}
if ($moved) {
  Start-Process -FilePath %s
}
Remove-Item -LiteralPath %s -Force -ErrorAction SilentlyContinue
`, pid, psSingleQuote(newExe), psSingleQuote(currentExe), psSingleQuote(currentExe), psSingleQuote(scriptPath))
}

func portableSwapCommand(scriptPath string) *exec.Cmd {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath)
	platform.HideWindow(cmd)
	return cmd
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
	scriptFile, err := os.CreateTemp(filepath.Dir(newExe), "portable-swap-*.ps1")
	if err != nil {
		return apperr.LauncherUpdate()
	}
	scriptPath := scriptFile.Name()
	script := portableSwapScript(newExe, current, scriptPath, os.Getpid())
	if _, err := scriptFile.WriteString(script); err != nil {
		_ = scriptFile.Close()
		_ = os.Remove(scriptPath)
		return apperr.LauncherUpdate()
	}
	if err := scriptFile.Close(); err != nil {
		_ = os.Remove(scriptPath)
		return apperr.LauncherUpdate()
	}
	cmd := portableSwapCommand(scriptPath)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return apperr.LauncherUpdate()
	}
	quitAfterStart()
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
	return fetchManifestURL(ctx, cfg, url, runtime.GOOS, runtime.GOARCH)
}

func fetchManifestURL(ctx context.Context, cfg *config.AppConfig, url, platformName, arch string) (*manifest, artifact, error) {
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
	art, ok := pickArtifact(m.Artifacts, platformName, arch)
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
	if _, err := safeArtifactFilename(art); err != nil {
		return nil, artifact{}, apperr.LauncherUpdate()
	}
	if err := validateArtifactMetadata(art); err != nil {
		return nil, artifact{}, apperr.LauncherUpdate()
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
	pub, err := loadPublicKey()
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return apperr.LauncherUpdate()
	}
	if err := validateArtifactMetadata(art); err != nil {
		return apperr.LauncherUpdate()
	}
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
	return saveAndVerifyArtifact(req.Body, req.ContentLength, art, dest, pub, maxArtifactSize)
}

func saveAndVerifyArtifact(body io.Reader, contentLength int64, art artifact, dest string, pub ed25519.PublicKey, hardLimit int64) error {
	if len(pub) != ed25519.PublicKeySize {
		return apperr.LauncherUpdate()
	}
	if err := validateArtifactMetadata(art); err != nil {
		return apperr.LauncherUpdate()
	}
	if hardLimit <= 0 {
		hardLimit = maxArtifactSize
	}
	if art.Size < 0 || art.Size > hardLimit {
		return apperr.LauncherUpdate()
	}
	limit := uint64(hardLimit)
	if art.Size > 0 && uint64(art.Size) < limit {
		limit = uint64(art.Size)
	}
	if contentLength > 0 && uint64(contentLength) > limit {
		return apperr.LauncherUpdate()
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
	var totalPtr *uint64
	if contentLength > 0 {
		t := uint64(contentLength)
		totalPtr = &t
	}
	var downloaded uint64
	start := time.Now()
	lastEmit := time.Time{}
	buffer := make([]byte, 32*1024)
	for {
		remaining := limit - downloaded
		readSize := len(buffer)
		if remaining < uint64(readSize) {
			readSize = int(remaining) + 1
		}
		n, readErr := body.Read(buffer[:readSize])
		if n > 0 {
			if uint64(n) > remaining {
				return apperr.LauncherUpdate()
			}
			if _, err := file.Write(buffer[:n]); err != nil {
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
			return apperr.LauncherUpdate()
		}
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
	if err := verifyDownloadedArtifact(art, pub, sha256Hash.Sum(nil), sha512Hash.Sum(nil)); err != nil {
		return apperr.LauncherUpdate()
	}
	_ = os.Remove(dest)
	if err := os.Rename(tempPath, dest); err != nil {
		return apperr.Io(err.Error())
	}
	_ = os.Remove(tempPath)
	return nil
}

func validateArtifactMetadata(art artifact) error {
	if strings.TrimSpace(art.Digest) == "" {
		return errors.New("update artifact digest is missing")
	}
	switch strings.ToLower(strings.TrimSpace(art.DigestAlgo)) {
	case "", "sha256", "sha512":
	default:
		return errors.New("unsupported update artifact digest algorithm")
	}
	if strings.TrimSpace(art.Signature) == "" {
		return errors.New("update artifact signature is missing")
	}
	switch strings.ToLower(strings.TrimSpace(art.SignatureAlgo)) {
	case "ed25519", "ed25519ph":
	default:
		return errors.New("unsupported update artifact signature algorithm")
	}
	return nil
}

func verifyDownloadedArtifact(art artifact, pub ed25519.PublicKey, sha256Sum, sha512Sum []byte) error {
	if len(pub) != ed25519.PublicKeySize {
		return errors.New("updater public key is missing")
	}
	if err := validateArtifactMetadata(art); err != nil {
		return err
	}
	expected, err := decodeB64(strings.TrimSpace(art.Digest))
	if err != nil {
		return err
	}
	actual := sha256Sum
	switch strings.ToLower(strings.TrimSpace(art.DigestAlgo)) {
	case "sha512":
		actual = sha512Sum
	case "", "sha256":
	default:
		return errors.New("unsupported update artifact digest algorithm")
	}
	if subtle.ConstantTimeCompare(actual, expected) != 1 {
		return errors.New("update artifact digest mismatch")
	}
	sig, err := decodeB64(strings.TrimSpace(art.Signature))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("invalid update artifact signature encoding")
	}
	switch strings.ToLower(strings.TrimSpace(art.SignatureAlgo)) {
	case "ed25519ph":
		digest := sha512Sum
		if err := ed25519.VerifyWithOptions(pub, digest, sig, &ed25519.Options{Hash: crypto.SHA512}); err != nil {
			return errors.New("update artifact signature mismatch")
		}
	case "ed25519":
		if !ed25519.Verify(pub, sha256Sum, sig) {
			return errors.New("update artifact signature mismatch")
		}
	default:
		return errors.New("unsupported update artifact signature algorithm")
	}
	return nil
}

func safeArtifactFilename(art artifact) (string, error) {
	name := art.Filename
	if name == "" {
		parsed, err := url.Parse(strings.TrimSpace(art.URL))
		if err != nil || parsed.Path == "" {
			return "", errors.New("update artifact URL has no filename")
		}
		base := path.Base(parsed.EscapedPath())
		if base == "" || base == "." || base == "/" {
			return "", errors.New("update artifact URL has no filename")
		}
		unescaped, err := url.PathUnescape(base)
		if err != nil {
			return "", errors.New("update artifact URL filename is invalid")
		}
		name = unescaped
	}
	if err := validateArtifactFilename(name); err != nil {
		return "", err
	}
	return name, nil
}

func validateArtifactFilename(name string) error {
	if name == "" || name == "." || name == ".." {
		return errors.New("update artifact filename is invalid")
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return errors.New("update artifact filename must be a single basename")
	}
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune(`<>:"|?*`, r) {
			return errors.New("update artifact filename contains invalid characters")
		}
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return errors.New("update artifact filename has a trailing dot or space")
	}
	if isWindowsReservedName(name) {
		return errors.New("update artifact filename is a reserved device name")
	}
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" || filepath.Base(name) != name {
		return errors.New("update artifact filename must be a single basename")
	}
	return nil
}

func isWindowsReservedName(name string) bool {
	base := name
	if idx := strings.IndexByte(base, '.'); idx >= 0 {
		base = base[:idx]
	}
	base = strings.ToUpper(base)
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}

func resolveUpdateDestination(updatesDir string, art artifact) (string, error) {
	name, err := safeArtifactFilename(art)
	if err != nil {
		return "", err
	}
	cleanDir := filepath.Clean(updatesDir)
	dest := filepath.Join(cleanDir, name)
	rel, err := filepath.Rel(cleanDir, dest)
	if err != nil || filepath.IsAbs(rel) || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("update destination escapes updates directory")
	}
	return dest, nil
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

func updateSigningKey() (ed25519.PublicKey, bool, error) {
	pub, err := loadPublicKey()
	if err != nil {
		return nil, false, err
	}
	if len(pub) != ed25519.PublicKeySize {
		return nil, false, nil
	}
	return pub, true, nil
}

func parsePublicKey(raw string) (ed25519.PublicKey, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	if decoded, err := decodeB64(trimmed); err == nil {
		if len(decoded) == ed25519.PublicKeySize {
			return ed25519.PublicKey(decoded), nil
		}
		if pubAny, err := x509.ParsePKIXPublicKey(decoded); err == nil {
			pub, ok := pubAny.(ed25519.PublicKey)
			if !ok {
				return nil, fmt.Errorf("updater public key has wrong type")
			}
			return pub, nil
		}
	}
	if block, _ := pem.Decode([]byte(trimmed)); block != nil {
		if len(block.Bytes) == ed25519.PublicKeySize {
			return ed25519.PublicKey(block.Bytes), nil
		}
		pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		pub, ok := pubAny.(ed25519.PublicKey)
		if !ok {
			return nil, fmt.Errorf("updater public key has wrong type")
		}
		return pub, nil
	}
	return nil, errors.New("invalid updater public key")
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
	return parsePublicKey(raw)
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
