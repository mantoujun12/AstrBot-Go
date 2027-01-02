package service

import (
	"path/filepath"
	"testing"
)

func TestIsPathWithinDirLexically(t *testing.T) {
	dataDir := t.TempDir()
	tests := []struct {
		name   string
		target string
		want   bool
	}{
		{name: "data dir itself", target: dataDir, want: true},
		{name: "nested subdirectory", target: filepath.Join(dataDir, "instances", "one", "data"), want: true},
		{name: "cleaned traversal staying inside", target: filepath.Join(dataDir, "instances", "..", "shared"), want: true},
		{name: "parent traversal", target: filepath.Join(dataDir, ".."), want: false},
		{name: "nested traversal escaping", target: filepath.Join(dataDir, "instances", "..", "..", "outside"), want: false},
		{name: "absolute outside path", target: filepath.Join(filepath.Dir(dataDir), "outside"), want: false},
		{name: "backslash UNC path", target: `\\server\share\folder`, want: false},
		{name: "forward slash UNC path", target: "//server/share/folder", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isPathWithinDirLexically(dataDir, tt.target); got != tt.want {
				t.Fatalf("isPathWithinDirLexically(%q, %q) = %v, want %v", dataDir, tt.target, got, tt.want)
			}
		})
	}
}
