package process

import "github.com/mantoujun12/AstrBot-Go/internal/launcher/config"

// ResourceAlertThreshold is a per-instance alert switch plus one upper
// bound per metric.
type ResourceAlertThreshold struct {
	Enabled     bool    `json:"enabled"`
	CPUPercent  float32 `json:"cpu_percent"`
	MemoryBytes uint64  `json:"memory_bytes"`
	DiskBytes   uint64  `json:"disk_bytes"`
}

// DefaultResourceAlertThreshold returns the alert defaults stored on new
// instance records.
func DefaultResourceAlertThreshold() ResourceAlertThreshold {
	return ResourceAlertThreshold{
		Enabled:     true,
		CPUPercent:  90.0,
		MemoryBytes: 4 * 1024 * 1024 * 1024,
		DiskBytes:   20 * 1024 * 1024 * 1024,
	}
}

// ResourceAlertThresholdFromInstance resolves the thresholds configured on
// an instance record, falling back to defaults for unset fields.
func ResourceAlertThresholdFromInstance(instance *config.InstanceConfig) ResourceAlertThreshold {
	defaults := DefaultResourceAlertThreshold()
	threshold := ResourceAlertThreshold{
		Enabled:     instance.ResourceAlertEnabled,
		CPUPercent:  defaults.CPUPercent,
		MemoryBytes: defaults.MemoryBytes,
		DiskBytes:   defaults.DiskBytes,
	}
	if instance.ResourceAlertCPUPercent != nil {
		threshold.CPUPercent = *instance.ResourceAlertCPUPercent
	}
	if instance.ResourceAlertMemoryBytes != nil {
		threshold.MemoryBytes = *instance.ResourceAlertMemoryBytes
	}
	if instance.ResourceAlertDiskBytes != nil {
		threshold.DiskBytes = *instance.ResourceAlertDiskBytes
	}
	return threshold
}
