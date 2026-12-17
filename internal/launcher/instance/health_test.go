package instance

import (
	"testing"
)

func TestOverallHealthGradeIgnoresSkippedAndPrioritizesFailures(t *testing.T) {
	skippedOnly := []HealthCheck{
		newHealthCheck(string(HealthKeyWebui), string(HealthStatusSkipped), "webui_not_running", nil),
	}
	if got := overallHealthGrade(skippedOnly); got != HealthHealthy {
		t.Errorf("grade = %q, want healthy", got)
	}
	mixed := []HealthCheck{
		newHealthCheck(string(HealthKeyDiskSpace), string(HealthStatusWarning), "space_low", nil),
		newHealthCheck(string(HealthKeyPython), string(HealthStatusFail), "runtime_missing", nil),
	}
	if got := overallHealthGrade(mixed); got != HealthCritical {
		t.Errorf("grade = %q, want critical", got)
	}
}

func TestDependencyCheckReportsMissingDistributionCount(t *testing.T) {
	check := dependencyCheckResult(0, 2)
	if check.Status != string(HealthStatusFail) || check.DetailCode != "dependencies_issues" || check.Value == nil || *check.Value != "2" {
		t.Errorf("check = %+v", check)
	}
	pass := dependencyCheckResult(0, 0)
	if pass.Status != string(HealthStatusPass) || pass.DetailCode != "dependencies_ready" {
		t.Errorf("pass = %+v", pass)
	}
}

func TestLocalProbeIPOnlyAcceptsLocalHosts(t *testing.T) {
	for host, want := range map[string]bool{
		"127.0.0.1":   true,
		"0.0.0.0":     true,
		"::":          true,
		"localhost":   true,
		"":            true,
		"example.com": false,
		"192.0.2.1":   false,
	} {
		_, ok := localProbeIP(host)
		if ok != want {
			t.Errorf("localProbeIP(%q) ok = %v, want %v", host, ok, want)
		}
	}
}
