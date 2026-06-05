package report

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/balyakin/ragimg/internal/fileutil"
	"github.com/balyakin/ragimg/internal/output"
)

type Options struct {
	OutputPath    string
	DocsRoot      string
	MaxEmbedBytes int64
	NoEmbedImages bool
	WarningWriter io.Writer
}

type Result struct {
	HTML              []byte
	NonEmbeddedAssets []string
	Warnings          []string
}

type pageData struct {
	GeneratedAt       string
	TotalChunks       int
	UniqueImages      int
	Providers         []string
	Models            []string
	Sources           []string
	Cards             []card
	NonEmbeddedAssets []string
}

type card struct {
	ID             string
	Caption        string
	AltText        string
	SectionHeading string
	SourceFile     string
	ImagePath      string
	Provider       string
	Model          string
	Detail         string
	CacheStatus    string
	PreviewSrc     string
	PreviewAlt     string
	PreviewMissing bool
	Placeholder    string
}

func Generate(chunks []output.Chunk, opts Options) (Result, error) {
	var result Result
	data := pageData{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		TotalChunks: len(chunks),
	}
	images := map[string]bool{}
	providers := map[string]bool{}
	models := map[string]bool{}
	sources := map[string]bool{}
	nonEmbedded := map[string]bool{}
	for _, chunk := range chunks {
		images[chunk.Metadata.ImagePath] = true
		providers[chunk.Metadata.Provider] = true
		models[chunk.Metadata.Provider+"/"+chunk.Metadata.Model+"/"+chunk.Metadata.Detail] = true
		sources[chunk.Metadata.SourceFile] = true
		c := card{
			ID:             chunk.ID,
			Caption:        chunk.Text,
			AltText:        chunk.Metadata.AltText,
			SectionHeading: chunk.Metadata.SectionHeading,
			SourceFile:     chunk.Metadata.SourceFile,
			ImagePath:      chunk.Metadata.ImagePath,
			Provider:       chunk.Metadata.Provider,
			Model:          chunk.Metadata.Model,
			Detail:         chunk.Metadata.Detail,
			CacheStatus:    cacheStatus(chunk.Metadata.Cached),
			PreviewAlt:     previewAlt(chunk),
		}
		src, placeholder, embedded, warn := previewSource(chunk, opts)
		if warn != "" {
			result.Warnings = append(result.Warnings, warn)
			if opts.WarningWriter != nil {
				fmt.Fprintln(opts.WarningWriter, "Warning:", warn)
			}
		}
		c.PreviewSrc = src
		c.Placeholder = placeholder
		c.PreviewMissing = src == ""
		if src != "" && !embedded {
			nonEmbedded[src] = true
		}
		data.Cards = append(data.Cards, c)
	}
	data.UniqueImages = len(images)
	data.Providers = sortedKeys(providers)
	data.Models = sortedKeys(models)
	data.Sources = sortedKeys(sources)
	data.NonEmbeddedAssets = sortedKeys(nonEmbedded)
	result.NonEmbeddedAssets = data.NonEmbeddedAssets
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, data); err != nil {
		return result, err
	}
	result.HTML = buf.Bytes()
	return result, nil
}

func Write(path string, html []byte, stdout io.Writer) error {
	if path == "-" {
		_, err := stdout.Write(html)
		return err
	}
	parent := filepath.Dir(path)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		if err == nil {
			err = fmt.Errorf("%s is not a directory", parent)
		}
		return fmt.Errorf("report output parent directory invalid: %w", err)
	}
	return fileutil.WriteFileAtomic(path, html, 0o644)
}

