// Package archive provides safe, bounded extraction for the zip and tar.gz
// archives downloaded by the launcher.
package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// Format identifies a supported archive container.
type Format int

const (
	FormatZip Format = iota
	FormatTarGz
)

// SymlinkPolicy controls whether relative symlinks are allowed.
type SymlinkPolicy int

const (
	RejectSymlinks SymlinkPolicy = iota
	AllowContainedSymlinks
)

// Limits bounds one extraction.
type Limits struct {
	EntryBytes uint64
	TotalBytes uint64
}

// DefaultLimits matches the previous backend's component extraction limits.
func DefaultLimits() Limits {
	return Limits{
		EntryBytes: 4 << 30,
		TotalBytes: 16 << 30,
	}
}

const (
	maxLinkTargetBytes = 4 << 10
	maxQueuedLinkBytes = 8 << 20
)

func archiveError(err error) error {
	if err == nil {
		return nil
	}
	return apperr.Io(err.Error())
}

func archivePathError(format string, args ...any) error {
	return apperr.Io(fmt.Sprintf(format, args...))
}

// ParseEntryRelPath converts an archive entry path to a relative slash path,
// rejecting absolute paths, parent traversal, drive prefixes, and control
// characters.
func ParseEntryRelPath(raw string) (string, bool) {
	for _, r := range raw {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	normalized := strings.ReplaceAll(raw, "\\", "/")
	first, _, _ := strings.Cut(normalized, "/")
	if first == "" || hasWindowsDrivePrefix(normalized) {
		return "", false
	}
	parts := make([]string, 0)
	for _, part := range strings.Split(normalized, "/") {
		switch part {
		case "", ".":
			continue
		case "..":
			return "", false
		default:
			if runtime.GOOS == "windows" && strings.Contains(part, ":") {
				return "", false
			}
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, "/"), true
}

func hasWindowsDrivePrefix(path string) bool {
	if len(path) < 2 || path[1] != ':' {
		return false
	}
	c := path[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func detectCommonTopDir(rawNames []string) string {
	candidate := ""
	hasCandidate := false
	sawNested := false
	valid := true
	for _, raw := range rawNames {
		rel, ok := ParseEntryRelPath(raw)
		if !ok {
			continue
		}
		first, rest, nested := strings.Cut(rel, "/")
		if first == "" {
			valid = false
			continue
		}
		if nested && rest != "" {
			sawNested = true
		}
		if !hasCandidate {
			candidate = first
			hasCandidate = true
		} else if candidate != first {
			valid = false
		}
	}
	if valid && sawNested && hasCandidate {
		return candidate
	}
	return ""
}

func stripCommonTopDir(rel, top string) (string, bool) {
	if top == "" {
		return rel, true
	}
	if rel == top {
		return "", false
	}
	stripped := strings.TrimPrefix(rel, top+"/")
	if stripped == rel || stripped == "" {
		return "", false
	}
	return stripped, true
}

func safeJoin(dest, rel string) (string, error) {
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return "", archivePathError("archive entry escapes destination")
		}
	}
	base, err := filepath.Abs(dest)
	if err != nil {
		return "", archiveError(err)
	}
	base = filepath.Clean(base)
	cleaned := filepath.Join(base, filepath.FromSlash(rel))
	if !strings.HasPrefix(cleaned, base+string(os.PathSeparator)) {
		return "", archivePathError("archive entry escapes destination")
	}
	return cleaned, nil
}

type pendingLink struct {
	path     string
	target   string
	relative string
}

func validateLinkTarget(target string) error {
	if target == "" {
		return archivePathError("symlink target path is empty")
	}
	normalized := strings.ReplaceAll(target, "\\", "/")
	if strings.HasPrefix(normalized, "/") || filepath.IsAbs(target) {
		return archivePathError("absolute symlink targets are not allowed in archives")
	}
	if hasWindowsDrivePrefix(normalized) {
		return archivePathError("symlink target uses unsupported Windows path prefix")
	}
	return nil
}

func createQueuedLinks(dest string, links []pendingLink) error {
	if len(links) == 0 {
		return nil
	}
	base, err := filepath.Abs(dest)
	if err != nil {
		return archiveError(err)
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		return archiveError(err)
	}

	// Reserve every parent directory before installing any link so a link
	// cannot replace an existing entry's parent.
	for _, link := range links {
		targetPath := filepath.Join(dest, filepath.FromSlash(link.path))
		parent := filepath.Dir(targetPath)
		relative, err := filepath.Rel(base, parent)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			return archivePathError("symlink parent escapes destination")
		}
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return archiveError(err)
		}
	}

	for _, link := range links {
		outPath := filepath.Join(dest, filepath.FromSlash(link.path))
		parent := filepath.Dir(outPath)
		targetAbs := filepath.Join(parent, filepath.FromSlash(link.target))
		relativeTarget, err := filepath.Rel(base, filepath.Clean(targetAbs))
		if err != nil || relativeTarget == ".." ||
			strings.HasPrefix(relativeTarget, ".."+string(os.PathSeparator)) ||
			filepath.IsAbs(relativeTarget) {
			return archivePathError("symlink target escapes destination")
		}
		// If the target already exists, canonicalize it to reject jumps
		// through an existing symlink outside the destination.
		if resolved, evalErr := filepath.EvalSymlinks(targetAbs); evalErr == nil {
			resolvedRelative, relErr := filepath.Rel(base, resolved)
			if relErr != nil || resolvedRelative == ".." ||
				strings.HasPrefix(resolvedRelative, ".."+string(os.PathSeparator)) ||
				filepath.IsAbs(resolvedRelative) {
				return archivePathError("symlink target escapes destination")
			}
		}
		relLinkTarget, err := filepath.Rel(parent, targetAbs)
		if err != nil {
			return archiveError(err)
		}
		if err := os.Symlink(relLinkTarget, outPath); err != nil {
			return archivePathError("failed to create symlink at %s: %v", redact.PathName(outPath), err)
		}
	}
	return nil
}

