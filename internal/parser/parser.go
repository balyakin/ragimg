package parser

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/balyakin/ragimg/internal/fileutil"
	"golang.org/x/net/html"
)

var (
	markdownRefRe = regexp.MustCompile(`(?m)^\s*\[([^\]]+)\]:\s*(\S+)(?:\s+["'(]([^"')]+)["')])?\s*$`)
	htmlAttrRe    = regexp.MustCompile(`(?is)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*("([^"]*)"|'([^']*)'|([^\s"'>/]+))`)
	headingRe     = regexp.MustCompile(`(?m)^(#{1,6})\s+(.+?)\s*#*\s*$`)
)

type ParseError struct {
	Path string
	Err  error
}

func (e ParseError) Error() string {
	return fmt.Sprintf("%s: %v", e.Path, e.Err)
}

func (e ParseError) Unwrap() error {
	return e.Err
}

func ParseFile(path string) ([]ImageRef, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".md", ".mdx":
		return ParseMarkdownFile(path)
	case ".html", ".htm":
		return ParseHTMLFile(path)
	default:
		return nil, fmt.Errorf("unsupported document extension %q", ext)
	}
}

func ParseMarkdownFile(path string) ([]ImageRef, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, ParseError{Path: path, Err: err}
	}
	return ParseMarkdown(path, string(data))
}

func ParseHTMLFile(path string) ([]ImageRef, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, ParseError{Path: path, Err: err}
	}
	return ParseHTML(path, data)
}

func IsSupportedDoc(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".mdx", ".html", ".htm":
		return true
	default:
		return false
	}
}

func IsSupportedImage(path string) bool {
	ext := strings.ToLower(filepath.Ext(stripURLLikeSuffix(path)))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return true
	default:
		return false
	}
}

type mdRefDef struct {
	src   string
	title string
}

type imageCandidate struct {
	pos   int
	end   int
	src   string
	alt   string
	title string
}

type headingPoint struct {
	pos   int
	level int
	text  string
	stack []string
}

func ParseMarkdown(path, text string) ([]ImageRef, error) {
	headings := markdownHeadings(text)
	refDefs := markdownRefDefs(text)
	candidates := markdownImageCandidates(text, refDefs)
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].pos < candidates[j].pos })
	refs := make([]ImageRef, 0, len(candidates))
	for i, c := range candidates {
		ref, err := buildRef(path, "markdown", c.src, c.alt, c.title)
		if err != nil {
			continue
		}
		h := headingFor(headings, c.pos)
		ref.SectionHeading = h.text
		ref.HeadingPath = cleanHeadingPath(h.stack)
		ref.ContextBefore = contextBefore(text, c.pos, 300)
		ref.ContextAfter = contextAfter(text, c.end, 300)
		ref.ReferenceIndex = i
		refs = append(refs, ref)
	}
	return refs, nil
}

func markdownRefDefs(text string) map[string]mdRefDef {
	out := map[string]mdRefDef{}
	matches := markdownRefRe.FindAllStringSubmatch(text, -1)
	for _, m := range matches {
		id := strings.ToLower(strings.TrimSpace(m[1]))
		if id == "" {
			continue
		}
		out[id] = mdRefDef{src: strings.TrimSpace(m[2]), title: strings.TrimSpace(m[3])}
	}
	return out
}