func previewSource(chunk output.Chunk, opts Options) (src, placeholder string, embedded bool, warn string) {
	if chunk.Metadata.IsRemote {
		return "", "Remote preview unavailable. The report does not fetch remote images.", false, ""
	}
	abs := chunk.Metadata.ImagePath
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(opts.DocsRoot, filepath.FromSlash(chunk.Metadata.ImagePath))
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", "Preview unavailable. Local image was not found.", false, fmt.Sprintf("preview not found for %s", chunk.Metadata.ImagePath)
	}
	ext := strings.ToLower(filepath.Ext(abs))
	if !opts.NoEmbedImages && ext != ".svg" && info.Size() <= opts.MaxEmbedBytes {
		data, err := os.ReadFile(abs)
		if err != nil {
			return "", "Preview unavailable. Local image could not be read.", false, fmt.Sprintf("preview unreadable for %s", chunk.Metadata.ImagePath)
		}
		mimeType := mime.TypeByExtension(ext)
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
		return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), "", true, ""
	}
	ref := relativePreviewRef(abs, opts.OutputPath)
	return ref, "", false, ""
}

func relativePreviewRef(abs, outputPath string) string {
	if outputPath == "-" {
		return filepath.ToSlash(abs)
	}
	base := filepath.Dir(outputPath)
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}

func cacheStatus(cached bool) string {
	if cached {
		return "cache hit"
	}
	return "new"
}

