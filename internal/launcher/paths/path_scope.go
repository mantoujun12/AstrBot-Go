package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrPathOutsideDir reports a target that resolves outside its collection
// root, including through symlinks or junctions.
var ErrPathOutsideDir = errors.New("path escapes destination directory")

// ResolveWithinDir resolves an existing target and verifies that it stays
// inside an existing base directory after canonicalizing both paths.
func ResolveWithinDir(baseDir, target string) (string, error) {
	base, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	absoluteTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absoluteTarget)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(base, resolved)
	if err != nil || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(os.PathSeparator)) ||
		filepath.IsAbs(relative) {
		return "", ErrPathOutsideDir
	}
	return resolved, nil
}
