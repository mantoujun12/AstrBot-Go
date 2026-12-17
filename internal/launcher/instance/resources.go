package instance

import (
	"math"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

// ValidateResourceAlertThreshold validates the alert bounds accepted by the
// settings dialog.
func ValidateResourceAlertThreshold(thresholds process.ResourceAlertThreshold) error {
	cpu := float64(thresholds.CPUPercent)
	if math.IsNaN(cpu) || math.IsInf(cpu, 0) || cpu <= 0 || cpu > 100 {
		return apperr.Config("CPU threshold must be between 0 and 100 percent")
	}
	if thresholds.MemoryBytes == 0 {
		return apperr.Config("Memory threshold must be greater than zero")
	}
	if thresholds.DiskBytes == 0 {
		return apperr.Config("Disk threshold must be greater than zero")
	}
	return nil
}

// GetResourceAlertThreshold reads the stored alert thresholds for an
// instance, applying defaults for fields the record leaves unset.
func GetResourceAlertThreshold(instanceID string) (process.ResourceAlertThreshold, error) {
	if err := ValidateInstanceID(instanceID); err != nil {
		return process.ResourceAlertThreshold{}, err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return process.ResourceAlertThreshold{}, err
	}
	instance, ok := manifest.Instances[instanceID]
	if !ok {
		return process.ResourceAlertThreshold{}, apperr.InstanceNotFound(instanceID)
	}
	return process.ResourceAlertThresholdFromInstance(&instance), nil
}

// SaveResourceAlertThreshold validates and stores alert thresholds on the
// instance record.
func SaveResourceAlertThreshold(instanceID string, thresholds process.ResourceAlertThreshold) error {
	if err := ValidateInstanceID(instanceID); err != nil {
		return err
	}
	if err := ValidateResourceAlertThreshold(thresholds); err != nil {
		return err
	}
	return config.WithManifestMut(func(manifest *config.AppManifest) error {
		instance, ok := manifest.Instances[instanceID]
		if !ok {
			return apperr.InstanceNotFound(instanceID)
		}
		instance.ResourceAlertEnabled = thresholds.Enabled
		instance.ResourceAlertCPUPercent = &thresholds.CPUPercent
		instance.ResourceAlertMemoryBytes = &thresholds.MemoryBytes
		instance.ResourceAlertDiskBytes = &thresholds.DiskBytes
		manifest.Instances[instanceID] = instance
		return nil
	})
}
