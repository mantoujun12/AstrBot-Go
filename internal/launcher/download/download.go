package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/archive"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

const (
	downloadAttemptsPerURL        = 2
	downloadRetryBackoff          = 750 * time.Millisecond
	progressInterval              = 100 * time.Millisecond
	maxDownloadBytes       uint64 = 2 << 30
)

// ExpectedIntegrity is the publisher-declared size and checksum of a
// download; either check may be absent.
type ExpectedIntegrity struct {
	Size   *uint64
	SHA256 string
}

type integrityFailure struct {
	err *apperr.Error
}

// downloadByteLimit returns the maximum number of bytes a download may
// stream to disk: the publisher-declared size when present, capped by the
// global ceiling.
func downloadByteLimit(integrity *ExpectedIntegrity) uint64 {
	if integrity != nil && integrity.Size != nil && *integrity.Size < maxDownloadBytes {
		return *integrity.Size
	}
	return maxDownloadBytes
}

func (e integrityFailure) Error() string { return e.err.Error() }
func (e integrityFailure) Unwrap() error { return e.err }

func isIntegrityFailure(err error) bool {
	var failure integrityFailure
	return errors.As(err, &failure)
}

// ParseSHA256Sums parses sha256sum-style checksum files into (digest, name)
// pairs, skipping malformed lines.
func ParseSHA256Sums(content string) [][2]string {
	sums := make([][2]string, 0)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		index := strings.IndexFunc(line, unicode.IsSpace)
		if index < 0 {
			continue
		}
		digest := strings.ToLower(strings.TrimSpace(line[:index]))
		name := strings.TrimSpace(line[index:])
		name = strings.TrimSpace(strings.TrimPrefix(name, "*"))
		if len(digest) != 64 || !isHexString(digest) || name == "" {
			continue
		}
		sums = append(sums, [2]string{digest, name})
	}
	return sums
}

func isHexString(value string) bool {
	for _, c := range value {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// SHA256FromSums looks up the published digest for file_name.
func SHA256FromSums(content, fileName string) (string, bool) {
	for _, pair := range ParseSHA256Sums(content) {
		if pair[1] == fileName {
			return pair[0], true
		}
	}
	return "", false
}

// ResolveExpectedSHA256 fetches the published checksum best-effort; a
// missing file or entry returns "" so callers continue with structure checks.
func ResolveExpectedSHA256(ctx context.Context, client *net.Client, checksumURLs []string, fileName string) string {
	if len(checksumURLs) == 0 {
		return ""
	}
	content, ok := fetchChecksumText(ctx, client, checksumURLs)
	if !ok {
		slog.Warn("Checksum file for " + fileName + " is unavailable; continuing with size and structure checks only")
		return ""
	}
	digest, found := SHA256FromSums(content, fileName)
	if !found {
		slog.Warn("Checksum file has no entry for " + fileName + "; continuing with size and structure checks only")
		return ""
	}
	return digest
}

func fetchChecksumText(ctx context.Context, client *net.Client, urls []string) (string, bool) {
	for _, rawURL := range urls {
		resp, err := net.SendGet(ctx, client, rawURL, false)
		if err != nil {
			slog.Warn("Failed to fetch checksum file from " + redact.URLForLog(rawURL) + ": " + redact.Text(err.Error()))
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			slog.Warn("Checksum file request to " + redact.URLForLog(rawURL) + " returned " + resp.Status)
			_ = resp.Body.Close()
			continue
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			slog.Warn("Failed to read checksum file from " + redact.URLForLog(rawURL) + ": " + redact.Text(err.Error()))
			continue
		}
		return string(body), true
	}
	return "", false
}

func sha256FileHex(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hasher := sha256.New()
	buffer := make([]byte, 64*1024)
	for {
		read, err := file.Read(buffer)
		if read > 0 {
			_, _ = hasher.Write(buffer[:read])
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

type downloadOutcome struct {
	downloaded uint64
	total      *uint64
}

// isDownloadCancelled reports whether a failure came from cancelling the
// download, through the context, an apperr.DownloadCancelled error, or the
// shared control state.
func isDownloadCancelled(err error, opts *Options) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}
	var appErr *apperr.Error
	if errors.As(err, &appErr) && appErr.Code() == apperr.CodeDownloadCancelled {
		return true
	}
	return opts != nil && opts.Control != nil && opts.Control.State() == ControlCancelled
}

// DownloadFileWithFallbacks tries each URL with two attempts, verifying
// integrity and structure before atomically replacing dest.
func DownloadFileWithFallbacks(ctx context.Context, client *net.Client, urls []string, dest string, integrity *ExpectedIntegrity, opts *Options) error {
	var lastErr error
	if len(urls) == 0 {
		return apperr.Network(i18n.Current().DownloadNoURLs())
	}
	for index, rawURL := range urls {
		if index > 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			if isDownloadCancelled(nil, opts) {
				return apperr.DownloadCancelled()
			}
			slog.Warn("Retrying download with fallback URL: " + redact.URLForLog(rawURL))
			opts.EmitProgress(0, nil, nil, nil, "downloading", MessageAccelerationFallback)
		}
		for attempt := 1; attempt <= downloadAttemptsPerURL; attempt++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			if isDownloadCancelled(nil, opts) {
				return apperr.DownloadCancelled()
			}
			err := downloadFileVerified(ctx, client, rawURL, dest, integrity, opts)
			if err == nil {
				return nil
			}
			if isDownloadCancelled(err, opts) {
				if errors.Is(err, context.Canceled) {
					return err
				}
				var appErr *apperr.Error
				if errors.As(err, &appErr) && appErr.Code() == apperr.CodeDownloadCancelled {
					return err
				}
				return apperr.DownloadCancelled()
			}
			slog.Warn(fmt.Sprintf("Download failed for %s (attempt %d/%d): %s",
				redact.URLForLog(rawURL), attempt, downloadAttemptsPerURL, redact.Text(err.Error())))
			lastErr = err
			if isIntegrityFailure(err) {
				break
			}
			if attempt < downloadAttemptsPerURL {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(downloadRetryBackoff):
				}
			}
		}
	}
	if lastErr != nil {
		return lastErr
	}
	return apperr.Network(i18n.Current().DownloadNoURLs())
}

