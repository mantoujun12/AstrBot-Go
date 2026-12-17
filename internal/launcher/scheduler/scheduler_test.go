package scheduler

import (
	"testing"
	"time"
)

func testJob(mode string) Job {
	return Job{Name: "job", Action: "backup", InstanceID: "instance", Mode: mode, Enabled: true}
}

func TestNextRunModes(t *testing.T) {
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.Local)

	oncePast := testJob("once")
	past := "2026-05-10T09:30"
	oncePast.RunAt = &past
	if _, ok := nextRun(oncePast, now); ok {
		t.Fatal("past once job produced a run time")
	}
	onceFuture := testJob("once")
	future := "2026-05-10T18:30"
	onceFuture.RunAt = &future
	if next, ok := nextRun(onceFuture, now); !ok || next.Hour() != 18 || next.Minute() != 30 {
		t.Errorf("future once = %v ok=%v", next, ok)
	}

	interval := testJob("interval")
	minutes := uint32(90)
	interval.IntervalMinutes = &minutes
	if next, ok := nextRun(interval, now); !ok || !next.Equal(now.Add(90*time.Minute)) {
		t.Errorf("interval = %v ok=%v", next, ok)
	}

	before := testJob("daily")
	timeValue := "13:30"
	before.Time = &timeValue
	if next, ok := nextRun(before, now); !ok || next.Day() != now.Day() || next.Hour() != 13 {
		t.Errorf("daily before = %v ok=%v", next, ok)
	}
	after := testJob("daily")
	timeValue = "07:30"
	after.Time = &timeValue
	if next, ok := nextRun(after, now); !ok || next.Day() != now.AddDate(0, 0, 1).Day() {
		t.Errorf("daily after = %v ok=%v", next, ok)
	}

	weekly := testJob("weekly")
	today := uint8(now.Weekday())
	lateTime := "23:59"
	weekly.Weekday = &today
	weekly.Time = &lateTime
	if next, ok := nextRun(weekly, now); !ok || next.Day() != now.Day() {
		t.Errorf("weekly today = %v ok=%v", next, ok)
	}
	weekly.Time = &timeValue
	if next, ok := nextRun(weekly, now); !ok || next.Day() != now.AddDate(0, 0, 7).Day() {
		t.Errorf("weekly next week = %v ok=%v", next, ok)
	}
	tomorrow := uint8((int(now.Weekday()) + 1) % 7)
	weekly.Weekday = &tomorrow
	if next, ok := nextRun(weekly, now); !ok || next.Day() != now.AddDate(0, 0, 1).Day() {
		t.Errorf("weekly tomorrow = %v ok=%v", next, ok)
	}

	bad := testJob("weekly")
	weekday := uint8(9)
	bad.Weekday = &weekday
	bad.Time = &timeValue
	if _, ok := nextRun(bad, now); ok {
		t.Fatal("invalid weekday produced a run time")
	}
}

func TestScheduledActionValidationAndNotificationPolicy(t *testing.T) {
	for _, action := range []string{"start_instance", "stop_instance", "backup", "hot_backup", "clear_cache"} {
		if !validAction(action) {
			t.Errorf("validAction(%q) = false", action)
		}
	}
	for _, action := range []string{"", "shell", "START_INSTANCE"} {
		if validAction(action) {
			t.Errorf("validAction(%q) = true", action)
		}
	}
	if _, err := normalize(Job{Name: "bad", Action: "shell", InstanceID: "instance", Mode: "interval"}); err == nil {
		t.Fatal("normalize accepted an unknown action")
	}
	for _, action := range []string{"start_instance", "stop_instance", "backup", "hot_backup", "clear_cache"} {
		want := action == "stop_instance" || action == "clear_cache"
		if notifiesDirectly(action) != want {
			t.Errorf("notifiesDirectly(%q) = %v, want %v", action, !want, want)
		}
	}
}

func TestWriteAndLoadJobsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	note := "nightly"
	minutes := uint32(30)
	job := Job{ID: "job-1", Name: "nightly", Action: "hot_backup", InstanceID: "inst", Mode: "interval", IntervalMinutes: &minutes, Enabled: true, LastError: &note}
	if !writeJobs(dir, []Job{job}) {
		t.Fatal("writeJobs failed")
	}
	loaded := loadJobs(dir)
	if len(loaded) != 1 || loaded[0].ID != "job-1" || loaded[0].IntervalMinutes == nil || *loaded[0].IntervalMinutes != 30 {
		t.Errorf("loaded = %+v", loaded)
	}
}
