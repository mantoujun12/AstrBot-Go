package service

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

// DataDirService exposes the data directory selection and folder opener to
// the frontend.
type DataDirService struct {
	process *process.ProcessManager
}

// NewDataDirService creates the data directory service backed by the shared
// process manager.
func NewDataDirService(manager *process.ProcessManager) *DataDirService {
	return &DataDirService{process: manager}
}

// DataDirChangeResult reports the previous and new data directories.
type DataDirChangeResult struct {
	OldDir string `json:"old_dir"`
	NewDir string `json:"new_dir"`
}

func mapDataDirError(err error) error {
	locale := i18n.Current()
	switch {
	case errors.Is(err, paths.ErrDataDirEmpty):
		return apperr.Other(locale.DataDirEmpty())
	case errors.Is(err, paths.ErrDataDirNotAbsolute):
		return apperr.Other(locale.DataDirNotAbsolute())
	case errors.Is(err, paths.ErrDataDirIsFile):
		return apperr.Other(locale.DataDirIsFile())
	case errors.Is(err, paths.ErrConfigDirUnknown):
		return apperr.Other(locale.ConfigDirUnknown())
	default:
		return apperr.Io(err.Error())
	}
}

func comparableDataDir(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	cleaned := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

// SetDataDir persists a new data directory override, or resets to the
// default when newDir is empty, and creates the record subdirectories.
func (s *DataDirService) SetDataDir(newDir string) (DataDirChangeResult, error) {
	if s.process != nil && len(s.process.ActiveIDs()) != 0 {
		return DataDirChangeResult{}, apperr.Other(i18n.Current().DataDirChangeRunning())
	}

	oldDir, err := paths.DataDir()
	if err != nil {
		return DataDirChangeResult{}, apperr.Io(err.Error())
	}
	trimmed := strings.TrimSpace(newDir)
	var newPath string
	if trimmed == "" {
		newPath, err = paths.DefaultDataDir()
		if err != nil {
			return DataDirChangeResult{}, apperr.Io(err.Error())
		}
	} else {
		if err := paths.ValidateDataDir(trimmed); err != nil {
			return DataDirChangeResult{}, mapDataDirError(err)
		}
		newPath = trimmed
	}

	if comparableDataDir(newPath) == comparableDataDir(oldDir) {
		return DataDirChangeResult{}, apperr.Other(i18n.Current().DataDirUnchanged())
	}

	override := ""
	if trimmed != "" {
		override = newPath
	}
	if err := paths.SetDataDirOverride(override); err != nil {
		return DataDirChangeResult{}, mapDataDirError(err)
	}
	if err := paths.EnsureDataDirs(); err != nil {
		return DataDirChangeResult{}, apperr.Io(err.Error())
	}

	return DataDirChangeResult{OldDir: oldDir, NewDir: newPath}, nil
}

// isPathWithinDirLexically checks containment without touching the filesystem
// so UNC and device paths are rejected before any network access can happen.
func isPathWithinDirLexically(dataDir, target string) bool {
	if strings.HasPrefix(target, `\\`) || strings.HasPrefix(target, "//") {
		return false
	}
	baseAbs, err := filepath.Abs(dataDir)
	if err != nil {
		return false
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	if !strings.EqualFold(filepath.VolumeName(baseAbs), filepath.VolumeName(targetAbs)) {
		return false
	}
	relative, err := filepath.Rel(baseAbs, targetAbs)
	if err != nil || filepath.IsAbs(relative) {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator))
}

// OpenFolder opens a directory inside the data directory in the OS file
// manager. Paths outside the data directory are rejected.
func (s *DataDirService) OpenFolder(path string) error {
	dataDir, err := paths.DataDir()
	if err != nil {
		return apperr.Io(err.Error())
	}
	if !isPathWithinDirLexically(dataDir, path) {
		return apperr.Other(i18n.Current().FolderOutsideDataDir())
	}
	scopedDir, err := paths.ResolveWithinDir(dataDir, path)
	if err != nil {
		if errors.Is(err, paths.ErrPathOutsideDir) {
			return apperr.Other(i18n.Current().FolderOutsideDataDir())
		}
		if os.IsNotExist(err) {
			return apperr.Other(i18n.Current().FolderNotFound())
		}
		return apperr.Io(err.Error())
	}
	info, err := os.Stat(scopedDir)
	if err != nil || !info.IsDir() {
		return apperr.Other(i18n.Current().FolderNotFound())
	}
	app := application.Get()
	if app == nil {
		return apperr.Io("the Wails application is not running")
	}
	if err := app.Env.OpenFileManager(scopedDir, false); err != nil {
		return apperr.Io(err.Error())
	}
	return nil
}
