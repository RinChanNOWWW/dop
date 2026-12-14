package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newValidateCmd(app *App) *cobra.Command {
	var jsonOutput bool

	cmd := &cobra.Command{
		Use:   "validate [command-id]",
		Short: "Validate YAML shortcut command definitions",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			_, repo, err := app.openWorkspace()
			if err != nil {
				return err
			}

			if len(args) == 1 {
				command, err := repo.Get(args[0])
				if err != nil {
					if jsonOutput {
						_ = writeJSON(app.Out, map[string]any{"valid": false, "error": err.Error()})
					}
					return err
				}
				if jsonOutput {
					return writeJSON(app.Out, map[string]any{"valid": true, "command": command.ID, "source_path": command.SourcePath})
				}
				fmt.Fprintf(app.Out, "OK: %s (%s)\n", command.ID, command.SourcePath)
				return nil
			}

			issues, err := repo.ValidateAll()
			if err != nil {
				return err
			}
			if jsonOutput {
				_ = writeJSON(app.Out, map[string]any{
					"valid":  len(issues) == 0,
					"issues": issues,
				})
				if len(issues) > 0 {
					return &ExitCodeError{Code: 1}
				}
				return nil
			}
			if len(issues) == 0 {
				fmt.Fprintln(app.Out, "All command definitions are valid.")
				return nil
			}
			for _, issue := range issues {
				fmt.Fprintf(app.ErrOut, "INVALID %s: %s\n", issue.File, issue.Error)
			}
			return &ExitCodeError{Code: 1}
		},
	}

	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output as JSON")
	return cmd
}
