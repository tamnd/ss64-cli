package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) listCmd() *cobra.Command {
	var shell string
	var limit int

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List all commands for a shell",
		Long: `List all commands from the SS64 reference for the chosen shell.

Shells: bash (default), ps (PowerShell), cmd (Windows CMD), osx (macOS).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a.progressf("fetching %s command list...", shell)
			cmds, err := a.client.ListCommands(cmd.Context(), shell)
			if err != nil {
				return codeError(exitError, err)
			}
			if limit > 0 && limit < len(cmds) {
				cmds = cmds[:limit]
			}
			return a.renderOrEmpty(cmds, len(cmds))
		},
	}
	cmd.Flags().StringVar(&shell, "shell", "bash", "shell: bash|ps|cmd|osx")
	cmd.Flags().IntVar(&limit, "limit", 30, "maximum number of commands to return (0 = all)")
	return cmd
}
