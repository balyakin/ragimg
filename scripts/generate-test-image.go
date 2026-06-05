//go:build ignore

package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		panic("usage: go run scripts/generate-test-image.go <output.png>")
	}

	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 247, G: 249, B: 252, A: 255}), image.Point{}, draw.Src)
	drawBox(img, image.Rect(60, 80, 220, 170), color.RGBA{R: 50, G: 110, B: 180, A: 255})
	drawBox(img, image.Rect(420, 80, 580, 170), color.RGBA{R: 42, G: 150, B: 110, A: 255})
	drawBox(img, image.Rect(240, 230, 400, 320), color.RGBA{R: 190, G: 96, B: 45, A: 255})
	drawArrow(img, 220, 125, 420, 125)
	drawArrow(img, 320, 230, 320, 170)

	file, err := os.Create(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer file.Close()

	if err := png.Encode(file, img); err != nil {
		panic(err)
	}
}

func drawBox(img *image.RGBA, rect image.Rectangle, fill color.RGBA) {
	draw.Draw(img, rect, image.NewUniform(fill), image.Point{}, draw.Src)
	border := color.RGBA{R: 30, G: 45, B: 60, A: 255}
	for x := rect.Min.X; x < rect.Max.X; x++ {
		img.Set(x, rect.Min.Y, border)
		img.Set(x, rect.Max.Y-1, border)
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		img.Set(rect.Min.X, y, border)
		img.Set(rect.Max.X-1, y, border)
	}
}

func drawArrow(img *image.RGBA, x1 int, y1 int, x2 int, y2 int) {
	line := color.RGBA{R: 30, G: 45, B: 60, A: 255}
	if y1 == y2 {
		for x := x1; x <= x2; x++ {
			img.Set(x, y1, line)
			img.Set(x, y1+1, line)
		}
		for offset := 0; offset < 12; offset++ {
			img.Set(x2-offset, y2-offset, line)
			img.Set(x2-offset, y2+offset, line)
		}
		return
	}
	for y := y2; y <= y1; y++ {
		img.Set(x1, y, line)
		img.Set(x1+1, y, line)
	}
	for offset := 0; offset < 12; offset++ {
		img.Set(x2-offset, y2+offset, line)
		img.Set(x2+offset, y2+offset, line)
	}
}
