package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Mapper maps a validated relative archive path to a relative extraction
// path. Returning keep=false skips the entry.
type Mapper func(rel string) (destRel string, keep bool)

// ExtractZipMapped extracts a zip archive using a caller-provided path
// mapper. Paths are validated before the mapper is invoked.
func ExtractZipMapped(archivePath, destDir string, symlinks SymlinkPolicy, limits Limits, mapper Mapper) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return archiveError(err)
	}
	root, err := os.OpenRoot(destDir)
	if err != nil {
		return archiveError(err)
	}
	defer func() { _ = root.Close() }()
	file, err := zip.OpenReader(archivePath)
	if err != nil {
		return archiveError(err)
	}
	defer func() { _ = file.Close() }()

	budget := newOutputBudget(limits)
	remainingLinkBytes := uint64(maxQueuedLinkBytes)
	pending := make([]pendingLink, 0)
	for index, entry := range file.File {
		rel, ok := ParseEntryRelPath(entry.Name)
		if !ok {
			return archivePathError("archive contains unsafe zip path: %q", entry.Name)
		}
		destRel, keep := mapper(rel)
		if !keep {
			continue
		}
		cleanDest, ok := ParseEntryRelPath(destRel)
		if !ok {
			return archivePathError("mapped destination is unsafe: %q", destRel)
		}
		relPath, err := validateArchiveRelPath(cleanDest)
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
			accounted := size + uint64(len(relPath))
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
			pending = append(pending, pendingLink{path: cleanDest, target: target})
			continue
		}
		isDir := entry.FileInfo().IsDir()
		var mode *uint32
		if perm := entry.Mode().Perm(); perm != 0 {
			mode = new(uint32(perm))
		}
		if err := writeEntry(root, relPath, isDir, reader, mode, entry.UncompressedSize64, budget); err != nil {
			_ = reader.Close()
			return err
		}
		if err := reader.Close(); err != nil {
			return archiveError(err)
		}
	}
	return createQueuedLinks(destDir, pending)
}

// ExtractTarGzMapped extracts a tar.gz archive using a caller-provided path
// mapper. Paths are validated before the mapper is invoked.
func ExtractTarGzMapped(archivePath, destDir string, symlinks SymlinkPolicy, limits Limits, mapper Mapper) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return archiveError(err)
	}
	root, err := os.OpenRoot(destDir)
	if err != nil {
		return archiveError(err)
	}
	defer func() { _ = root.Close() }()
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
		rel, ok := ParseEntryRelPath(header.Name)
		if !ok {
			return archivePathError("archive contains unsafe entry path: %q", header.Name)
		}
		destRel, keep := mapper(rel)
		if !keep {
			continue
		}
		cleanDest, ok := ParseEntryRelPath(destRel)
		if !ok {
			return archivePathError("mapped destination is unsafe: %q", destRel)
		}
		relPath, err := validateArchiveRelPath(cleanDest)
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
			accounted := uint64(len(header.Linkname)) + uint64(len(relPath))
			if accounted > remainingLinkBytes {
				return archivePathError("symlink entries exceed the total link limit")
			}
			remainingLinkBytes -= accounted
			if err := validateLinkTarget(header.Linkname); err != nil {
				return err
			}
			pending = append(pending, pendingLink{path: cleanDest, target: header.Linkname})
		case tar.TypeLink:
			targetRel, ok := ParseEntryRelPath(header.Linkname)
			if !ok {
				return archivePathError("archive contains unsafe hard link target: %q", header.Linkname)
			}
			targetDest, targetKeep := mapper(targetRel)
			if !targetKeep {
				return archivePathError("hard link target was skipped: %q", header.Linkname)
			}
			targetPath, err := validateArchiveRelPath(targetDest)
			if err != nil {
				return err
			}
			if _, exists := extracted[filepath.Clean(targetPath)]; !exists {
				return archivePathError("hard link target has not been extracted: %q", header.Linkname)
			}
			if err := linkOrCopy(root, targetPath, relPath, budget); err != nil {
				return err
			}
			extracted[filepath.Clean(relPath)] = struct{}{}
		case tar.TypeDir, tar.TypeReg, tar.TypeRegA:
			isDir := header.Typeflag == tar.TypeDir
			var mode *uint32
			if header.Mode != 0 {
				mode = new(uint32(header.Mode))
			}
			if err := writeEntry(root, relPath, isDir, reader, mode, uint64(header.Size), budget); err != nil {
				return err
			}
			if !isDir {
				extracted[filepath.Clean(relPath)] = struct{}{}
			}
		default:
			return archivePathError("unsupported tar entry type at %q", header.Name)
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

func linkOrCopy(root *os.Root, source, dest string, budget *outputBudget) error {
	if parent := filepath.Dir(dest); parent != "." {
		if err := root.MkdirAll(parent, 0o755); err != nil {
			return archiveError(err)
		}
	}
	if err := root.Link(source, dest); err == nil {
		return nil
	}
	info, err := root.Stat(source)
	if err != nil {
		return archiveError(err)
	}
	file, err := root.Open(source)
	if err != nil {
		return archiveError(err)
	}
	defer func() { _ = file.Close() }()
	var mode *uint32
	if info.Mode().Perm() != 0 {
		mode = new(uint32(info.Mode().Perm()))
	}
	return writeEntry(root, dest, false, file, mode, uint64(info.Size()), budget)
}
