package cmd

import (
	"os"

	"github.com/balyakin/ragimg/internal/config"
	"github.com/balyakin/ragimg/internal/run"
	"github.com/spf13/cobra"
)

func newStatsCommand() *cobra.Command {
	opts := config.Stats{}
	inputChanged := false
	cmd := &cobra.Command{
		Use:   "stats [chunks.jsonl|-]",
		Short: "Print summary statistics for chunk output",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && !inputChanged {
				opts.Input = args[0]
			}
			cfg, err := config.ResolveStats(opts)
			if err != nil {
				return exitError{code: run.ExitUserError, err: err}
			}
			code, err := run.Stats(cfg, run.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr})
			if err != nil {
				return exitError{code: code, err: err}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.Input, "input", opts.Input, "Input JSONL path or - for stdin")
	cmd.PreRun = func(cmd *cobra.Command, args []string) {
		inputChanged = cmd.Flags().Changed("input")
	}
	return cmd
}