type outputBudget struct {
	entryLimit uint64
	remaining  uint64
}

func newOutputBudget(limits Limits) *outputBudget {
	return &outputBudget{entryLimit: limits.EntryBytes, remaining: limits.TotalBytes}
}

func (b *outputBudget) reserve(size uint64) error {
	if size > b.entryLimit {
		return archivePathError("archive entry exceeds the %d byte limit", b.entryLimit)
	}
	if size > b.remaining {
		return archivePathError("archive exceeds the total expansion limit")
	}
	b.remaining -= size
	return nil
}

func writeEntry(outPath string, isDir bool, reader io.Reader, unixMode *uint32, declaredSize uint64, budget *outputBudget) error {
	if isDir {
		if err := os.MkdirAll(outPath, 0o755); err != nil {
			return archivePathError("failed to create directory %s: %v", redact.PathName(outPath), err)
		}
		return nil
	}
	if err := budget.reserve(declaredSize); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return archivePathError("failed to create directory %s: %v", redact.PathName(filepath.Dir(outPath)), err)
	}
	file, err := os.Create(outPath)
	if err != nil {
		return archiveError(err)
	}
	written, copyErr := io.Copy(file, io.LimitReader(reader, int64(declaredSize)+1))
	closeErr := file.Close()
	if copyErr != nil {
		return archiveError(copyErr)
	}
	if closeErr != nil {
		return archiveError(closeErr)
	}
	if written != int64(declaredSize) {
		return archivePathError("archive entry size mismatch: expected %d bytes, wrote %d bytes", declaredSize, written)
	}
	if runtime.GOOS != "windows" && unixMode != nil {
		_ = os.Chmod(outPath, os.FileMode(*unixMode&0o777))
	}
	return nil
}

func validateZipFile(path string) error {
	file, err := zip.OpenReader(path)
	if err != nil {
		return archivePathError("Zip archive is unreadable or truncated: %v", err)
	}
	defer func() { _ = file.Close() }()
	for index, entry := range file.File {
		reader, err := entry.Open()
		if err != nil {
			return archivePathError("Zip entry %d is unreadable: %v", index, err)
		}
		_ = reader.Close()
	}
	return nil
}

// ValidateZip verifies that a zip archive is structurally readable.
func ValidateZip(path string) error {
	return validateZipFile(path)
}