func markdownImageCandidates(text string, refs map[string]mdRefDef) []imageCandidate {
	var out []imageCandidate
	for i := 0; i < len(text); {
		next := strings.Index(text[i:], "![")
		if next < 0 {
			break
		}
		pos := i + next
		altStart := pos + 2
		altEnd := strings.IndexByte(text[altStart:], ']')
		if altEnd < 0 {
			i = altStart
			continue
		}
		altEnd += altStart
		alt := text[altStart:altEnd]
		if altEnd+1 >= len(text) {
			i = altEnd + 1
			continue
		}
		switch text[altEnd+1] {
		case '(':
			close := findClosingParen(text, altEnd+2)
			if close < 0 {
				i = altEnd + 2
				continue
			}
			src, title := parseMarkdownDestination(text[altEnd+2 : close])
			if src != "" {
				out = append(out, imageCandidate{pos: pos, end: close + 1, src: src, alt: alt, title: title})
			}
			i = close + 1
		case '[':
			idEnd := strings.IndexByte(text[altEnd+2:], ']')
			if idEnd < 0 {
				i = altEnd + 2
				continue
			}
			idEnd += altEnd + 2
			id := strings.TrimSpace(text[altEnd+2 : idEnd])
			if id == "" {
				id = alt
			}
			if def, ok := refs[strings.ToLower(id)]; ok {
				out = append(out, imageCandidate{pos: pos, end: idEnd + 1, src: def.src, alt: alt, title: def.title})
			}
			i = idEnd + 1
		default:
			i = altEnd + 1
		}
	}
	for _, loc := range regexp.MustCompile(`(?is)<img\b[^>]*>`).FindAllStringIndex(text, -1) {
		tag := text[loc[0]:loc[1]]
		attrs := parseHTMLAttrs(tag)
		src := firstNonEmpty(attrs["src"], attrs["data-src"], attrs["data-original"], attrs["data-lazy-src"])
		if src != "" {
			out = append(out, imageCandidate{pos: loc[0], end: loc[1], src: src, alt: attrs["alt"], title: attrs["title"]})
		}
	}
	return out
}

func findClosingParen(text string, start int) int {
	escaped := false
	for i := start; i < len(text); i++ {
		if escaped {
			escaped = false
			continue
		}
		if text[i] == '\\' {
			escaped = true
			continue
		}
		if text[i] == ')' {
			return i
		}
	}
	return -1
}

func parseMarkdownDestination(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if strings.HasPrefix(raw, "<") {
		if end := strings.Index(raw, ">"); end > 0 {
			src := raw[1:end]
			title := strings.TrimSpace(raw[end+1:])
			return src, trimTitle(title)
		}
	}
	inQuote := byte(0)
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if inQuote != 0 {
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\n' {
			src := strings.TrimSpace(raw[:i])
			title := trimTitle(strings.TrimSpace(raw[i:]))
			return src, title
		}
	}
	return raw, ""
}

func trimTitle(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, `"'()`)
	return strings.TrimSpace(raw)
}

func markdownHeadings(text string) []headingPoint {
	matches := headingRe.FindAllStringSubmatchIndex(text, -1)
	var points []headingPoint
	stack := map[int]string{}
	for _, m := range matches {
		level := m[3] - m[2]
		title := strings.TrimSpace(text[m[4]:m[5]])
		for l := level; l <= 6; l++ {
			delete(stack, l)
		}
		stack[level] = title
		var path []string
		for l := 1; l <= 6; l++ {
			if h := stack[l]; h != "" {
				path = append(path, h)
			}
		}
		points = append(points, headingPoint{pos: m[0], level: level, text: title, stack: path})
	}
	return points
}

func headingFor(points []headingPoint, pos int) headingPoint {
	var out headingPoint
	for _, p := range points {
		if p.pos > pos {
			break
		}
		out = p
	}
	return out
}

