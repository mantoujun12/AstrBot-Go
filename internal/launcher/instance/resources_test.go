package instance

import (
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

func TestValidateResourceAlertThresholdRejectsOutOfRangeBounds(t *testing.T) {
	valid := process.ResourceAlertThreshold{
		Enabled:     true,
		CPUPercent:  90,
		MemoryBytes: 1024,
		DiskBytes:   1024,
	}
	if err := ValidateResourceAlertThreshold(valid); err != nil {
		t.Fatalf("valid thresholds rejected: %v", err)
	}

	cases := []process.ResourceAlertThreshold{
		{CPUPercent: 0, MemoryBytes: 1, DiskBytes: 1},
		{CPUPercent: 100.1, MemoryBytes: 1, DiskBytes: 1},
		{CPUPercent: 50, MemoryBytes: 0, DiskBytes: 1},
		{CPUPercent: 50, MemoryBytes: 1, DiskBytes: 0},
	}
	for _, thresholds := range cases {
		if err := ValidateResourceAlertThreshold(thresholds); err == nil {
			t.Errorf("out-of-range thresholds accepted: %+v", thresholds)
		}
	}
}
