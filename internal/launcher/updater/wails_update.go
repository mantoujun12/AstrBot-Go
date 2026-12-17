package updater

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/wailsapp/wails/v3/pkg/application"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	launcherNet "github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/notify"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	wailsProviderName        = "astrbot-manifest"
	releaseArtifactURLKey    = "artifact.url"
	releasePublishedAtKey    = "publishedAt"
	wailsMaxArtifactSize     = maxArtifactSize
	wailsDownloadClientError = "launcher update download failed"
)

// wailsManifestProvider adapts the existing signed latest.json protocol to
// the Wails updater. Verification, staging, archive extraction, and the
// platform swap helper are handled by the Wails updater.
type wailsManifestProvider struct{}

func (wailsManifestProvider) Name() string { return wailsProviderName }

func (wailsManifestProvider) Check(ctx context.Context, req wailsupdater.CheckRequest) (*wailsupdater.Release, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}
	m, art, err := fetchManifestURL(ctx, &cfg, latestManifestURL, req.Platform, req.Arch)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, nil
	}
	latest := strings.TrimPrefix(strings.TrimSpace(m.Version), "v")
	current := strings.TrimPrefix(strings.TrimSpace(req.CurrentVersion), "v")
	if semver.Compare("v"+current, "v"+latest) >= 0 {
		return nil, nil
	}
	return releaseForArtifact(m, art, req.Platform, req.Arch)
}

func (wailsManifestProvider) Download(ctx context.Context, rel *wailsupdater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	if rel == nil || rel.Metadata == nil {
		return errors.New("update release is missing metadata")
	}
	rawURL, _ := rel.Metadata[releaseArtifactURLKey].(string)
	if strings.TrimSpace(rawURL) == "" {
		return errors.New("update release is missing the artifact URL")
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}
	client, err := network.BuildDownloadClientFromConfig(&cfg)
	if err != nil {
		return err
	}
	resp, err := launcherNet.SendGet(ctx, client, rawURL, false)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := launcherNet.EnsureSuccessStatus(resp, func(string) error { return apperr.LauncherUpdate() }); err != nil {
		return err
	}
	return streamArtifact(resp.Body, resp.ContentLength, rel.Artifact.Size, dst, onProgress)
}

func releaseForArtifact(m *manifest, art artifact, platformName, arch string) (*wailsupdater.Release, error) {
	if m == nil {
		return nil, errors.New("update manifest is missing")
	}
	verification, err := artifactVerification(art)
	if err != nil {
		return nil, err
	}
	filename, err := safeArtifactFilename(art)
	if err != nil {
		return nil, err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(m.Version), "v")
	if latest == "" {
		return nil, errors.New("update manifest version is missing")
	}
	metadata := map[string]any{releaseArtifactURLKey: art.URL}
	rel := &wailsupdater.Release{
		Version: latest,
		Channel: m.Channel,
		Name:    m.Name,
		Notes:   m.Notes,
		Artifact: wailsupdater.Artifact{
			Filename: filename,
			Filetype: art.Filetype,
			Size:     art.Size,
			Platform: platformName,
			Arch:     arch,
		},
		Verification: verification,
		Metadata:     metadata,
	}
	if m.PublishedAt != "" {
		metadata[releasePublishedAtKey] = m.PublishedAt
		if parsed, err := time.Parse(time.RFC3339, m.PublishedAt); err == nil {
			rel.PublishedAt = parsed
		}
	}
	return rel, nil
}

func artifactVerification(art artifact) (*wailsupdater.Verification, error) {
	if err := validateArtifactMetadata(art); err != nil {
		return nil, err
	}
	digest, err := decodeB64(strings.TrimSpace(art.Digest))
	if err != nil {
		return nil, errors.New("update artifact digest is invalid")
	}
	signature, err := decodeB64(strings.TrimSpace(art.Signature))
	if err != nil {
		return nil, errors.New("update artifact signature is invalid")
	}
	return &wailsupdater.Verification{
		DigestAlgo:    strings.ToLower(strings.TrimSpace(art.DigestAlgo)),
		Digest:        digest,
		SignatureAlgo: strings.ToLower(strings.TrimSpace(art.SignatureAlgo)),
		Signature:     signature,
	}, nil
}

func infoFromRelease(rel *wailsupdater.Release) Info {
	info := Info{
		Supported:      true,
		Available:      true,
		CurrentVersion: Version,
		LatestVersion:  strings.TrimPrefix(strings.TrimSpace(rel.Version), "v"),
	}
	if rel.Notes != "" {
		notes := rel.Notes
		info.Notes = &notes
	}
	if rel.Metadata != nil {
		if published, ok := rel.Metadata[releasePublishedAtKey].(string); ok && published != "" {
			value := published
			info.PublishedAt = &value
		}
	}
	return info
}

func (s *Service) wailsUpdater() (*wailsupdater.Updater, error) {
	app := application.Get()
	if app == nil || app.Updater == nil {
		return nil, apperr.LauncherUpdate()
	}
	pub, enabled, err := updateSigningKey()
	if err != nil || !enabled {
		return nil, apperr.LauncherUpdate()
	}
	s.wailsOnce.Do(func() {
		s.wailsErr = app.Updater.Init(wailsupdater.Config{
			CurrentVersion: strings.TrimPrefix(strings.TrimSpace(Version), "v"),
			Providers:      []wailsupdater.Provider{wailsManifestProvider{}},
			PublicKey:      append([]byte(nil), pub...),
		})
	})
	if s.wailsErr != nil {
		return nil, s.wailsErr
	}
	return app.Updater, nil
}

