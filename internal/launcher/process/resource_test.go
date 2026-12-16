package process

import (
	"testing"
	"time"
)

func TestAlertTrackerRequiresTwoConsecutiveBreachesAndTwoClears(t *testing.T) {
	tracker := newAlertTracker()
	if tracker.observe("cpu", true) {
		t.Fatal("first breach fired an alert")
	}
	if !tracker.observe("cpu", true) {
		t.Fatal("second breach did not fire")
	}
	if tracker.observe("cpu", true) {
		t.Fatal("sustained breach fired twice")
	}
	if tracker.observe("cpu", false) {
		t.Fatal("clear fired an alert")
	}
	// One clear is not enough yet; another breach must not re-fire the active
	// alert.
	if tracker.observe("cpu", true) {
		t.Fatal("single clear flapped the alert")
	}
	if tracker.observe("cpu", true) {
		t.Fatal("active alert re-fired without a confirmed clear")
	}
	_ = tracker.observe("cpu", false)
	_ = tracker.observe("cpu", false)
	if tracker.observe("cpu", true) {
		t.Fatal("first breach after full clear should wait")
	}
	if !tracker.observe("cpu", true) {
		t.Fatal("second breach after full clear did not fire")
	}
}

func TestCpuMeterComputesDeltaAcrossConsecutiveSamples(t *testing.T) {
	meter := &cpuMeter{}
	now := time.Now()
	first := []processCpuTime{{key: processKey{pid: 1, startedAt: 10}, cpuNs: 100}}
	if meter.observe(first, now) != nil {
		t.Fatal("first probe should not report CPU")
	}
	second := []processCpuTime{{key: processKey{pid: 1, startedAt: 10}, cpuNs: 100 + 500_000_000}}
	usage := meter.observe(second, now.Add(time.Second))
	if usage == nil || *usage <= 0 {
		t.Fatalf("second probe usage = %v, want positive", usage)
	}
}

func TestDiskSampleDueCadence(t *testing.T) {
	if !isDiskSampleDue(1) {
		t.Fatal("first tick should sample disk")
	}
	if isDiskSampleDue(2) {
		t.Fatal("second tick should not sample disk")
	}
	if !isDiskSampleDue(diskSampleIntervalTicks) {
		t.Fatal("interval tick should sample disk")
	}
}

func TestResourceHistoryRetainsBoundSamples(t *testing.T) {
	history := newResourceHistory()
	for i := range maxHistorySamples + 5 {
		value := uint64(i)
		history.push(ResourceSample{Timestamp: uint64(i), DiskBytes: &value})
	}
	if len(history.samples) != maxHistorySamples {
		t.Fatalf("samples len = %d, want %d", len(history.samples), maxHistorySamples)
	}
	if history.samples[0].Timestamp != 5 {
		t.Errorf("oldest timestamp = %d, want 5", history.samples[0].Timestamp)
	}
}
