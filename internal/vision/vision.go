package vision

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/balyakin/ragimg/internal/hashutil"
	"github.com/balyakin/ragimg/internal/parser"
)

type Caption struct {
	Ref      parser.ImageRef
	Text     string
	Tokens   int
	Provider string
	Model    string
	Detail   string
	Error    error
}

type Client interface {
	Describe(ctx context.Context, ref parser.ImageRef) Caption
	ProviderName() string
	ModelName() string
}

const DefaultPromptTemplate = `Describe this documentation image for retrieval in a RAG system.

Success criteria:
- Be specific and technical.
- Preserve visible labels, numbers, arrows, relationships, table data, UI text, and code.
- Preserve non-English visible text verbatim instead of translating it unless the surrounding documentation clearly
  asks for translation.
- Explain why the image matters in the surrounding documentation.
- If the image is decorative, say "decorative image" and keep the answer short.
- Do not invent details that are not visible or supported by context.
- Output only the caption text.

Alt text:
{{ALT_TEXT}}

Section heading:
{{SECTION_HEADING}}

Heading path:
{{HEADING_PATH}}

Context before:
{{CONTEXT_BEFORE}}

Context after:
{{CONTEXT_AFTER}}
`

func LoadPromptTemplate(path string) (string, error) {
	if path == "" {
		return DefaultPromptTemplate, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read prompt file: %w", err)
	}
	return string(data), nil
}

func RenderPrompt(template string, ref parser.ImageRef) (string, error) {
	replacements := map[string]string{
		"ALT_TEXT":        ref.AltText,
		"SECTION_HEADING": ref.SectionHeading,
		"HEADING_PATH":    strings.Join(ref.HeadingPath, " > "),
		"CONTEXT_BEFORE":  ref.ContextBefore,
		"CONTEXT_AFTER":   ref.ContextAfter,
	}
	out := template
	for key, val := range replacements {
		out = strings.ReplaceAll(out, "{{"+key+"}}", val)
	}
	if idx := strings.Index(out, "{{"); idx >= 0 {
		end := strings.Index(out[idx:], "}}")
		if end >= 0 {
			return "", fmt.Errorf("unknown prompt placeholder %s", out[idx:idx+end+2])
		}
	}
	return out, nil
}

func PromptVersion() string {
	return hashutil.PromptVersion
}

func MIMEType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}
