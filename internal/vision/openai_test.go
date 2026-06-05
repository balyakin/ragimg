package vision

import (
	"strings"
	"testing"

	"github.com/balyakin/ragimg/internal/parser"
)

func TestOpenAIImageURLRejectsSVGInDottedDirectory(t *testing.T) {
	path := t.TempDir() + "/assets.v1/diagram.svg"
	ref := parser.ImageRef{ImagePath: path}
	_, err := openAIImageURL(ref)
	if err == nil || !strings.Contains(err.Error(), "SVG input is unsupported") {
		t.Fatalf("expected SVG unsupported error, got %v", err)
	}
}
