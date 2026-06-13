package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func (a *App) cmdCmd() *cobra.Command {
	var shell string

	cmd := &cobra.Command{
		Use:   "cmd <name>",
		Short: "Show reference for a specific command",
		Long: `Fetch and display the SS64 reference page for a command.

Example:
  ss64 cmd grep
  ss64 cmd grep --shell bash
  ss64 cmd Get-Item --shell ps`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			a.progressf("fetching %s/%s...", shell, name)
			detail, err := a.client.GetCommand(cmd.Context(), name, shell)
			if err != nil {
				return codeError(exitError, fmt.Errorf("command %q not found in %s: %w", name, shell, err))
			}
			return a.render(detail)
		},
	}
	cmd.Flags().StringVar(&shell, "shell", "bash", "shell: bash|ps|cmd|osx")
	return cmd
}
