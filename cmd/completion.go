package cmd

import (
	"fmt"

	"github.com/balyakin/ragimg/internal/run"
	"github.com/spf13/cobra"
)

func newCompletionCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "completion bash|zsh|fish|powershell",
		Short: "Generate shell completion scripts",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var err error
			switch args[0] {
			case "bash":
				err = root.GenBashCompletion(cmd.OutOrStdout())
			case "zsh":
				err = root.GenZshCompletion(cmd.OutOrStdout())
			case "fish":
				err = root.GenFishCompletion(cmd.OutOrStdout(), true)
			case "powershell":
				err = root.GenPowerShellCompletion(cmd.OutOrStdout())
			default:
				return exitError{code: run.ExitUserError, err: fmt.Errorf("unsupported shell %q", args[0])}
			}
			if err != nil {
				return exitError{code: run.ExitInternalError, err: err}
			}
			return nil
		},
	}
}
