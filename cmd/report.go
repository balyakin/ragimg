package cmd

import (
	"os"

	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/run"
	"github.com/spf13/cobra"
)

func newReportCommand() *cobra.Command {
	opts := config.DefaultReport()
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Generate a static HTML audit report from chunks",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.ResolveReport(opts)
			if err != nil {
				return exitError{code: run.ExitUserError, err: err}
			}
			code, err := run.Report(cfg, run.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr})
			if err != nil {
				return exitError{code: code, err: err}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Input, "input", opts.Input, "Input JSONL path or - for stdin")
	f.StringVar(&opts.Output, "output", opts.Output, "Output HTML path or - for stdout")
	f.StringVar(&opts.DocsRoot, "docs-root", opts.DocsRoot, "Docs root for resolving local previews")
	f.Int64Var(&opts.MaxEmbedBytes, "max-embed-bytes", opts.MaxEmbedBytes, "Maximum local image bytes to embed")
	f.BoolVar(&opts.NoEmbedImages, "no-embed-images", opts.NoEmbedImages, "Reference local images instead of embedding")
	f.BoolVar(&opts.NoColor, "no-color", opts.NoColor, "Disable colored output")
	f.BoolVar(&opts.Quiet, "quiet", opts.Quiet, "Suppress report progress output")
	return cmd
}
