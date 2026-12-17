package process

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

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

const maxHistorySamples = 720
const diskSampleIntervalTicks = 12

// ResourceSample is one resource usage snapshot for an instance.
type ResourceSample struct {
	Timestamp   uint64   `json:"timestamp"`
	CPUPercent  *float32 `json:"cpu_percent"`
	MemoryBytes *uint64  `json:"memory_bytes"`
	DiskBytes   *uint64  `json:"disk_bytes"`
}

// ResourceAlertEvent is emitted when a metric crosses its threshold for two
// consecutive samples.
type ResourceAlertEvent struct {
	InstanceID string  `json:"instance_id"`
	Metric     string  `json:"metric"`
	Value      float64 `json:"value"`
	Threshold  float64 `json:"threshold"`
}

type processKey struct {
	pid       uint32
	startedAt uint64
}

type processCpuTime struct {
	key   processKey
	cpuNs uint64
}

type cpuMeter struct {
	lastCpuNs map[processKey]uint64
	lastProbe time.Time
	hasProbe  bool
}

func (m *cpuMeter) observe(processes []processCpuTime, now time.Time) *float32 {
	var usage *float32
	if m.hasProbe && len(processes) > 0 {
		elapsed := now.Sub(m.lastProbe).Nanoseconds()
		if elapsed > 0 {
			var consumed uint64
			for _, process := range processes {
				if previous, ok := m.lastCpuNs[process.key]; ok {
					if process.cpuNs > previous {
						consumed += process.cpuNs - previous
					}
				} else {
					consumed += process.cpuNs
				}
			}
			singleCore := float32(float64(consumed) / float64(elapsed) * 100.0)
			cores := float32(runtime.NumCPU())
			if cores > 1 {
				singleCore /= cores
			}
			usage = &singleCore
		}
	}
	m.lastCpuNs = make(map[processKey]uint64, len(processes))
	for _, process := range processes {
		m.lastCpuNs[process.key] = process.cpuNs
	}
	m.hasProbe = len(processes) > 0
	if m.hasProbe {
		m.lastProbe = now
	}
	return usage
}

// ResourceHistory retains a bounded sample history for one live instance.
type ResourceHistory struct {
	samples        []ResourceSample
	diskSampleTick uint32
	lastDiskBytes  *uint64
	meter          cpuMeter
}

func newResourceHistory() *ResourceHistory {
	return &ResourceHistory{samples: make([]ResourceSample, 0, 64)}
}

func (h *ResourceHistory) push(sample ResourceSample) {
	if sample.DiskBytes != nil {
		value := *sample.DiskBytes
		h.lastDiskBytes = &value
	}
	if len(h.samples) >= maxHistorySamples {
		h.samples = h.samples[1:]
	}
	h.samples = append(h.samples, sample)
}

func isDiskSampleDue(tick uint32) bool {
	return tick == 1 || tick%diskSampleIntervalTicks == 0
}

func unixSecondsNow() uint64 { return uint64(time.Now().Unix()) }

func computeDiskUsage(path string) *uint64 {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return nil
	}
	var total uint64
	_ = filepath.WalkDir(path, func(_ string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				total += uint64(info.Size())
			}
		}
		return nil
	})
	return &total
}

func sampleProcessResources(pid uint32, meter *cpuMeter) (*float32, *uint64) {
	times, memory := sampleProcessTreeUsage(pid)
	now := time.Now()
	return meter.observe(times, now), memory
}

const alertConfirmSamples = 2

type alertTracker struct {
	breachStreak map[string]uint8
	clearStreak  map[string]uint8
	active       map[string]bool
}

func newAlertTracker() *alertTracker {
	return &alertTracker{
		breachStreak: make(map[string]uint8),
		clearStreak:  make(map[string]uint8),
		active:       make(map[string]bool),
	}
}

func (t *alertTracker) clear() {
	if t == nil {
		return
	}
	clear(t.breachStreak)
	clear(t.clearStreak)
	clear(t.active)
}

func (t *alertTracker) observe(metric string, breached bool) bool {
	if !breached {
		delete(t.breachStreak, metric)
		streak := t.clearStreak[metric]
		if streak < 255 {
			streak++
		}
		t.clearStreak[metric] = streak
		if streak >= alertConfirmSamples {
			delete(t.active, metric)
		}
		return false
	}
	delete(t.clearStreak, metric)
	streak := t.breachStreak[metric]
	if streak < 255 {
		streak++
	}
	t.breachStreak[metric] = streak
	if streak >= alertConfirmSamples {
		if t.active[metric] {
			return false
		}
		t.active[metric] = true
		return true
	}
	return false
}

func (t ResourceAlertThreshold) breachedMetrics(sample ResourceSample) []string {
	if !t.Enabled {
		return nil
	}
	metrics := make([]string, 0, 3)
	if sample.CPUPercent != nil && *sample.CPUPercent > t.CPUPercent {
		metrics = append(metrics, "cpu")
	}
	if sample.MemoryBytes != nil && *sample.MemoryBytes > t.MemoryBytes {
		metrics = append(metrics, "memory")
	}
	if sample.DiskBytes != nil && *sample.DiskBytes > t.DiskBytes {
		metrics = append(metrics, "disk")
	}
	return metrics
}

func (t ResourceAlertThreshold) thresholdFor(metric string) (float64, bool) {
	switch metric {
	case "cpu":
		return float64(t.CPUPercent), true
	case "memory":
		return float64(t.MemoryBytes), true
	case "disk":
		return float64(t.DiskBytes), true
	default:
		return 0, false
	}
}

func sampleMetric(sample ResourceSample, metric string) (float64, bool) {
	switch metric {
	case "cpu":
		if sample.CPUPercent == nil {
			return 0, false
		}
		return float64(*sample.CPUPercent), true
	case "memory":
		if sample.MemoryBytes == nil {
			return 0, false
		}
		return float64(*sample.MemoryBytes), true
	case "disk":
		if sample.DiskBytes == nil {
			return 0, false
		}
		return float64(*sample.DiskBytes), true
	default:
		return 0, false
	}
}
