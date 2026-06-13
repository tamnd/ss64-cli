package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

func (a *App) searchCmd() *cobra.Command {
	var shell string
	var limit int

	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search command list by name or description",
		Long: `Search the SS64 command index for commands matching a substring query.

The search is case-insensitive and checks both the command name and description.

Example:
  ss64 search grep
  ss64 search "file" --shell bash --limit 10`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := strings.ToLower(args[0])
			a.progressf("searching %s for %q...", shell, args[0])
			cmds, err := a.client.ListCommands(cmd.Context(), shell)
			if err != nil {
				return codeError(exitError, err)
			}
			var results []any
			for _, c := range cmds {
				if strings.Contains(strings.ToLower(c.Name), query) ||
					strings.Contains(strings.ToLower(c.Description), query) {
					results = append(results, c)
				}
			}
			if limit > 0 && limit < len(results) {
				results = results[:limit]
			}
			return a.renderOrEmpty(results, len(results))
		},
	}
	cmd.Flags().StringVar(&shell, "shell", "bash", "shell: bash|ps|cmd|osx")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of results (0 = all)")
	return cmd
}
