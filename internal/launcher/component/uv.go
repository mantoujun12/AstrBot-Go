// Package component manages the runtime components (Python, Node.js, uv)
// installed under the launcher data directory.
package component

import (
	"os"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
)

// IsUVInstalled reports whether both uv and uvx exist in the uv component
// directory.
func IsUVInstalled() bool {
	uvDir, err := paths.ComponentDir("uv")
	if err != nil {
		return false
	}
	if _, err := os.Stat(paths.UVExePath(uvDir)); err != nil {
		return false
	}
	if _, err := os.Stat(paths.UVxExePath(uvDir)); err != nil {
		return false
	}
	return true
}