func (s *Service) checkWails(ctx context.Context) (Info, error) {
	if !wailsUpdateSupported() {
		return notAvailable(false), nil
	}
	if _, enabled, err := updateSigningKey(); err != nil {
		return Info{}, apperr.LauncherUpdate()
	} else if !enabled {
		return notAvailable(false), nil
	}
	u, err := s.wailsUpdater()
	if err != nil {
		slog.Warn("Launcher updater is unavailable: " + redact.Text(err.Error()))
		return Info{}, apperr.LauncherUpdate()
	}
	rel, err := u.Check(ctx)
	if err != nil {
		slog.Warn("Launcher update check failed: " + redact.Text(err.Error()))
		return Info{}, apperr.LauncherUpdate()
	}
	if rel == nil {
		return notAvailable(true), nil
	}
	info := infoFromRelease(rel)
	notify.NotifyUpdateAvailable(info.LatestVersion)
	return info, nil
}

func (s *Service) downloadWails(ctx context.Context) (Info, error) {
	if !wailsUpdateSupported() {
		return notAvailable(false), nil
	}
	if _, enabled, err := updateSigningKey(); err != nil {
		return Info{}, apperr.LauncherUpdate()
	} else if !enabled {
		return notAvailable(false), nil
	}
	if !s.begin() {
		return Info{}, apperr.LauncherUpdate()
	}
	defer s.finish()
	u, err := s.wailsUpdater()
	if err != nil {
		slog.Warn("Launcher updater is unavailable: " + redact.Text(err.Error()))
		return Info{}, apperr.LauncherUpdate()
	}
	rel, err := u.Check(ctx)
	if err != nil {
		slog.Warn("Launcher update check failed: " + redact.Text(err.Error()))
		return Info{}, apperr.LauncherUpdate()
	}
	if rel == nil {
		return notAvailable(true), nil
	}
	if err := u.DownloadAndInstall(ctx); err != nil {
		slog.Warn(wailsDownloadClientError + ": " + redact.Text(err.Error()))
		return Info{}, apperr.LauncherUpdate()
	}
	return infoFromRelease(rel), nil
}

func (s *Service) installWails() error {
	if !wailsUpdateSupported() {
		return apperr.LauncherUpdate()
	}
	u, err := s.wailsUpdater()
	if err != nil {
		slog.Warn("Launcher updater is unavailable: " + redact.Text(err.Error()))
		return apperr.LauncherUpdate()
	}
	if err := u.Restart(context.Background()); err != nil {
		slog.Warn("Launcher update restart failed: " + redact.Text(err.Error()))
		return apperr.LauncherUpdate()
	}
	return nil
}

// wailsUpdateSupported reports whether the running executable can be safely
// replaced by the Wails updater helper. Linux installs only update as an
// AppImage; macOS only updates a bundled .app. Other non-Windows platforms are
// not supported.
func wailsUpdateSupported() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	switch runtime.GOOS {
	case "linux":
		return appImageFor(exe) != ""
	case "darwin":
		_, ok := macAppBundle(exe)
		return ok
	default:
		return false
	}
}

func appImageFor(exe string) string {
	return appImagePathFor(exe, os.Getenv("APPIMAGE"), os.Getenv("APPDIR"))
}

func appImagePathFor(exe, image, mount string) string {
	if image == "" || mount == "" {
		return ""
	}
	cleanMount := filepath.Clean(mount)
	cleanExe := filepath.Clean(exe)
	if !strings.HasPrefix(cleanExe, cleanMount+string(filepath.Separator)) {
		return ""
	}
	info, err := os.Stat(image)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return image
}

func macAppBundle(exe string) (string, bool) {
	dir := filepath.Clean(exe)
	for {
		if strings.HasSuffix(filepath.Base(dir), ".app") {
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				return dir, true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func streamArtifact(body io.Reader, contentLength, declaredSize int64, dst io.Writer, onProgress func(written, total int64)) error {
	if declaredSize < 0 || declaredSize > wailsMaxArtifactSize {
		return apperr.LauncherUpdate()
	}
	limit := uint64(wailsMaxArtifactSize)
	if declaredSize > 0 && uint64(declaredSize) < limit {
		limit = uint64(declaredSize)
	}
	if contentLength > 0 && uint64(contentLength) > limit {
		return apperr.LauncherUpdate()
	}
	total := declaredSize
	if total <= 0 && contentLength > 0 {
		total = contentLength
	}
	var totalPtr *uint64
	if total > 0 {
		value := uint64(total)
		totalPtr = &value
	}
	start := time.Now()
	lastEmit := time.Time{}
	var downloaded uint64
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
			if _, err := dst.Write(buffer[:n]); err != nil {
				return apperr.Io(err.Error())
			}
			downloaded += uint64(n)
			if onProgress != nil {
				onProgress(int64(downloaded), total)
			}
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
	if onProgress != nil {
		onProgress(int64(downloaded), total)
	}
	if declaredSize > 0 && int64(downloaded) != declaredSize {
		return apperr.LauncherUpdate()
	}
	return nil
}
