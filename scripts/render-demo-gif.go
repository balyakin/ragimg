//go:build ignore

package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"log"
	"os"
	"path/filepath"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

var pal = color.Palette{
	color.RGBA{0x17, 0x21, 0x1b, 0xff},
	color.RGBA{0xfb, 0xfc, 0xfb, 0xff},
	color.RGBA{0x17, 0x6b, 0x5b, 0xff},
	color.RGBA{0xd8, 0xde, 0xd9, 0xff},
	color.RGBA{0x8a, 0x4b, 0x0f, 0xff},
	color.RGBA{0x5e, 0x6b, 0x63, 0xff},
}

func main() {
	out := "docs/demo.gif"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		log.Fatal(err)
	}
	frames := []struct {
		title string
		lines []string
	}{
		{
			"$ ragimg index --docs testdata/demo-docs --output chunks.jsonl --dry-run",
			[]string{
				"Images found:            4",
				"Skipped:                 1",
				"Dedup hits:              1",
				"Cache hits:              0",
				"Would process:           2",
				"Provider:           openai",
				"Model:      gpt-5.4-mini",
				"Estimated cost: pricing table not configured",
			},
		},
		{
			"$ ragimg index --docs ./docs --output chunks.jsonl",
			[]string{
				"queued     docs/architecture.png      image, 148 KB, 1200x800",
				"skipped    docs/logo.svg              junk filename: logo",
				"cache_hit  docs/setup/screenshot.png  unchanged",
				"dedup_hit  docs/intro/architecture.png already described",
				"Done",
				"Written chunks:        928",
			},
		},
		{
			"$ ragimg report --input chunks.jsonl --output ragimg-report.html",
			[]string{
				"Report: ragimg-report.html",
				"",
				"Static HTML audit report",
				"Search captions",
				"Filter by source file",
				"Review captions next to source images",
			},
		},
	}
	anim := gif.GIF{LoopCount: 0}
	for _, frame := range frames {
		img := image.NewPaletted(image.Rect(0, 0, 960, 540), pal)
		draw.Draw(img, img.Bounds(), image.NewUniform(pal[1]), image.Point{}, draw.Src)
		drawRect(img, image.Rect(32, 32, 928, 508), pal[0])
		drawRect(img, image.Rect(32, 32, 928, 78), pal[2])
		drawText(img, 52, 62, frame.title, pal[1])
		y := 122
		for _, line := range frame.lines {
			c := pal[1]
			if len(line) >= 7 && line[:7] == "skipped" {
				c = pal[4]
			}
			if len(line) >= 8 && (line[:8] == "cache_hi" || line[:8] == "dedup_hi") {
				c = pal[3]
			}
			drawText(img, 70, y, line, c)
			y += 34
		}
		anim.Image = append(anim.Image, img)
		anim.Delay = append(anim.Delay, 180)
	}
	f, err := os.Create(out)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := gif.EncodeAll(f, &anim); err != nil {
		log.Fatal(err)
	}
}

func drawRect(img draw.Image, r image.Rectangle, c color.Color) {
	draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func drawText(img draw.Image, x, y int, s string, c color.Color) {
	d := font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(s)
}
