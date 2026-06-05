package filter

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/balyakin/ragimg/internal/parser"
)

func TestAnalyzeLocalImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "diagram.png")
	writeTestPNG(t, path, 512, 512)
	ref := parser.ImageRef{ImagePath: path}
	res := Analyze(ref, dir, nil)
	if res.Action != ActionQueued {
		t.Fatalf("expected queued, got %+v", res)
	}
	if res.Width != 512 || res.Height != 512 || res.ImageHash == "" {
		t.Fatalf("unexpected metadata: %+v", res)
	}
}

func TestAnalyzeJunkFilename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logo.png")
	writeTestPNG(t, path, 512, 512)
	res := Analyze(parser.ImageRef{ImagePath: path}, dir, nil)
	if res.Action != ActionSkipped || res.Reason != "junk filename: logo" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestAnalyzeRemoteAllowHosts(t *testing.T) {
	ref := parser.ImageRef{ImagePath: "https://assets.example.com/diagram.png", IsRemote: true}
	res := Analyze(ref, t.TempDir(), []string{"docs.example.com"})
	if res.Action != ActionSkipped || res.Reason != "remote URL blocked by allow-hosts" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestAnalyzeRemoteUnsupportedScheme(t *testing.T) {
	ref := parser.ImageRef{ImagePath: "ftp://example.com/diagram.png", IsRemote: true}
	res := Analyze(ref, t.TempDir(), nil)
	if res.Action != ActionSkipped || res.Reason != "remote URL with unsupported scheme" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestAnalyzeRemoteJunkFilenameWinsOverUnsupportedExtension(t *testing.T) {
	ref := parser.ImageRef{ImagePath: "https://example.com/tracking.bmp", IsRemote: true}
	res := Analyze(ref, t.TempDir(), nil)
	if res.Action != ActionSkipped || res.Reason != "junk filename: tracking" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestAnalyzeSymlinkedParentOutsideDocs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs extra privileges on Windows")
	}
	docs := t.TempDir()
	outside := t.TempDir()
	writeTestPNG(t, filepath.Join(outside, "diagram.png"), 512, 512)
	if err := os.Symlink(outside, filepath.Join(docs, "linked")); err != nil {
		t.Skipf("create symlink: %v", err)
	}
	res := Analyze(parser.ImageRef{ImagePath: filepath.Join(docs, "linked", "diagram.png")}, docs, nil)
	if res.Action != ActionSkipped || res.Reason != "symlink outside docs root" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestAnalyzeRegularOutsideDocsImageAllowed(t *testing.T) {
	docs := t.TempDir()
	outside := t.TempDir()
	path := filepath.Join(outside, "diagram.png")
	writeTestPNG(t, path, 512, 512)
	res := Analyze(parser.ImageRef{ImagePath: path}, docs, nil)
	if res.Action != ActionQueued {
		t.Fatalf("expected regular outside-docs image to be allowed, got %+v", res)
	}
}

func TestAnalyzeGitLFSPointer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "diagram.png")
	if err := os.WriteFile(path, []byte("version https://git-lfs.github.com/spec/v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := Analyze(parser.ImageRef{ImagePath: path}, dir, nil)
	if res.Action != ActionSkipped || res.Reason != "file size below 1024 bytes" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func writeTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
