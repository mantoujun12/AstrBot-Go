package service

import (
	"math"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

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

func TestTrayPanelIconPlacementKeepsGapAboveIcon(t *testing.T) {
	work := application.Rect{Width: 1600, Height: 952}
	icon := application.Rect{X: 1200, Y: 700, Width: 40, Height: 40}
	x, y := placeTrayPanelAtIcon(icon, work, trayPanelEdgeBottom, 178)

	wantX := icon.X + icon.Width/2 - trayPanelWidth/2
	if x != wantX {
		t.Errorf("panel x = %d, want %d", x, wantX)
	}
	if y+178 != icon.Y-trayPanelGap {
		t.Errorf("panel bottom = %d, want %d", y+178, icon.Y-trayPanelGap)
	}

	anchor := newTraySessionAnchorWithEdge(trayPanelEdgeBottom, x, y, trayPanelWidth, 178, work)
	_, tallY := anchor.positionForHeight(458)
	if tallY+458 != y+178 {
		t.Errorf("panel bottom moved after resize: got %d, want %d", tallY+458, y+178)
	}
}

func TestTrayPanelClickPlacementAnchorsAboveIcon(t *testing.T) {
	work := application.Rect{X: 1920, Width: 1600, Height: 952}
	click := application.Point{X: 3000, Y: 970}
	x, y := placeTrayPanelAtClick(click, work, trayPanelEdgeBottom, 160)

	if x != click.X-trayPanelWidth/2 {
		t.Fatalf("panel x = %d, want %d", x, click.X-trayPanelWidth/2)
	}
	if y != work.Height-160-trayPanelGap {
		t.Fatalf("panel y = %d, want %d", y, work.Height-160-trayPanelGap)
	}

	anchor := newTraySessionAnchor(x, y, trayPanelWidth, 160, work)
	tallX, tallY := anchor.positionForHeight(458)
	if tallX != x {
		t.Errorf("panel x changed after resize: got %d, want %d", tallX, x)
	}
	if tallY+458 != y+160 {
		t.Errorf("panel bottom moved after resize: got %d, want %d", tallY+458, y+160)
	}
}

func TestTrayRightClickReentryDoesNotBlock(t *testing.T) {
	service := NewTrayService(nil, nil, nil)
	service.rightClickActive.Store(true)
	service.mu.Lock()
	defer service.mu.Unlock()

	done := make(chan struct{})
	go func() {
		service.handleRightClick()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("reentrant tray right click blocked on the service mutex")
	}
}

func ptrHeight(height float64) *float64 {
	return &height
}
