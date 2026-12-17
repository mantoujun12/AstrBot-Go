package instance

import "github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"

// ValidateInstanceID keeps instance IDs within one child path component.
func ValidateInstanceID(instanceID string) error {
	return paths.ValidateInstanceID(instanceID)
}