// ValidateTarGz verifies that a tar.gz archive decompresses and parses to
// the end, including the gzip trailer.
func ValidateTarGz(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return archiveError(err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return archiveError(err)
	}
	reader := tar.NewReader(gz)
	for {
		_, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return archiveError(err)
		}
		if _, err := io.Copy(io.Discard, reader); err != nil {
			return archiveError(err)
		}
	}
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return archiveError(err)
	}
	if err := gz.Close(); err != nil {
		return archiveError(err)
	}
	return nil
}

// ExtractZipFlat extracts a zip archive into destDir, stripping a common
// top-level directory when all entries share one.
func ExtractZipFlat(archivePath, destDir string, symlinks SymlinkPolicy, limits Limits) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return archiveError(err)
	}
	file, err := zip.OpenReader(archivePath)
	if err != nil {
		return archiveError(err)
	}
	defer func() { _ = file.Close() }()

	rawNames := make([]string, 0, len(file.File))
	for _, entry := range file.File {
		if entry.Mode()&os.ModeSymlink != 0 && symlinks == RejectSymlinks {
			return archivePathError("symlinks are not allowed in this archive")
		}
		rawNames = append(rawNames, entry.Name)
	}
	topDir := detectCommonTopDir(rawNames)

	budget := newOutputBudget(limits)
	remainingLinkBytes := uint64(maxQueuedLinkBytes)
	pending := make([]pendingLink, 0)
	for index, entry := range file.File {
		rawName := entry.Name
		rel, ok := ParseEntryRelPath(rawName)
		if !ok {
			return archivePathError("archive contains unsafe zip path: %q", rawName)
		}
		stripped, keep := stripCommonTopDir(rel, topDir)
		if !keep {
			continue
		}
		outPath, err := safeJoin(destDir, stripped)
		if err != nil {
			return err
		}
		reader, err := entry.Open()
		if err != nil {
			return archivePathError("Zip entry %d is unreadable: %v", index, err)
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			if symlinks == RejectSymlinks {
				_ = reader.Close()
				return archivePathError("symlinks are not allowed in this archive")
			}
			size := entry.UncompressedSize64
			if size > maxLinkTargetBytes {
				_ = reader.Close()
				return archivePathError("ZIP symlink target exceeds the %d byte limit", maxLinkTargetBytes)
			}
			accounted := size + uint64(len(outPath))
			if accounted > remainingLinkBytes {
				_ = reader.Close()
				return archivePathError("ZIP symlink entries exceed the total link limit")
			}
			remainingLinkBytes -= accounted
			targetBytes, readErr := io.ReadAll(io.LimitReader(reader, int64(maxLinkTargetBytes)+1))
			_ = reader.Close()
			if readErr != nil {
				return archiveError(readErr)
			}
			if uint64(len(targetBytes)) > maxLinkTargetBytes || uint64(len(targetBytes)) != size {
				return archivePathError("ZIP symlink target exceeds the byte limit or size mismatch")
			}
			target := string(targetBytes)
			if err := validateLinkTarget(target); err != nil {
				return err
			}
			pending = append(pending, pendingLink{path: stripped, target: target})
			continue
		}

		isDir := entry.FileInfo().IsDir()
		var mode *uint32
		if perm := entry.Mode().Perm(); perm != 0 {
			value := uint32(perm)
			mode = &value
		}
		if err := writeEntry(outPath, isDir, reader, mode, entry.UncompressedSize64, budget); err != nil {
			_ = reader.Close()
			return err
		}
		if err := reader.Close(); err != nil {
			return archiveError(err)
		}
	}
	return createQueuedLinks(destDir, pending)
}

