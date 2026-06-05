package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMarkdownImages(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "docs", "guide.md")
	if err := os.MkdirAll(filepath.Dir(doc), 0o755); err != nil {
		t.Fatal(err)
	}
	text := `# Authentication

The diagram explains the login flow.

![OAuth flow](images/auth.png "Flow")

More details.

![Reference][arch]

[arch]: https://example.com/architecture.png "Architecture"

<img src="../assets/ui.webp" alt="UI screenshot">
`
	refs, err := ParseMarkdown(doc, text)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 3 {
		t.Fatalf("expected 3 refs, got %d", len(refs))
	}
	if refs[0].AltText != "OAuth flow" || refs[0].Title != "Flow" {
		t.Fatalf("unexpected first ref: %+v", refs[0])
	}
	if refs[0].ImagePath != filepath.Join(filepath.Dir(doc), "images", "auth.png") {
		t.Fatalf("unexpected local path: %s", refs[0].ImagePath)
	}
	if !refs[1].IsRemote || refs[1].ImagePath != "https://example.com/architecture.png" {
		t.Fatalf("unexpected remote ref: %+v", refs[1])
	}
	if refs[2].AltText != "UI screenshot" {
		t.Fatalf("unexpected mdx img ref: %+v", refs[2])
	}
	for i, ref := range refs {
		if ref.ReferenceIndex != i {
			t.Fatalf("reference index %d = %d", i, ref.ReferenceIndex)
		}
		if ref.SectionHeading != "Authentication" {
			t.Fatalf("missing heading context: %+v", ref)
		}
	}
}

func TestParseHTMLImages(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "index.html")
	html := []byte(`<main>
<h1>API</h1>
<section><h2>Token Exchange</h2><p>Before text</p><figure><img data-src="img/token.png" alt="Token diagram"><figcaption>After text</figcaption></figure></section>
<img srcset="https://cdn.example.com/a.png 1x, https://cdn.example.com/a@2x.png 2x" alt="Remote">
</main>`)
	refs, err := ParseHTML(doc, html)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("expected 2 refs, got %d", len(refs))
	}
	if refs[0].SectionHeading != "Token Exchange" {
		t.Fatalf("unexpected heading: %+v", refs[0].HeadingPath)
	}
	if refs[0].ImagePath != filepath.Join(dir, "img", "token.png") {
		t.Fatalf("unexpected image path: %s", refs[0].ImagePath)
	}
	if refs[1].ImagePath != "https://cdn.example.com/a.png" || !refs[1].IsRemote {
		t.Fatalf("unexpected srcset ref: %+v", refs[1])
	}
}

func TestParseMarkdownUnsupportedURLSchemeRemainsRemoteForFiltering(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "guide.md")
	refs, err := ParseMarkdown(doc, `![bad](ftp://example.com/diagram.png)`)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 {
		t.Fatalf("expected 1 ref, got %d", len(refs))
	}
	if !refs[0].IsRemote || refs[0].ImagePath != "ftp://example.com/diagram.png" {
		t.Fatalf("unsupported URL scheme was not preserved as remote: %+v", refs[0])
	}
}

func TestParseMarkdownWithoutHeadingUsesEmptyHeadingPath(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "guide.md")
	refs, err := ParseMarkdown(doc, `![Diagram](images/diagram.png)`)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 {
		t.Fatalf("expected 1 ref, got %d", len(refs))
	}
	if refs[0].HeadingPath == nil {
		t.Fatalf("heading path must be empty slice, got nil: %+v", refs[0])
	}
	if len(refs[0].HeadingPath) != 0 {
		t.Fatalf("expected empty heading path, got %+v", refs[0].HeadingPath)
	}
}

func TestParseHTMLBeforeContextUsesNearestText(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "index.html")
	oldText := strings.Repeat("old context ", 80)
	html := []byte(`<main><section><p>` + oldText + `nearest before text</p><img src="diagram.png"></section></main>`)
	refs, err := ParseHTML(doc, html)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 {
		t.Fatalf("expected 1 ref, got %d", len(refs))
	}
	if !strings.Contains(refs[0].ContextBefore, "nearest before text") {
		t.Fatalf("before context does not include nearest text: %q", refs[0].ContextBefore)
	}
}

func FuzzParseMarkdown(f *testing.F) {
	f.Add("![Diagram](images/diagram.png)")
	f.Add("# Heading\n\n![Alt][ref]\n\n[ref]: https://example.com/a.png")
	f.Fuzz(func(t *testing.T, data string) {
		_, _ = ParseMarkdown("fuzz.md", data)
	})
}

func FuzzParseHTML(f *testing.F) {
	f.Add(`<main><img src="images/diagram.png" alt="Diagram"></main>`)
	f.Add(`<section><h2>Heading</h2><img srcset="https://example.com/a.png 1x"></section>`)
	f.Fuzz(func(t *testing.T, data string) {
		_, _ = ParseHTML("fuzz.html", []byte(data))
	})
}
