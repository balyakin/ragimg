package cmd

import (
	"fmt"
	"os"

	"github.com/balyakin/ragimg/internal/run"
	"github.com/spf13/cobra"
)

type exitError struct {
	code int
	err  error
}

func (e exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e exitError) Unwrap() error {
	return e.err
}

func Execute() int {
	root := newRootCommand()
	if err := root.Execute(); err != nil {
		if ee, ok := err.(exitError); ok {
			if ee.err != nil && ee.err.Error() != "" {
				fmt.Fprintln(os.Stderr, "Error:", ee.err)
			}
			return ee.code
		}
		fmt.Fprintln(os.Stderr, "Error:", err)
		return run.ExitUserError
	}
	return run.ExitSuccess
}

func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "ragimg",
		Short:         "Turn documentation images into RAG-ready text chunks",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newIndexCommand())
	root.AddCommand(newPreviewCommand())
	root.AddCommand(newReportCommand())
	root.AddCommand(newStatsCommand())
	root.AddCommand(newCompletionCommand(root))
	root.AddCommand(newVersionCommand())
	return root
}