// DownloadFileVerified downloads one URL with integrity and structure checks
// before atomically replacing dest.
func DownloadFileVerified(ctx context.Context, client *net.Client, rawURL, dest string, integrity *ExpectedIntegrity, opts *Options) error {
	return downloadFileVerified(ctx, client, rawURL, dest, integrity, opts)
}

func downloadFileVerified(ctx context.Context, client *net.Client, rawURL, dest string, integrity *ExpectedIntegrity, opts *Options) error {
	slog.Debug("Downloading " + redact.URLForLog(rawURL) + " -> " + filepath.Base(dest))
	if parent := filepath.Dir(dest); parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return apperr.Io(err.Error())
		}
	}
	tempPath, file, err := fsops.CreateUniqueSiblingFile(dest, "part")
	if err != nil {
		return apperr.Io(err.Error())
	}
	outcome, downloadErr := downloadFileInner(ctx, client, rawURL, file, integrity, opts)
	closeErr := file.Close()
	if downloadErr != nil {
		_ = os.Remove(tempPath)
		return downloadErr
	}
	if closeErr != nil {
		_ = os.Remove(tempPath)
		return apperr.Io(closeErr.Error())
	}
	if err := finalizeDownloadedFile(tempPath, dest, outcome, integrity); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return nil
}

