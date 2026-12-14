package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newDeleteCmd(app *App) *cobra.Command {
	var jsonOutput bool

	cmd := &cobra.Command{
		Use:     "delete <command-id>",
		Aliases: []string{"rm", "remove"},
		Short:   "Delete a registered shortcut command",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			_, repo, err := app.openWorkspace()
			if err != nil {
				return err
			}
			id := args[0]
			if err := repo.Delete(id); err != nil {
				return err
			}
			if jsonOutput {
				return writeJSON(app.Out, map[string]any{
					"status": "deleted",
					"id":     id,
				})
			}
			fmt.Fprintf(app.Out, "Deleted command %q\n", id)
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output as JSON")
	return cmd
}
