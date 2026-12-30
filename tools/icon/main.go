package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

func drawIcon(size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	fSize := float64(size)
	radius := fSize * 0.22
	margin := fSize * 0.04
	cx, cy := fSize/2, fSize/2

	// 1. 圆角渐变背景（深靛蓝 -> 亮科技蓝）
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			if !inRoundedRect(fx, fy, margin, margin, fSize-2*margin, fSize-2*margin, radius) {
				continue
			}
			t := clamp01((fx*0.45 + fy*0.55) / fSize)
			r := uint8(lerp(37, 79, t))
			g := uint8(lerp(99, 70, t))
			b := uint8(lerp(235, 229, t))
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}

	// 2. 居中白色圆环与对勾（代表自动答题与核验通过）
	ringR := fSize * 0.30
	ringW := fSize * 0.068
	// 对勾三点
	ax, ay := cx-fSize*0.145, cy+fSize*0.01
	bx, by := cx-fSize*0.035, cy+fSize*0.125
	dx, dy := cx+fSize*0.165, cy-fSize*0.115
	strokeR := fSize * 0.046

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			distCenter := math.Hypot(fx-cx, fy-cy)
			onRing := math.Abs(distCenter-ringR) <= ringW/2
			onCheck := distSegment(fx, fy, ax, ay, bx, by) <= strokeR || distSegment(fx, fy, bx, by, dx, dy) <= strokeR
			if onRing || onCheck {
				img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	return img
}

func inRoundedRect(x, y, rx, ry, rw, rh, r float64) bool {
	if x < rx || x > rx+rw || y < ry || y > ry+rh {
		return false
	}
	if x >= rx+r && x <= rx+rw-r {
		return true
	}
	if y >= ry+r && y <= ry+rh-r {
		return true
	}
	cx := rx + r
	if x > rx+rw-r {
		cx = rx + rw - r
	}
	cy := ry + r
	if y > ry+rh-r {
		cy = ry + rh - r
	}
	return math.Hypot(x-cx, y-cy) <= r
}

func distSegment(px, py, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(px-x1, py-y1)
	}
	t := clamp01(((px-x1)*dx + (py-y1)*dy) / l2)
	return math.Hypot(px-(x1+t*dx), py-(y1+t*dy))
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func writePNG(path string, img image.Image) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
}

func main() {
	writePNG("resources/icon.png", drawIcon(1024))
	writePNG("cmd/ocs-tiku-desktop/tray.png", drawIcon(64))
}