// ExtractTarGzFlat extracts a tar.gz archive into destDir, stripping a
// common top-level directory when all entries share one.
func ExtractTarGzFlat(archivePath, destDir string, symlinks SymlinkPolicy, limits Limits) error {
	rawNames, err := tarEntryNames(archivePath)
	if err != nil {
		return err
	}
	topDir := detectCommonTopDir(rawNames)

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return archiveError(err)
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return archiveError(err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return archiveError(err)
	}
	reader := tar.NewReader(gz)
	budget := newOutputBudget(limits)
	pending := make([]pendingLink, 0)
	extracted := make(map[string]struct{})
	remainingLinkBytes := uint64(maxQueuedLinkBytes)

	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return archiveError(err)
		}
		rawName := header.Name
		rel, ok := ParseEntryRelPath(rawName)
		if !ok {
			return archivePathError("archive contains unsafe entry path: %q", rawName)
		}
		stripped, keep := stripCommonTopDir(rel, topDir)
		if !keep {
			continue
		}
		outPath, err := safeJoin(destDir, stripped)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeSymlink:
			if symlinks == RejectSymlinks {
				return archivePathError("symlinks are not allowed in this archive")
			}
			if uint64(len(header.Linkname)) > maxLinkTargetBytes {
				return archivePathError("symlink target exceeds the %d byte limit", maxLinkTargetBytes)
			}
			accounted := uint64(len(header.Linkname)) + uint64(len(outPath))
			if accounted > remainingLinkBytes {
				return archivePathError("symlink entries exceed the total link limit")
			}
			remainingLinkBytes -= accounted
			if err := validateLinkTarget(header.Linkname); err != nil {
				return err
			}
			pending = append(pending, pendingLink{path: stripped, target: header.Linkname})
		case tar.TypeLink:
			if err := extractTarHardLink(destDir, outPath, stripped, header.Linkname, topDir, extracted, budget); err != nil {
				return err
			}
			extracted[filepath.Clean(outPath)] = struct{}{}
		case tar.TypeDir, tar.TypeReg, tar.TypeRegA:
			isDir := header.Typeflag == tar.TypeDir
			var mode *uint32
			if header.Mode != 0 {
				value := uint32(header.Mode)
				mode = &value
			}
			if err := writeEntry(outPath, isDir, reader, mode, uint64(header.Size), budget); err != nil {
				return err
			}
			if !isDir {
				extracted[filepath.Clean(outPath)] = struct{}{}
			}
		default:
			return archivePathError("unsupported tar entry type at %q", rawName)
		}
	}
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return archiveError(err)
	}
	if err := gz.Close(); err != nil {
		return archiveError(err)
	}
	return createQueuedLinks(destDir, pending)
}

func extractTarHardLink(destDir, outPath, stripped, targetName, topDir string, extracted map[string]struct{}, budget *outputBudget) error {
	if err := validateLinkTarget(targetName); err != nil {
		return err
	}
	normalizedTarget := strings.ReplaceAll(targetName, "\\", "/")
	var candidate string
	if targetRel, ok := ParseEntryRelPath(normalizedTarget); ok {
		if mapped, keep := stripCommonTopDir(targetRel, topDir); keep {
			candidate = filepath.Join(destDir, filepath.FromSlash(mapped))
		}
	}
	if candidate == "" {
		candidate = filepath.Join(filepath.Dir(outPath), filepath.FromSlash(normalizedTarget))
	}
	relative, err := filepath.Rel(destDir, filepath.Clean(candidate))
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) || filepath.IsAbs(relative) {
		return archivePathError("hard link target is unsafe")
	}
	candidate = filepath.Clean(candidate)
	if _, ok := extracted[candidate]; !ok {
		return archivePathError("hard link target is unsafe or was not extracted earlier in the archive")
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return archiveError(err)
	}
	if err := os.Link(candidate, outPath); err != nil {
		info, statErr := os.Stat(candidate)
		if statErr != nil {
			return archiveError(statErr)
		}
		source, openErr := os.Open(candidate)
		if openErr != nil {
			return archiveError(openErr)
		}
		defer func() { _ = source.Close() }()
		return writeEntry(outPath, false, source, nil, uint64(info.Size()), budget)
	}
	return nil
}

func tarEntryNames(archivePath string) ([]string, error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return nil, archiveError(err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return nil, archiveError(err)
	}
	defer func() { _ = gz.Close() }()
	reader := tar.NewReader(gz)
	names := make([]string, 0)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, archiveError(err)
		}
		names = append(names, header.Name)
		if _, err := io.Copy(io.Discard, reader); err != nil {
			return nil, archiveError(err)
		}
	}
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return nil, archiveError(err)
	}
	return names, nil
}
