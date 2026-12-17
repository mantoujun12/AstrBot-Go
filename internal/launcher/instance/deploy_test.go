package instance

import (
	"testing"
)

func TestVersionsMatchHandlesVPrefixCaseAndTrim(t *testing.T) {
	cases := []struct {
		installed, target string
		want              bool
	}{
		{"v4.29.4", "v4.29.4", true},
		{"4.29.4", "v4.29.4", true},
		{"V4.29.4", "4.29.4", true},
		{" v4.29.4 ", "4.29.4", true},
		{"4.29.5", "4.29.4", false},
		{"", "v4.29.4", false},
	}
	for _, tc := range cases {
		if got := versionsMatch(tc.installed, tc.target); got != tc.want {
			t.Errorf("versionsMatch(%q, %q) = %v, want %v", tc.installed, tc.target, got, tc.want)
		}
	}
}

func TestPreserveRelativePathsPerScope(t *testing.T) {
	if paths := preserveRelativePaths(RepairDataDirectory); len(paths) != 0 {
		t.Errorf("data_directory paths = %v, want empty", paths)
	}
	if paths := preserveRelativePaths(RepairDatabaseOnly); len(paths) != 1 || paths[0] != "data_v4.db" {
		t.Errorf("database_only paths = %v", paths)
	}
	core := preserveRelativePaths(RepairCoreConfigAndDataFiles)
	if len(core) != 3 || core[0] != "data_v4.db" || core[1] != "cmd_config.json" || core[2] != "mcp_server.json" {
		t.Errorf("core_config_and_data_files paths = %v", core)
	}
	all := preserveRelativePaths(RepairConfigAndDataFiles)
	if len(all) != 4 || all[0] != "config" {
		t.Errorf("config_and_data_files paths = %v", all)
	}
}
