package instance

import (
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
)

// ValidateInstanceID keeps instance IDs within one child path component;
// naming rules belong to the OS. Windows can normalize trailing spaces and
// dots into an empty or parent path, so those aliases are rejected on every
// platform.
func ValidateInstanceID(instanceID string) error {
	normalized := strings.TrimRight(instanceID, " ")
	if strings.TrimRight(normalized, ".") == "" ||
		strings.ContainsAny(instanceID, "/\\:\x00") {
		return apperr.Other("Instance id must be a single child directory name")
	}
	return nil
}
