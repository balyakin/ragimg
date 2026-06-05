package run

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/balyakin/ragimg/internal/config"
)

func TestPreviewRejectsUnsupportedURLScheme(t *testing.T) {
	cfg := config.DefaultPreview()
	cfg.Image = "ftp://example.com/diagram.png"
	cfg.DryRun = true
	code, err := Preview(context.Background(), cfg, IO{Stdout: io.Discard, Stderr: io.Discard})
	if err == nil {
		t.Fatal("expected unsupported URL scheme error")
	}
	if code != ExitUserError {
		t.Fatalf("code = %d, want %d", code, ExitUserError)
	}
}

func TestPreviewDryRunAllowsOllamaRemoteURL(t *testing.T) {
	cfg := config.DefaultPreview()
	cfg.Provider = config.ProviderOllama
	cfg.Model = config.DefaultOllamaModel
	cfg.Detail = "auto"
	cfg.Image = "https://example.com/diagram.png"
	cfg.DryRun = true
	var stdout bytes.Buffer
	code, err := Preview(context.Background(), cfg, IO{Stdout: &stdout, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if code != ExitSuccess {
		t.Fatalf("code = %d, want %d", code, ExitSuccess)
	}
	if !strings.Contains(stdout.String(), "remote: true") {
		t.Fatalf("preview did not print remote metadata: %q", stdout.String())
	}
}

func TestPreviewRefUsesContractSourceType(t *testing.T) {
	cfg := config.DefaultPreview()
	cfg.Image = "diagram.png"
	ref, err := previewRef(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if ref.SourceType != "markdown" {
		t.Fatalf("source type = %q, want markdown", ref.SourceType)
	}
}
