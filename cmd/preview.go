package cmd

import (
	"context"
	"os"

	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/run"
	"github.com/spf13/cobra"
)

func newPreviewCommand() *cobra.Command {
	opts := config.DefaultPreview()
	cmd := &cobra.Command{
		Use:   "preview",
		Short: "Describe one image or show the resolved prompt in dry-run mode",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.ResolvePreview(opts)
			if err != nil {
				return exitError{code: run.ExitUserError, err: err}
			}
			code, err := run.Preview(context.Background(), cfg, run.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr})
			if err != nil {
				return exitError{code: code, err: err}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Image, "image", opts.Image, "Local image path or http(s) URL")
	f.StringVar(&opts.Context, "context", opts.Context, "Surrounding documentation context")
	f.StringVar(&opts.Alt, "alt", opts.Alt, "Image alt text")
	f.StringVar(&opts.Provider, "provider", opts.Provider, "Vision provider: openai, ollama")
	f.StringVar(&opts.Model, "model", opts.Model, "Provider model override")
	f.StringVar(&opts.APIKey, "api-key", opts.APIKey, "Provider API key override")
	f.StringVar(&opts.OllamaURL, "ollama-url", opts.OllamaURL, "Ollama base URL")
	f.StringVar(&opts.Detail, "detail", opts.Detail, "Vision detail: low, high, auto")
	f.StringVar(&opts.PromptFile, "prompt-file", opts.PromptFile, "Custom prompt template path")
	f.DurationVar(&opts.Timeout, "timeout", opts.Timeout, "Per-image request timeout")
	f.BoolVar(&opts.NoColor, "no-color", opts.NoColor, "Disable colored output")
	f.BoolVar(&opts.DryRun, "dry-run", opts.DryRun, "Print prompt and metadata without API calls")
	return cmd
}