func downloadFileInner(ctx context.Context, client *net.Client, rawURL string, file *os.File, integrity *ExpectedIntegrity, opts *Options) (downloadOutcome, error) {
	resp, err := net.SendGet(ctx, client, rawURL, false)
	if err != nil {
		return downloadOutcome{}, apperr.Network(redact.Text(err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	if err := net.EnsureSuccessStatus(resp, func(detail string) error { return apperr.Network(detail) }); err != nil {
		return downloadOutcome{}, err
	}

	limit := downloadByteLimit(integrity)
	if resp.ContentLength >= 0 && uint64(resp.ContentLength) > limit {
		return downloadOutcome{}, apperr.Network(i18n.Current().DownloadSizeMismatch(limit, uint64(resp.ContentLength)))
	}

	var total *uint64
	if resp.ContentLength >= 0 {
		value := uint64(resp.ContentLength)
		total = &value
	}
	var downloaded uint64
	now := time.Now()
	lastEmit := now
	lastPercent := uint8(0)
	meter := NewSpeedMeter(now)

	opts.EmitProgress(0, total, Percent0To99(0, total), nil, "downloading", MessageStarting)

	buffer := make([]byte, 32*1024)
	for {
		if opts != nil && opts.Control != nil {
			state := opts.Control.State()
			if state == ControlCancelled {
				opts.EmitProgress(downloaded, total, Percent0To99(downloaded, total), nil, "downloading", MessageCancelled)
				return downloadOutcome{}, apperr.DownloadCancelled()
			}
			if state == ControlPaused {
				opts.EmitProgress(downloaded, total, Percent0To99(downloaded, total), nil, "downloading", MessagePaused)
				if err := opts.Control.WaitForChange(ctx); err != nil {
					return downloadOutcome{}, apperr.DownloadCancelled()
				}
				if opts.Control.State() == ControlRunning {
					opts.EmitProgress(downloaded, total, Percent0To99(downloaded, total), nil, "downloading", MessageResuming)
				}
				continue
			}
		}
		read, readErr := resp.Body.Read(buffer)
		if read > 0 {
			if downloaded+uint64(read) > limit {
				return downloadOutcome{}, apperr.Network(i18n.Current().DownloadSizeMismatch(limit, downloaded+uint64(read)))
			}
			if _, err := file.Write(buffer[:read]); err != nil {
				return downloadOutcome{}, apperr.Io(err.Error())
			}
			downloaded += uint64(read)
			current := time.Now()
			percent := Percent0To99(downloaded, total)
			currentPercent := uint8(0)
			if percent != nil {
				currentPercent = *percent
			}
			if current.Sub(lastEmit) >= progressInterval || currentPercent > lastPercent {
				opts.EmitProgress(downloaded, total, percent, meter.Update(downloaded, current), "downloading", MessageDownloading)
				lastEmit = current
				lastPercent = currentPercent
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return downloadOutcome{}, apperr.Network(redact.Text(readErr.Error()))
		}
	}

	percent := Percent0To99(downloaded, total)
	if percent == nil {
		value := uint8(99)
		percent = &value
	}
	opts.EmitProgress(downloaded, total, percent, meter.Update(downloaded, time.Now()), "downloading", MessageCompleted)
	return downloadOutcome{downloaded: downloaded, total: total}, nil
}

func validateFileLength(path string, expectedTotal *uint64, written uint64) error {
	info, err := os.Stat(path)
	if err != nil {
		return apperr.Network(i18n.Current().DownloadFileInfoFailed(err.Error()))
	}
	actual := uint64(info.Size())
	if actual != written {
		return apperr.Network(i18n.Current().DownloadIncomplete(written, actual))
	}
	if expectedTotal != nil && *expectedTotal != actual {
		return apperr.Network(i18n.Current().DownloadSizeMismatch(*expectedTotal, actual))
	}
	if actual == 0 {
		return apperr.Network(i18n.Current().DownloadEmpty())
	}
	return nil
}

func verifyExpectedIntegrity(path string, written uint64, integrity *ExpectedIntegrity) error {
	if integrity == nil {
		return nil
	}
	if integrity.Size != nil && *integrity.Size != written {
		return integrityFailure{err: apperr.DownloadIntegrity("size", formatBytes(*integrity.Size), formatBytes(written))}
	}
	if integrity.SHA256 != "" {
		actual, err := sha256FileHex(path)
		if err != nil {
			return apperr.Io(err.Error())
		}
		if !strings.EqualFold(actual, integrity.SHA256) {
			return integrityFailure{err: apperr.DownloadIntegrity("sha256", integrity.SHA256, actual)}
		}
	}
	return nil
}

func validateDownloadedArtifact(path, dest string, expectedTotal *uint64, written uint64, integrity *ExpectedIntegrity) error {
	if err := validateFileLength(path, expectedTotal, written); err != nil {
		return err
	}
	if err := verifyExpectedIntegrity(path, written, integrity); err != nil {
		return err
	}
	name := strings.ToLower(filepath.Base(dest))
	locale := i18n.Current()
	switch {
	case strings.HasSuffix(name, ".zip"):
		if err := archive.ValidateZip(path); err != nil {
			return apperr.Network(locale.DownloadInvalidZip(err.Error()))
		}
	case strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz"):
		if err := archive.ValidateTarGz(path); err != nil {
			return apperr.Network(locale.DownloadInvalidTarGz(err.Error()))
		}
	}
	return nil
}

func finalizeDownloadedFile(tempPath, dest string, outcome downloadOutcome, integrity *ExpectedIntegrity) error {
	if err := validateDownloadedArtifact(tempPath, dest, outcome.total, outcome.downloaded, integrity); err != nil {
		return err
	}
	if err := fsops.ReplaceFileAtomically(tempPath, dest); err != nil {
		return apperr.Io(err.Error())
	}
	return nil
}
