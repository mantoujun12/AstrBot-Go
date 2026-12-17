package service

import (
	"math"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

func TestTrayPanelHeightClampsAndRestoresFromConfig(t *testing.T) {
	cases := []struct {
		name string
		raw  float64
		want int
	}{
		{"below minimum", 100, trayPanelMinHeight},
		{"minimum boundary", trayPanelMinHeight, trayPanelMinHeight},
		{"rounds to integer", 412.6, 413},
		{"maximum boundary", trayPanelMaxHeight, trayPanelMaxHeight},
		{"above maximum", 900, trayPanelMaxHeight},
	}
	for _, tc := range cases {
		got, ok := normalizeTrayPanelHeight(tc.raw)
		if !ok || got != tc.want {
			t.Errorf("%s: normalizeTrayPanelHeight(%v) = %d, %v; want %d, true", tc.name, tc.raw, got, ok, tc.want)
		}
	}
	if _, ok := normalizeTrayPanelHeight(math.NaN()); ok {
		t.Error("NaN height must be ignored")
	}
	if _, ok := normalizeTrayPanelHeight(math.Inf(1)); ok {
		t.Error("infinite height must be ignored")
	}

	previousLoad := loadTrayConfig
	t.Cleanup(func() { loadTrayConfig = previousLoad })

	for _, tc := range []struct {
		name   string
		height *float64
		want   int
	}{
		{"missing height keeps default", nil, trayPanelDefaultHeight},
		{"non-finite height keeps default", ptrHeight(math.NaN()), trayPanelDefaultHeight},
		{"stored height is clamped", ptrHeight(900), trayPanelMaxHeight},
		{"stored height is rounded", ptrHeight(411.6), 412},
	} {
		loadTrayConfig = func() (config.AppConfig, error) {
			return config.AppConfig{TrayPanelHeight: tc.height}, nil
		}
		service := NewTrayService(nil, nil, nil)
		service.mu.Lock()
		service.restorePanelHeightLocked()
		service.mu.Unlock()
		if service.panelHeight != tc.want {
			t.Errorf("%s: panelHeight = %d, want %d", tc.name, service.panelHeight, tc.want)
		}
	}
}

func TestSetTrayPanelHeightPersistsOnlyClampedChanges(t *testing.T) {
	previousSave := saveTrayPanelHeightFn
	t.Cleanup(func() { saveTrayPanelHeightFn = previousSave })
	saved := []float64{}
	saveTrayPanelHeightFn = func(height float64) error {
		saved = append(saved, height)
		return nil
	}

	service := NewTrayService(nil, nil, nil)
	service.SetTrayPanelHeight(412.4)
	service.SetTrayPanelHeight(412.2)
	service.SetTrayPanelHeight(100)
	service.SetTrayPanelHeight(900)
	service.SetTrayPanelHeight(math.NaN())

	want := []float64{412, 160, 600}
	if len(saved) != len(want) {
		t.Fatalf("saved heights = %v, want %v", saved, want)
	}
	for index := range want {
		if saved[index] != want[index] {
			t.Errorf("saved[%d] = %v, want %v", index, saved[index], want[index])
		}
	}
	if service.panelHeight != trayPanelMaxHeight {
		t.Errorf("panelHeight = %d, want %d", service.panelHeight, trayPanelMaxHeight)
	}
}

func ptrHeight(height float64) *float64 {
	return &height
}
