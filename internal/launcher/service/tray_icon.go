package service

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
)

const (
	trayBadgeRed   = 0x00
	trayBadgeGreen = 0xa8
	trayBadgeBlue  = 0x50
)

var trayBadgeColor = color.RGBA{R: trayBadgeRed, G: trayBadgeGreen, B: trayBadgeBlue, A: 0xff}
var trayDigitColor = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}

// 3x5 bitmap glyphs for digits 0-9 plus "+" for two-digit counts.
var trayGlyphs = [11][5]uint8{
	{0b111, 0b101, 0b101, 0b101, 0b111},
	{0b010, 0b110, 0b010, 0b010, 0b111},
	{0b111, 0b001, 0b111, 0b100, 0b111},
	{0b111, 0b001, 0b111, 0b001, 0b111},
	{0b101, 0b101, 0b111, 0b001, 0b001},
	{0b111, 0b100, 0b111, 0b001, 0b111},
	{0b111, 0b100, 0b111, 0b101, 0b111},
	{0b111, 0b001, 0b001, 0b010, 0b010},
	{0b111, 0b101, 0b111, 0b101, 0b111},
	{0b111, 0b101, 0b111, 0b001, 0b111},
	{0b000, 0b010, 0b111, 0b010, 0b000},
}

type trayDisc struct {
	centerX float64
	centerY float64
	radius  float64
}

func normalizeTrayRunning(running int) int {
	if running <= 0 {
		return 0
	}
	if running > 9 {
		return 10
	}
	return running
}

// composeTrayIcon returns base unchanged when nothing runs, otherwise draws a
// running-count badge onto the bottom-right corner of the app icon.
func composeTrayIcon(base []byte, running int) ([]byte, error) {
	count := normalizeTrayRunning(running)
	if count == 0 {
		return base, nil
	}
	source, err := png.Decode(bytes.NewReader(base))
	if err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	img := image.NewRGBA(bounds)
	draw.Draw(img, bounds, source, bounds.Min, draw.Src)
	drawTrayBadge(img, count)

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func drawTrayBadge(img *image.RGBA, count int) {
	width := img.Bounds().Dx()
	height := img.Bounds().Dy()
	side := math.Min(float64(width), float64(height))
	badge := trayDisc{
		radius:  side * 0.22,
		centerX: float64(width) - side*0.22 - side*0.02,
		centerY: float64(height) - side*0.22 - side*0.02,
	}
	halo := trayDisc{
		centerX: badge.centerX,
		centerY: badge.centerY,
		radius:  badge.radius * 1.18,
	}
	blendTrayDisc(img, halo, color.RGBA{R: 0, G: 0, B: 0, A: 0xff}, 0.35)
	blendTrayDisc(img, badge, trayBadgeColor, 1.0)
	drawTrayCount(img, badge, count)
}

func blendTrayDisc(img *image.RGBA, disc trayDisc, base color.RGBA, alpha float64) {
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	x0 := maxInt(0, int(math.Floor(disc.centerX-disc.radius-1)))
	x1 := minInt(width, int(math.Ceil(disc.centerX+disc.radius+1)))
	y0 := maxInt(0, int(math.Floor(disc.centerY-disc.radius-1)))
	y1 := minInt(height, int(math.Ceil(disc.centerY+disc.radius+1)))

	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			dx := float64(x) + 0.5 - disc.centerX
			dy := float64(y) + 0.5 - disc.centerY
			coverage := clampFloat(disc.radius+0.5-math.Hypot(dx, dy), 0, 1)
			if coverage <= 0 {
				continue
			}
			a := coverage * alpha
			existing := img.RGBAAt(bounds.Min.X+x, bounds.Min.Y+y)
			baseAlpha := float64(existing.A) / 255.0
			outAlpha := a + baseAlpha*(1-a)
			if outAlpha <= 0 {
				continue
			}
			blendChannel := func(src, dst uint8) uint8 {
				value := (float64(src)*a + float64(dst)*baseAlpha*(1-a)) / outAlpha
				return uint8(math.Round(clampFloat(value, 0, 255)))
			}
			img.SetRGBA(bounds.Min.X+x, bounds.Min.Y+y, color.RGBA{
				R: blendChannel(base.R, existing.R),
				G: blendChannel(base.G, existing.G),
				B: blendChannel(base.B, existing.B),
				A: uint8(math.Round(clampFloat(outAlpha*255, 0, 255))),
			})
		}
	}
}

func drawTrayCount(img *image.RGBA, badge trayDisc, count int) {
	glyph := trayGlyphs[minInt(count, 10)]
	scale := math.Max(1.0, (badge.radius*2*0.55)/5.0)
	originX := badge.centerX - 3*scale/2
	originY := badge.centerY - 5*scale/2
	for row, bits := range glyph {
		for col := 0; col < 3; col++ {
			if bits&(0b100>>uint(col)) == 0 {
				continue
			}
			fillTrayBlock(img, originX+float64(col)*scale, originY+float64(row)*scale, scale)
		}
	}
}

func fillTrayBlock(img *image.RGBA, x, y, size float64) {
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	x0 := maxInt(0, minInt(width, int(math.Round(x))))
	y0 := maxInt(0, minInt(height, int(math.Round(y))))
	x1 := maxInt(0, minInt(width, int(math.Round(x+size))))
	y1 := maxInt(0, minInt(height, int(math.Round(y+size))))
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			img.SetRGBA(bounds.Min.X+px, bounds.Min.Y+py, trayDigitColor)
		}
	}
}

func clampFloat(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
