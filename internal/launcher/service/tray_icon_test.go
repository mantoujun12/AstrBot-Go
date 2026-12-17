package service

import (
	"bytes"
	"image/png"
	"testing"

	buildassets "github.com/mantoujun12/AstrBot-Go/build"
)

func TestComposeTrayIconUsesAppIconAndAddsRunningBadge(t *testing.T) {
	idle, err := composeTrayIcon(buildassets.AppIconPNG, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(idle, buildassets.AppIconPNG) {
		t.Error("idle tray icon should use the embedded app icon unchanged")
	}

	badged, err := composeTrayIcon(buildassets.AppIconPNG, 3)
	if err != nil {
		t.Fatal(err)
	}
	baseImage, err := png.Decode(bytes.NewReader(buildassets.AppIconPNG))
	if err != nil {
		t.Fatal(err)
	}
	badgeImage, err := png.Decode(bytes.NewReader(badged))
	if err != nil {
		t.Fatal(err)
	}
	baseBounds := baseImage.Bounds()
	badgeBounds := badgeImage.Bounds()
	if badgeBounds.Dx() != baseBounds.Dx() || badgeBounds.Dy() != baseBounds.Dy() {
		t.Fatalf("badged size = %dx%d, want %dx%d", badgeBounds.Dx(), badgeBounds.Dy(), baseBounds.Dx(), baseBounds.Dy())
	}

	foundBadge := false
	width, height := badgeBounds.Dx(), badgeBounds.Dy()
	for y := height / 2; y < height; y++ {
		for x := width / 2; x < width; x++ {
			r, g, b, a := badgeImage.At(x, y).RGBA()
			if a == 0xffff && r>>8 == 0x00 && g>>8 == 0xa8 && b>>8 == 0x50 {
				foundBadge = true
			}
		}
	}
	if !foundBadge {
		t.Error("running badge green pixel missing from the bottom-right quadrant")
	}

	br, bg, bb, ba := baseImage.At(0, 0).RGBA()
	rr, rg, rb, ra := badgeImage.At(0, 0).RGBA()
	if br != rr || bg != rg || bb != rb || ba != ra {
		t.Error("top-left pixel should stay untouched by the badge")
	}
}
