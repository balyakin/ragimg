package run

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/parser"
	"github.com/balyakin/ragimg/internal/vision"
)

func Preview(ctx context.Context, cfg config.Preview, io IO) (int, error) {
	if io.Stdout == nil {
		io.Stdout = os.Stdout
	}
	if io.Stderr == nil {
		io.Stderr = os.Stderr
	}
	ref, err := previewRef(cfg)
	if err != nil {
		return ExitUserError, err
	}
	template, err := vision.LoadPromptTemplate(cfg.PromptFile)
	if err != nil {
		return ExitUserError, err
	}
	prompt, err := vision.RenderPrompt(template, ref)
	if err != nil {
		return ExitUserError, err
	}
	if cfg.DryRun {
		fmt.Fprintln(io.Stdout, "Prompt:")
		fmt.Fprintln(io.Stdout, prompt)
		fmt.Fprintln(io.Stdout)
		fmt.Fprintln(io.Stdout, "Image metadata:")
		fmt.Fprintf(io.Stdout, "path: %s\n", ref.ImagePath)
		fmt.Fprintf(io.Stdout, "remote: %t\n", ref.IsRemote)
		fmt.Fprintf(io.Stdout, "alt: %s\n", ref.AltText)
		fmt.Fprintf(io.Stdout, "context: %s\n", ref.ContextBefore)
		fmt.Fprintf(io.Stdout, "provider: %s\n", cfg.Provider)
		fmt.Fprintf(io.Stdout, "model: %s\n", cfg.Model)
		fmt.Fprintf(io.Stdout, "detail: %s\n", cfg.Detail)
		return ExitSuccess, nil
	}
	if cfg.Provider == config.ProviderOllama && ref.IsRemote {
		return ExitUserError, fmt.Errorf("ollama provider supports local images only; remote image URLs are unsupported")
	}
	if cfg.Provider == config.ProviderOpenAI && cfg.APIKey == "" {
		return ExitUserError, fmt.Errorf("API key required for openai provider. Set OPENAI_API_KEY, pass --api-key, use --dry-run, or run with --provider ollama")
	}
	client := previewClient(cfg, template)
	cap := client.Describe(ctx, ref)
	if cap.Error != nil {
		return ExitProviderError, cap.Error
	}
	fmt.Fprintln(io.Stdout, cap.Text)
	return ExitSuccess, nil
}

func previewRef(cfg config.Preview) (parser.ImageRef, error) {
	ref := parser.ImageRef{
		SourceFile:     "",
		SourceType:     "markdown",
		OriginalPath:   cfg.Image,
		AltText:        cfg.Alt,
		ContextBefore:  parser.NormalizeContext(cfg.Context),
		ReferenceIndex: 0,
	}
	if u, err := url.Parse(cfg.Image); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		ref.ImagePath = cfg.Image
		ref.IsRemote = true
		return ref, nil
	}
	if isUnsupportedPreviewURL(cfg.Image) {
		return ref, fmt.Errorf("--image must be a local path or an http/https URL")
	}
	abs, err := filepath.Abs(cfg.Image)
	if err != nil {
		return ref, err
	}
	ref.ImagePath = filepath.Clean(abs)
	ref.SourceFile = ref.ImagePath
	return ref, nil
}

func isUnsupportedPreviewURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return false
	}
	return strings.Contains(raw, "://") || strings.HasPrefix(strings.ToLower(raw), "data:")
}

func previewClient(cfg config.Preview, template string) vision.Client {
	if cfg.Provider == config.ProviderOllama {
		return vision.NewOllama(cfg.OllamaURL, cfg.Model, template, cfg.Timeout)
	}
	return vision.NewOpenAI(cfg.APIKey, cfg.Model, cfg.Detail, template, cfg.Timeout)
}