func previewAlt(chunk output.Chunk) string {
	if chunk.Metadata.AltText != "" {
		return chunk.Metadata.AltText
	}
	if chunk.Metadata.SectionHeading != "" {
		return "Image for " + chunk.Metadata.SectionHeading
	}
	return "Documentation image preview"
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func DefaultDocsRoot(inputPath string, explicit string, warn io.Writer) string {
	if explicit != "" {
		abs, err := fileutil.AbsClean(explicit)
		if err == nil {
			return abs
		}
		return explicit
	}
	if inputPath != "-" {
		data, err := os.ReadFile(inputPath + ".run.json")
		if err == nil {
			var m struct {
				DocsRoot string `json:"docs_root"`
			}
			if jsonErr := json.Unmarshal(data, &m); jsonErr == nil && m.DocsRoot != "" {
				return m.DocsRoot
			}
		}
	}
	cwd, _ := os.Getwd()
	if warn != nil {
		fmt.Fprintln(warn, "Warning: --docs-root not provided and no sibling run manifest found; resolving previews from current working directory.")
	}
	return cwd
}

var reportTemplate = template.Must(template.New("report").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>ragimg audit report</title>
  <style>
    :root { color-scheme: light; --ink:#17211b; --muted:#5e6b63; --line:#d8ded9; --bg:#fbfcfb; --panel:#ffffff; --accent:#176b5b; --warn:#8a4b0f; }
    * { box-sizing: border-box; }
    body { margin:0; font-family: ui-sans-serif, system-ui, -apple-system, Segoe UI, sans-serif; color:var(--ink); background:var(--bg); }
    header { padding:28px 32px 18px; border-bottom:1px solid var(--line); background:#fff; }
    h1 { margin:0 0 10px; font-size:28px; line-height:1.2; letter-spacing:0; }
    h2 { margin:0 0 12px; font-size:18px; line-height:1.3; letter-spacing:0; }
    p { line-height:1.55; }
    .summary { display:grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap:12px; margin-top:16px; }
    .metric { border:1px solid var(--line); border-radius:8px; padding:12px; background:#f7faf8; }
    .metric strong { display:block; font-size:24px; }
    .toolbar { position:sticky; top:0; z-index:2; display:grid; grid-template-columns:minmax(220px, 1fr) minmax(180px, 300px); gap:12px; padding:14px 32px; border-bottom:1px solid var(--line); background:rgba(251,252,251,.97); }
    label { display:block; font-weight:650; font-size:13px; margin-bottom:6px; }
    input, select { width:100%; border:1px solid var(--line); border-radius:6px; padding:10px 12px; font:inherit; background:#fff; color:var(--ink); }
    input:focus, select:focus { outline:3px solid rgba(23,107,91,.22); border-color:var(--accent); }
    main { padding:24px 32px 40px; }
    .grid { display:grid; grid-template-columns:repeat(auto-fill, minmax(310px, 1fr)); gap:18px; }
    article { border:1px solid var(--line); border-radius:8px; background:var(--panel); overflow:hidden; }
    .preview { display:flex; align-items:center; justify-content:center; min-height:220px; border-bottom:1px solid var(--line); background:#eef3f0; }
    .preview img { display:block; max-width:100%; max-height:320px; object-fit:contain; }
    .placeholder { padding:24px; color:var(--muted); text-align:center; }
    .body { padding:16px; }
    .caption { white-space:pre-wrap; margin:0 0 14px; }
    dl { display:grid; grid-template-columns:110px minmax(0,1fr); gap:7px 10px; margin:0; font-size:13px; }
    dt { color:var(--muted); }
    dd { margin:0; overflow-wrap:anywhere; }
    .assets { margin:26px 0 0; border-top:1px solid var(--line); padding-top:18px; color:var(--muted); }
    .hidden { display:none; }
    @media (max-width: 720px) { header, main { padding-left:16px; padding-right:16px; } .toolbar { grid-template-columns:1fr; padding-left:16px; padding-right:16px; } dl { grid-template-columns:1fr; } }
  </style>
</head>
<body>
  <header>
    <h1>ragimg audit report</h1>
    <p>Generated at {{.GeneratedAt}}</p>
    <section class="summary" aria-label="Summary">
      <div class="metric"><span>Total chunks</span><strong>{{.TotalChunks}}</strong></div>
      <div class="metric"><span>Unique images</span><strong>{{.UniqueImages}}</strong></div>
      <div class="metric"><span>Providers</span><strong>{{len .Providers}}</strong></div>
      <div class="metric"><span>Models</span><strong>{{len .Models}}</strong></div>
    </section>
  </header>
  <section class="toolbar" aria-label="Filters">
    <div>
      <label for="search">Search captions</label>
      <input id="search" type="search" autocomplete="off">
    </div>
    <div>
      <label for="source">Source file</label>
      <select id="source">
        <option value="">All sources</option>
        {{range .Sources}}<option value="{{.}}">{{.}}</option>{{end}}
      </select>
    </div>
  </section>
  <main>
    <section class="grid" id="grid" aria-label="Image captions">
      {{range .Cards}}
      <article data-source="{{.SourceFile}}" data-search="{{.Caption}} {{.AltText}} {{.SectionHeading}} {{.SourceFile}} {{.ImagePath}}">
        <div class="preview">
          {{if .PreviewMissing}}
            <div class="placeholder">{{.Placeholder}}</div>
          {{else}}
            <img src="{{.PreviewSrc}}" alt="{{.PreviewAlt}}">
          {{end}}
        </div>
        <div class="body">
          <h2>{{.SectionHeading}}</h2>
          <p class="caption">{{.Caption}}</p>
          <dl>
            <dt>Alt text</dt><dd>{{.AltText}}</dd>
            <dt>Source</dt><dd>{{.SourceFile}}</dd>
            <dt>Image</dt><dd>{{.ImagePath}}</dd>
            <dt>Provider</dt><dd>{{.Provider}} / {{.Model}} / {{.Detail}}</dd>
            <dt>Cache</dt><dd>{{.CacheStatus}}</dd>
          </dl>
        </div>
      </article>
      {{end}}
    </section>
    {{if .NonEmbeddedAssets}}
    <section class="assets" aria-label="Non-embedded assets">
      <h2>Non-embedded assets</h2>
      <ul>{{range .NonEmbeddedAssets}}<li>{{.}}</li>{{end}}</ul>
    </section>
    {{end}}
  </main>
  <script>
    const search = document.getElementById('search');
    const source = document.getElementById('source');
    const cards = Array.from(document.querySelectorAll('article'));
    function applyFilters() {
      const q = search.value.trim().toLowerCase();
      const src = source.value;
      for (const card of cards) {
        const matchesText = !q || card.dataset.search.toLowerCase().includes(q);
        const matchesSource = !src || card.dataset.source === src;
        card.classList.toggle('hidden', !(matchesText && matchesSource));
      }
    }
    search.addEventListener('input', applyFilters);
    source.addEventListener('change', applyFilters);
  </script>
</body>
</html>
`))
