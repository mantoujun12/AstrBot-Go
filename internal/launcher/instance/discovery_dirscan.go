package instance

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

// ValidateScanPaths trims, validates, canonicalizes, and deduplicates the
// user-configured directory-scan roots. Empty entries are skipped, while a
// missing path or a file is rejected rather than silently dropped.
func ValidateScanPaths(rawPaths []string) ([]string, error) {
	validated := make([]string, 0, len(rawPaths))
	seen := make(map[string]struct{}, len(rawPaths))
	for _, raw := range rawPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		info, err := os.Stat(trimmed)
		if err != nil {
			return nil, apperr.Config("Scan directory does not exist: " + trimmed)
		}
		if !info.IsDir() {
			return nil, apperr.Config("Scan path is not a directory: " + trimmed)
		}
		absolute, err := filepath.Abs(trimmed)
		if err != nil {
			return nil, apperr.Config(fmt.Sprintf("Failed to resolve scan directory: %v", err))
		}
		canonical, err := filepath.EvalSymlinks(absolute)
		if err != nil {
			return nil, apperr.Config(fmt.Sprintf("Failed to resolve scan directory: %v", err))
		}
		value := normalizeCanonicalPath(canonical)
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		validated = append(validated, value)
	}
	return validated, nil
}

// normalizeCanonicalPath strips the Windows verbatim prefix so stored scan
// paths stay readable in the UI, matching the previous backend.
func normalizeCanonicalPath(path string) string {
	return strings.TrimPrefix(path, `\\?\`)
}
