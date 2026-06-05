package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/balyakin/ragimg/internal/output"
)

func TestGenerateUsesRelativeReferencesForNonEmbeddedAssets(t *testing.T) {
	dir := t.TempDir()
	docs := filepath.Join(dir, "docs")
	out := filepath.Join(dir, "out")
	if err := os.MkdirAll(filepath.Join(docs, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "images", "diagram.svg"), []byte(`<svg width="120" height="120"></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Generate([]output.Chunk{{
		ID:   "img_1",
		Text: "caption",
		Metadata: output.Metadata{
			ChunkType:    "image_caption",
			SourceFile:   "README.md",
			ImagePath:    "images/diagram.svg",
			OriginalPath: "images/diagram.svg",
			Provider:     "openai",
			Model:        "gpt-5.4-mini",
			Detail:       "low",
			ImageHash:    "h",
			CacheKey:     "k",
			IndexedAt:    "2026-06-05T00:00:00Z",
		},
	}}, Options{
		OutputPath:    filepath.Join(out, "report.html"),
		DocsRoot:      docs,
		MaxEmbedBytes: 2_097_152,
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(res.HTML)
	if strings.Contains(html, "data:image/svg") {
		t.Fatalf("SVG was embedded: %s", html)
	}
	if !strings.Contains(html, `src="../docs/images/diagram.svg"`) {
		t.Fatalf("report did not reference SVG relative to output: %s", html)
	}
}
