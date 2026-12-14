package cli

import (
	"fmt"

	"github.com/dop-engine/dop/internal/version"
	"github.com/spf13/cobra"
)

func newVersionCmd(app *App) *cobra.Command {
	var jsonOutput bool

	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print dop version information",
		RunE: func(c *cobra.Command, args []string) error {
			if jsonOutput {
				return writeJSON(app.Out, map[string]string{
					"version":    version.Version,
					"commit":     version.Commit,
					"build_time": version.BuildTime,
				})
			}
			fmt.Fprintln(app.Out, version.Full())
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output as JSON")
	return cmd
}