func ParseHTML(path string, data []byte) ([]ImageRef, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ParseError{Path: path, Err: err}
	}
	var refs []ImageRef
	var headingStack []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if level := headingLevel(n.Data); level > 0 {
				text := NormalizeContext(textContent(n))
				if text != "" {
					if len(headingStack) >= level {
						headingStack = headingStack[:level-1]
					}
					for len(headingStack) < level-1 {
						headingStack = append(headingStack, "")
					}
					headingStack = append(headingStack, text)
				}
			}
			if n.Data == "img" {
				attrs := nodeAttrs(n)
				src := firstNonEmpty(attrs["src"], srcsetFirst(attrs["srcset"]), attrs["data-src"], attrs["data-original"], attrs["data-lazy-src"])
				if src != "" {
					ref, err := buildRef(path, "html", src, attrs["alt"], attrs["title"])
					if err == nil {
						ref.ReferenceIndex = len(refs)
						ref.HeadingPath = cleanHeadingPath(headingStack)
						if len(ref.HeadingPath) > 0 {
							ref.SectionHeading = ref.HeadingPath[len(ref.HeadingPath)-1]
						}
						before, after := htmlContextAround(n)
						ref.ContextBefore = before
						ref.ContextAfter = after
						refs = append(refs, ref)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return refs, nil
}

func buildRef(sourceFile, sourceType, original, alt, title string) (ImageRef, error) {
	original = html.UnescapeString(strings.TrimSpace(original))
	ref := ImageRef{
		SourceFile:   filepath.Clean(sourceFile),
		SourceType:   sourceType,
		OriginalPath: original,
		AltText:      html.UnescapeString(strings.TrimSpace(alt)),
		Title:        html.UnescapeString(strings.TrimSpace(title)),
	}
	if isRemoteURLLike(original) {
		ref.ImagePath = original
		ref.IsRemote = true
		return ref, nil
	}
	local, err := fileutil.ResolveLocalRef(sourceFile, original)
	if err != nil {
		return ref, err
	}
	ref.ImagePath = local
	return ref, nil
}

func contextBefore(text string, pos, limit int) string {
	if pos <= 0 {
		return ""
	}
	prefix := text[:pos]
	return NormalizeContext(lastRunes(prefix, limit))
}

func contextAfter(text string, pos, limit int) string {
	if pos >= len(text) {
		return ""
	}
	return NormalizeContext(firstRunes(text[pos:], limit))
}

func lastRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	start := len(runes) - limit
	for i := start; i < len(runes); i++ {
		if runes[i] == '\n' || runes[i] == '.' {
			return string(runes[i+1:])
		}
	}
	return string(runes[start:])
}

func firstRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	end := limit
	for i := end - 1; i > 0; i-- {
		if runes[i] == '\n' || runes[i] == '.' {
			return string(runes[:i+1])
		}
	}
	return string(runes[:end])
}

func parseHTMLAttrs(tag string) map[string]string {
	attrs := map[string]string{}
	for _, m := range htmlAttrRe.FindAllStringSubmatch(tag, -1) {
		value := firstNonEmpty(m[3], m[4], m[5])
		attrs[strings.ToLower(m[1])] = html.UnescapeString(value)
	}
	return attrs
}

func nodeAttrs(n *html.Node) map[string]string {
	attrs := map[string]string{}
	for _, a := range n.Attr {
		attrs[strings.ToLower(a.Key)] = html.UnescapeString(a.Val)
	}
	return attrs
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func srcsetFirst(srcset string) string {
	if srcset == "" {
		return ""
	}
	first := strings.Split(srcset, ",")[0]
	fields := strings.Fields(first)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func headingLevel(tag string) int {
	if len(tag) == 2 && tag[0] == 'h' && tag[1] >= '1' && tag[1] <= '6' {
		return int(tag[1] - '0')
	}
	return 0
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
			b.WriteByte(' ')
		}
		if cur.Type == html.ElementNode && (cur.Data == "script" || cur.Data == "style") {
			return
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func htmlContextAround(img *html.Node) (string, string) {
	parent := meaningfulParent(img)
	var before, after strings.Builder
	seen := false
	for c := parent.FirstChild; c != nil; c = c.NextSibling {
		if c == img {
			seen = true
			continue
		}
		text := textContent(c)
		if !seen {
			before.WriteString(text)
			before.WriteByte(' ')
		} else {
			after.WriteString(text)
			after.WriteByte(' ')
		}
	}
	return NormalizeContext(lastRunes(before.String(), 300)), NormalizeContext(firstRunes(after.String(), 300))
}

func meaningfulParent(n *html.Node) *html.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type != html.ElementNode {
			continue
		}
		switch p.Data {
		case "p", "li", "figure", "section", "article", "main", "div", "td", "tr":
			return p
		}
	}
	if n.Parent != nil {
		return n.Parent
	}
	return n
}

func cleanHeadingPath(in []string) []string {
	out := make([]string, 0, len(in))
	for _, h := range in {
		h = strings.TrimSpace(h)
		if h != "" {
			out = append(out, h)
		}
	}
	return out
}

func stripURLLikeSuffix(path string) string {
	if u, err := url.Parse(path); err == nil && u.Path != "" {
		return u.Path
	}
	return fileutil.StripLocalQueryFragment(path)
}

func isRemoteURLLike(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return false
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		return u.Host != ""
	}
	return strings.Contains(raw, "://") || strings.HasPrefix(strings.ToLower(raw), "data:")
}
