package cmd

import (
	"context"
	"os"

	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/run"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func newIndexCommand() *cobra.Command {
	opts := config.DefaultIndex()
	cmd := &cobra.Command{
		Use:   "index",
		Short: "Scan local Markdown and HTML docs and export image captions",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Args = os.Args[1:]
			cfg, err := config.ResolveIndex(opts, changedFlags(cmd))
			if err != nil {
				return exitError{code: run.ExitUserError, err: err}
			}
			res, err := run.Index(context.Background(), cfg, run.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr})
			if err != nil && res.Code == 0 {
				res.Code = run.ExitInternalError
			}
			if err != nil {
				return exitError{code: res.Code, err: err}
			}
			if res.Code != run.ExitSuccess {
				return exitError{code: res.Code}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Docs, "docs", opts.Docs, "Local documentation directory")
	f.StringVar(&opts.Output, "output", opts.Output, "Output path")
	f.StringVar(&opts.Format, "format", opts.Format, "Output format: jsonl, json, csv, md")
	f.StringArrayVar(&opts.Include, "include", opts.Include, "Include document/image glob")
	f.StringArrayVar(&opts.Exclude, "exclude", opts.Exclude, "Exclude document/image glob")
	f.IntVar(&opts.MaxImages, "max-images", opts.MaxImages, "Limit new provider requests after cache lookup")
	f.StringVar(&opts.Provider, "provider", opts.Provider, "Vision provider: openai, ollama")
	f.StringVar(&opts.Model, "model", opts.Model, "Provider model override")
	f.StringVar(&opts.APIKey, "api-key", opts.APIKey, "Provider API key override")
	f.StringVar(&opts.OllamaURL, "ollama-url", opts.OllamaURL, "Ollama base URL")
	f.StringArrayVar(&opts.AllowHosts, "allow-hosts", opts.AllowHosts, "Allowed remote image host")
	f.IntVar(&opts.Workers, "workers", opts.Workers, "Concurrent workers")
	f.DurationVar(&opts.Timeout, "timeout", opts.Timeout, "Per-image request timeout")
	f.StringVar(&opts.Detail, "detail", opts.Detail, "Vision detail: low, high, auto")
	f.StringVar(&opts.PromptFile, "prompt-file", opts.PromptFile, "Custom prompt template path")
	f.StringVar(&opts.PricingFile, "pricing-file", opts.PricingFile, "Optional pricing YAML")
	f.StringVar(&opts.Cache, "cache", opts.Cache, "Cache file path")
	f.BoolVar(&opts.NoCache, "no-cache", opts.NoCache, "Disable reading and writing cache")
	f.StringVar(&opts.Resume, "resume", opts.Resume, "Progress file path")
	f.BoolVar(&opts.NoResume, "no-resume", opts.NoResume, "Ignore and remove the configured progress file before processing")
	f.BoolVar(&opts.Dedup, "dedup", opts.Dedup, "Process identical image/context pairs once")
	f.BoolVar(&opts.Verbose, "verbose", opts.Verbose, "Print per-image decisions")
	f.BoolVar(&opts.Quiet, "quiet", opts.Quiet, "Suppress progress output")
	f.BoolVar(&opts.NoColor, "no-color", opts.NoColor, "Disable colored output")
	f.StringVar(&opts.Log, "log", opts.Log, "Optional structured log file path")
	f.StringVar(&opts.LogFormat, "log-format", opts.LogFormat, "Log format: text, json")
	f.BoolVar(&opts.DryRun, "dry-run", opts.DryRun, "Scan, estimate, and exit before API calls")
	f.BoolVar(&opts.FailOnError, "fail-on-error", opts.FailOnError, "Return non-zero if any image fails")
	f.StringVar(&opts.Config, "config", opts.Config, "Config file path")
	return cmd
}

func changedFlags(cmd *cobra.Command) config.FlagSet {
	out := config.FlagSet{}
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		out[f.Name] = f.Changed
	})
	return out
}
